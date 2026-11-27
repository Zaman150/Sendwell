package ghl

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

// ---------- stubs ----------

type stubSealer struct{}

func (stubSealer) Seal(_ context.Context, _ uuid.UUID, plain string) (string, error) {
	return "sealed:" + plain, nil
}

func (stubSealer) Open(_ context.Context, _ uuid.UUID, sealed string) (string, error) {
	v, ok := strings.CutPrefix(sealed, "sealed:")
	if !ok {
		return "", errors.New("not sealed")
	}
	return v, nil
}

type stubRepo struct {
	mu         sync.Mutex
	settings   map[uuid.UUID]*models.GHLSettings
	pushes     map[string]*models.GHLPush
	campaigns  map[uuid.UUID]uuid.UUID // campaign -> org
	suppressed map[string]bool
	owner      uuid.UUID
	lastErr    string
}

func newStubRepo() *stubRepo {
	return &stubRepo{settings: map[uuid.UUID]*models.GHLSettings{}, pushes: map[string]*models.GHLPush{},
		campaigns: map[uuid.UUID]uuid.UUID{}, suppressed: map[string]bool{}, owner: uuid.New()}
}

func (r *stubRepo) GetSettings(_ context.Context, orgID uuid.UUID) (*models.GHLSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.settings[orgID]; ok {
		c := *s
		return &c, nil
	}
	return nil, nil
}

func (r *stubRepo) GetSettingsByHook(_ context.Context, hookID uuid.UUID) (*models.GHLSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.settings {
		if s.InboundHookID == hookID {
			c := *s
			return &c, nil
		}
	}
	return nil, nil
}

func (r *stubRepo) SaveSettings(_ context.Context, s *models.GHLSettings) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s.InboundHookID == uuid.Nil {
		s.InboundHookID = uuid.New()
	}
	c := *s
	r.settings[s.OrganizationID] = &c
	return nil
}

func (r *stubRepo) SetLastPush(_ context.Context, _ uuid.UUID, lastErr string, _ bool) error {
	r.lastErr = lastErr
	return nil
}

func pushKey(p *models.GHLPush) string {
	return p.OrganizationID.String() + "|" + p.ContactEmail + "|" + p.CampaignKey
}

func (r *stubRepo) EnqueuePush(_ context.Context, p *models.GHLPush) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.pushes[pushKey(p)]; ok {
		return false, nil
	}
	p.ID, p.Status, p.NextAttemptAt = uuid.New(), models.GHLPushPending, time.Now().Add(-time.Second)
	c := *p
	r.pushes[pushKey(p)] = &c
	return true, nil
}

func (r *stubRepo) byID(id uuid.UUID) *models.GHLPush {
	for _, p := range r.pushes {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (r *stubRepo) ClaimPush(_ context.Context, id uuid.UUID, _ time.Duration) (*models.GHLPush, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.byID(id)
	if p == nil || p.Status != models.GHLPushPending {
		return nil, nil
	}
	c := *p
	return &c, nil
}

func (r *stubRepo) ClaimDuePushes(_ context.Context, limit int, _ time.Duration) ([]models.GHLPush, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []models.GHLPush
	for _, p := range r.pushes {
		if p.Status == models.GHLPushPending && !p.NextAttemptAt.After(time.Now()) && len(out) < limit {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (r *stubRepo) SavePushProgress(_ context.Context, p *models.GHLPush) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cur := r.byID(p.ID); cur != nil {
		cur.GHLContactID, cur.GHLOpportunityID = p.GHLContactID, p.GHLOpportunityID
	}
	return nil
}

func (r *stubRepo) FinishPush(_ context.Context, p *models.GHLPush) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := *p
	r.pushes[pushKey(p)] = &c
	return nil
}

func (r *stubRepo) ListPushes(context.Context, uuid.UUID, int) ([]models.GHLPush, error) {
	return nil, nil
}

func (r *stubRepo) ContactDetails(context.Context, uuid.UUID, *uuid.UUID, string) (string, string, string, error) {
	return "Sanne", "de Vries", "Studio Noord", nil
}

func (r *stubRepo) CampaignName(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return "Q4 agencies", nil
}

func (r *stubRepo) CampaignInOrganization(_ context.Context, orgID, campaignID uuid.UUID) (bool, error) {
	return r.campaigns[campaignID] == orgID, nil
}

func (r *stubRepo) Suppressed(_ context.Context, _ uuid.UUID, email string) (bool, error) {
	return r.suppressed[email], nil
}

func (r *stubRepo) ActingUser(context.Context, uuid.UUID, *uuid.UUID) (uuid.UUID, error) {
	return r.owner, nil
}

type stubAPI struct {
	mu          sync.Mutex
	upserts     []ContactInput
	tags        [][]string
	opps        []OpportunityInput
	failUpsert  error
	failOpp     error
	tokens      []string
	pipelines   []models.GHLPipeline
	pipelineErr error
}

func token(ctx context.Context, ts TokenSource) string {
	t, _ := ts.AccessToken(ctx)
	return t
}

func (a *stubAPI) UpsertContact(ctx context.Context, ts TokenSource, in ContactInput) (string, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tokens = append(a.tokens, token(ctx, ts))
	if a.failUpsert != nil {
		return "", false, a.failUpsert
	}
	a.upserts = append(a.upserts, in)
	return "ghl-contact-1", true, nil
}

func (a *stubAPI) AddTags(_ context.Context, _ TokenSource, _, _ string, tags []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tags = append(a.tags, tags)
	return nil
}

func (a *stubAPI) ListPipelines(ctx context.Context, ts TokenSource, _ string) ([]models.GHLPipeline, error) {
	a.tokens = append(a.tokens, token(ctx, ts))
	return a.pipelines, a.pipelineErr
}

func (a *stubAPI) CreateOpportunity(_ context.Context, _ TokenSource, in OpportunityInput) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failOpp != nil {
		return "", a.failOpp
	}
	a.opps = append(a.opps, in)
	return "ghl-opp-1", nil
}

type stubContacts struct {
	upserts  []models.AddContact
	enrolled []uuid.UUID
}

func (c *stubContacts) UpsertContact(_ context.Context, _, _ uuid.UUID, in models.AddContact) (*models.Contact, error) {
	c.upserts = append(c.upserts, in)
	return &models.Contact{ID: uuid.New()}, nil
}

func (c *stubContacts) AddToCampaign(_ context.Context, _, _, _, campaignID uuid.UUID) error {
	c.enrolled = append(c.enrolled, campaignID)
	return nil
}

func newTestService() (*Service, *stubRepo, *stubAPI, *stubContacts) {
	repo, api, contacts := newStubRepo(), &stubAPI{}, &stubContacts{}
	s := New(Deps{Repo: repo, Sealer: stubSealer{}, API: api, Contacts: contacts, PublicURL: "https://api.example.test/"})
	s.spawn = func(f func()) { f() }
	return s, repo, api, contacts
}

func connected(repo *stubRepo, orgID uuid.UUID) *models.GHLSettings {
	s := &models.GHLSettings{
		OrganizationID: orgID, LocationID: "loc123", AuthType: models.GHLAuthPrivateToken, TokenSealed: "sealed:pit-abcdefgh",
		PipelineID: "pipe1", PipelineStageID: "stage1", Tags: []string{"sendwell", "interested"},
		InterestedIntents: models.GHLDefaultInterestedIntents, Enabled: true, InboundEnabled: true,
		InboundHookID: uuid.New(), InboundSealed: "sealed:topsecret", InboundDigest: repository.InboundSecretDigest("topsecret"),
	}
	repo.settings[orgID] = s
	return s
}

// ---------- push ----------

func replyEvent(intent, aiIntent string, campaignID uuid.UUID) map[string]any {
	return map[string]any{"contact_email": "Sanne@StudioNoord.nl", "intent": intent, "ai_intent": aiIntent, "campaign_id": campaignID.String()}
}

func TestInterestedReplyPushesContactTagsAndOneOpportunity(t *testing.T) {
	s, repo, api, _ := newTestService()
	orgID, campaign := uuid.New(), uuid.New()
	connected(repo, orgID)

	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("positive", "agreed", campaign))
	// A second interested reply from the same person in the same campaign opens nothing new.
	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("positive", "scheduling", campaign))

	if len(api.upserts) != 1 || len(api.opps) != 1 {
		t.Fatalf("want one upsert and one opportunity, got %d and %d", len(api.upserts), len(api.opps))
	}
	up := api.upserts[0]
	if up.Email != "sanne@studionoord.nl" || up.FirstName != "Sanne" || up.CompanyName != "Studio Noord" || up.LocationID != "loc123" {
		t.Fatalf("unexpected upsert %+v", up)
	}
	if api.tokens[0] != "pit-abcdefgh" {
		t.Fatalf("the sealed token was not opened for the call")
	}
	if strings.Join(api.tags[0], ",") != "sendwell,interested" {
		t.Fatalf("tags %v", api.tags[0])
	}
	opp := api.opps[0]
	if opp.PipelineID != "pipe1" || opp.PipelineStageID != "stage1" || opp.ContactID != "ghl-contact-1" || opp.Status != "open" ||
		opp.Name != "Sanne de Vries - Q4 agencies" {
		t.Fatalf("unexpected opportunity %+v", opp)
	}
	var p *models.GHLPush
	for _, v := range repo.pushes {
		p = v
	}
	if p.Status != models.GHLPushPushed || p.GHLOpportunityID != "ghl-opp-1" || p.Intent != "agreed" || p.PushedAt == nil {
		t.Fatalf("push not recorded: %+v", p)
	}
}

func TestReplyIgnoredWhenNotInterestedOrSyncOff(t *testing.T) {
	s, repo, api, _ := newTestService()
	orgID := uuid.New()
	set := connected(repo, orgID)

	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("negative", "not_interested", uuid.New()))
	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignEmailSent, replyEvent("positive", "agreed", uuid.New()))
	set.Enabled = false
	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("positive", "agreed", uuid.New()))
	s.OnEvent(context.Background(), uuid.New(), models.WebhookEventCampaignReplyReceived, replyEvent("positive", "agreed", uuid.New()))

	if len(repo.pushes) != 0 || len(api.upserts) != 0 {
		t.Fatalf("nothing should be pushed, got %d pushes", len(repo.pushes))
	}
}

func TestCoarseIntentCountsWhenConfigured(t *testing.T) {
	if got := InterestedIntent([]string{"positive"}, "", "Positive"); got != "positive" {
		t.Fatalf("got %q", got)
	}
	if got := InterestedIntent(models.GHLDefaultInterestedIntents, "not_now", "positive"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestFailedPushRetriesAndReusesTheContact(t *testing.T) {
	s, repo, api, _ := newTestService()
	orgID := uuid.New()
	connected(repo, orgID)
	api.failOpp = &APIError{Status: 503, Message: "busy"}

	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("", "wants_info", uuid.New()))
	var p *models.GHLPush
	for _, v := range repo.pushes {
		p = v
	}
	if p.Status != models.GHLPushPending || p.Attempts != 1 || p.GHLContactID != "ghl-contact-1" || !p.NextAttemptAt.After(time.Now()) {
		t.Fatalf("want a pending retry holding the contact id, got %+v", p)
	}
	if !strings.Contains(p.LastError, "503") || repo.lastErr == "" {
		t.Fatalf("error not recorded: %q", p.LastError)
	}

	api.failOpp = nil
	p.NextAttemptAt = time.Now().Add(-time.Second)
	if n := s.RunDue(context.Background()); n != 1 {
		t.Fatalf("want one due push, got %d", n)
	}
	for _, v := range repo.pushes {
		p = v
	}
	if p.Status != models.GHLPushPushed || len(api.upserts) != 1 || p.Attempts != 2 {
		t.Fatalf("retry should reuse the contact and finish: upserts=%d push=%+v", len(api.upserts), p)
	}
}

func TestBadRequestFailsWithoutRetry(t *testing.T) {
	s, repo, api, _ := newTestService()
	orgID := uuid.New()
	connected(repo, orgID)
	api.failUpsert = &APIError{Status: 422, Message: "email is invalid"}

	s.OnEvent(context.Background(), orgID, models.WebhookEventCampaignReplyReceived, replyEvent("", "agreed", uuid.New()))
	for _, p := range repo.pushes {
		if p.Status != models.GHLPushFailed {
			t.Fatalf("want failed, got %s", p.Status)
		}
	}
}

func TestBackoffHonoursRateLimit(t *testing.T) {
	if d := Backoff(2, errors.New("x")); d != 4*time.Minute {
		t.Fatalf("got %s", d)
	}
	if d := Backoff(1, &RateLimitError{RetryAfter: 2 * time.Hour}); d != 2*time.Hour {
		t.Fatalf("got %s", d)
	}
}

func TestOpportunityName(t *testing.T) {
	if got := OpportunityName("", "", "", "a@b.nl", ""); got != "a@b.nl" {
		t.Fatalf("got %q", got)
	}
	if got := OpportunityName("", "", "Acme", "a@b.nl", "Fall"); got != "Acme - Fall" {
		t.Fatalf("got %q", got)
	}
}

// ---------- settings ----------

func TestUpdateSealsTokenMintsSecretAndHidesToken(t *testing.T) {
	s, repo, _, _ := newTestService()
	orgID, user := uuid.New(), uuid.New()
	loc, tok := "loc123", "pit-0123456789"
	view, xerr := s.Update(context.Background(), orgID, user, &models.GHLSettingsInput{LocationID: &loc, Token: &tok})
	if xerr != nil {
		t.Fatal(xerr)
	}
	stored := repo.settings[orgID]
	if stored.TokenSealed != "sealed:"+tok || stored.InboundSealed == "" || stored.InboundDigest == "" {
		t.Fatalf("secrets not sealed: %+v", stored)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), tok) {
		t.Fatal("the token reached the response")
	}
	if !view.HasToken || view.TokenHint != "...6789" || view.InboundSecret == "" ||
		view.InboundURL != "https://api.example.test"+InboundPath+stored.InboundHookID.String() {
		t.Fatalf("unexpected view %+v", view)
	}
	if strings.Join(view.Tags, ",") != "sendwell,interested" || len(view.InterestedIntents) != 4 {
		t.Fatalf("defaults missing: %+v", view)
	}

	// Rotating replaces the secret; saving again without rotating keeps it.
	first := stored.InboundDigest
	if _, xerr := s.Update(context.Background(), orgID, user, &models.GHLSettingsInput{}); xerr != nil {
		t.Fatal(xerr)
	}
	if repo.settings[orgID].InboundDigest != first {
		t.Fatal("secret changed without a rotation")
	}
	if _, xerr := s.Update(context.Background(), orgID, user, &models.GHLSettingsInput{RotateInboundSecret: true}); xerr != nil {
		t.Fatal(xerr)
	}
	if repo.settings[orgID].InboundDigest == first {
		t.Fatal("rotation kept the old secret")
	}
}

func TestUpdateValidates(t *testing.T) {
	s, repo, _, _ := newTestService()
	orgID, other := uuid.New(), uuid.New()
	foreign := uuid.New()
	repo.campaigns[foreign] = other
	on := true
	bad := "loc/../x"
	cases := map[string]*models.GHLSettingsInput{
		"enable before connecting": {Enabled: &on},
		"campaign of another org":  {DefaultCampaignID: &foreign},
		"bad location":             {LocationID: &bad},
		"bad intent":               {InterestedIntents: []string{"Agreed!"}},
		"too many tags":            {Tags: strings.Split("a,b,c,d,e,f,g,h,i,j,k,l,m,n,o,p,q,r,s,t,u", ",")},
	}
	for name, in := range cases {
		if _, xerr := s.Update(context.Background(), orgID, uuid.New(), in); xerr == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	tags, xerr := normalizeTags([]string{" Sendwell ", "sendwell", "", "HOT"})
	if xerr != nil || strings.Join(tags, ",") != "sendwell,hot" {
		t.Fatalf("tags %v %v", tags, xerr)
	}
}

func TestTestConnectionMapsAuthFailure(t *testing.T) {
	s, repo, api, _ := newTestService()
	orgID := uuid.New()
	if _, xerr := s.Test(context.Background(), orgID, nil); xerr == nil || xerr.Identifier != "ghl_not_connected" {
		t.Fatalf("want not connected, got %v", xerr)
	}
	connected(repo, orgID)
	api.pipelineErr = &APIError{Status: 401, Message: "Invalid JWT"}
	if _, xerr := s.Test(context.Background(), orgID, nil); xerr == nil || xerr.Identifier != "ghl_unauthorized" {
		t.Fatalf("want unauthorized, got %v", xerr)
	}
	api.pipelineErr = nil
	api.pipelines = []models.GHLPipeline{{ID: "p", Name: "Sales"}}
	out, xerr := s.Test(context.Background(), orgID, &models.GHLTestInput{Token: "pit-other-token"})
	if xerr != nil || len(out) != 1 || api.tokens[len(api.tokens)-1] != "pit-other-token" {
		t.Fatalf("test with a typed token failed: %v %v", out, xerr)
	}
}

// ---------- inbound ----------

func TestInboundEnrolsIntoDefaultOrNamedCampaign(t *testing.T) {
	s, repo, _, contacts := newTestService()
	orgID, def, named := uuid.New(), uuid.New(), uuid.New()
	set := connected(repo, orgID)
	set.DefaultCampaignID = &def
	repo.campaigns[def], repo.campaigns[named] = orgID, orgID

	out, xerr := s.Inbound(context.Background(), set.InboundHookID, "topsecret", InboundPayload{Email: "Piet@Acme.nl", FirstName: "Piet", Company: "Acme"})
	if xerr != nil || out.Status != models.GHLInboundEnrolled || *out.CampaignID != def {
		t.Fatalf("default enrolment failed: %+v %v", out, xerr)
	}
	if c := contacts.upserts[0]; c.Email != "piet@acme.nl" || c.Source != models.ContactSourceCRMSync || c.Company != "Acme" {
		t.Fatalf("unexpected contact write %+v", c)
	}
	out, xerr = s.Inbound(context.Background(), set.InboundHookID, "", InboundPayload{Email: "a@acme.nl", CampaignID: named.String(), Secret: "topsecret"})
	if xerr != nil || *out.CampaignID != named || contacts.enrolled[1] != named {
		t.Fatalf("named enrolment failed: %+v %v", out, xerr)
	}
}

func TestInboundRefusals(t *testing.T) {
	s, repo, _, contacts := newTestService()
	orgID, def, foreign := uuid.New(), uuid.New(), uuid.New()
	set := connected(repo, orgID)
	set.DefaultCampaignID = &def
	repo.campaigns[def], repo.campaigns[foreign] = orgID, uuid.New()
	repo.suppressed["gone@acme.nl"] = true

	check := func(name string, hook uuid.UUID, secret string, in InboundPayload, want *errx.Error) {
		t.Helper()
		if _, xerr := s.Inbound(context.Background(), hook, secret, in); xerr != want {
			t.Errorf("%s: want %v, got %v", name, want, xerr)
		}
	}
	ok := InboundPayload{Email: "x@acme.nl"}
	check("wrong secret", set.InboundHookID, "nope", ok, ErrInboundUnauthorized)
	check("no secret", set.InboundHookID, "", ok, ErrInboundUnauthorized)
	check("unknown hook", uuid.New(), "topsecret", ok, ErrInboundUnauthorized)
	check("bad email", set.InboundHookID, "topsecret", InboundPayload{Email: "Piet <p@acme.nl>"}, errInboundEmail)
	check("foreign campaign", set.InboundHookID, "topsecret", InboundPayload{Email: "x@acme.nl", CampaignID: foreign.String()}, errInboundCampaign)

	out, xerr := s.Inbound(context.Background(), set.InboundHookID, "topsecret", InboundPayload{Email: "Gone@Acme.nl"})
	if xerr != nil || out.Status != models.GHLInboundSuppressed {
		t.Fatalf("suppressed: %+v %v", out, xerr)
	}
	if len(contacts.upserts) != 0 || len(contacts.enrolled) != 0 {
		t.Fatal("a refused or suppressed address was written")
	}

	repo.settings[orgID].InboundEnabled = false
	check("inbound off", set.InboundHookID, "topsecret", ok, errInboundOff)
}

func TestParseInbound(t *testing.T) {
	p, err := ParseInbound([]byte(`{"email":"a@b.nl","full_name":"Anna van Dijk","company_name":"Dijk BV","customData":{"campaign_id":"c1","secret":"s"}}`))
	if err != nil || p.Email != "a@b.nl" || p.FirstName != "Anna" || p.LastName != "van Dijk" || p.Company != "Dijk BV" || p.CampaignID != "c1" || p.Secret != "s" {
		t.Fatalf("standard webhook: %+v %v", p, err)
	}
	p, _ = ParseInbound([]byte(`{"firstName":"Bo","lastName":"Li","companyName":"X","email":"bo@x.nl","campaignId":"c2"}`))
	if p.FirstName != "Bo" || p.LastName != "Li" || p.Company != "X" || p.CampaignID != "c2" {
		t.Fatalf("camelCase: %+v", p)
	}
	if _, err := ParseInbound([]byte(`[1]`)); err == nil {
		t.Fatal("want an error for a non-object body")
	}
}

// ---------- client ----------

func fastClient(url string) *Client {
	c := NewClient(url)
	c.Limiter.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestClientCallsTheDocumentedEndpoints(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Version") != APIVersion || r.Header.Get("Authorization") != "Bearer pit-1" {
			t.Errorf("missing headers on %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		switch r.URL.Path {
		case "/contacts/upsert":
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"new":true,"contact":{"id":"c-1"},"traceId":"t"}`))
		case "/contacts/c-1/tags":
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"tags":["sendwell"],"tagsAdded":["sendwell"]}`))
		case "/opportunities/pipelines":
			_, _ = w.Write([]byte(`{"pipelines":[{"id":"p1","name":"Sales","stages":[{"id":"s1","name":"New","position":0},{"id":"s2","name":"Hot","position":1}]}]}`))
		case "/opportunities/":
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"opportunity":{"id":"o-1"}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c, ts, ctx := fastClient(srv.URL), StaticToken("pit-1"), context.Background()

	id, created, err := c.UpsertContact(ctx, ts, ContactInput{LocationID: "L", Email: "a@b.nl", FirstName: "A"})
	if err != nil || id != "c-1" || !created {
		t.Fatalf("upsert: %s %v %v", id, created, err)
	}
	if err := c.AddTags(ctx, ts, "L", "c-1", []string{"sendwell"}); err != nil {
		t.Fatal(err)
	}
	pipes, err := c.ListPipelines(ctx, ts, "L")
	if err != nil || len(pipes) != 1 || len(pipes[0].Stages) != 2 || pipes[0].Stages[1].ID != "s2" {
		t.Fatalf("pipelines: %+v %v", pipes, err)
	}
	opp, err := c.CreateOpportunity(ctx, ts, OpportunityInput{LocationID: "L", PipelineID: "p1", PipelineStageID: "s1", ContactID: "c-1", Name: "A"})
	if err != nil || opp != "o-1" {
		t.Fatalf("opportunity: %s %v", opp, err)
	}
	if !strings.Contains(seen[0], `"locationId":"L"`) || strings.Contains(seen[0], "tags") {
		t.Fatalf("upsert must carry the location and no tags: %s", seen[0])
	}
	if !strings.HasPrefix(seen[2], "GET /opportunities/pipelines?locationId=L") {
		t.Fatalf("pipelines request: %s", seen[2])
	}
	if !strings.Contains(seen[3], `"status":"open"`) {
		t.Fatalf("opportunity request: %s", seen[3])
	}
}

func TestCreateOpportunityReusesTheExistingOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"statusCode":400,"message":"duplicate opportunity","code":"OPPORTUNITY_NO_DUPLICATE","meta":{"existingId":"o-9"}}`))
	}))
	defer srv.Close()
	id, err := fastClient(srv.URL).CreateOpportunity(context.Background(), StaticToken("t"), OpportunityInput{LocationID: "L"})
	if err != nil || id != "o-9" {
		t.Fatalf("got %s %v", id, err)
	}
}

func TestClientWaitsOutABurst429(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Interval-Milliseconds", "10000")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"statusCode":429,"message":"Too Many Requests"}`))
			return
		}
		_, _ = w.Write([]byte(`{"pipelines":[]}`))
	}))
	defer srv.Close()
	c := fastClient(srv.URL)
	var slept []time.Duration
	c.Limiter.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		c.Limiter.mu.Lock()
		c.Limiter.buckets["L"].pausedUntil = time.Time{}
		c.Limiter.mu.Unlock()
		return nil
	}
	if _, err := c.ListPipelines(context.Background(), StaticToken("t"), "L"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(slept) != 1 || slept[0] < 9*time.Second {
		t.Fatalf("want one wait of about 10s and a retry, got calls=%d slept=%v", calls, slept)
	}
}

func TestClientReturnsDailyLimitInsteadOfSleeping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Daily-Remaining", "0")
		w.Header().Set("X-RateLimit-Daily-Reset", "3600000")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	_, err := fastClient(srv.URL).ListPipelines(context.Background(), StaticToken("t"), "L")
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter != time.Hour || !Retryable(err) {
		t.Fatalf("want a one-hour rate limit error, got %v", err)
	}
}

// ---------- limiter ----------

func TestLimiterHoldsTheBurstPerLocation(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(3, 10*time.Second)
	l.now = func() time.Time { return now }
	var waited []time.Duration
	l.sleep = func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		now = now.Add(d)
		return nil
	}
	for i := 0; i < 3; i++ {
		_ = l.Wait(context.Background(), "A")
		now = now.Add(time.Second)
	}
	_ = l.Wait(context.Background(), "B")
	if len(waited) != 0 {
		t.Fatalf("no wait expected yet, got %v", waited)
	}
	_ = l.Wait(context.Background(), "A")
	if len(waited) != 1 || waited[0] != 7*time.Second {
		t.Fatalf("want a 7s wait for the oldest request to leave the window, got %v", waited)
	}

	h := http.Header{}
	h.Set("X-RateLimit-Remaining", "2")
	h.Set("X-RateLimit-Interval-Milliseconds", "5000")
	l.Observe("B", h)
	_ = l.Wait(context.Background(), "B")
	if waited[len(waited)-1] != 5*time.Second {
		t.Fatalf("a nearly spent window should pause the location, got %v", waited)
	}
}

func TestSecretMatches(t *testing.T) {
	d := repository.InboundSecretDigest("abc")
	if !SecretMatches("abc", d) || SecretMatches("abd", d) || SecretMatches("", d) || SecretMatches("abc", "") {
		t.Fatal("secret comparison is wrong")
	}
}
