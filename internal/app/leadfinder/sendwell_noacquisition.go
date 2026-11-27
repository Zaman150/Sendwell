package leadfinder

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/nlcompliance"
)

// SignalNoAcquisition marks a site that says it wants no sales approaches.
const SignalNoAcquisition = "no_acquisition"

// DomainSuppressor suppresses a whole domain for a workspace, keeping an existing entry.
type DomainSuppressor interface {
	SuppressDomainOnce(ctx context.Context, orgID uuid.UUID, domain, reason, source string, campaignID *uuid.UUID) (bool, error)
}

// noAcquisitionPage is the first page whose visible text refuses sales approaches.
func noAcquisitionPage(pages []*page) string {
	for _, p := range pages {
		if p == nil {
			continue
		}
		if nlcompliance.RefusesAcquisition(strings.Join(p.segments, " ")) {
			return p.url.String()
		}
	}
	return ""
}

// suppressNoAcquisition suppresses the lead's domain for its workspace when its
// site refused sales approaches.
func (s *Service) suppressNoAcquisition(ctx context.Context, l *models.Lead) {
	if s.Suppress == nil || l.Site.NoAcquisitionURL == "" {
		return
	}
	domain := l.Domain
	if domain == "" {
		return
	}
	if nlcompliance.SharedMailDomain(domain) {
		return
	}
	reason := "The website says it wants no sales approaches (acquisitie): " + l.Site.NoAcquisitionURL
	if _, err := s.Suppress.SuppressDomainOnce(ctx, l.OrganizationID, domain, reason, "no_acquisition", nil); err != nil {
		log.Warn().Err(err).Str("lead_id", l.ID.String()).Msg("lead finder: could not suppress a no-acquisition domain")
	}
}

// ReadPage is one page a crawl read: its address, title and visible text.
type ReadPage struct {
	URL   string
	Title string
	Text  string
	// Links are the page's outgoing link targets, as written.
	Links []string
}

// readPageTextMax bounds the text kept per page.
const readPageTextMax = 12000

func readPages(pages []*page) []ReadPage {
	out := make([]ReadPage, 0, len(pages))
	for _, p := range pages {
		if p == nil || p.url == nil {
			continue
		}
		text := strings.Join(p.segments, "\n")
		if len(text) > readPageTextMax {
			text = text[:readPageTextMax]
		}
		links := make([]string, 0, len(p.links))
		for _, l := range p.links {
			links = append(links, l.href)
		}
		out = append(out, ReadPage{URL: p.url.String(), Title: p.title, Text: text, Links: links})
	}
	return out
}

// ReadSite reads a website the way enrichment does and returns its pages.
func (s *Service) ReadSite(ctx context.Context, website string) ([]ReadPage, error) {
	res, err := s.crawler.Crawl(ctx, website)
	if err != nil {
		return nil, err
	}
	if !res.Site.Reachable {
		return nil, errors.New("the website could not be read: " + firstNonEmpty(res.Site.Error, "no answer"))
	}
	return res.Pages, nil
}
