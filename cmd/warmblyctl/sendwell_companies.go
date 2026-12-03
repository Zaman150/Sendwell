package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/warmbly/warmbly/internal/app/companydir"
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

func runCompaniesImport(ctx context.Context, args []string) error {
	fs := newFlagSet("companies import")
	file := fs.String("file", "", "the dataset: CSV (comma or pipe separated) or JSON lines, optionally .gz")
	source := fs.String("source", "", "a short name for the dataset; a re-import of the same source updates its rows (default: the register's own name, else pdl)")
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
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	res, err := companydir.Import(ctx, repository.NewCompanyDirectoryRepository(c.db.Pool), f, *file,
		companydir.Options{Source: *source, Country: *country, Limit: *limit},
		func(r companydir.Result) { fmt.Fprintf(os.Stderr, "\r%d companies imported", r.Imported) })
	if err != nil {
		return err
	}
	as := *source
	if as == "" {
		as = "its detected source"
	}
	fmt.Fprintf(os.Stderr, "\rImported %d companies from %s as %s (%d skipped).\n", res.Imported, *file, as, res.Skipped)
	return nil
}
