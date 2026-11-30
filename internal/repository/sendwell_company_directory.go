package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DirectoryCompany is one company in the instance's company directory.
type DirectoryCompany struct {
	Source      string
	SourceID    string
	Name        string
	Domain      string
	Industry    string
	SizeMin     *int
	SizeMax     *int
	Founded     *int
	Locality    string
	Region      string
	Country     string
	CountryCode string
	LinkedInURL string
}

// DirectoryQuery searches the directory. Zero values are no filter.
type DirectoryQuery struct {
	Text         string
	CountryCode  string
	EmployeesMin int
	EmployeesMax int
	FoundedMin   int
	FoundedMax   int
	Limit        int
	Offset       int
}

// CompanyDirectoryRepository reads and loads the company directory, instance
// reference data imported from an open dataset and shared by every workspace.
type CompanyDirectoryRepository struct{ db *pgxpool.Pool }

// NewCompanyDirectoryRepository builds the repository.
func NewCompanyDirectoryRepository(db *pgxpool.Pool) *CompanyDirectoryRepository {
	return &CompanyDirectoryRepository{db: db}
}

const directoryColumns = `source, source_id, name, domain, industry, size_min, size_max, founded, locality, region, country, country_code, linkedin_url`

func scanDirectory(rows pgx.Rows) ([]DirectoryCompany, error) {
	defer rows.Close()
	out := []DirectoryCompany{}
	for rows.Next() {
		var c DirectoryCompany
		if err := rows.Scan(&c.Source, &c.SourceID, &c.Name, &c.Domain, &c.Industry, &c.SizeMin, &c.SizeMax, &c.Founded,
			&c.Locality, &c.Region, &c.Country, &c.CountryCode, &c.LinkedInURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Search finds companies by words in their name or industry, a country, a
// head-count range and founding years. A range filter leaves out companies
// whose value is unknown, the way a company database does.
func (r *CompanyDirectoryRepository) Search(ctx context.Context, q DirectoryQuery) ([]DirectoryCompany, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 100
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+directoryColumns+` FROM company_directory
		WHERE ($1 = '' OR search @@ websearch_to_tsquery('simple', $1))
		  AND ($2 = '' OR country_code = $2)
		  AND ($3 = 0 OR COALESCE(size_max, size_min) >= $3)
		  AND ($4 = 0 OR size_min <= $4)
		  AND ($5 = 0 OR founded >= $5)
		  AND ($6 = 0 OR founded <= $6)
		ORDER BY (domain = ''), size_max DESC NULLS LAST, name, source_id
		LIMIT $7 OFFSET $8`,
		q.Text, q.CountryCode, q.EmployeesMin, q.EmployeesMax, q.FoundedMin, q.FoundedMax, q.Limit, q.Offset)
	if err != nil {
		return nil, err
	}
	return scanDirectory(rows)
}

// Get reads one company.
func (r *CompanyDirectoryRepository) Get(ctx context.Context, source, id string) (*DirectoryCompany, error) {
	rows, err := r.db.Query(ctx, `SELECT `+directoryColumns+` FROM company_directory WHERE source = $1 AND source_id = $2`, source, id)
	if err != nil {
		return nil, err
	}
	out, err := scanDirectory(rows)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

// SourceCount is how many companies one dataset holds.
type SourceCount struct {
	Source     string    `json:"source"`
	Companies  int64     `json:"companies"`
	ImportedAt time.Time `json:"imported_at"`
}

// Counts is the directory by dataset.
func (r *CompanyDirectoryRepository) Counts(ctx context.Context) ([]SourceCount, error) {
	rows, err := r.db.Query(ctx, `SELECT source, count(*), max(imported_at) FROM company_directory GROUP BY source ORDER BY source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SourceCount{}
	for rows.Next() {
		var c SourceCount
		if err := rows.Scan(&c.Source, &c.Companies, &c.ImportedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// HasRows reports whether anything was imported.
func (r *CompanyDirectoryRepository) HasRows(ctx context.Context) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_directory)`).Scan(&ok)
	return ok, err
}

// Import upserts a batch through a staging table, so a re-import of a newer
// release of the same dataset updates rows in place.
func (r *CompanyDirectoryRepository) Import(ctx context.Context, batch []DirectoryCompany) (int, error) {
	if len(batch) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE company_directory_stage (LIKE company_directory INCLUDING DEFAULTS EXCLUDING GENERATED) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE company_directory_stage DROP COLUMN search`); err != nil {
		return 0, err
	}
	now := time.Now()
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"company_directory_stage"},
		[]string{"source", "source_id", "name", "domain", "industry", "size_min", "size_max", "founded", "locality", "region", "country", "country_code", "linkedin_url", "imported_at"},
		pgx.CopyFromSlice(len(batch), func(i int) ([]any, error) {
			c := batch[i]
			return []any{c.Source, c.SourceID, c.Name, c.Domain, c.Industry, c.SizeMin, c.SizeMax, c.Founded, c.Locality, c.Region, c.Country, c.CountryCode, c.LinkedInURL, now}, nil
		}))
	if err != nil {
		return 0, fmt.Errorf("copy: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO company_directory (source, source_id, name, domain, industry, size_min, size_max, founded, locality, region, country, country_code, linkedin_url, imported_at)
		SELECT DISTINCT ON (source, source_id) source, source_id, name, domain, industry, size_min, size_max, founded, locality, region, country, country_code, linkedin_url, imported_at
		FROM company_directory_stage
		ON CONFLICT (source, source_id) DO UPDATE SET
		    name = EXCLUDED.name, domain = EXCLUDED.domain, industry = EXCLUDED.industry, size_min = EXCLUDED.size_min,
		    size_max = EXCLUDED.size_max, founded = EXCLUDED.founded, locality = EXCLUDED.locality, region = EXCLUDED.region,
		    country = EXCLUDED.country, country_code = EXCLUDED.country_code, linkedin_url = EXCLUDED.linkedin_url,
		    imported_at = EXCLUDED.imported_at`); err != nil {
		return 0, err
	}
	return int(n), tx.Commit(ctx)
}
