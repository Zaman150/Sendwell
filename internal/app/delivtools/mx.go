package delivtools

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/smtp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxMXHosts     = 5
	maxSTARTTLSMX  = 3
	maxIPsPerMXOut = 4
)

// TLSReport is what one MX host offered on port 25.
type TLSReport struct {
	Tested        bool      `json:"tested"`
	Connected     bool      `json:"connected"`
	STARTTLS      bool      `json:"starttls"`
	Handshake     bool      `json:"handshake"`
	TLSVersion    string    `json:"tls_version,omitempty"`
	CertSubject   string    `json:"cert_subject,omitempty"`
	CertIssuer    string    `json:"cert_issuer,omitempty"`
	CertNotAfter  time.Time `json:"cert_not_after,omitzero"`
	CertValid     bool      `json:"cert_valid"`
	HostnameMatch bool      `json:"hostname_match"`
	Error         string    `json:"error,omitempty"`
}

// MXReport is one mail exchanger for the domain.
type MXReport struct {
	Host       string     `json:"host"`
	Preference uint16     `json:"preference"`
	IPs        []string   `json:"ips,omitempty"`
	Private    bool       `json:"private"`
	Resolves   bool       `json:"resolves"`
	TLS        *TLSReport `json:"tls,omitempty"`
}

// MXSummary wraps the MX list and lookup state.
type MXSummary struct {
	Hosts        []MXReport `json:"hosts"`
	NullMX       bool       `json:"null_mx"`
	LookupFailed bool       `json:"lookup_failed"`
}

// checkMX resolves the MX hosts and probes STARTTLS on the first few.
func (s *Service) checkMX(ctx context.Context, domain string) (MXSummary, []Finding) {
	var sum MXSummary
	recs, err := s.lookupMX(ctx, domain)
	if err != nil && !notFound(err) {
		sum.LookupFailed = true
		return sum, []Finding{{Severity: SeverityInfo, Area: "mx", Title: "We could not read your MX records right now", Fix: "Try again in a minute."}}
	}
	if len(recs) == 1 && strings.TrimSuffix(recs[0].Host, ".") == "" {
		sum.NullMX = true
		return sum, []Finding{{Severity: SeverityInfo, Area: "mx", Title: "This domain declares it accepts no mail (null MX)",
			Detail: "Replies and bounces to this domain cannot be delivered.",
			Fix:    "If you send cold email from it, publish real MX records so prospects can reply."}}
	}
	if len(recs) == 0 {
		return sum, []Finding{{Severity: SeverityWarning, Area: "mx", Title: "No MX records found",
			Detail: "Replies to this domain have nowhere to go, and some receivers distrust senders whose domain cannot receive mail.",
			Fix:    "Publish the MX records your mailbox provider gives you."}}
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].Pref < recs[j].Pref })
	if len(recs) > maxMXHosts {
		recs = recs[:maxMXHosts]
	}
	sum.Hosts = make([]MXReport, len(recs))
	var wg sync.WaitGroup
	for i, r := range recs {
		sum.Hosts[i] = MXReport{Host: strings.ToLower(strings.TrimSuffix(r.Host, ".")), Preference: r.Pref}
		wg.Add(1)
		go func(m *MXReport, probe bool) {
			defer wg.Done()
			s.inspectMX(ctx, m, probe)
		}(&sum.Hosts[i], i < maxSTARTTLSMX)
	}
	wg.Wait()
	return sum, mxFindings(sum)
}

// inspectMX resolves one host and, when probe is set, tests STARTTLS on it.
func (s *Service) inspectMX(ctx context.Context, m *MXReport, probe bool) {
	ips, err := s.lookupIP(ctx, m.Host)
	if err != nil || len(ips) == 0 {
		return
	}
	m.Resolves = true
	var dialable net.IP
	for _, ip := range ips {
		if len(m.IPs) < maxIPsPerMXOut {
			m.IPs = append(m.IPs, ip.String())
		}
		if !s.publicIP(ip) {
			m.Private = true
		}
	}
	if m.Private || !probe {
		return
	}
	// Prefer IPv4: many networks still have no outbound IPv6 on port 25.
	for _, ip := range ips {
		if ip.To4() != nil {
			dialable = ip
			break
		}
	}
	if dialable == nil {
		dialable = ips[0]
	}
	rep := s.probeSTARTTLS(ctx, m.Host, dialable)
	m.TLS = &rep
}

// probeSTARTTLS connects to the validated IP (never re-resolving the name),
// says EHLO, upgrades with STARTTLS and judges the certificate.
func (s *Service) probeSTARTTLS(ctx context.Context, host string, ip net.IP) TLSReport {
	rep := TLSReport{Tested: true}
	select {
	case s.smtpBudget <- struct{}{}:
		defer func() { <-s.smtpBudget }()
	case <-ctx.Done():
		rep.Tested = false
		rep.Error = "the check was busy, try again shortly"
		return rep
	}
	ctx, cancel := context.WithTimeout(ctx, smtpTotalBudget)
	defer cancel()
	conn, err := s.dial(ctx, "tcp", net.JoinHostPort(ip.String(), s.smtpPort))
	if err != nil {
		rep.Error = "could not connect to port 25"
		return rep
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	rep.Connected = true

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		rep.Error = "the server did not send an SMTP greeting"
		return rep
	}
	defer c.Close()
	if err := c.Hello(s.heloName); err != nil {
		rep.Error = "the server refused our EHLO"
		return rep
	}
	rep.STARTTLS, _ = c.Extension("STARTTLS")
	if !rep.STARTTLS {
		_ = c.Quit()
		return rep
	}
	// Verification happens below so a bad certificate is reported, not fatal.
	cfg := &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: tls.VersionTLS10} //nolint:gosec // inspected manually
	if err := c.StartTLS(cfg); err != nil {
		rep.Error = "the TLS handshake failed"
		return rep
	}
	rep.Handshake = true
	state, _ := c.TLSConnectionState()
	rep.TLSVersion = tls.VersionName(state.Version)
	if len(state.PeerCertificates) > 0 {
		leaf := state.PeerCertificates[0]
		rep.CertSubject = leaf.Subject.CommonName
		rep.CertIssuer = leaf.Issuer.CommonName
		if rep.CertIssuer == "" && len(leaf.Issuer.Organization) > 0 {
			rep.CertIssuer = leaf.Issuer.Organization[0]
		}
		rep.CertNotAfter = leaf.NotAfter.UTC()
		inter := x509.NewCertPool()
		for _, ic := range state.PeerCertificates[1:] {
			inter.AddCert(ic)
		}
		_, verr := leaf.Verify(x509.VerifyOptions{Roots: s.rootCAs, Intermediates: inter})
		rep.CertValid = verr == nil
		rep.HostnameMatch = leaf.VerifyHostname(host) == nil
	}
	_ = c.Quit()
	return rep
}

func mxFindings(sum MXSummary) []Finding {
	var out []Finding
	for _, m := range sum.Hosts {
		switch {
		case !m.Resolves:
			out = append(out, Finding{Severity: SeverityCritical, Area: "mx", Title: m.Host + " does not resolve",
				Detail: "Mail sent to this MX host cannot be delivered.", Fix: "Fix or remove this MX record."})
			continue
		case m.Private:
			out = append(out, Finding{Severity: SeverityWarning, Area: "mx", Title: m.Host + " points at a private address",
				Detail: "Internet senders cannot reach a private address, so it was not tested.", Fix: "Point the MX record at a public mail server."})
			continue
		case m.TLS == nil:
			continue
		}
		t := m.TLS
		switch {
		case !t.Tested || !t.Connected:
			out = append(out, Finding{Severity: SeverityInfo, Area: "tls", Title: "Could not test STARTTLS on " + m.Host,
				Detail: "Our server could not open a connection on port 25 (" + t.Error + "). Many networks block it, so this is not necessarily a fault on your side."})
		case !t.STARTTLS:
			out = append(out, Finding{Severity: SeverityWarning, Area: "tls", Title: m.Host + " does not offer STARTTLS",
				Detail: "Mail to you travels unencrypted, and providers increasingly flag it.", Fix: "Enable STARTTLS with a valid certificate on this server, or ask your provider."})
		case !t.Handshake:
			out = append(out, Finding{Severity: SeverityWarning, Area: "tls", Title: m.Host + " offers STARTTLS but the TLS handshake failed",
				Fix: "Check the server's TLS configuration and certificate."})
		default:
			if !t.CertValid || !t.HostnameMatch {
				detail := []string{}
				if !t.CertValid {
					detail = append(detail, "the certificate is not trusted or has expired")
				}
				if !t.HostnameMatch {
					detail = append(detail, "it does not cover "+m.Host)
				}
				out = append(out, Finding{Severity: SeverityWarning, Area: "tls", Title: m.Host + " has a certificate problem",
					Detail: strings.Join(detail, " and ") + ". Encryption still works opportunistically, but MTA-STS and DANE would fail.",
					Fix:    "Install a certificate from a public CA that names " + m.Host + "."})
			} else {
				out = append(out, Finding{Severity: SeverityOK, Area: "tls", Title: fmt.Sprintf("%s supports STARTTLS (%s) with a valid certificate", m.Host, t.TLSVersion)})
			}
			if t.TLSVersion == "TLS 1.0" || t.TLSVersion == "TLS 1.1" {
				out = append(out, Finding{Severity: SeverityWarning, Area: "tls", Title: m.Host + " negotiated " + t.TLSVersion,
					Fix: "Enable TLS 1.2 or 1.3 on the server."})
			}
		}
	}
	return out
}
