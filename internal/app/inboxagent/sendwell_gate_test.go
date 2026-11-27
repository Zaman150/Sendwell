package inboxagent

import "testing"

func TestNeverDraft(t *testing.T) {
	cases := []struct {
		class, subject, text string
		skip                 bool
	}{
		{"unsubscribe", "", "whatever", true},
		{"auto_reply", "", "Delivery failed", true},
		{"out_of_office", "", "Ik ben afwezig", true},
		{"", "Re: Idee", "Graag afmelden.", true},
		{"", "Re: Idee", "Uitschrijven graag", true},
		{"positive", "Re: Idee", "Klinkt goed, bel me morgen.", false},
		{"", "Re: Idee", "Wat kost het?", false},
	}
	for _, c := range cases {
		if skip, _ := neverDraft(c.class, c.subject, c.text); skip != c.skip {
			t.Errorf("%q / %q: skip %v, want %v", c.class, c.text, skip, c.skip)
		}
	}
}
