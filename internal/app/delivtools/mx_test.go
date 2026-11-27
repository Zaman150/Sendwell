package delivtools

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// testPKI is a throwaway CA and a leaf for mx.acme.com signed by it.
func testPKI(t *testing.T) (*x509.CertPool, tls.Certificate) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(caDER)
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafTmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "mx.acme.com"},
		DNSNames: []string{"mx.acme.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return pool, tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}
}

// fakeSMTP serves just enough SMTP for the STARTTLS probe.
func fakeSMTP(t *testing.T, cert *tls.Certificate) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSMTP(conn, cert)
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

func serveSMTP(conn net.Conn, cert *tls.Certificate) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var c net.Conn = conn
	rd := bufio.NewReader(c)
	write := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
	write("220 mx.acme.com ESMTP test")
	secure := false
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			if cert != nil && !secure {
				write("250-mx.acme.com")
				write("250 STARTTLS")
			} else {
				write("250 mx.acme.com")
			}
		case cmd == "STARTTLS":
			write("220 ready")
			tc := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}})
			if tc.Handshake() != nil {
				return
			}
			c, rd, secure = tc, bufio.NewReader(tc), true
		case cmd == "QUIT":
			write("221 bye")
			return
		default:
			write("502 no")
		}
	}
}

func mxService(t *testing.T, mxHost string, roots *x509.CertPool, port string) *Service {
	r := newFake()
	r.mx["acme.com"] = []*net.MX{{Host: mxHost + ".", Pref: 10}}
	r.ip[mxHost] = []net.IP{net.ParseIP("127.0.0.1")}
	s := testService(r, nil)
	s.publicIP = func(net.IP) bool { return true }
	s.smtpPort, s.rootCAs = port, roots
	return s
}

func TestSTARTTLSValidCertificate(t *testing.T) {
	roots, cert := testPKI(t)
	s := mxService(t, "mx.acme.com", roots, fakeSMTP(t, &cert))
	sum, fs := s.checkMX(context.Background(), "acme.com")
	tr := sum.Hosts[0].TLS
	if tr == nil || !tr.Connected || !tr.STARTTLS || !tr.Handshake || !tr.CertValid || !tr.HostnameMatch {
		t.Fatalf("tls report = %+v", tr)
	}
	if tr.TLSVersion != "TLS 1.3" || tr.CertIssuer != "Test CA" {
		t.Fatalf("version/issuer = %q %q", tr.TLSVersion, tr.CertIssuer)
	}
	if !hasFinding(fs, SeverityOK, "supports STARTTLS") {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestSTARTTLSHostnameMismatchAndUntrusted(t *testing.T) {
	roots, cert := testPKI(t)
	port := fakeSMTP(t, &cert)
	s := mxService(t, "other.acme.com", roots, port)
	sum, fs := s.checkMX(context.Background(), "acme.com")
	if tr := sum.Hosts[0].TLS; !tr.CertValid || tr.HostnameMatch {
		t.Fatalf("mismatch report = %+v", tr)
	}
	if !hasFinding(fs, SeverityWarning, "certificate problem") {
		t.Fatalf("findings = %+v", fs)
	}
	s = mxService(t, "mx.acme.com", x509.NewCertPool(), port)
	if sum, _ := s.checkMX(context.Background(), "acme.com"); sum.Hosts[0].TLS.CertValid {
		t.Fatal("certificate from an unknown CA reported valid")
	}
}

func TestNoSTARTTLS(t *testing.T) {
	s := mxService(t, "mx.acme.com", nil, fakeSMTP(t, nil))
	sum, fs := s.checkMX(context.Background(), "acme.com")
	if tr := sum.Hosts[0].TLS; !tr.Connected || tr.STARTTLS {
		t.Fatalf("report = %+v", tr)
	}
	if !hasFinding(fs, SeverityWarning, "does not offer STARTTLS") {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestMXNeverDialsPrivateAddresses(t *testing.T) {
	r := newFake()
	r.mx["acme.com"] = []*net.MX{{Host: "mx.acme.com.", Pref: 10}}
	r.ip["mx.acme.com"] = []net.IP{net.ParseIP("10.0.0.5")}
	s := testService(r, nil)
	s.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("dialled a private address")
		return nil, errors.New("unreachable")
	}
	sum, fs := s.checkMX(context.Background(), "acme.com")
	if !sum.Hosts[0].Private || sum.Hosts[0].TLS != nil || !hasFinding(fs, SeverityWarning, "private address") {
		t.Fatalf("sum = %+v findings = %+v", sum, fs)
	}
}

func TestMXUnreachableIsInfoNotFailure(t *testing.T) {
	r := newFake()
	r.mx["acme.com"] = []*net.MX{{Host: "mx.acme.com.", Pref: 10}}
	r.ip["mx.acme.com"] = []net.IP{net.ParseIP("8.8.8.8")}
	s := testService(r, nil)
	s.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("blocked") }
	_, fs := s.checkMX(context.Background(), "acme.com")
	if !hasFinding(fs, SeverityInfo, "Could not test STARTTLS") || Worst(fs) != SeverityInfo {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestMXMissingAndNull(t *testing.T) {
	r := newFake()
	r.mx["null.com"] = []*net.MX{{Host: ".", Pref: 0}}
	s := testService(r, nil)
	if _, fs := s.checkMX(context.Background(), "none.com"); !hasFinding(fs, SeverityWarning, "No MX") {
		t.Errorf("none: %+v", fs)
	}
	if sum, _ := s.checkMX(context.Background(), "null.com"); !sum.NullMX {
		t.Errorf("null MX not detected")
	}
}

func TestCheckDomainAggregates(t *testing.T) {
	r := newFake()
	r.txt["acme.com"] = []string{"v=spf1 ip4:1.2.3.4 -all"}
	r.txt["_dmarc.acme.com"] = []string{"v=DMARC1; p=reject; rua=mailto:d@acme.com"}
	rep := testService(r, nil).CheckDomain(context.Background(), "acme.com")
	if !rep.SPF.Found || !rep.DMARC.Found || rep.Verdict != SeverityWarning {
		t.Fatalf("report = %+v", rep)
	}
}
