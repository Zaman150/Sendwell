package companydir

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/pkg/safehttp"
)

// Job is one import, running or finished.
type Job struct {
	State      string     `json:"state"` // running, done, failed
	From       string     `json:"from"`  // the file name or the host it was downloaded from
	Source     string     `json:"source"`
	Country    string     `json:"country,omitempty"`
	Imported   int        `json:"imported"`
	Skipped    int        `json:"skipped"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// ErrBusy is returned while another import runs.
var ErrBusy = errors.New("an import is already running; wait for it to finish")

// Manager runs one import at a time on this process and remembers the last.
type Manager struct {
	Repo   Importer
	Client *http.Client

	mu  sync.Mutex
	job *Job
}

// NewManager builds the manager; downloads go through the SSRF-hardened client.
func NewManager(repo Importer) *Manager {
	c := safehttp.Client(0)
	return &Manager{Repo: repo, Client: c}
}

// Last is the running or last import, nil when none ran since the process started.
func (m *Manager) Last() *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job == nil {
		return nil
	}
	j := *m.job
	return &j
}

func (m *Manager) begin(from string, opts Options) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job != nil && m.job.State == "running" {
		return nil, ErrBusy
	}
	m.job = &Job{State: "running", From: from, Source: firstNonEmpty(opts.Source, "pdl"), Country: opts.Country, StartedAt: time.Now()}
	return m.job, nil
}

func (m *Manager) finish(res Result, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.job.Imported, m.job.Skipped, m.job.FinishedAt = res.Imported, res.Skipped, &now
	m.job.State = "done"
	if err != nil {
		m.job.State, m.job.Error = "failed", PublicReason(err)
	}
}

func (m *Manager) progress(res Result) {
	m.mu.Lock()
	m.job.Imported, m.job.Skipped = res.Imported, res.Skipped
	m.mu.Unlock()
}

// StartURL downloads a dataset from a public http(s) address and imports it
// in the background. The file name in the address says its format.
func (m *Manager) StartURL(raw string, opts Options) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return userErr("the address must be a public http or https link to the dataset")
	}
	if _, err := m.begin(u.Host, opts); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		res, err := m.download(ctx, u, opts)
		if err != nil {
			log.Warn().Err(err).Str("host", u.Host).Msg("companydir: import failed")
		}
		m.finish(res, err)
	}()
	return nil
}

func (m *Manager) download(ctx context.Context, u *url.URL, opts Options) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Result{}, err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		log.Warn().Err(err).Str("host", u.Host).Msg("companydir: download failed")
		return Result{}, userErr("the dataset could not be downloaded from %s; check the link is public and current", u.Host)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Result{}, userErr("the dataset could not be downloaded: %s answered %s (download links often expire; get a fresh one)", u.Host, resp.Status)
	}
	name := path.Base(resp.Request.URL.Path)
	if strings.Contains(resp.Header.Get("Content-Type"), "gzip") && !strings.HasSuffix(strings.ToLower(name), ".gz") {
		name += ".gz"
	}
	return Import(ctx, m.Repo, resp.Body, name, opts, m.progress)
}

// RunReader imports an uploaded file while the request lasts.
func (m *Manager) RunReader(ctx context.Context, r io.Reader, name string, opts Options) (Result, error) {
	if _, err := m.begin(name, opts); err != nil {
		return Result{}, err
	}
	res, err := Import(ctx, m.Repo, r, name, opts, m.progress)
	m.finish(res, err)
	return res, err
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

// PublicReason is what an operator is shown for a failed import.
func PublicReason(err error) string {
	var ue *UserError
	if errors.As(err, &ue) {
		return ue.Msg
	}
	return "the import stopped on an internal error; the backend log has the details"
}
