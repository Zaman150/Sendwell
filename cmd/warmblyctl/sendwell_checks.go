package main

import (
	"context"

	"github.com/warmbly/warmbly/internal/app/instancecheck"
	"github.com/warmbly/warmbly/internal/config"
	"github.com/warmbly/warmbly/internal/pkg/emailverify"
)

// checkVerifier tests outbound :25 from this machine, the way the backend
// does, so the CLI reports the same address-check findings as the panel.
func checkVerifier(ctx context.Context) instancecheck.VerifierProbe {
	v := emailverify.New(emailverify.Config{HeloHost: config.VerifyHeloHost(), PortCheckHosts: config.VerifyPortCheckHosts()})
	if v.ProbeReady() {
		v.CheckSMTPPort(ctx)
	}
	return v
}
