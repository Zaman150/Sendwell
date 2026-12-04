package leadfinder

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: the US CMS NPI registry lists every practice and practitioner that
// bills US healthcare, with address, phone and the person responsible. It is
// public, free and keyless, so health searches in the US read it beside the map.

const (
	npiURL     = "https://npiregistry.cms.hhs.gov/api/"
	censusURL  = "https://geocoding.geo.census.gov/geocoder/locations/addressbatch"
	npiPage    = 200
	npiMaxSkip = 1000
	// npiStateKM2 is an area wide enough to search its whole state rather than one city.
	npiStateKM2       = 20000
	nominatimReverse  = "https://nominatim.openstreetmap.org/reverse"
	placeAtCacheLimit = 2000
)

// ErrOutsideCoverage means the source does not cover the place or kind of business searched.
var ErrOutsideCoverage = errors.New("this source does not cover that place or kind of business")

// areaPlace is where a search area lies, read off its centre.
type areaPlace struct {
	Country string // ISO code, upper case
	State   string // US state code, empty elsewhere
	City    string
	Zip3    string // first three digits of a US postcode, the metro area NPI searches by
}

var placeAtCache sync.Map // "lat,lng" rounded -> areaPlace

// placeAt reverse-geocodes a point through Nominatim, cached per ~1 km.
func placeAt(ctx context.Context, ua string, c models.LatLng) (areaPlace, error) {
	key := fmt.Sprintf("%.2f,%.2f", c.Lat, c.Lng)
	if v, ok := placeAtCache.Load(key); ok {
		return v.(areaPlace), nil
	}
	nominatimMu.Lock()
	wait := time.Until(nominatimNext)
	nominatimNext = time.Now().Add(max(wait, 0) + 1100*time.Millisecond)
	nominatimMu.Unlock()
	if wait > 0 {
		select {
		case <-ctx.Done():
			return areaPlace{}, ctx.Err()
		case <-time.After(wait):
		}
	}
	v := url.Values{"lat": {strconv.FormatFloat(c.Lat, 'f', 5, 64)}, "lon": {strconv.FormatFloat(c.Lng, 'f', 5, 64)},
		"format": {"jsonv2"}, "zoom": {"18"}, "accept-language": {"en"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nominatimReverse+"?"+v.Encode(), nil)
	if err != nil {
		return areaPlace{}, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return areaPlace{}, errors.New("the location lookup did not answer; try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return areaPlace{}, statusErr(resp.StatusCode)
	}
	var body struct {
		Address map[string]string `json:"address"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return areaPlace{}, errors.New("the location lookup sent an answer that could not be read")
	}
	a := body.Address
	p := areaPlace{Country: strings.ToUpper(a["country_code"]), City: firstNonEmpty(a["city"], a["town"], a["village"])}
	if iso := a["ISO3166-2-lvl4"]; p.Country == "US" && strings.HasPrefix(iso, "US-") {
		p.State = strings.TrimPrefix(iso, "US-")
		if zip := a["postcode"]; len(zip) >= 5 && strings.Trim(zip[:5], "0123456789") == "" {
			p.Zip3 = zip[:3]
		}
	}
	if p.Country != "" {
		n := 0
		placeAtCache.Range(func(any, any) bool { n++; return n < placeAtCacheLimit })
		if n < placeAtCacheLimit {
			placeAtCache.Store(key, p)
		}
	}
	return p, nil
}

// NPISource searches the NPI registry for the health categories it covers, in the US.
type NPISource struct{ UA string }

func (NPISource) ID() models.LeadProvider { return models.LeadProviderNPI }

type npiAddress struct {
	Line1   string `json:"address_1"`
	Line2   string `json:"address_2"`
	City    string `json:"city"`
	State   string `json:"state"`
	Postal  string `json:"postal_code"`
	Country string `json:"country_code"`
	Phone   string `json:"telephone_number"`
	Purpose string `json:"address_purpose"`
}

type npiResult struct {
	Number string `json:"number"`
	Type   string `json:"enumeration_type"`
	Basic  struct {
		OrgName     string `json:"organization_name"`
		First       string `json:"first_name"`
		Middle      string `json:"middle_name"`
		Last        string `json:"last_name"`
		Credential  string `json:"credential"`
		Status      string `json:"status"`
		OfficialFst string `json:"authorized_official_first_name"`
		OfficialLst string `json:"authorized_official_last_name"`
		OfficialTtl string `json:"authorized_official_title_or_position"`
		OfficialCrd string `json:"authorized_official_credential"`
		OfficialTel string `json:"authorized_official_telephone_number"`
	} `json:"basic"`
	Addresses  []npiAddress `json:"addresses"`
	Taxonomies []struct {
		Desc    string `json:"desc"`
		Primary bool   `json:"primary"`
	} `json:"taxonomies"`
}

// location is the practice address, the mailing one when none is listed.
func (r npiResult) location() npiAddress {
	for _, a := range r.Addresses {
		if a.Purpose == "LOCATION" {
			return a
		}
	}
	if len(r.Addresses) > 0 {
		return r.Addresses[0]
	}
	return npiAddress{}
}

func (r npiResult) specialty() string {
	for _, t := range r.Taxonomies {
		if t.Primary {
			return t.Desc
		}
	}
	if len(r.Taxonomies) > 0 {
		return r.Taxonomies[0].Desc
	}
	return ""
}

// primaryIn reports whether the record's primary taxonomy is one searched, so a
// practice that only lists the speciality beside its main one stays out.
func (r npiResult) primaryIn(terms []string) bool {
	desc := strings.ToLower(r.specialty())
	for _, t := range terms {
		if strings.Contains(desc, strings.ToLower(strings.TrimSuffix(t, "*"))) {
			return true
		}
	}
	return false
}

func npiCursor(c string) (term, skip int) {
	if a, b, ok := strings.Cut(c, ":"); ok {
		term, _ = strconv.Atoi(a)
		skip, _ = strconv.Atoi(b)
	}
	return max(term, 0), max(skip, 0)
}

func (n NPISource) Search(ctx context.Context, q Query) (*Page, error) {
	if q.Category == nil || len(q.Category.NPI) == 0 || q.Area.Bounds == WorldArea.Bounds {
		return nil, ErrOutsideCoverage
	}
	center := areaCenter(q.Area)
	place, err := placeAt(ctx, n.UA, center)
	if err != nil {
		return nil, err
	}
	if place.Country != "US" || place.State == "" {
		return nil, ErrOutsideCoverage
	}
	// A metro reads its ZIP prefix, so Miami Beach and Coral Gables count for Miami.
	city, zip3 := place.City, place.Zip3
	if zip3 != "" {
		city = ""
	}
	if AreaKM2(q.Area.Bounds) > npiStateKM2 {
		city, zip3 = "", ""
	}
	term, skip := npiCursor(q.Cursor)
	if term >= len(q.Category.NPI) {
		return &Page{}, nil
	}
	results, err := n.fetch(ctx, q.Category.NPI[term], city, zip3, place.State, skip)
	if err != nil {
		return nil, err
	}
	next := ""
	switch {
	case len(results) == npiPage && skip+npiPage <= npiMaxSkip:
		next = fmt.Sprintf("%d:%d", term, skip+npiPage)
	case term+1 < len(q.Category.NPI):
		next = fmt.Sprintf("%d:0", term+1)
	}
	leads := npiLeads(results, city, zip3, place.State, q.Category, center)
	n.locate(ctx, leads)
	return &Page{Leads: leads, NextCursor: next, InPlace: zip3 != "" && q.Location != ""}, nil
}

// locate pins each lead at its street address with the free US Census batch
// geocoder; a lead it cannot place keeps the area's centre.
func (n NPISource) locate(ctx context.Context, leads []models.Lead) {
	if len(leads) == 0 {
		return
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("addressFile", "addresses.csv")
	if err != nil {
		return
	}
	cw := csv.NewWriter(fw)
	for i, l := range leads {
		_ = cw.Write([]string{strconv.Itoa(i), l.Street, l.City, l.Region, l.Postcode})
	}
	cw.Flush()
	_ = mw.WriteField("benchmark", "Public_AR_Current")
	if mw.Close() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, censusURL, &body)
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", n.UA)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		log.Debug().Err(err).Msg("leadfinder: census geocoder did not answer")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	cr := csv.NewReader(io.LimitReader(resp.Body, 4<<20))
	cr.FieldsPerRecord = -1
	for {
		rec, err := cr.Read()
		if err != nil {
			return
		}
		if len(rec) < 6 || rec[2] != "Match" {
			continue
		}
		i, err := strconv.Atoi(rec[0])
		lng, lat, ok := strings.Cut(rec[5], ",")
		if err != nil || !ok || i < 0 || i >= len(leads) {
			continue
		}
		x, ex := strconv.ParseFloat(lng, 64)
		y, ey := strconv.ParseFloat(lat, 64)
		if ex == nil && ey == nil {
			leads[i].Latitude, leads[i].Longitude = y, x
		}
	}
}

func (n NPISource) fetch(ctx context.Context, taxonomy, city, zip3, state string, skip int) ([]npiResult, error) {
	v := url.Values{"version": {"2.1"}, "taxonomy_description": {taxonomy}, "state": {state},
		"limit": {strconv.Itoa(npiPage)}, "skip": {strconv.Itoa(skip)}}
	if city != "" {
		v.Set("city", city)
	}
	if zip3 != "" {
		v.Set("postal_code", zip3+"*")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, npiURL+"?"+v.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", n.UA)
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil, errors.New("the NPI registry did not answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusErr(resp.StatusCode)
	}
	var body struct {
		Results []npiResult `json:"results"`
		Errors  []struct {
			Description string `json:"description"`
		} `json:"Errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&body); err != nil {
		return nil, errors.New("the NPI registry sent an answer that could not be read")
	}
	if len(body.Errors) > 0 && len(body.Results) == 0 {
		return nil, errors.New("the NPI registry refused the search: " + body.Errors[0].Description)
	}
	return body.Results, nil
}

// npiRecord is the registry's public page for one NPI number.
func npiRecord(number string) string {
	return "https://npiregistry.cms.hhs.gov/provider-view/" + number
}

// npiAddrKey is one street address, so a practice and the people at it meet.
func npiAddrKey(a npiAddress) string {
	zip := a.Postal
	if len(zip) > 5 {
		zip = zip[:5]
	}
	return strings.Join(strings.Fields(strings.ToUpper(a.Line1)), " ") + "|" + zip
}

func npiPersonName(first, middle, last, cred string) (name, firstName, lastName string) {
	firstName, lastName = titleWords(strings.ToLower(first)), titleWords(strings.ToLower(last))
	name = strings.TrimSpace(firstName + " " + titleWords(strings.ToLower(middle)) + " " + lastName)
	name = strings.Join(strings.Fields(name), " ")
	if c := strings.Trim(strings.TrimSpace(cred), "-"); c != "" {
		name += ", " + c
	}
	return name, firstName, lastName
}

func npiPhone(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(d) == 10 {
		return "+1" + d
	}
	return strings.TrimSpace(s)
}

// npiLeads turns registry records into practices, each with the practitioners
// registered at its address; a practitioner with no practice record is a lead of their own.
func npiLeads(results []npiResult, city, zip3, state string, c *Category, at models.LatLng) []models.Lead {
	var leads []models.Lead
	byAddr := map[string]int{}
	inPlace := func(a npiAddress) bool {
		return strings.EqualFold(a.State, state) && (city == "" || strings.EqualFold(a.City, city)) &&
			strings.HasPrefix(a.Postal, zip3)
	}
	base := func(r npiResult, a npiAddress, name string) models.Lead {
		street := strings.TrimSpace(titleWords(strings.ToLower(a.Line1)) + " " + titleWords(strings.ToLower(a.Line2)))
		zip := a.Postal
		if len(zip) > 5 {
			zip = zip[:5]
		}
		cityName := titleWords(strings.ToLower(a.City))
		return models.Lead{Provider: models.LeadProviderNPI, ExternalID: r.Number, Name: name, Category: r.specialty(),
			Categories: []string{c.Label}, Street: street, City: cityName, Region: a.State, Postcode: zip, Country: "US",
			Address: strings.Join([]string{street, cityName, strings.TrimSpace(a.State + " " + zip)}, ", "),
			Phone:   npiPhone(a.Phone), Latitude: at.Lat, Longitude: at.Lng, Socials: map[string]string{}}
	}
	for _, r := range results {
		a := r.location()
		if r.Type != "NPI-2" || r.Basic.OrgName == "" || !inPlace(a) || !r.primaryIn(c.NPI) || (r.Basic.Status != "" && r.Basic.Status != "A") {
			continue
		}
		l := base(r, a, titleWords(strings.ToLower(r.Basic.OrgName)))
		if r.Basic.OfficialLst != "" {
			name, first, last := npiPersonName(r.Basic.OfficialFst, "", r.Basic.OfficialLst, r.Basic.OfficialCrd)
			p := toLeadPerson(FoundPerson{Name: name, First: first, Last: last, Title: titleWords(strings.ToLower(r.Basic.OfficialTtl)),
				Phone: npiPhone(r.Basic.OfficialTel), Source: models.LeadPersonRegistry, URL: npiRecord(r.Number)})
			l.People = append(l.People, p)
		}
		if _, ok := byAddr[npiAddrKey(a)]; !ok {
			byAddr[npiAddrKey(a)] = len(leads)
		}
		leads = append(leads, l)
	}
	if c.NPIOrgsOnly {
		return leads
	}
	for _, r := range results {
		a := r.location()
		if r.Type != "NPI-1" || r.Basic.Last == "" || !inPlace(a) || !r.primaryIn(c.NPI) || (r.Basic.Status != "" && r.Basic.Status != "A") {
			continue
		}
		name, first, last := npiPersonName(r.Basic.First, r.Basic.Middle, r.Basic.Last, r.Basic.Credential)
		p := toLeadPerson(FoundPerson{Name: name, First: first, Last: last, Title: r.specialty(), Phone: npiPhone(a.Phone),
			Source: models.LeadPersonRegistry, URL: npiRecord(r.Number)})
		if i, ok := byAddr[npiAddrKey(a)]; ok {
			leads[i].People = append(leads[i].People, p)
			continue
		}
		l := base(r, a, name)
		l.People = []models.LeadPerson{p}
		byAddr[npiAddrKey(a)] = len(leads)
		leads = append(leads, l)
	}
	return leads
}

func init() {
	providerMeta[models.LeadProviderNPI] = ProviderInfo{
		Name:        "NPI registry (US healthcare)",
		Description: "Every US practice and practitioner registered with CMS, with address, phone and the person responsible. Free and keyless; health categories in the US only.",
		PageSize:    npiPage, MaxPages: 30,
		Fields: []string{"name", "address", "phone", "specialty", "people"},
	}
}

// fillAreaCountry gives leads the country of the place searched when their
// source sent none, so their phone numbers are read in the right country.
func (s *Service) fillAreaCountry(ctx context.Context, search *models.LeadSearch, leads []models.Lead) {
	if search.Area.Bounds == WorldArea.Bounds || s.geocoder == nil {
		return
	}
	cc := strings.ToUpper(search.Country)
	for i := range leads {
		if leads[i].Country != "" {
			continue
		}
		if cc == "" {
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			p, err := placeAt(pctx, s.geocoder.userAgent, areaCenter(search.Area))
			cancel()
			if err != nil || p.Country == "" {
				return
			}
			cc = p.Country
		}
		leads[i].Country = cc
	}
}

// saveListedPeople keeps the people a source listed with each lead (the NPI registry's practitioners).
func (s *Service) saveListedPeople(ctx context.Context, orgID uuid.UUID, leads []models.Lead, ids []uuid.UUID) {
	var with []uuid.UUID
	for i, l := range leads {
		if len(l.People) > 0 && i < len(ids) {
			with = append(with, ids[i])
		}
	}
	if len(with) == 0 {
		return
	}
	existing, err := s.Repo.PeopleForLeads(ctx, orgID, with)
	if err != nil {
		log.Warn().Err(err).Msg("leadfinder: could not read the people of listed leads")
		return
	}
	for i, l := range leads {
		if len(l.People) == 0 || i >= len(ids) {
			continue
		}
		have := map[string]bool{}
		for _, p := range existing[ids[i]] {
			have[p.NameKey] = true
		}
		var add []models.LeadPerson
		for _, p := range l.People {
			if p.NameKey != "" && !have[p.NameKey] {
				have[p.NameKey] = true
				add = append(add, p)
			}
		}
		if len(add) == 0 {
			continue
		}
		if _, err := s.Repo.SavePeople(ctx, orgID, ids[i], add); err != nil {
			log.Warn().Err(err).Msg("leadfinder: could not save the people a source listed")
		}
	}
}
