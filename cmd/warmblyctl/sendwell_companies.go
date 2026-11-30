package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/warmbly/warmbly/internal/app/leadfinder"
	"github.com/warmbly/warmbly/internal/repository"
)

// Sendwell: the company directory a lead search without a location reads. It
// is loaded from an open dataset (People Data Labs' free company dataset by
// default) and shared by every workspace on the instance.

func runCompanies(ctx context.Context, args []string) error {
	if len(args) == 0 {
		companiesUsage(os.Stderr)
		return errors.New("`companies` needs a subcommand. Pick one from the list above.")
	}
	switch args[0] {
	case "help", "-h", "--help":
		companiesUsage(os.Stdout)
		return nil
	case "import":
		return runCompaniesImport(ctx, args[1:])
	case "status":
		return runCompaniesStatus(ctx, args[1:])
	}
	companiesUsage(os.Stderr)
	return fmt.Errorf("unknown subcommand `companies %s`. Pick one from the list above.", args[0])
}

func companiesUsage(w *os.File) {
	fmt.Fprint(w, "Load the company directory that lead searches without a location read.\n\nUsage:\n  warmblyctl companies <subcommand> [flags]\n\nSubcommands:\n")
	for _, c := range commands {
		if strings.HasPrefix(c.name, "companies ") {
			fmt.Fprintf(w, "  %-28s %s\n    %s\n", strings.TrimPrefix(c.name, "companies "), c.summary, c.example)
		}
	}
}

func runCompaniesStatus(ctx context.Context, args []string) error {
	fs := newFlagSet("companies status")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	rows, err := c.db.Pool.Query(ctx, `SELECT source, count(*), max(imported_at) FROM company_directory GROUP BY source ORDER BY source`)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var src string
		var n int64
		var at any
		if err := rows.Scan(&src, &n, &at); err != nil {
			return err
		}
		found = true
		fmt.Printf("%-12s %12d companies  imported %v\n", src, n, at)
	}
	if !found {
		fmt.Println("The company directory is empty. Load one with `warmblyctl companies import --file <dataset>`.")
	}
	return rows.Err()
}

// companyColumns are the header names each field is read from, first match wins.
var companyColumns = map[string][]string{
	"id":       {"id", "company_id", "pdl_id"},
	"name":     {"name", "company_name", "company"},
	"domain":   {"website", "domain", "url", "company_website"},
	"industry": {"industry", "industries"},
	"size":     {"size", "company_size", "size_range", "employees", "employee_count"},
	"founded":  {"founded", "year_founded", "founded_year"},
	"locality": {"locality", "city"},
	"region":   {"region", "state"},
	"country":  {"country", "country_name"},
	"linkedin": {"linkedin_url", "linkedin"},
}

func runCompaniesImport(ctx context.Context, args []string) error {
	fs := newFlagSet("companies import")
	file := fs.String("file", "", "the dataset: CSV (comma or pipe separated) or JSON lines, optionally .gz")
	source := fs.String("source", "pdl", "a short name for the dataset; a re-import of the same source updates its rows")
	country := fs.String("country", "", "only import companies in this country (ISO code or name)")
	limit := fs.Int("limit", 0, "stop after this many companies; 0 is all")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noExtraArgs(fs); err != nil {
		return err
	}
	if strings.TrimSpace(*file) == "" {
		return errors.New("--file is required")
	}
	only := ""
	if *country != "" {
		if only = leadfinder.CountryCode(*country); only == "" {
			return fmt.Errorf("unknown country %q", *country)
		}
	}
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var r io.Reader = bufio.NewReaderSize(f, 1<<20)
	name := strings.ToLower(*file)
	if strings.HasSuffix(name, ".gz") {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		defer func() { _ = gz.Close() }()
		r = gz
		name = strings.TrimSuffix(name, ".gz")
	}
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	repo := repository.NewCompanyDirectoryRepository(c.db.Pool)

	const batchSize = 20000
	batch := make([]repository.DirectoryCompany, 0, batchSize)
	total, skipped := 0, 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := repo.Import(ctx, batch); err != nil {
			return err
		}
		total += len(batch)
		batch = batch[:0]
		fmt.Fprintf(os.Stderr, "\r%d companies imported", total)
		return nil
	}
	add := func(get func(field string) string) error {
		co, ok := directoryRow(*source, get)
		if !ok || (only != "" && co.CountryCode != only) {
			skipped++
			return nil
		}
		batch = append(batch, co)
		if len(batch) >= batchSize {
			return flush()
		}
		return nil
	}
	done := func() bool { return *limit > 0 && total+len(batch) >= *limit }

	if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".ndjson") {
		dec := json.NewDecoder(r)
		for !done() {
			var rec map[string]any
			if err := dec.Decode(&rec); err == io.EOF {
				break
			} else if err != nil {
				return fmt.Errorf("reading %s: %w", *file, err)
			}
			if err := add(func(field string) string { return jsonField(rec, companyColumns[field]) }); err != nil {
				return err
			}
		}
	} else {
		br := bufio.NewReader(r)
		head, err := br.Peek(4096)
		if err != nil && err != io.EOF {
			return err
		}
		cr := csv.NewReader(br)
		cr.ReuseRecord = true
		cr.LazyQuotes = true
		cr.FieldsPerRecord = -1
		if first, _, _ := strings.Cut(string(head), "\n"); strings.Count(first, "|") > strings.Count(first, ",") {
			cr.Comma = '|'
		}
		header, err := cr.Read()
		if err != nil {
			return fmt.Errorf("reading the header of %s: %w", *file, err)
		}
		at := map[string]int{}
		for field, names := range companyColumns {
			at[field] = -1
			for _, n := range names {
				for i, h := range header {
					if at[field] < 0 && strings.EqualFold(strings.TrimSpace(strings.Trim(h, "\ufeff\"")), n) {
						at[field] = i
					}
				}
			}
		}
		if at["name"] < 0 {
			return fmt.Errorf("%s has no name column; its header is %v", *file, header)
		}
		for !done() {
			rec, err := cr.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				skipped++
				continue
			}
			if err := add(func(field string) string {
				if i := at[field]; i >= 0 && i < len(rec) {
					return strings.TrimSpace(rec[i])
				}
				return ""
			}); err != nil {
				return err
			}
		}
	}
	if err := flush(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\rImported %d companies from %s as %q (%d skipped).\n", total, *file, *source, skipped)
	return nil
}

func jsonField(rec map[string]any, names []string) string {
	for _, n := range names {
		switch v := rec[n].(type) {
		case string:
			return strings.TrimSpace(v)
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return ""
}

// directoryRow reads one dataset record; ok is false when it has no name.
func directoryRow(source string, get func(string) string) (repository.DirectoryCompany, bool) {
	name := get("name")
	if name == "" {
		return repository.DirectoryCompany{}, false
	}
	domain := strings.ToLower(get("domain"))
	domain = strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
	domain = strings.TrimPrefix(strings.TrimSuffix(domain, "/"), "www.")
	if i := strings.IndexByte(domain, '/'); i > 0 {
		domain = domain[:i]
	}
	country := get("country")
	co := repository.DirectoryCompany{Source: source, Name: clipField(name, 300), Domain: clipField(domain, 253),
		Industry: clipField(get("industry"), 200), Locality: clipField(get("locality"), 120), Region: clipField(get("region"), 120),
		Country: clipField(strings.ToLower(country), 80), CountryCode: leadfinder.CountryCode(country), LinkedInURL: clipField(get("linkedin"), 300)}
	co.SizeMin, co.SizeMax = parseSize(get("size"))
	if y, err := strconv.Atoi(strings.TrimSuffix(get("founded"), ".0")); err == nil && y > 1000 && y < 2200 {
		co.Founded = &y
	}
	co.SourceID = get("id")
	if co.SourceID == "" {
		key := domain
		if key == "" {
			key = strings.ToLower(name) + "|" + co.CountryCode
		}
		sum := sha1.Sum([]byte(key))
		co.SourceID = hex.EncodeToString(sum[:10])
	}
	return co, true
}

// parseSize reads "11-50", "10001+" or a plain count.
func parseSize(s string) (lo, hi *int) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return nil, nil
	}
	num := func(v string) *int {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 0 {
			return nil
		}
		return &n
	}
	if strings.HasSuffix(s, "+") {
		return num(strings.TrimSuffix(s, "+")), nil
	}
	if a, b, ok := strings.Cut(s, "-"); ok {
		return num(a), num(b)
	}
	n := num(strings.TrimSuffix(s, ".0"))
	return n, n
}

func clipField(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
