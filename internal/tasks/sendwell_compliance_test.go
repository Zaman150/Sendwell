package tasks

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

type fixedCompliance models.ComplianceSettings

func (f fixedCompliance) Get(context.Context, uuid.UUID) (models.ComplianceSettings, *errx.Error) {
	return models.ComplianceSettings(f), nil
}

func TestIdentitySitsAboveOptOut(t *testing.T) {
	s := &tasksService{compliance: fixedCompliance{CompanyName: "Kindwell", AddressLine: "Herengracht 1", Postcode: "1015 BA",
		City: "Amsterdam", Country: "NL", KvKNumber: "12345678", Language: "nl", DataSourceEnabled: true}}
	contact := &models.Contact{CustomFields: map[string]string{"source": "https://www.bakkerij.nl/team"}}
	h, p := s.appendIdentity(context.Background(), uuid.New(), contact, "<p>Hoi</p>", "Hoi")
	h, p = appendOptOut(h, p, models.UnsubscribeSettings{Mode: models.UnsubscribeModeText, Text: "Laat het weten als dit niet relevant is."}, "")
	want := "Hoi\n\nKindwell · Herengracht 1, 1015 BA Amsterdam · KvK 12345678\nU ontvangt deze e-mail omdat uw zakelijke contactgegevens openbaar vermeld staan op bakkerij.nl.\n\nLaat het weten als dit niet relevant is."
	if p != want {
		t.Fatalf("plain:\n%s\nwant\n%s", p, want)
	}
	if strings.Index(h, "KvK") > strings.Index(h, "Laat het weten") {
		t.Fatal("identity below the opt-out in HTML")
	}
}

func TestNoComplianceSourceLeavesBody(t *testing.T) {
	s := &tasksService{}
	if h, p := s.appendIdentity(context.Background(), uuid.New(), nil, "<p>x</p>", "x"); h != "<p>x</p>" || p != "x" {
		t.Fatal("body changed without a compliance source")
	}
}

func TestDutchOptOutKeepsCustomWording(t *testing.T) {
	d := dutchOptOut(models.UnsubscribeSettings{}.Effective("text"))
	if d.Text != optOutTextNL || d.LinkText != "Afmelden" {
		t.Fatalf("defaults not translated: %+v", d)
	}
	own := models.UnsubscribeSettings{Text: "Geen zin meer? Zeg het gerust."}.Effective("text")
	if got := dutchOptOut(own); got.Text != "Geen zin meer? Zeg het gerust." {
		t.Fatalf("custom wording replaced: %s", got.Text)
	}
}

func TestEUOptOutDefaultsToLink(t *testing.T) {
	base := models.UnsubscribeSettings{}.Effective("inherit")
	eu := models.ComplianceSettings{EUTargeting: true}
	if got := euOptOut(base, eu, "inherit", "en"); got.Mode != models.UnsubscribeModeLink {
		t.Fatalf("EU inherit mode %s, want link", got.Mode)
	}
	if got := euOptOut(base, eu, "text", "en"); got.Mode != models.UnsubscribeModeText {
		t.Fatal("a campaign that chose text was switched to link")
	}
	if got := euOptOut(base, models.ComplianceSettings{}, "inherit", "en"); got.Mode != models.UnsubscribeModeText {
		t.Fatal("non-EU workspace switched to link")
	}
	if got := euOptOut(base, eu, "inherit", "nl"); got.LinkText != "Afmelden" {
		t.Fatalf("Dutch reader got %q", got.LinkText)
	}
}

type outboxSpy struct{ held []string }

func (o *outboxSpy) SendingPaused(context.Context, uuid.UUID) (bool, string, error) {
	return false, "", nil
}
func (o *outboxSpy) HoldForReview(_ context.Context, _, _ uuid.UUID, reason string) error {
	o.held = append(o.held, reason)
	return nil
}

func TestPreSendCheckUsesWorkspaceRules(t *testing.T) {
	spy := &outboxSpy{}
	s := &tasksService{outbox: spy, compliance: fixedCompliance{CompanyName: "Kindwell", AddressLine: "Herengracht 1", Postcode: "1015 BA",
		City: "Amsterdam", Country: "NL", KvKNumber: "12345678", PrivacyPolicyURL: "https://kindwell.nl/privacy"},
		sendRules: SendRulesFunc(func(context.Context, uuid.UUID) (models.ICPProfile, *errx.Error) {
			return models.ICPProfile{WebsiteURL: "https://www.kindwell.nl", BannedPhrases: []string{"100% gratis"}, MaxWords: 40, MaxLinks: 1}, nil
		})}
	account := &models.Email{Email: "jan@mail.kindwell.nl"}
	contact := &models.Contact{VerificationStatus: "valid"}
	ok := s.preSendCheck(context.Background(), uuid.New(), &models.Campaign{}, contact, account, "Hoi",
		`<p>Kort idee. <a href="https://kindwell.nl/case">case</a> <a href="https://t.kindwell.nl/u/1">afmelden</a></p>`, "", "https://t.kindwell.nl/u/")
	if len(ok) != 0 {
		t.Fatalf("clean email flagged: %v", ok)
	}
	bad := s.preSendCheck(context.Background(), uuid.New(), &models.Campaign{}, contact, account, "100% gratis voor {{company}}",
		`<p><a href="https://calendly.com/x">plan</a></p>`, "", "")
	s.holdForPreSend(context.Background(), &models.Campaign{ID: uuid.New()}, &models.Contact{ID: uuid.New()}, bad)
	if len(spy.held) != 1 || !strings.Contains(spy.held[0], "calendly.com") || !strings.Contains(spy.held[0], "banned phrase") {
		t.Fatalf("held %v (findings %v)", spy.held, bad)
	}
}

func TestNoPixelInFirstEmail(t *testing.T) {
	if openPixelAllowed(true) || !openPixelAllowed(false) {
		t.Fatal("pixel rule")
	}
}
