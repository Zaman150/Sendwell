package instancecheck

import (
	"context"

	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

const docsVerification = "/email-verification.md"

// VerifierProbe is the in-house verifier's live state.
type VerifierProbe interface {
	ProbeReady() bool
	SMTPPort() emailverify.PortState
}

func verifierChecks() []check {
	return []check{
		{id: "verifier_probe_identity", run: checkVerifierIdentity},
		{id: "verifier_port_25", run: checkVerifierPort},
	}
}

func checkVerifierIdentity(_ context.Context, d Deps, _ Input) *Finding {
	if d.Verifier == nil || d.Verifier.ProbeReady() {
		return nil
	}
	return result(CategoryMail, SeverityWarning, "Address checks skip the mailbox probe",
		"EMAIL_VERIFY_HELO_HOST is not set to a public hostname, so address checks cover syntax, mail server and disposable domains only. "+
			"Set it to a hostname whose A record points at this server, and EMAIL_VERIFY_MAIL_FROM to an address on it.",
		docsVerification)
}

func checkVerifierPort(_ context.Context, d Deps, _ Input) *Finding {
	if d.Verifier == nil || !d.Verifier.ProbeReady() {
		return nil
	}
	st := d.Verifier.SMTPPort()
	if !st.Blocked() {
		return nil
	}
	return result(CategoryMail, SeverityWarning, "Outbound port 25 is blocked",
		"This server cannot reach mail servers on port 25 ("+st.Detail+"), so address checks fall back to syntax, mail server and disposable domains, "+
			"and most addresses stay unknown. Ask your host to open outbound port 25, run the backend where it is open, or connect a verification service. "+
			"Sending is not affected: mailboxes send through their own provider.",
		docsVerification)
}
