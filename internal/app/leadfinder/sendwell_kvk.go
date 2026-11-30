package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// KvKBase is the Dutch Chamber of Commerce API.
const KvKBase = "https://api.kvk.nl/api"

// KvK looks a Dutch company's legal form up in the Handelsregister through the
// KvK's paid API, so an eenmanszaak or VOF is never cold-emailed. Off unless
// KVK_API_KEY is set. Officers are not available through these APIs.
type KvK struct {
	Key    string
	Base   string
	Client *http.Client

	mu   sync.Mutex
	next time.Time
}

// NewKvK returns nil without a key, so the lookup stays off.
func NewKvK(key string) *KvK {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	return &KvK{Key: key, Base: KvKBase, Client: &http.Client{Timeout: 10 * time.Second}}
}

func (k *KvK) get(ctx context.Context, path string, q url.Values, into any) bool {
	k.mu.Lock()
	at := k.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	k.next = at.Add(250 * time.Millisecond)
	k.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Until(at)):
	}
	u := k.Base + path
	if q != nil {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	req.Header.Set("apikey", k.Key)
	resp, err := k.Client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into) == nil
}

// KvKProfile is what the Handelsregister says about a company.
type KvKProfile struct {
	Number    string
	LegalForm string
	// Employees is the registered head count; 0 when not given.
	Employees int
	// Founded is the year the company started; 0 when not given.
	Founded int
}

// LegalForm finds a company by name and city and returns its KvK number and
// legal form ("Eenmanszaak", "Besloten Vennootschap"). ok is false when it
// could not tell.
func (k *KvK) LegalForm(ctx context.Context, name, city string) (kvkNumber, form string, ok bool) {
	p, ok := k.Lookup(ctx, name, city)
	return p.Number, p.LegalForm, ok && p.LegalForm != ""
}

// Lookup finds a company by name and city and reads its basisprofiel. ok is
// false when no registration matched.
func (k *KvK) Lookup(ctx context.Context, name, city string) (KvKProfile, bool) {
	if k == nil || strings.TrimSpace(name) == "" {
		return KvKProfile{}, false
	}
	q := url.Values{"naam": {name}, "resultatenPerPagina": {"5"}}
	if city != "" {
		q.Set("plaats", city)
	}
	var found struct {
		Resultaten []struct {
			KvKNummer string `json:"kvkNummer"`
			Naam      string `json:"naam"`
		} `json:"resultaten"`
	}
	if !k.get(ctx, "/v2/zoeken", q, &found) || len(found.Resultaten) == 0 {
		return KvKProfile{}, false
	}
	want := normName(name)
	nr := ""
	for _, r := range found.Resultaten {
		if got := normName(r.Naam); got == want || strings.Contains(got, want) || strings.Contains(want, got) {
			nr = r.KvKNummer
			break
		}
	}
	if nr == "" {
		return KvKProfile{}, false
	}
	var profile struct {
		TotaalWerkzamePersonen int `json:"totaalWerkzamePersonen"`
		MaterieleRegistratie   struct {
			DatumAanvang string `json:"datumAanvang"`
		} `json:"materieleRegistratie"`
		Embedded struct {
			Eigenaar struct {
				Rechtsvorm            string `json:"rechtsvorm"`
				UitgebreideRechtsvorm string `json:"uitgebreideRechtsvorm"`
			} `json:"eigenaar"`
		} `json:"_embedded"`
	}
	out := KvKProfile{Number: nr}
	if !k.get(ctx, "/v1/basisprofielen/"+url.PathEscape(nr), nil, &profile) {
		return out, true
	}
	out.LegalForm = firstNonEmpty(profile.Embedded.Eigenaar.Rechtsvorm, profile.Embedded.Eigenaar.UitgebreideRechtsvorm)
	out.Employees = profile.TotaalWerkzamePersonen
	if d := profile.MaterieleRegistratie.DatumAanvang; len(d) >= 4 {
		if y, err := strconv.Atoi(d[:4]); err == nil && y > 1600 {
			out.Founded = y
		}
	}
	return out, true
}
