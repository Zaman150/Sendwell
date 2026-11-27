package inboxtriage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

func TestChips(t *testing.T) {
	answers := json.RawMessage(`{"asks_for_call":{"noul":0.9},"mentions_competitor":{"noul":0.7},"mentions_pricing":{"noul":0.2}}`)
	var keys []string
	for _, c := range Chips("wrong_person", answers) {
		keys = append(keys, c.Key)
	}
	if got := strings.Join(keys, ","); got != "wrong_person,asks_for_call,mentions_competitor" {
		t.Fatalf("chips %s", got)
	}
	if c := Chips("wants_pricing", nil); len(c) != 1 || c[0].Label != "Mentions pricing" {
		t.Fatalf("pricing intent chip %v", c)
	}
}

type memLabels struct{ labels []models.MiniCategory }

func (m *memLabels) ListThreadLabels(context.Context, uuid.UUID, string) ([]models.MiniCategory, *errx.Error) {
	return m.labels, nil
}
func (m *memLabels) SetThreadLabels(_ context.Context, _, _ uuid.UUID, _ string, ids []uuid.UUID) ([]models.MiniCategory, *errx.Error) {
	var out []models.MiniCategory
	for _, id := range ids {
		out = append(out, models.MiniCategory{ID: id})
	}
	m.labels = out
	return out, nil
}

type names map[string]uuid.UUID

func (n names) ResolveCategoryNames(_ context.Context, _, _ uuid.UUID, titles []string) (map[string]uuid.UUID, *errx.Error) {
	out := map[string]uuid.UUID{}
	for _, t := range titles {
		k := strings.ToLower(t)
		if _, ok := n[k]; !ok {
			n[k] = uuid.New()
		}
		out[k] = n[k]
	}
	return out, nil
}

type memStore struct{ intent string }

func (m *memStore) LatestVerdicts(context.Context, uuid.UUID, []string) (map[string]repository.TriageVerdict, error) {
	return nil, nil
}
func (m *memStore) CorrectVerdict(_ context.Context, _ uuid.UUID, _, intent string) error {
	m.intent = intent
	return nil
}

func TestCorrectReplacesCategoryAndKeepsOtherLabels(t *testing.T) {
	n := names{}
	ids, _ := n.ResolveCategoryNames(context.Background(), uuid.Nil, uuid.Nil, []string{"Not now", "VIP", "Needs review"})
	labels := &memLabels{labels: []models.MiniCategory{{ID: ids["not now"]}, {ID: ids["vip"]}, {ID: ids["needs review"], Title: "Needs review"}}}
	store := &memStore{}
	s := &Service{Store: store, Labels: labels, Names: n}
	got, xerr := s.Correct(context.Background(), uuid.New(), uuid.New(), "t1", "interested")
	if xerr != nil {
		t.Fatal(xerr)
	}
	if len(got) != 2 || got[0].ID != ids["vip"] || got[1].ID != n["interested"] || store.intent != "agreed" {
		t.Fatalf("labels %v intent %q", got, store.intent)
	}
	if _, xerr := s.Correct(context.Background(), uuid.New(), uuid.New(), "t1", "maybe"); xerr == nil {
		t.Fatal("unknown category accepted")
	}
}

func TestToggleStar(t *testing.T) {
	labels := &memLabels{}
	s := &Service{Labels: labels, Names: names{}}
	if _, starred, _ := s.ToggleStar(context.Background(), uuid.New(), uuid.New(), "t1"); !starred || len(labels.labels) != 1 {
		t.Fatal("star not added")
	}
	if _, starred, _ := s.ToggleStar(context.Background(), uuid.New(), uuid.New(), "t1"); starred || len(labels.labels) != 0 {
		t.Fatal("star not removed")
	}
}
