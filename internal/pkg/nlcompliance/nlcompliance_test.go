package nlcompliance

import "testing"

func TestNaturalPersonForm(t *testing.T) {
	cases := []struct {
		company, form, want string
		ok                  bool
	}{
		{"Jansen Schilderwerken", "Eenmanszaak", "eenmanszaak", true},
		{"Jansen", "eenmanszaak", "eenmanszaak", true},
		{"Bakkerij De Vries", "V.O.F.", "vof", true},
		{"Bakkerij De Vries", "Vennootschap onder firma", "vof", true},
		{"Bakkerij De Vries VOF", "", "vof", true},
		{"Bakkerij De Vries v.o.f.", "", "vof", true},
		{"Huisartsen Noord", "Maatschap", "maatschap", true},
		{"Fonds Oost C.V.", "", "cv", true},
		{"Kindwell Solutions B.V.", "", "", false},
		{"Kindwell Solutions", "B.V.", "", false},
		{"Stichting Vof", "Stichting", "", false}, // the stated form wins over the name
		{"Covoff", "", "", false},
	}
	for _, c := range cases {
		got, ok := NaturalPersonForm(c.company, c.form)
		if got != c.want || ok != c.ok {
			t.Errorf("%q / %q: got %q %v, want %q %v", c.company, c.form, got, ok, c.want, c.ok)
		}
	}
}

func TestNamedAddress(t *testing.T) {
	cases := []struct {
		email, first, last string
		want               bool
	}{
		{"jan@bakkerij.nl", "Jan", "de Vries", true},
		{"j.devries@bakkerij.nl", "Jan", "de Vries", true},
		{"jan.devries@bakkerij.nl", "", "", true},
		{"info@bakkerij.nl", "Jan", "de Vries", false},
		{"verkoop@bakkerij.nl", "", "", false},
		{"sales+nl@bakkerij.nl", "", "", false},
		{"bakkerij@bakkerij.nl", "", "", false},
	}
	for _, c := range cases {
		if got := NamedAddress(c.email, c.first, c.last); got != c.want {
			t.Errorf("%s: got %v, want %v", c.email, got, c.want)
		}
	}
}

func TestRefusesAcquisition(t *testing.T) {
	yes := []string{
		"Acquisitie wordt niet op prijs gesteld.",
		"Met vriendelijke groet,\nPiet\n\nAcquisitie naar aanleiding van dit bericht wordt niet op prijs gesteld",
		"Acquisitie n.a.v. deze vacature wordt niet op prijs gesteld.",
		"Geen acquisitie a.u.b.",
		"Wij zijn niet gediend van commerciële acquisitie.",
		"Acquisitie niet gewenst",
		"Acquisition is not appreciated.",
	}
	no := []string{
		"Bedankt voor uw bericht, ik kom erop terug.",
		"Onze acquisitie van klanten gaat goed.",
		"We zijn bezig met de acquisitie van een nieuw pand en hebben nu geen tijd.",
	}
	for _, s := range yes {
		if !RefusesAcquisition(s) {
			t.Errorf("missed: %q", s)
		}
	}
	for _, s := range no {
		if RefusesAcquisition(s) {
			t.Errorf("false positive: %q", s)
		}
	}
}

func TestSharedMailDomain(t *testing.T) {
	for _, d := range []string{"gmail.com", "ziggo.nl", "KPNmail.nl", "hotmail.nl", "outlook.com", ""} {
		if !SharedMailDomain(d) {
			t.Errorf("%q should be shared", d)
		}
	}
	for _, d := range []string{"bakkerij.nl", "kindwell.nl"} {
		if SharedMailDomain(d) {
			t.Errorf("%q should not be shared", d)
		}
	}
	if AddressDomain("Jan@Bakkerij.NL") != "bakkerij.nl" || AddressDomain("nope") != "" {
		t.Error("AddressDomain")
	}
}
