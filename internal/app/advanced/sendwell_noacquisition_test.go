package advanced

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/repository"
)

type domainRepo struct {
	repository.AdvancedOutreachRepository
	domains []string
}

func (d *domainRepo) SuppressDomainOnce(_ context.Context, _ uuid.UUID, domain, _, source string, _ *uuid.UUID) (bool, error) {
	if source != "no_acquisition" {
		panic("wrong source " + source)
	}
	d.domains = append(d.domains, domain)
	return true, nil
}

func TestNoAcquisitionSuppressesDomain(t *testing.T) {
	repo := &domainRepo{}
	s := &service{repo: repo}
	ctx, org := context.Background(), uuid.New()
	if !s.suppressNoAcquisition(ctx, org, "piet@bakkerij.nl", "Dank u.\n\nAcquisitie wordt niet op prijs gesteld.", nil) {
		t.Fatal("notice not acted on")
	}
	if s.suppressNoAcquisition(ctx, org, "piet@ziggo.nl", "Acquisitie wordt niet op prijs gesteld.", nil) {
		t.Fatal("a consumer domain was suppressed whole")
	}
	if s.suppressNoAcquisition(ctx, org, "piet@bakkerij.nl", "Graag een offerte.", nil) {
		t.Fatal("ordinary reply suppressed the domain")
	}
	if len(repo.domains) != 1 || repo.domains[0] != "bakkerij.nl" {
		t.Fatalf("suppressed %v", repo.domains)
	}
}
