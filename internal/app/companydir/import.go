// Package companydir loads open company datasets into the instance's company
// directory, the table lead searches without a location read. The same import
// runs from `warmblyctl companies import` and from the admin panel.
package companydir

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/warmbly/warmbly/internal/app/leadfinder"
	"github.com/warmbly/warmbly/internal/repository"
)

// UserError is a reason an import failed that an operator can act on, safe to show.
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

func userErr(format string, a ...any) error { return &UserError{Msg: fmt.Sprintf(format, a...)} }

// Importer writes a batch of companies. Implemented by repository.CompanyDirectoryRepository.
type Importer interface {
	Import(ctx context.Context, batch []repository.DirectoryCompany) (int, error)
}

// Options is what one import loads.
type Options struct {
	// Source names the dataset; a re-import of the same source updates its rows.
	Source string
	// Country keeps only companies in this country (ISO code or name); empty keeps all.
	Country string
	// Limit stops after this many companies; 0 is all.
	Limit int
	// WebsitesOnly skips companies with no website, which enrichment cannot read.
	WebsitesOnly bool
}

// Result is how an import went.
type Result struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// columns are the header names each field is read from, first match wins.
var columns = map[string][]string{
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

const batchSize = 20000

// Import reads a dataset from r and loads it. name is the file name, which
// says the format: .json, .jsonl or .ndjson for JSON lines, anything else CSV
// (comma or pipe separated); a .gz ending is decompressed. progress, when set,
// is called after each batch with the running total.
func Import(ctx context.Context, repo Importer, r io.Reader, name string, opts Options, progress func(Result)) (Result, error) {
	var res Result
	source := strings.TrimSpace(opts.Source)
	named := source != ""
	if source == "" {
		source = "pdl"
	}
	only := ""
	if strings.TrimSpace(opts.Country) != "" {
		if only = leadfinder.CountryCode(opts.Country); only == "" {
			return res, userErr("unknown country %q", opts.Country)
		}
	}
	r = bufio.NewReaderSize(r, 1<<20)
	name = strings.ToLower(name)
	if strings.HasSuffix(name, ".gz") {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return res, userErr("the file ends in .gz but is not gzip")
		}
		defer func() { _ = gz.Close() }()
		r = gz
		name = strings.TrimSuffix(name, ".gz")
	}
	// Registers publish their CSV inside a zip archive.
	if strings.HasSuffix(name, ".zip") {
		inner, closeZip, err := unzipLargestCSV(r)
		if err != nil {
			return res, err
		}
		defer closeZip()
		r = inner
		name = strings.TrimSuffix(name, ".zip") + ".csv"
	}
	batch := make([]repository.DirectoryCompany, 0, batchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := repo.Import(ctx, batch); err != nil {
			return err
		}
		res.Imported += len(batch)
		batch = batch[:0]
		if progress != nil {
			progress(res)
		}
		return nil
	}
	add := func(get func(string) string) error {
		co, ok := Row(source, get)
		if !ok || (only != "" && co.CountryCode != only) || (opts.WebsitesOnly && co.Domain == "") {
			res.Skipped++
			return nil
		}
		batch = append(batch, co)
		if len(batch) >= batchSize {
			return flush()
		}
		return nil
	}
	done := func() bool { return opts.Limit > 0 && res.Imported+len(batch) >= opts.Limit }

	if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".ndjson") {
		dec := json.NewDecoder(r)
		for !done() {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			var rec map[string]any
			if err := dec.Decode(&rec); err == io.EOF {
				break
			} else if err != nil {
				return res, userErr("the file is not valid JSON lines")
			}
			if err := add(func(field string) string { return jsonField(rec, columns[field]) }); err != nil {
				return res, err
			}
		}
	} else {
		br := bufio.NewReader(r)
		head, err := br.Peek(4096)
		if err != nil && err != io.EOF {
			return res, err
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
			return res, userErr("the file's header row could not be read")
		}
		reg := detectRegister(header)
		if reg.source != "" && !named {
			source = reg.source
		}
		at := map[string]int{}
		fields := map[string][]string{}
		for field, names := range columns {
			fields[field] = append(fields[field], names...)
		}
		for field, names := range registerColumns {
			fields[field] = append(fields[field], names...)
		}
		for field, names := range fields {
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
			return res, userErr("the file has no name column; its header is %s", strings.Join(header, ", "))
		}
		for !done() {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			rec, err := cr.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				res.Skipped++
				continue
			}
			cell := func(field string) string {
				if i := at[field]; i >= 0 && i < len(rec) {
					return strings.TrimSpace(rec[i])
				}
				return ""
			}
			if reg.source != "" && (closed(cell("status")) || closed(cell("winding"))) {
				res.Skipped++
				continue
			}
			if err := add(func(field string) string {
				v := cell(field)
				switch {
				case field == "country" && v == "":
					return reg.country
				case field == "size" && reg.sireneSize:
					return sireneTranches[v]
				case field == "founded":
					return foundedYear(v)
				}
				return v
			}); err != nil {
				return res, err
			}
		}
	}
	return res, flush()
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

// Row reads one dataset record; ok is false when it has no name.
func Row(source string, get func(string) string) (repository.DirectoryCompany, bool) {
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
	co := repository.DirectoryCompany{Source: source, Name: clip(name, 300), Domain: clip(domain, 253),
		Industry: clip(get("industry"), 200), Locality: clip(get("locality"), 120), Region: clip(get("region"), 120),
		Country: clip(strings.ToLower(country), 80), CountryCode: leadfinder.CountryCode(country), LinkedInURL: clip(get("linkedin"), 300)}
	co.SizeMin, co.SizeMax = ParseSize(get("size"))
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

// ParseSize reads "11-50", "10001+" or a plain count.
func ParseSize(s string) (lo, hi *int) {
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

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
