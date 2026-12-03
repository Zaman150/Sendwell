package companydir

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
)

// emptyChecker reports whether the directory holds anything yet.
type emptyChecker interface {
	HasRows(ctx context.Context) (bool, error)
}

// ImportOnBoot loads COMPANY_DIRECTORY_IMPORT_URL in the background when the
// directory is still empty, so an operator can seed it without the admin API.
func (m *Manager) ImportOnBoot(ctx context.Context) {
	raw := strings.TrimSpace(os.Getenv("COMPANY_DIRECTORY_IMPORT_URL"))
	if raw == "" {
		return
	}
	if c, ok := m.Repo.(emptyChecker); ok {
		has, err := c.HasRows(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("companydir: could not tell whether the directory is empty; boot import skipped")
			return
		}
		if has {
			return // already seeded; a re-import is an admin action
		}
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("COMPANY_DIRECTORY_IMPORT_LIMIT")))
	opts := Options{
		Source:       strings.TrimSpace(os.Getenv("COMPANY_DIRECTORY_IMPORT_SOURCE")),
		Country:      strings.TrimSpace(os.Getenv("COMPANY_DIRECTORY_IMPORT_COUNTRY")),
		Limit:        max(limit, 0),
		WebsitesOnly: strings.EqualFold(strings.TrimSpace(os.Getenv("COMPANY_DIRECTORY_IMPORT_WEBSITES_ONLY")), "true"),
	}
	if err := m.StartURL(raw, opts); err != nil {
		log.Warn().Err(err).Msg("companydir: boot import did not start")
		return
	}
	log.Info().Int("limit", opts.Limit).Bool("websites_only", opts.WebsitesOnly).Msg("companydir: boot import started")
}
