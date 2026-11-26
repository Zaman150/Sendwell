package oauth

import "testing"

func TestAppNameRefusesSendwellLookalikes(t *testing.T) {
	for _, name := range []string{"Sendwell", "S e n d w e l l", "5endwell", "$endwe11", "Sеndwеll", "SendvvelI", "Sendwell Support"} {
		if _, err := appName(name, ""); err == nil {
			t.Errorf("appName(%q) accepted", name)
		}
	}
	for _, name := range []string{"Send Grid", "Acme Outreach", "Wellsend"} {
		if _, err := appName(name, ""); err != nil {
			t.Errorf("appName(%q) refused: %v", name, err)
		}
	}
}

func TestAppNameStillRefusesUpstreamName(t *testing.T) {
	if _, err := appName("Warmbly Sync", ""); err == nil {
		t.Fatal("an app named after the upstream product was accepted")
	}
}
