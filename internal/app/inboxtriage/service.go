// Package inboxtriage backs the inbox Board and Triage views: the reply
// categories a member sorts into, correcting one (which also corrects the
// tagger's stored verdict, so drafts and stats follow), starring, and the
// intent chips read from the tagger's answers.
package inboxtriage

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/app/inboxtag"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// Category is one Board column and Triage decision.
type Category struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// Intent is the tagger intent a correction writes.
	Intent string `json:"intent"`
	// Shortcut is the digit that sets it in Board and Triage.
	Shortcut string `json:"shortcut"`
}

// Categories are the columns, in order. Titles match the tagger's labels.
var Categories = []Category{
	{"interested", "Interested", inboxtag.IntentAgreed, "1"},
	{"meeting", "Meeting", inboxtag.IntentScheduling, "2"},
	{"not_now", "Not now", inboxtag.IntentNotNow, "3"},
	{"not_interested", "Not interested", inboxtag.IntentNotInterested, "4"},
	{"wrong_person", "Wrong person", inboxtag.IntentWrongPerson, "5"},
	{"unsubscribe", "Unsubscribe", inboxtag.IntentOptOut, "6"},
}

// StarredTitle is the label a star sets.
const StarredTitle = "Starred"

func categoryByKey(key string) (Category, bool) {
	for _, c := range Categories {
		if c.Key == key {
			return c, true
		}
	}
	return Category{}, false
}

// Chip is one intent chip on a reply.
type Chip struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// chipSignals are the tagger signals shown as chips.
var chipSignals = []Chip{
	{inboxtag.SigAsksForCall, "Wants a call"},
	{inboxtag.SigMentionsPricing, "Mentions pricing"},
	{inboxtag.SigMentionsCompetitor, "Uses a competitor"},
	{inboxtag.SigAlreadyUsingSimilar, "Uses something similar"},
}

// Chips reads a stored verdict's intent and answers into chips.
func Chips(intent string, answers json.RawMessage) []Chip {
	var out []Chip
	if intent == inboxtag.IntentWrongPerson {
		out = append(out, Chip{"wrong_person", "Wrong person"})
	}
	var a map[string]inboxtag.Answer
	if len(answers) > 0 {
		_ = json.Unmarshal(answers, &a)
	}
	for _, c := range chipSignals {
		if v, ok := a[c.Key]; ok && v.Noul >= inboxtag.Yes {
			out = append(out, c)
		}
	}
	if intent == inboxtag.IntentWantsPricing && !hasChip(out, inboxtag.SigMentionsPricing) {
		out = append(out, Chip{inboxtag.SigMentionsPricing, "Mentions pricing"})
	}
	return out
}

func hasChip(cs []Chip, key string) bool {
	for _, c := range cs {
		if c.Key == key {
			return true
		}
	}
	return false
}

// Store reads and corrects verdicts.
type Store interface {
	LatestVerdicts(ctx context.Context, orgID uuid.UUID, threadIDs []string) (map[string]repository.TriageVerdict, error)
	CorrectVerdict(ctx context.Context, orgID uuid.UUID, threadID, intent string) error
}

// Labels reads and writes a thread's labels.
type Labels interface {
	ListThreadLabels(ctx context.Context, orgID uuid.UUID, threadID string) ([]models.MiniCategory, *errx.Error)
	SetThreadLabels(ctx context.Context, orgID, userID uuid.UUID, threadID string, categoryIDs []uuid.UUID) ([]models.MiniCategory, *errx.Error)
}

// CategoryNames finds or creates labels by title.
type CategoryNames interface {
	ResolveCategoryNames(ctx context.Context, orgID, userID uuid.UUID, names []string) (map[string]uuid.UUID, *errx.Error)
}

// Service is the triage backend.
type Service struct {
	Store  Store
	Labels Labels
	Names  CategoryNames
}

// Insights is each thread's intent chips.
func (s *Service) Insights(ctx context.Context, orgID uuid.UUID, threadIDs []string) (map[string][]Chip, *errx.Error) {
	verdicts, err := s.Store.LatestVerdicts(ctx, orgID, threadIDs)
	if err != nil {
		return nil, errx.InternalError()
	}
	out := make(map[string][]Chip, len(verdicts))
	for id, v := range verdicts {
		if chips := Chips(v.Intent, v.Answers); len(chips) > 0 {
			out[id] = chips
		}
	}
	return out, nil
}

// NextLabels replaces any category label with the chosen one, keeping every
// other label. byTitle maps lowercased titles to label ids.
func NextLabels(current []models.MiniCategory, byTitle map[string]uuid.UUID, chosen string) []uuid.UUID {
	isCategory := map[uuid.UUID]bool{}
	for _, c := range Categories {
		if id, ok := byTitle[strings.ToLower(c.Title)]; ok {
			isCategory[id] = true
		}
	}
	out := []uuid.UUID{}
	// A member who picked a category has reviewed it, so the tagger's "Needs review" comes off.
	for _, l := range current {
		if !isCategory[l.ID] && !strings.EqualFold(l.Title, inboxtag.LabelNeedsReview) {
			out = append(out, l.ID)
		}
	}
	if id, ok := byTitle[strings.ToLower(chosen)]; ok {
		out = append(out, id)
	}
	return out
}

// Correct files a thread under a category and corrects the stored verdict.
func (s *Service) Correct(ctx context.Context, orgID, userID uuid.UUID, threadID, key string) ([]models.MiniCategory, *errx.Error) {
	cat, ok := categoryByKey(key)
	if !ok {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_category", "unknown category")
	}
	titles := make([]string, 0, len(Categories))
	for _, c := range Categories {
		titles = append(titles, c.Title)
	}
	byTitle, xerr := s.Names.ResolveCategoryNames(ctx, orgID, userID, titles)
	if xerr != nil {
		return nil, xerr
	}
	current, xerr := s.Labels.ListThreadLabels(ctx, orgID, threadID)
	if xerr != nil {
		return nil, xerr
	}
	labels, xerr := s.Labels.SetThreadLabels(ctx, orgID, userID, threadID, NextLabels(current, byTitle, cat.Title))
	if xerr != nil {
		return nil, xerr
	}
	if err := s.Store.CorrectVerdict(ctx, orgID, threadID, cat.Intent); err != nil {
		return nil, errx.InternalError()
	}
	return labels, nil
}

// ToggleStar adds or removes the Starred label.
func (s *Service) ToggleStar(ctx context.Context, orgID, userID uuid.UUID, threadID string) ([]models.MiniCategory, bool, *errx.Error) {
	byTitle, xerr := s.Names.ResolveCategoryNames(ctx, orgID, userID, []string{StarredTitle})
	if xerr != nil {
		return nil, false, xerr
	}
	star := byTitle[strings.ToLower(StarredTitle)]
	current, xerr := s.Labels.ListThreadLabels(ctx, orgID, threadID)
	if xerr != nil {
		return nil, false, xerr
	}
	ids, starred := []uuid.UUID{}, true
	for _, l := range current {
		if l.ID == star {
			starred = false
			continue
		}
		ids = append(ids, l.ID)
	}
	if starred {
		ids = append(ids, star)
	}
	labels, xerr := s.Labels.SetThreadLabels(ctx, orgID, userID, threadID, ids)
	return labels, starred, xerr
}
