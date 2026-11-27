package instancecheck

import (
	"context"
	"testing"

	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

type fakeProbe struct {
	ready bool
	port  emailverify.PortState
}

func (f fakeProbe) ProbeReady() bool                { return f.ready }
func (f fakeProbe) SMTPPort() emailverify.PortState { return f.port }

func TestVerifierPortFinding(t *testing.T) {
	blocked := fakeProbe{ready: true, port: emailverify.PortState{Checked: true, Detail: "could not connect"}}
	if f := checkVerifierPort(context.Background(), Deps{Verifier: blocked}, Input{}); f == nil || f.Severity != SeverityWarning {
		t.Fatalf("blocked port: %+v", f)
	}
	open := fakeProbe{ready: true, port: emailverify.PortState{Checked: true, Open: true}}
	if f := checkVerifierPort(context.Background(), Deps{Verifier: open}, Input{}); f != nil {
		t.Fatalf("open port reported: %+v", f)
	}
	if f := checkVerifierPort(context.Background(), Deps{}, Input{}); f != nil {
		t.Fatal("reported without a verifier")
	}
}

func TestVerifierIdentityFinding(t *testing.T) {
	if f := checkVerifierIdentity(context.Background(), Deps{Verifier: fakeProbe{}}, Input{}); f == nil {
		t.Fatal("missing HELO host not reported")
	}
	if f := checkVerifierIdentity(context.Background(), Deps{Verifier: fakeProbe{ready: true}}, Input{}); f != nil {
		t.Fatalf("reported with a HELO host: %+v", f)
	}
}
