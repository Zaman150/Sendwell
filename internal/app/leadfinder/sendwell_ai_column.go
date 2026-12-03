package leadfinder

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/credits"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// AICredits bills AI work to the workspace. Implemented by the credit service.
type AICredits interface {
	Reserve(ctx context.Context, orgID uuid.UUID, estimate models.Micro) error
	Charge(ctx context.Context, orgID uuid.UUID, u credits.Usage, reason, idempotencyKey string) (models.Micro, error)
	Quote(ctx context.Context, u credits.Usage) models.Micro
	Unmetered() bool
}

// AIColumnSource is the workspace's AI columns.
type AIColumnSource func(ctx context.Context, orgID uuid.UUID) []models.ICPAIColumn

// aiColumnMaxRows bounds one run; the dashboard sends a column in batches.
const aiColumnMaxRows = 25

// aiColumnTextMax bounds the site text sent with each question.
const aiColumnTextMax = 12000

const aiColumnSystem = `You answer one question about one company for a B2B sales team, using only the facts given (its listing and the text of its own website).
Answer in at most 30 words, with no preamble. If the facts do not answer the question, answer exactly "Unknown".`

var aiNumber = regexp.MustCompile(`-?\d[\d.,]*`)

// ErrNoAIProvider is returned when the instance has no AI provider.
var ErrNoAIProvider = errx.NewWithIdentifier(errx.BadRequest, "ai_not_configured",
	"no AI provider is set up on this instance (AI_PROVIDER), so AI columns cannot run")

// RunAIColumn asks the AI one column's question about each lead, from the
// lead's listing and its website's text, and stores the answers.
func (s *Service) RunAIColumn(ctx context.Context, orgID uuid.UUID, columnID string, ids []uuid.UUID) ([]models.Lead, error) {
	if s.AI == nil {
		return nil, ErrNoAIProvider
	}
	if len(ids) == 0 || len(ids) > aiColumnMaxRows {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_lead_ids", fmt.Sprintf("run an AI column on 1 to %d leads at a time", aiColumnMaxRows))
	}
	var col *models.ICPAIColumn
	if s.AIColumns != nil {
		for _, c := range s.AIColumns(ctx, orgID) {
			if c.ID == columnID {
				col = &c
				break
			}
		}
	}
	if col == nil {
		return nil, errx.NewWithIdentifier(errx.NotFound, "ai_column_not_found", "that AI column does not exist")
	}
	if col.Kind == models.ColumnKindFormula {
		return nil, errx.NewWithIdentifier(errx.BadRequest, "invalid_ai_column", "a formula column is computed in the table; there is nothing to run")
	}
	leads, err := s.Repo.LeadsByIDs(ctx, orgID, ids)
	if err != nil {
		return nil, err
	}
	model := s.AI.ModelForTier(true)
	bill := s.AICredits != nil && !s.AICredits.Unmetered() && !s.AI.IsLocal()
	if bill {
		estimate := s.AICredits.Quote(ctx, credits.AIUsage(model, 4000, 80)) * models.Micro(len(leads))
		if err := s.AICredits.Reserve(ctx, orgID, estimate); err != nil {
			return nil, creditErr(err)
		}
	}
	runID := uuid.NewString()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range leads {
		wg.Add(1)
		sem <- struct{}{}
		go func(l *models.Lead) {
			defer wg.Done()
			defer func() { <-sem }()
			lctx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			ans := s.answerAI(lctx, orgID, l, col, model, bill, runID)
			if l.Site.AI == nil {
				l.Site.AI = map[string]models.LeadAIAnswer{}
			}
			l.Site.AI[col.ID] = ans
			if err := s.Repo.SaveSite(context.WithoutCancel(ctx), orgID, l.ID, l.Site); err != nil {
				log.Warn().Err(err).Str("lead", l.ID.String()).Msg("leadfinder: could not save an AI column answer")
			}
		}(&leads[i])
	}
	wg.Wait()
	return leads, nil
}

func (s *Service) answerAI(ctx context.Context, orgID uuid.UUID, l *models.Lead, col *models.ICPAIColumn, model string, bill bool, runID string) models.LeadAIAnswer {
	now := time.Now()
	var b strings.Builder
	fmt.Fprintf(&b, "Company: %s\nCategory: %s\nAddress: %s\nWebsite: %s\n", l.Name, l.Category, firstNonEmpty(l.Address, l.City), l.Website)
	if l.Description != "" {
		fmt.Fprintf(&b, "Listing: %s\n", l.Description)
	}
	if l.Website != "" {
		if pages, err := s.ReadSite(ctx, l.Website); err == nil {
			b.WriteString("\nWebsite text:\n")
			for _, p := range pages {
				if b.Len() >= aiColumnTextMax {
					break
				}
				fmt.Fprintf(&b, "## %s (%s)\n%s\n\n", p.Title, p.URL, p.Text)
			}
		}
	}
	facts := b.String()
	if len(facts) > aiColumnTextMax {
		facts = facts[:aiColumnTextMax]
	}
	format := ""
	switch col.Format {
	case models.AIColumnYesNo:
		format = `Answer with exactly "Yes", "No" or "Unknown".`
	case models.AIColumnNumber:
		format = `Answer with one number only, or "Unknown".`
	}
	res, err := s.AI.Complete(ctx, generation.CompletionRequest{
		System: aiColumnSystem + "\n" + format, Prompt: "Question: " + col.Prompt + "\n\n" + facts,
		Model: model, MaxTokens: 120, Temperature: generation.Deterministic(),
	})
	if err != nil || res == nil {
		return models.LeadAIAnswer{Error: "The AI did not answer; run it again", At: &now}
	}
	if bill {
		key := "lead_ai_column:" + runID + ":" + l.ID.String()
		if _, err := s.AICredits.Charge(context.WithoutCancel(ctx), orgID, credits.AIUsage(model, res.InputTokens, res.OutputTokens), "lead_ai_column", key); err != nil {
			log.Warn().Err(err).Msg("leadfinder: could not charge an AI column answer")
		}
	}
	return models.LeadAIAnswer{Value: shapeAnswer(res.Text, col.Format), At: &now}
}

// shapeAnswer trims the model's answer to the column's format.
func shapeAnswer(text, format string) string {
	t := strings.Trim(strings.TrimSpace(text), `"'`)
	low := strings.ToLower(t)
	switch format {
	case models.AIColumnYesNo:
		first := strings.Trim(strings.Fields(low + " ")[0], ".,!;:")
		switch first {
		case "yes", "ja":
			return "Yes"
		case "no", "nee", "nein":
			return "No"
		}
		return "Unknown"
	case models.AIColumnNumber:
		if m := aiNumber.FindString(t); m != "" {
			return strings.TrimRight(m, ".,")
		}
		return "Unknown"
	}
	return clipText(t, 300)
}
