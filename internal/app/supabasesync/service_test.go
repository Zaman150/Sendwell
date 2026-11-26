package supabasesync

import (
	"context"
	"encoding/csv"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

type stubRepo struct {
	src        *models.SupabaseLeadSource
	suppressed map[string]bool
	known      map[string]bool
	finished   struct {
		cursor *time.Time
		result *models.SupabaseSyncResult
		err    string
	}
	busy bool
}

func (r *stubRepo) Create(context.Context, *models.SupabaseLeadSource) error { return nil }
func (r *stubRepo) List(context.Context, uuid.UUID) ([]models.SupabaseLeadSource, error) {
	return nil, nil
}
func (r *stubRepo) Get(context.Context, uuid.UUID, uuid.UUID) (*models.SupabaseLeadSource, error) {
	return r.src, nil
}
func (r *stubRepo) Update(context.Context, *models.SupabaseLeadSource, bool) error { return nil }
func (r *stubRepo) Delete(context.Context, uuid.UUID, uuid.UUID) (bool, error)     { return true, nil }
func (r *stubRepo) ClaimDue(context.Context, int, time.Duration) ([]models.SupabaseLeadSource, error) {
	return []models.SupabaseLeadSource{*r.src}, nil
}
func (r *stubRepo) Claim(context.Context, uuid.UUID, uuid.UUID, time.Duration) (*models.SupabaseLeadSource, bool, error) {
	if r.busy {
		return nil, false, nil
	}
	return r.src, true, nil
}
func (r *stubRepo) Finish(_ context.Context, _ uuid.UUID, cursor *time.Time, result *models.SupabaseSyncResult, runErr string) error {
	r.finished.cursor, r.finished.result, r.finished.err = cursor, result, runErr
	return nil
}
func (r *stubRepo) ImportingUser(context.Context, *models.SupabaseLeadSource) (uuid.UUID, error) {
	return uuid.New(), nil
}
func (r *stubRepo) SuppressedEmails(_ context.Context, _ uuid.UUID, emails []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, e := range emails {
		if r.suppressed[e] {
			out[e] = true
		}
	}
	return out, nil
}
func (r *stubRepo) KnownPeople(_ context.Context, _ uuid.UUID, keys []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, k := range keys {
		if r.known[k] {
			out[k] = true
		}
	}
	return out, nil
}
func (r *stubRepo) CampaignInOrganization(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

type stubFetcher struct {
	rows    []Row
	queries []Query
}

func (f *stubFetcher) Fetch(_ context.Context, q Query) ([]Row, error) {
	f.queries = append(f.queries, q)
	if q.Offset > 0 {
		return nil, nil
	}
	return f.rows, nil
}

func row(email, status, name, scraped string) Row {
	return Row{"email": email, "email_status": status, "name": name, "company": "Studio Noord", "domain": "studionoord.nl",
		"source": "contact page", "scraped_at": scraped, "socials": map[string]any{"instagram": "studionoord"}}
}

func newTestService(rows []Row, repo *stubRepo) (*Service, *stubFetcher, *[][]string, **models.ContactImportCommit) {
	f := &stubFetcher{rows: rows}
	var imported [][]string
	var opts *models.ContactImportCommit
	commit := func(_ context.Context, _ string, _ uuid.UUID, data []byte, o *models.ContactImportCommit) (*models.ContactImportResult, *errx.Error) {
		recs, _ := csv.NewReader(strings.NewReader(string(data))).ReadAll()
		imported, opts = recs, o
		return &models.ContactImportResult{}, nil
	}
	return NewService(Config{URL: "https://x.supabase.co", ServiceKey: "k"}, repo, f, commit), f, &imported, &opts
}

func TestRunImportsOnlyValidUnsuppressedNewLeads(t *testing.T) {
	src := &models.SupabaseLeadSource{ID: uuid.New(), OrganizationID: uuid.New(), TableName: "leads"}
	repo := &stubRepo{src: src, suppressed: map[string]bool{"blocked@acme.nl": true}, known: map[string]bool{"oud.nl|piet de vries": true}}
	svc, f, imported, opts := newTestService([]Row{
		row("Sanne@StudioNoord.nl", "valid", "Sanne de Vries", "2026-11-20T10:00:00Z"),
		row("sanne@studionoord.nl", "valid", "Sanne de Vries", "2026-11-20T10:00:00Z"),
		row("info@kast.nl", "catch_all", "", "2026-11-21T10:00:00Z"),
		row("blocked@acme.nl", "valid", "", "2026-11-22T10:00:00Z"),
		row("piet@oud.nl", "valid", "Piet de Vries", "2026-11-23T10:00:00Z"),
		row("not an address", "valid", "", "2026-11-24T10:00:00Z"),
	}, repo)

	result, xerr := svc.SyncNow(context.Background(), src.OrganizationID, src.ID)
	if xerr != nil {
		t.Fatalf("SyncNow: %v", xerr)
	}
	if got := *imported; len(got) != 2 || got[1][0] != "sanne@studionoord.nl" || got[1][1] != "Sanne" || got[1][2] != "de Vries" {
		t.Fatalf("imported rows = %v, want only Sanne", got)
	}
	if (*imported)[1][9] != "contact page" || (*imported)[1][10] != "2026-11-20T10:00:00Z" {
		t.Fatalf("provenance not carried: %v", (*imported)[1])
	}
	if (*opts).Dedup != models.ContactImportDedupSkip || (*opts).Source != models.ContactSourceSupabaseSync {
		t.Fatalf("import options = %+v, want skip and supabase_sync", **opts)
	}
	want := models.SupabaseSyncResult{Read: 6, SkippedStatus: 1, SkippedInvalid: 1, SkippedSuppressed: 1, SkippedDuplicate: 2}
	if result.Read != want.Read || result.SkippedStatus != want.SkippedStatus || result.SkippedInvalid != want.SkippedInvalid ||
		result.SkippedSuppressed != want.SkippedSuppressed || result.SkippedDuplicate != want.SkippedDuplicate {
		t.Fatalf("result = %+v, want %+v", *result, want)
	}
	if got := f.queries[0].Statuses; len(got) != 1 || got[0] != "valid" {
		t.Fatalf("asked for statuses %v, want only valid", got)
	}
	if repo.finished.cursor == nil || !repo.finished.cursor.Equal(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("cursor = %v, want the newest scraped_at read", repo.finished.cursor)
	}
}

func TestRunAsksForCatchAllAndUnknownOnlyWhenTheWorkspaceAllowsThem(t *testing.T) {
	src := &models.SupabaseLeadSource{ID: uuid.New(), OrganizationID: uuid.New(), TableName: "leads", IncludeCatchAll: true, IncludeUnknown: true}
	svc, f, imported, _ := newTestService([]Row{row("info@kast.nl", "catch-all", "", "")}, &stubRepo{src: src})
	if _, xerr := svc.SyncNow(context.Background(), src.OrganizationID, src.ID); xerr != nil {
		t.Fatalf("SyncNow: %v", xerr)
	}
	if got := f.queries[0].Statuses; len(got) != 3 {
		t.Fatalf("statuses = %v, want valid, catch_all and unknown", got)
	}
	if len(*imported) != 2 || (*imported)[1][5] != "catch-all" {
		t.Fatalf("imported = %v, want the catch-all lead with its verdict", *imported)
	}
}

func TestSyncNowRefusesWithoutConfigAndWhileRunning(t *testing.T) {
	src := &models.SupabaseLeadSource{ID: uuid.New(), OrganizationID: uuid.New(), TableName: "leads"}
	svc := NewService(Config{}, &stubRepo{src: src}, &stubFetcher{}, nil)
	if _, xerr := svc.SyncNow(context.Background(), src.OrganizationID, src.ID); xerr != errNotConfigured {
		t.Fatalf("unconfigured: got %v", xerr)
	}
	busy, _, _, _ := newTestService(nil, &stubRepo{src: src, busy: true})
	if _, xerr := busy.SyncNow(context.Background(), src.OrganizationID, src.ID); xerr != errBusy {
		t.Fatalf("busy: got %v", xerr)
	}
}

func TestBuildURLFiltersStatusAndCursor(t *testing.T) {
	from := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	raw := BuildURL("https://abc.supabase.co", Query{Table: "enriched_leads", StatusColumn: "email_status", Statuses: []string{"valid"},
		ScrapedColumn: "scraped_at", EmailColumn: "email", ScrapedFrom: &from, Offset: 500, Limit: 500})
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Path != "/rest/v1/enriched_leads" || q.Get("email_status") != "in.(valid,deliverable,ok)" ||
		q.Get("scraped_at") != "gte.2026-11-20T08:00:00Z" || q.Get("offset") != "500" || !strings.HasPrefix(q.Get("order"), "scraped_at.asc") {
		t.Fatalf("unexpected request %s", raw)
	}
}

func TestApplyRefusesUnsafeNamesAndIntervals(t *testing.T) {
	svc, _, _, _ := newTestService(nil, &stubRepo{})
	bad := "leads; drop table x"
	if xerr := svc.apply(context.Background(), &models.SupabaseLeadSource{}, &models.SupabaseLeadSourceInput{TableName: &bad}); xerr == nil {
		t.Fatal("accepted an unsafe table name")
	}
	two := 2
	if xerr := svc.apply(context.Background(), &models.SupabaseLeadSource{}, &models.SupabaseLeadSourceInput{IntervalMinutes: &two}); xerr == nil {
		t.Fatal("accepted a 2 minute interval")
	}
	other := uuid.New()
	if xerr := svc.apply(context.Background(), &models.SupabaseLeadSource{}, &models.SupabaseLeadSourceInput{TargetCampaignID: &other}); xerr == nil {
		t.Fatal("accepted a campaign from another workspace")
	}
}

func TestReadLeadMapsColumns(t *testing.T) {
	lead, kind, ok := ReadLead(Row{"mail": "Jan@Bakkerij.NL", "status": "valid", "full_name": "Jan", "phone": float64(31612345678)},
		models.SupabaseLeadColumns{Email: "mail", EmailStatus: "status", Name: "full_name"})
	if !ok || kind != "valid" || lead.Email != "jan@bakkerij.nl" || lead.FirstName != "Jan" || lead.LastName != "" || lead.Phone != "31612345678" {
		t.Fatalf("lead = %+v kind=%q ok=%v", lead, kind, ok)
	}
	if lead.PersonKey() != "bakkerij.nl|jan" {
		t.Fatalf("person key = %q", lead.PersonKey())
	}
}

func TestRereadOnlyWhenWhichRowsQualifyChanges(t *testing.T) {
	base := models.SupabaseLeadSource{TableName: "leads"}
	label := base
	label.Label = "renamed"
	widened := base
	widened.IncludeCatchAll = true
	if rereadNeeded(base, label) {
		t.Fatal("a new label re-read the table")
	}
	if !rereadNeeded(base, widened) {
		t.Fatal("including catch-all did not re-read the table")
	}
}
