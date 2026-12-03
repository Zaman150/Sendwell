package companydir

import (
	"archive/zip"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Sendwell: official company registers as datasets, next to People Data Labs'.
// Their CSV headers are matched like any other; a register adds the country
// all its companies are in, which rows are closed companies, and how it writes
// head counts.

// registerColumns are each register's header names per field, added after the generic ones.
var registerColumns = map[string][]string{
	// UK Companies House (BasicCompanyData), France's SIRENE (StockUniteLegale), Norway's Enhetsregisteret.
	"id":       {"companynumber", "siren", "organisasjonsnummer"},
	"name":     {"companyname", "denominationunitelegale", "navn"},
	"domain":   {"hjemmeside"},
	"industry": {"siccode.sictext_1", "naeringskode1.beskrivelse", "activiteprincipaleunitelegale"},
	"size":     {"antallansatte", "trancheeffectifsunitelegale"},
	"founded":  {"incorporationdate", "datecreationunitelegale", "stiftelsesdato"},
	"locality": {"regaddress.posttown", "forretningsadresse.poststed"},
	"region":   {"regaddress.county", "forretningsadresse.kommune"},
	"country":  {"forretningsadresse.landkode"},
	"status":   {"companystatus", "etatadministratifunitelegale", "konkurs"},
	"winding":  {"underavvikling"},
}

// register is what a dataset's header says about the register it came from.
type register struct {
	// source names the dataset when the import does not.
	source string
	// country is the ISO code every company is in, for rows that do not say.
	country string
	// sireneSize reads head counts as SIRENE's tranche codes.
	sireneSize bool
}

// detectRegister names the register a header comes from, the zero value for none.
func detectRegister(header []string) register {
	has := map[string]bool{}
	for _, h := range header {
		has[normHeader(h)] = true
	}
	switch {
	case has["companynumber"] && has["companyname"]:
		return register{source: "companies_house", country: "GB"}
	case has["siren"] && has["denominationunitelegale"]:
		return register{source: "sirene", country: "FR", sireneSize: true}
	case has["organisasjonsnummer"] && has["navn"]:
		return register{source: "brreg", country: "NO"}
	}
	return register{}
}

func normHeader(h string) string {
	return strings.ToLower(strings.TrimSpace(strings.Trim(h, "\ufeff\" ")))
}

// closed reports a register row for a company that has stopped trading.
func closed(status string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case s == "":
		return false
	case s == "c", s == "true", s == "ja": // SIRENE "cessée"; Enhetsregisteret bankrupt or winding up.
		return true
	case strings.HasPrefix(s, "dissolved"), strings.HasPrefix(s, "liquidation"), strings.Contains(s, "receivership"),
		strings.HasPrefix(s, "converted"), strings.HasPrefix(s, "removed"), strings.Contains(s, "insolvency"):
		return true
	}
	return false
}

// sireneTranches are SIRENE's head count bands.
var sireneTranches = map[string]string{
	"00": "0", "01": "1-2", "02": "3-5", "03": "6-9", "11": "10-19", "12": "20-49", "21": "50-99", "22": "100-199",
	"31": "200-249", "32": "250-499", "41": "500-999", "42": "1000-1999", "51": "2000-4999", "52": "5000-9999", "53": "10000+",
}

var yearIn = regexp.MustCompile(`\b(1[6-9]\d\d|20\d\d)\b`)

// foundedYear is the year in a date written any way the registers write it.
func foundedYear(s string) string {
	if m := yearIn.FindString(s); m != "" {
		return m
	}
	return s
}

// unzipLargestCSV saves a zip archive to a temporary file and returns its largest
// CSV entry; registers publish one CSV per archive. close removes the file.
func unzipLargestCSV(r io.Reader) (io.Reader, func(), error) {
	f, err := os.CreateTemp("", "companydir-*.zip")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = f.Close(); _ = os.Remove(f.Name()) }
	n, err := io.Copy(f, r)
	if err != nil {
		cleanup()
		return nil, nil, userErr("the archive could not be saved for reading")
	}
	zr, err := zip.NewReader(f, n)
	if err != nil {
		cleanup()
		return nil, nil, userErr("the file ends in .zip but is not a zip archive")
	}
	var csvs []*zip.File
	for _, e := range zr.File {
		if strings.HasSuffix(strings.ToLower(e.Name), ".csv") {
			csvs = append(csvs, e)
		}
	}
	if len(csvs) == 0 {
		cleanup()
		return nil, nil, userErr("the archive holds no CSV file")
	}
	sort.Slice(csvs, func(i, j int) bool { return csvs[i].UncompressedSize64 > csvs[j].UncompressedSize64 })
	rc, err := csvs[0].Open()
	if err != nil {
		cleanup()
		return nil, nil, userErr("the archive's CSV could not be opened")
	}
	return rc, func() { _ = rc.Close(); cleanup() }, nil
}
