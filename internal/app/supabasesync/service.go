package supabasesync

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// staleRun is how long a run may hold a source before another process takes it over.
const staleRun = 30 * time.Minute

var tableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)

// Service manages Supabase lead sources and runs them.
type Service struct {
	cfg     Config
	repo    repository.SupabaseLeadSourceRepository
	fetch   Fetcher
	commit  func(ctx context.Context, userID string, orgID uuid.UUID, csv []byte, opts *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error)
	nowFunc func() time.Time
}

// NewService wires a run to the contact importer through commit, so dedupe and enrolment stay the importer's.
func NewService(cfg Config, repo repository.SupabaseLeadSourceRepository, fetch Fetcher,
	commit func(ctx context.Context, userID string, orgID uuid.UUID, csv []byte, opts *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error)) *Service {
	return &Service{cfg: cfg, repo: repo, fetch: fetch, commit: commit, nowFunc: time.Now}
}

var (
	errNotConfigured = errx.NewWithIdentifier(errx.Unprocessable, "supabase_not_configured", "Supabase is not set up on this instance. Set SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY on the backend.")
	errNotFound      = errx.New(errx.NotFound, "Supabase lead source not found")
	errBusy          = errx.NewWithIdentifier(errx.Conflict, "supabase_sync_running", "This source is already syncing. Try again when the current run ends.")
	errSyncFailed    = errx.NewWithIdentifier(errx.Unprocessable, "supabase_sync_failed", "The sync did not finish. The source's last error says what Supabase answered.")
)

// Configured reports whether the instance has Supabase credentials.
func (s *Service) Configured() bool { return s.cfg.Configured() }

func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]models.SupabaseLeadSource, *errx.Error) {
	out, err := s.repo.List(ctx, orgID)
	if err != nil {
		return nil, errx.New(errx.Internal, "failed to list Supabase lead sources")
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*models.SupabaseLeadSource, *errx.Error) {
	src, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return nil, errx.New(errx.Internal, "failed to load Supabase lead source")
	}
	if src == nil {
		return nil, errNotFound
	}
	return src, nil
}

func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, in *models.SupabaseLeadSourceInput) (*models.SupabaseLeadSource, *errx.Error) {
	src := &models.SupabaseLeadSource{OrganizationID: orgID, CreatedByUserID: &userID, IntervalMinutes: models.SupabaseSyncDefaultInterval, Enabled: true, CategoryIDs: []string{}}
	if in == nil || in.TableName == nil {
		return nil, errx.New(errx.BadRequest, "table_name is required")
	}
	if xerr := s.apply(ctx, src, in); xerr != nil {
		return nil, xerr
	}
	if err := s.repo.Create(ctx, src); err != nil {
		return nil, errx.New(errx.Internal, "failed to create Supabase lead source")
	}
	return src, nil
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, in *models.SupabaseLeadSourceInput) (*models.SupabaseLeadSource, *errx.Error) {
	src, xerr := s.Get(ctx, orgID, id)
	if xerr != nil {
		return nil, xerr
	}
	if in == nil {
		return nil, errx.New(errx.BadRequest, "missing payload")
	}
	before := *src
	if xerr := s.apply(ctx, src, in); xerr != nil {
		return nil, xerr
	}
	if err := s.repo.Update(ctx, src, rereadNeeded(before, *src)); err != nil {
		return nil, errx.New(errx.Internal, "failed to update Supabase lead source")
	}
	return src, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) *errx.Error {
	ok, err := s.repo.Delete(ctx, orgID, id)
	if err != nil {
		return errx.New(errx.Internal, "failed to delete Supabase lead source")
	}
	if !ok {
		return errNotFound
	}
	return nil
}

// apply validates in and copies it onto src; a campaign must belong to the same workspace.
func (s *Service) apply(ctx context.Context, src *models.SupabaseLeadSource, in *models.SupabaseLeadSourceInput) *errx.Error {
	if in.TableName != nil {
		t := strings.TrimSpace(*in.TableName)
		if !tableName.MatchString(t) {
			return errx.New(errx.BadRequest, "table_name must be a plain Supabase table name (letters, digits, underscores)")
		}
		src.TableName = t
	}
	if in.Label != nil {
		src.Label = strings.TrimSpace(*in.Label)
	}
	if in.Columns != nil {
		for _, c := range []string{in.Columns.Email, in.Columns.EmailStatus, in.Columns.Name, in.Columns.Company, in.Columns.Domain,
			in.Columns.Phone, in.Columns.Socials, in.Columns.LinkedinURL, in.Columns.Source, in.Columns.ScrapedAt} {
			if c != "" && !tableName.MatchString(c) {
				return errx.New(errx.BadRequest, "column names must be plain Supabase column names")
			}
		}
		src.Columns = *in.Columns
	}
	if in.IncludeCatchAll != nil {
		src.IncludeCatchAll = *in.IncludeCatchAll
	}
	if in.IncludeUnknown != nil {
		src.IncludeUnknown = *in.IncludeUnknown
	}
	if in.ClearCampaign {
		src.TargetCampaignID = nil
	} else if in.TargetCampaignID != nil {
		ok, err := s.repo.CampaignInOrganization(ctx, src.OrganizationID, *in.TargetCampaignID)
		if err != nil {
			return errx.New(errx.Internal, "failed to check the campaign")
		}
		if !ok {
			return errx.New(errx.BadRequest, "target_campaign_id is not a campaign in this workspace")
		}
		src.TargetCampaignID = in.TargetCampaignID
	}
	if in.CategoryIDs != nil {
		src.CategoryIDs = in.CategoryIDs
	}
	if in.IntervalMinutes != nil {
		if *in.IntervalMinutes < 5 || *in.IntervalMinutes > 1440 {
			return errx.New(errx.BadRequest, "interval_minutes must be between 5 and 1440")
		}
		src.IntervalMinutes = *in.IntervalMinutes
	}
	if in.Enabled != nil {
		src.Enabled = *in.Enabled
	}
	return nil
}

// SyncNow runs one source immediately, for the dashboard button and for n8n.
func (s *Service) SyncNow(ctx context.Context, orgID, id uuid.UUID) (*models.SupabaseSyncResult, *errx.Error) {
	if !s.Configured() {
		return nil, errNotConfigured
	}
	src, claimed, err := s.repo.Claim(ctx, orgID, id, staleRun)
	if err != nil {
		return nil, errx.New(errx.Internal, "failed to start the sync")
	}
	if !claimed {
		if existing, _ := s.repo.Get(ctx, orgID, id); existing == nil {
			return nil, errNotFound
		}
		return nil, errBusy
	}
	result, runErr := s.run(ctx, src)
	if runErr != nil {
		return nil, errSyncFailed
	}
	return result, nil
}

// Start runs due sources every minute until ctx ends. Safe with several backends: each source is claimed.
func (s *Service) Start(ctx context.Context) {
	if !s.Configured() {
		log.Info().Msg("supabase lead sync: SUPABASE_URL or SUPABASE_SERVICE_ROLE_KEY unset, scheduler off")
		return
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		s.RunDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// RunDue claims and runs every source whose time has come.
func (s *Service) RunDue(ctx context.Context) {
	due, err := s.repo.ClaimDue(ctx, 5, staleRun)
	if err != nil {
		log.Warn().Err(err).Msg("supabase lead sync: could not claim due sources")
		return
	}
	for i := range due {
		if _, err := s.run(ctx, &due[i]); err != nil {
			log.Warn().Err(err).Str("source_id", due[i].ID.String()).Msg("supabase lead sync: run failed")
		}
	}
}

// run reads the table from the cursor, drops what may not be imported, imports the rest and records the outcome.
func (s *Service) run(ctx context.Context, src *models.SupabaseLeadSource) (*models.SupabaseSyncResult, error) {
	result, cursor, err := s.collect(ctx, src)
	if err == nil {
		err = s.importLeads(ctx, src, result)
	}
	runErr := ""
	if err != nil {
		runErr = err.Error()
		cursor = nil
	}
	if ferr := s.repo.Finish(context.WithoutCancel(ctx), src.ID, cursor, result.summary(), runErr); ferr != nil {
		log.Warn().Err(ferr).Str("source_id", src.ID.String()).Msg("supabase lead sync: could not record the run")
	}
	return result.summary(), err
}

type runState struct {
	models.SupabaseSyncResult
	leads []Lead
}

func (r *runState) summary() *models.SupabaseSyncResult {
	if r == nil {
		return nil
	}
	out := r.SupabaseSyncResult
	return &out
}

func (s *Service) collect(ctx context.Context, src *models.SupabaseLeadSource) (*runState, *time.Time, error) {
	cols := src.Columns.WithDefaults()
	statuses := []string{"valid"}
	if src.IncludeCatchAll {
		statuses = append(statuses, "catch_all")
	}
	if src.IncludeUnknown {
		statuses = append(statuses, "unknown")
	}
	allowed := map[string]bool{}
	for _, st := range statuses {
		allowed[st] = true
	}
	state := &runState{}
	cursor := src.CursorScrapedAt
	seenEmail, seenPerson := map[string]bool{}, map[string]bool{}
	for page := 0; page < maxPages; page++ {
		rows, err := s.fetch.Fetch(ctx, Query{
			Table: src.TableName, StatusColumn: cols.EmailStatus, Statuses: statuses, ScrapedColumn: cols.ScrapedAt,
			EmailColumn: cols.Email, ScrapedFrom: src.CursorScrapedAt, Offset: page * pageSize, Limit: pageSize,
		})
		if err != nil {
			return state, nil, err
		}
		for _, row := range rows {
			state.Read++
			// The cursor passes every row read, usable or not, so none is fetched again.
			if at := ScrapedAt(row, cols); at != nil && (cursor == nil || at.After(*cursor)) {
				cursor = at
			}
			lead, kind, ok := ReadLead(row, cols)
			if !ok {
				state.SkippedInvalid++
				continue
			}
			if !allowed[kind] {
				state.SkippedStatus++
				continue
			}
			key := lead.PersonKey()
			if seenEmail[lead.Email] || (key != "" && seenPerson[key]) {
				state.SkippedDuplicate++
				continue
			}
			seenEmail[lead.Email] = true
			if key != "" {
				seenPerson[key] = true
			}
			state.leads = append(state.leads, lead)
		}
		if len(rows) < pageSize {
			break
		}
	}
	return state, cursor, nil
}

func (s *Service) importLeads(ctx context.Context, src *models.SupabaseLeadSource, state *runState) error {
	if len(state.leads) == 0 {
		return nil
	}
	emails := make([]string, len(state.leads))
	var keys []string
	for i, l := range state.leads {
		emails[i] = l.Email
		if k := l.PersonKey(); k != "" {
			keys = append(keys, k)
		}
	}
	suppressed, err := s.repo.SuppressedEmails(ctx, src.OrganizationID, emails)
	if err != nil {
		return err
	}
	known, err := s.repo.KnownPeople(ctx, src.OrganizationID, keys)
	if err != nil {
		return err
	}
	kept := state.leads[:0]
	for _, l := range state.leads {
		switch {
		case suppressed[l.Email]:
			state.SkippedSuppressed++
		case l.PersonKey() != "" && known[l.PersonKey()]:
			state.SkippedDuplicate++
		default:
			kept = append(kept, l)
		}
	}
	state.leads = kept
	if len(kept) == 0 {
		return nil
	}
	csvBytes, err := EncodeCSV(kept)
	if err != nil {
		return err
	}
	userID, err := s.repo.ImportingUser(ctx, src)
	if err != nil {
		return err
	}
	var campaigns []string
	if src.TargetCampaignID != nil {
		campaigns = []string{src.TargetCampaignID.String()}
	}
	subscribed := true
	result, xerr := s.commit(ctx, userID.String(), src.OrganizationID, csvBytes, &models.ContactImportCommit{
		Mapping: ImportMapping(), Dedup: models.ContactImportDedupSkip, HasHeader: true,
		CategoryIDs: src.CategoryIDs, CampaignIDs: campaigns, SubscribedDefault: &subscribed,
		Source: models.ContactSourceSupabaseSync, SourceDetail: src.TableName,
	})
	if xerr != nil {
		return xerr
	}
	state.Imported = result
	return nil
}

// CommitThrough adapts the contact service's ImportCommit to the run's commit function.
func CommitThrough(importCommit func(ctx context.Context, userID string, orgID uuid.UUID, file io.Reader, filename string, opts *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error)) func(ctx context.Context, userID string, orgID uuid.UUID, csv []byte, opts *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error) {
	return func(ctx context.Context, userID string, orgID uuid.UUID, csv []byte, opts *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error) {
		return importCommit(ctx, userID, orgID, bytes.NewReader(csv), "supabase-sync.csv", opts)
	}
}

// rereadNeeded reports a change to which rows qualify, after which the table is read from the start;
// rows imported already are skipped by the dedupe.
func rereadNeeded(before, after models.SupabaseLeadSource) bool {
	return before.TableName != after.TableName || before.Columns != after.Columns ||
		before.IncludeCatchAll != after.IncludeCatchAll || before.IncludeUnknown != after.IncludeUnknown
}
