package leadfinder

import (
	"context"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/models"
)

func pageAt(t *testing.T, raw, html string) *page {
	t.Helper()
	p := parsePage(html)
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	p.url = u
	return p
}

func TestNoAcquisitionPage(t *testing.T) {
	home := pageAt(t, "https://bakkerij.nl/", `<html><body><h1>Bakkerij</h1><p>Vers brood.</p></body></html>`)
	contact := pageAt(t, "https://bakkerij.nl/contact", `<html><body><footer><p>Acquisitie wordt niet op prijs gesteld.</p></footer></body></html>`)
	if got := noAcquisitionPage([]*page{home, contact}); got != "https://bakkerij.nl/contact" {
		t.Fatalf("got %q", got)
	}
	if got := noAcquisitionPage([]*page{home}); got != "" {
		t.Fatalf("plain site flagged: %q", got)
	}
}

type fakeSuppressor struct{ domains []string }

func (f *fakeSuppressor) SuppressDomainOnce(_ context.Context, _ uuid.UUID, domain, _, _ string, _ *uuid.UUID) (bool, error) {
	f.domains = append(f.domains, domain)
	return true, nil
}

func TestSuppressNoAcquisitionDomain(t *testing.T) {
	sup := &fakeSuppressor{}
	s := &Service{Deps: Deps{Suppress: sup}}
	org := uuid.New()
	s.suppressNoAcquisition(context.Background(), &models.Lead{OrganizationID: org, Domain: "bakkerij.nl", Site: models.LeadSite{NoAcquisitionURL: "https://bakkerij.nl/contact"}})
	s.suppressNoAcquisition(context.Background(), &models.Lead{OrganizationID: org, Domain: "bakkerij2.nl"})
	s.suppressNoAcquisition(context.Background(), &models.Lead{OrganizationID: org, Domain: "gmail.com", Site: models.LeadSite{NoAcquisitionURL: "https://x"}})
	if len(sup.domains) != 1 || sup.domains[0] != "bakkerij.nl" {
		t.Fatalf("suppressed %v", sup.domains)
	}
}
