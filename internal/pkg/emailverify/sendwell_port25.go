package emailverify

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// DefaultPortCheckHosts are large public mail servers that always answer on
// :25, so failing to reach every one of them means this server cannot.
var DefaultPortCheckHosts = []string{"gmail-smtp-in.l.google.com", "outlook-com.olc.protection.outlook.com"}

// PortCheckEvery is how often outbound :25 is re-checked.
const PortCheckEvery = 30 * time.Minute

// PortState is what the last outbound :25 check found.
type PortState struct {
	// Checked is false until the first check has finished.
	Checked   bool      `json:"checked"`
	Open      bool      `json:"open"`
	CheckedAt time.Time `json:"checked_at,omitempty"`
	// Detail names the host that answered, or why none did.
	Detail string `json:"detail,omitempty"`
}

// Blocked reports a finished check that reached no mail server.
func (s PortState) Blocked() bool { return s.Checked && !s.Open }

type portWatch struct {
	mu    sync.RWMutex
	state PortState
	hosts []string
	port  string
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
}

func newPortWatch(hosts []string) *portWatch {
	if len(hosts) == 0 {
		hosts = DefaultPortCheckHosts
	}
	d := &net.Dialer{Timeout: 6 * time.Second}
	return &portWatch{hosts: hosts, port: "25", dial: d.DialContext}
}

func (w *portWatch) get() PortState {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.state
}

// check dials each host until one greets with a 220 banner.
func (w *portWatch) check(ctx context.Context) PortState {
	var detail string
	for _, h := range w.hosts {
		if ok, why := w.greets(ctx, h); ok {
			detail = h + " answered"
			return w.set(PortState{Checked: true, Open: true, CheckedAt: time.Now().UTC(), Detail: detail})
		} else if detail == "" {
			detail = why
		}
	}
	return w.set(PortState{Checked: true, Open: false, CheckedAt: time.Now().UTC(), Detail: detail})
}

func (w *portWatch) set(s PortState) PortState {
	w.mu.Lock()
	w.state = s
	w.mu.Unlock()
	return s
}

func (w *portWatch) greets(ctx context.Context, host string) (bool, string) {
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := w.dial(c, "tcp", net.JoinHostPort(host, w.port))
	if err != nil {
		return false, "could not connect to " + host + " on port 25"
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "220") {
		return false, host + " accepted the connection but sent no greeting"
	}
	_, _ = conn.Write([]byte("QUIT\r\n"))
	return true, ""
}

// SMTPPort reports the last outbound :25 check.
func (v *SMTPVerifier) SMTPPort() PortState {
	if v.port == nil {
		return PortState{}
	}
	return v.port.get()
}

// CheckSMTPPort re-checks outbound :25 now.
func (v *SMTPVerifier) CheckSMTPPort(ctx context.Context) PortState { return v.port.check(ctx) }

// WatchSMTPPort checks outbound :25 at once and then every PortCheckEvery.
func (v *SMTPVerifier) WatchSMTPPort(ctx context.Context) {
	if !isFQDN(v.cfg.HeloHost) {
		return // the probe is off anyway; nothing would read the answer
	}
	v.port.check(ctx)
	t := time.NewTicker(PortCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			v.port.check(ctx)
		}
	}
}
