package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

// Sendwell: run the free open-source mailbox check from this machine for an
// instance whose own host blocks port 25. It pulls unknown lead addresses from
// the instance, probes them here, and posts the verdicts back; nothing inbound.

type relayEmail struct {
	OrganizationID string `json:"organization_id"`
	LeadID         string `json:"lead_id"`
	Email          string `json:"email"`
}

type relayVerdict struct {
	relayEmail
	Status    string `json:"status"`
	SubStatus string `json:"sub_status"`
}

func runVerifyRelay(ctx context.Context, args []string) error {
	fs := newFlagSet("verify-relay")
	api := fs.String("api", "", "the instance's API address, e.g. https://api.example.com")
	helo := fs.String("helo", "", "a public hostname to greet mail servers with (default: the API's host)")
	batch := fs.Int("batch", 25, "leads to take per round")
	workers := fs.Int("workers", 4, "addresses checked at once")
	once := fs.Bool("once", false, "stop when nothing is left instead of waiting for more")
	recheck := fs.Bool("recheck", false, "also check addresses skipped earlier as undisclosed, and those an earlier relay run could not settle")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noExtraArgs(fs); err != nil {
		return err
	}
	token := strings.TrimSpace(os.Getenv("VERIFY_RELAY_TOKEN"))
	base := strings.TrimRight(strings.TrimSpace(*api), "/")
	if base == "" || token == "" {
		return errors.New("set --api and the VERIFY_RELAY_TOKEN environment variable (the same value the instance has)")
	}
	host := strings.TrimSpace(*helo)
	if host == "" {
		host = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
		host, _, _ = strings.Cut(host, "/")
	}
	v := emailverify.New(emailverify.Config{HeloHost: host})
	if port := v.CheckSMTPPort(ctx); !port.Open {
		return fmt.Errorf("this machine cannot reach mail servers on port 25 either (%s); run the relay somewhere that can", port.Detail)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	// A minute early, so a clock ahead of the database's cannot offer an answered lead again.
	started := time.Now().Add(-time.Minute)
	total := 0
	for ctx.Err() == nil {
		pending, err := relayFetch(ctx, client, base, token, *batch, *recheck, started)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			if *once {
				fmt.Fprintf(os.Stderr, "Nothing left to check; %d verdicts sent.\n", total)
				return nil
			}
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Minute):
			}
			continue
		}
		verdicts := make([]relayVerdict, len(pending))
		sem := make(chan struct{}, max(*workers, 1))
		var wg sync.WaitGroup
		for i, p := range pending {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, p relayEmail) {
				defer wg.Done()
				defer func() { <-sem }()
				r := v.Verify(ctx, p.Email)
				verdicts[i] = relayVerdict{relayEmail: p, Status: string(r.Status), SubStatus: string(r.SubStatus)}
				fmt.Fprintf(os.Stderr, "%-8s %s\n", r.Status, p.Email)
			}(i, p)
		}
		wg.Wait()
		if err := relayPost(ctx, client, base, token, verdicts); err != nil {
			return err
		}
		total += len(verdicts)
	}
	return ctx.Err()
}

func relayFetch(ctx context.Context, client *http.Client, base, token string, limit int, recheck bool, started time.Time) ([]relayEmail, error) {
	u := fmt.Sprintf("%s/api/v1/internal/verify-relay/pending?limit=%d", base, limit)
	if recheck {
		// Leads this run has answered are written after it started, so none comes back twice.
		u += fmt.Sprintf("&recheck=1&before=%d", started.Unix())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the instance answered %s; check --api and that its VERIFY_RELAY_TOKEN matches", resp.Status)
	}
	var out struct {
		Data []relayEmail `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

func relayPost(ctx context.Context, client *http.Client, base, token string, verdicts []relayVerdict) error {
	body, _ := json.Marshal(map[string]any{"data": verdicts})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/internal/verify-relay/verdicts", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the instance refused the verdicts: %s", resp.Status)
	}
	return nil
}
