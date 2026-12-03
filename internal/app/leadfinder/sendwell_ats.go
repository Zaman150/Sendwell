package leadfinder

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Sendwell: a company's open roles from the job board its careers page links
// to. Greenhouse, Lever, Ashby, Workable, Recruitee and SmartRecruiters publish
// these boards through documented public APIs that need no key.

// atsMaxRoles bounds the titles kept per company.
const atsMaxRoles = 25

// atsBoard is one company's board on one applicant tracking system.
type atsBoard struct{ kind, token string }

// atsLinks find a board in a link or the page's markup; the first group is the board's token.
var atsLinks = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"greenhouse", regexp.MustCompile(`(?i)(?:boards|job-boards)(?:\.eu)?\.greenhouse\.io/(?:embed/job_board\?for=)?([a-z0-9_-]+)`)},
	{"lever", regexp.MustCompile(`(?i)jobs\.(?:eu\.)?lever\.co/([a-z0-9_-]+)`)},
	{"ashby", regexp.MustCompile(`(?i)jobs\.ashbyhq\.com/([a-z0-9_.%-]+)`)},
	{"workable", regexp.MustCompile(`(?i)apply\.workable\.com/([a-z0-9_-]+)`)},
	{"recruitee", regexp.MustCompile(`(?i)//([a-z0-9-]+)\.recruitee\.com`)},
	{"smartrecruiters", regexp.MustCompile(`(?i)(?:careers|jobs)\.smartrecruiters\.com/([a-z0-9_-]+)`)},
}

// atsSkip are path words a board link carries that are not a company token.
var atsSkip = toSet("embed api v1 jobs job careers apply j o")

// findBoard is the first job board the read pages link to.
func findBoard(res *CrawlResult) (atsBoard, bool) {
	try := func(s string) (atsBoard, bool) {
		for _, a := range atsLinks {
			if m := a.re.FindStringSubmatch(s); m != nil && !atsSkip[strings.ToLower(m[1])] {
				return atsBoard{kind: a.kind, token: m[1]}, true
			}
		}
		return atsBoard{}, false
	}
	for _, p := range res.Pages {
		for _, l := range append([]string{p.URL}, p.Links...) {
			if b, ok := try(l); ok {
				return b, true
			}
		}
	}
	return try(res.HomeHTML)
}

// atsRoles lists the board's open role titles; nil when it answers with none or not at all.
func atsRoles(ctx context.Context, b atsBoard) []string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var u string
	switch b.kind {
	case "greenhouse":
		u = "https://boards-api.greenhouse.io/v1/boards/" + b.token + "/jobs"
	case "lever":
		u = "https://api.lever.co/v0/postings/" + b.token + "?mode=json"
	case "ashby":
		u = "https://api.ashbyhq.com/posting-api/job-board/" + b.token
	case "workable":
		u = "https://apply.workable.com/api/v1/widget/accounts/" + b.token
	case "recruitee":
		u = "https://" + b.token + ".recruitee.com/api/offers/"
	case "smartrecruiters":
		u = "https://api.smartrecruiters.com/v1/companies/" + b.token + "/postings"
	default:
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil
	}
	return roleTitles(b.kind, body)
}

// roleTitles reads the titles out of each board's own answer shape.
func roleTitles(kind string, body []byte) []string {
	type titled struct {
		Title string `json:"title"`
		Text  string `json:"text"`
		Name  string `json:"name"`
	}
	var list []titled
	switch kind {
	case "lever":
		_ = json.Unmarshal(body, &list)
	case "recruitee":
		var v struct {
			Offers []titled `json:"offers"`
		}
		_ = json.Unmarshal(body, &v)
		list = v.Offers
	case "smartrecruiters":
		var v struct {
			Content []titled `json:"content"`
		}
		_ = json.Unmarshal(body, &v)
		list = v.Content
	default:
		var v struct {
			Jobs []titled `json:"jobs"`
		}
		_ = json.Unmarshal(body, &v)
		list = v.Jobs
	}
	seen := map[string]bool{}
	var out []string
	for _, j := range list {
		t := strings.Join(strings.Fields(firstNonEmpty(j.Title, j.Text, j.Name)), " ")
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, truncate(t, 120))
		if len(out) == atsMaxRoles {
			break
		}
	}
	return out
}
