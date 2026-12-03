package leadfinder

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/credits"
	"github.com/warmbly/warmbly/internal/app/instancesettings"
	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: saved searches that re-run on a schedule (Clay's scheduled
// sources). Each run asks the source again from its first page, keeps what it
// finds, enriches the new companies and tells whoever saved the search.

const (
	// refreshBatch is how many due searches one pass takes.
	refreshBatch = 10
	// refreshEnrichMax bounds how many new leads one refresh enriches by itself.
	refreshEnrichMax = 50
)

// RunDueRefreshes re-runs the saved searches whose schedule has come round.
func (s *Service) RunDueRefreshes(ctx context.Context) error {
	due, err := s.Repo.ClaimDueRefreshes(ctx, refreshBatch)
	if err != nil {
		return err
	}
	for i := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.refreshSearch(ctx, &due[i]); err != nil {
			log.Warn().Err(err).Str("search", due[i].ID.String()).Msg("leadfinder: scheduled refresh failed")
		}
	}
	return nil
}

// refreshSearch runs one search's first page again and returns how many leads are new to it.
func (s *Service) refreshSearch(ctx context.Context, search *models.LeadSearch) error {
	if search.Provider == models.LeadProviderImport {
		return nil
	}
	provider, keySource, err := s.resolve(ctx, search.OrganizationID, search.Provider)
	if err != nil {
		return err
	}
	chargeKey := ""
	if keySource == "instance" && s.metered() {
		chargeKey = fmt.Sprintf("lead_refresh:%s:%s", search.ID, time.Now().UTC().Format("2006-01-02T15"))
		if _, err := s.Credits.ChargeUpfront(ctx, search.OrganizationID, credits.UnitUsage(instancesettings.UnitLeadSearchPage, 1), "lead_search", chargeKey); err != nil {
			return creditErr(err)
		}
	}
	var category *Category
	if search.Category != "" {
		category = CategoryByID(search.Category)
	}
	pctx, cancel := context.WithTimeout(ctx, searchTimeout)
	page, err := provider.Search(pctx, Query{Text: search.Query, Category: category, Area: search.Area,
		Limit: providerMeta[search.Provider].PageSize, Location: search.LocationLabel, Country: search.Country,
		Companies: s.companyFilter(ctx, search.OrganizationID)})
	cancel()
	if err != nil {
		if chargeKey != "" {
			_, _ = s.Credits.RefundCharge(context.WithoutCancel(ctx), search.OrganizationID, chargeKey, "lead_search_refund")
		}
		return err
	}
	before, err := s.Repo.SearchLeadIDs(ctx, search.ID)
	if err != nil {
		return err
	}
	keep := make([]models.Lead, 0, len(page.Leads))
	seen := map[string]bool{}
	for _, l := range page.Leads {
		if l.ExternalID == "" || seen[l.ExternalID] || !Contains(search.Area, models.LatLng{Lat: l.Latitude, Lng: l.Longitude}) {
			continue
		}
		seen[l.ExternalID] = true
		keep = append(keep, sanitizeLead(l))
	}
	s.placeLeads(ctx, keep)
	ids, err := s.Repo.UpsertLeads(ctx, search.OrganizationID, &search.ID, keep)
	if err != nil {
		return err
	}
	// The count and last run move on; the search's paging stays where the user left it.
	if err := s.Repo.RecordSearchPage(ctx, search); err != nil {
		return err
	}
	var fresh []uuid.UUID
	for _, id := range ids {
		if !before[id] {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	userID := uuid.Nil
	if search.CreatedByUserID != nil {
		userID = *search.CreatedByUserID
	}
	enriched := fresh
	if len(enriched) > refreshEnrichMax {
		enriched = enriched[:refreshEnrichMax]
	}
	if userID != uuid.Nil {
		if _, err := s.StartEnrichment(ctx, search.OrganizationID, userID, enriched, EnrichOptions{Verify: true, People: true, WebSearch: true}); err != nil {
			log.Warn().Err(err).Str("search", search.ID.String()).Msg("leadfinder: could not enrich a refresh's new leads")
		}
	}
	if s.Audit != nil && userID != uuid.Nil {
		s.Audit.LogAction(ctx, search.OrganizationID, userID, models.AuditActionUpdate, models.AuditEntityLeadSearch, &search.ID, "", "",
			nil, map[string]string{"refresh": search.RefreshInterval, "new_leads": fmt.Sprint(len(fresh))})
	}
	if s.Notifier != nil && userID != uuid.Nil {
		org := search.OrganizationID
		noun := "leads"
		if len(fresh) == 1 {
			noun = "lead"
		}
		s.Notifier.Notify(ctx, userID, &org, models.NotifTeamActivity,
			fmt.Sprintf("%d new %s in %s", len(fresh), noun, search.Name),
			"Your scheduled search found new companies; their websites are being read now.",
			"/app/leads", map[string]any{"search_id": search.ID.String(), "new_leads": len(fresh)})
	}
	return nil
}
