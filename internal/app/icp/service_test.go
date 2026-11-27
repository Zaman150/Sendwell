package icp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/leadfinder"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

type memStore struct{ p *models.ICPProfile }

func (m *memStore) Get(context.Context, uuid.UUID) (*models.ICPProfile, error) { return m.p, nil }
func (m *memStore) Save(_ context.Context, _, _ uuid.UUID, p models.ICPProfile, _ bool) error {
	m.p = &p
	return nil
}

type notes struct {
	req *models.UpdateOrganizationRequest
}

func (n *notes) Update(_ context.Context, _ uuid.UUID, req *models.UpdateOrganizationRequest) (*models.Organization, *errx.Error) {
	n.req = req
	return &models.Organization{}, nil
}

type reader struct{ err error }

func (r reader) ReadSite(context.Context, string) ([]leadfinder.ReadPage, error) {
	if r.err != nil {
		return nil, r.err
	}
	return []leadfinder.ReadPage{{URL: "https://kindwell.nl/", Title: "Kindwell", Text: "Wij bouwen webshops voor bakkerijen."}}, nil
}

type ai struct {
	generation.Provider
	answer string
	prompt string
}

func (a *ai) ModelForTier(bool) string { return "test-model" }
func (a *ai) Complete(_ context.Context, req generation.CompletionRequest) (*generation.WritingResult, error) {
	a.prompt = req.Prompt
	return &generation.WritingResult{Text: a.answer}, nil
}

func TestSaveValidatesAndFillsPromptFields(t *testing.T) {
	n := &notes{}
	s := &Service{Store: &memStore{}, Notes: n}
	got, xerr := s.Save(context.Background(), uuid.New(), uuid.New(), models.ICPProfile{
		WebsiteURL: "kindwell.nl", WhatWeSell: "Webshops", WhoBuys: "Bakkerijen",
		Industries: []string{" Bakkerij ", "bakkerij", ""}, Signals: []string{"shopify", "made_up"},
	})
	if xerr != nil {
		t.Fatal(xerr)
	}
	if got.WebsiteURL != "https://kindwell.nl" || len(got.Industries) != 1 || len(got.Signals) != 1 || got.PeoplePerCompany != 2 || got.MaxWords != 160 {
		t.Fatalf("%+v", got)
	}
	if *n.req.ProductDescription != "Webshops" || !strings.Contains(*n.req.ICPNotes, "Industries: Bakkerij") {
		t.Fatalf("prompt fields %q / %q", *n.req.ProductDescription, *n.req.ICPNotes)
	}
	if _, xerr := s.Save(context.Background(), uuid.New(), uuid.New(), models.ICPProfile{PeoplePerCompany: 40}); xerr == nil {
		t.Fatal("40 people per company accepted")
	}
}

func TestLearnDraftsFromTheSite(t *testing.T) {
	model := &ai{answer: "Here it is:\n```json\n{\"what_we_sell\":\"Webshops\",\"who_buys\":\"Bakkerijen\",\"industries\":[\"Bakkerij\"],\"regions\":[\"Utrecht\"],\"disqualifiers\":[]}\n```"}
	s := &Service{Store: &memStore{}, Reader: reader{}, AI: model}
	d, xerr := s.Learn(context.Background(), "kindwell.nl")
	if xerr != nil {
		t.Fatal(xerr)
	}
	if d.WhatWeSell != "Webshops" || d.Regions[0] != "Utrecht" || len(d.Pages) != 1 || !strings.Contains(model.prompt, "bakkerijen") {
		t.Fatalf("%+v", d)
	}
}

func TestLearnFailsPlainly(t *testing.T) {
	if _, xerr := (&Service{}).Learn(context.Background(), "kindwell.nl"); xerr == nil || xerr.Identifier != "ai_not_configured" {
		t.Fatalf("no AI: %v", xerr)
	}
	s := &Service{Reader: reader{err: errors.New("down")}, AI: &ai{}}
	if _, xerr := s.Learn(context.Background(), "kindwell.nl"); xerr == nil || xerr.Identifier != "site_unreadable" {
		t.Fatalf("unreadable: %v", xerr)
	}
	s = &Service{Reader: reader{}, AI: &ai{answer: "I cannot help with that."}}
	if _, xerr := s.Learn(context.Background(), "kindwell.nl"); xerr == nil || xerr.Identifier != "ai_unreadable" {
		t.Fatalf("bad answer: %v", xerr)
	}
}
