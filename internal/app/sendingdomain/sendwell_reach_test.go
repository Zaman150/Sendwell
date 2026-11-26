package sendingdomain

import (
	"net/http"
	"strings"
	"testing"
)

func TestTrackingHeaderPrefersCurrentName(t *testing.T) {
	h := http.Header{}
	h.Set(TrackingServiceHeader, "tracking")
	h.Set(legacyTrackingServiceHeader, "stale")
	if got := trackingHeader(h, TrackingServiceHeader, legacyTrackingServiceHeader); got != "tracking" {
		t.Fatalf("got %q, want the current header's value", got)
	}
}

func TestTrackingHeaderReadsLegacyName(t *testing.T) {
	h := http.Header{}
	h.Set(legacyTrackingHostHeader, "example.com")
	if got := trackingHeader(h, TrackingHostHeader, legacyTrackingHostHeader); got != "example.com" {
		t.Fatalf("got %q, want the legacy header's value", got)
	}
}

func TestTrackingHeaderNamesCarryNoBrand(t *testing.T) {
	for _, name := range []string{TrackingServiceHeader, TrackingHostHeader} {
		if name != http.CanonicalHeaderKey(name) || len(name) == 0 {
			t.Fatalf("header %q is not canonical", name)
		}
		for _, bad := range []string{"Warmbly", "warmbly", "Sendwell"} {
			if strings.Contains(name, bad) {
				t.Fatalf("header %q names a product", name)
			}
		}
	}
}
