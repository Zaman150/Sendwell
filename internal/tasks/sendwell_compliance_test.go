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
