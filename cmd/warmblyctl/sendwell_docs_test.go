package main

import "testing"

func TestDocsURLPointsAtAPageThatExists(t *testing.T) {
	for in, want := range map[string]string{
		"/deploy.md#health-checks":            docsBase + "/deploy.md#health-checks",
		"email-verification.md":               docsBase + "/email-verification.md",
		"/development/instance-health/#redis": upstreamDocsBase + "/development/instance-health.mdx#redis",
		"/guides/deliverability/":             upstreamDocsBase + "/guides/deliverability.mdx",
		"https://example.com/x":               "https://example.com/x",
		"":                                    "",
	} {
		if got := docsURL(in); got != want {
			t.Errorf("docsURL(%q) = %q, want %q", in, got, want)
		}
	}
}
