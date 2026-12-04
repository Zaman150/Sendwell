package leadfinder

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/pkg/emailverify"
	"github.com/warmbly/warmbly/internal/repository"
)

// Sendwell: a verify relay is a machine that can reach mail servers on port 25
// when this server cannot. It pulls the addresses the server's own check left
// unknown, probes them with the same open-source check, and posts verdicts back.

// relayStore is the part of the repository the relay needs.
type relayStore interface {
	RelayPendingEmails(ctx context.Context, limit int, recheck bool, before *time.Time) ([]repository.RelayEmail, error)
	UpdateLeadEmails(ctx context.Context, orgID, id uuid.UUID, email string, emails any) error
}

// RelayVerdict is one address a relay checked.
type RelayVerdict struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	LeadID         uuid.UUID `json:"lead_id"`
	Email          string    `json:"email"`
	Status         string    `json:"status"`
	SubStatus      string    `json:"sub_status"`
}

var errNoRelayStore = errors.New("this repository cannot serve a verify relay")

// RelayPending lists addresses waiting for a relay, from at most limit leads.
func (s *Service) RelayPending(ctx context.Context, limit int, recheck bool, before *time.Time) ([]repository.RelayEmail, error) {
	st, ok := s.Repo.(relayStore)
	if !ok {
		return nil, errNoRelayStore
	}
	return st.RelayPendingEmails(ctx, min(max(limit, 1), 200), recheck, before)
}

// ApplyRelayVerdicts records what a relay found and re-picks each lead's primary address.
func (s *Service) ApplyRelayVerdicts(ctx context.Context, verdicts []RelayVerdict) (int, error) {
	st, ok := s.Repo.(relayStore)
	if !ok {
		return 0, errNoRelayStore
	}
	byLead := map[uuid.UUID][]RelayVerdict{}
	for _, v := range verdicts {
		byLead[v.LeadID] = append(byLead[v.LeadID], v)
	}
	applied := 0
	for leadID, vs := range byLead {
		l, err := s.Repo.GetLead(ctx, vs[0].OrganizationID, leadID)
		if err != nil || l == nil {
			continue // another workspace's id, or the lead was deleted
		}
		for _, v := range vs {
			for i := range l.Emails {
				e := &l.Emails[i]
				if !strings.EqualFold(e.Email, v.Email) || (e.Status != "" && e.Status != string(emailverify.StatusUnknown)) {
					continue
				}
				switch v.Status {
				case string(emailverify.StatusValid), string(emailverify.StatusRisky), string(emailverify.StatusInvalid):
					e.Status, e.SubStatus = v.Status, v.SubStatus
				default:
					// Still undecided from the relay too: offered again only to a later --recheck run.
					e.Status, e.SubStatus = string(emailverify.StatusUnknown), "relay_unknown"
				}
				applied++
			}
		}
		sort.SliceStable(l.Emails, func(i, j int) bool { return emailRank(l.Emails[i]) < emailRank(l.Emails[j]) })
		primary := ""
		if len(l.Emails) > 0 {
			if top := l.Emails[0]; top.Status != "suppressed" && top.Status != string(emailverify.StatusInvalid) {
				primary = top.Email
			}
		}
		if err := st.UpdateLeadEmails(ctx, l.OrganizationID, l.ID, primary, l.Emails); err != nil {
			return applied, err
		}
	}
	return applied, nil
}
