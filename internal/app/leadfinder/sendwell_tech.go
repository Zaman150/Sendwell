package leadfinder

import (
	"context"
	"net"
	"time"

	"github.com/warmbly/warmbly/internal/pkg/techdetect"
)

// homeHTMLMax bounds the home page markup kept for technology detection.
const homeHTMLMax = 512 << 10

// techLimit bounds how many technologies a lead lists.
const techLimit = 25

// detectTech names the technologies a home page's markup shows.
func detectTech(html string) []string {
	return techdetect.Detect(html, techLimit)
}

// dnsLookups are the resolver calls dnsTech makes; tests replace them.
var dnsLookups = struct {
	mx  func(ctx context.Context, name string) ([]*net.MX, error)
	txt func(ctx context.Context, name string) ([]string, error)
}{net.DefaultResolver.LookupMX, net.DefaultResolver.LookupTXT}

// dnsTech names the technologies a domain's MX and TXT records show: its
// mailbox provider and the services allowed to send as it or verified on it.
func dnsTech(ctx context.Context, domain string) []string {
	if domain == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var hosts []string
	if mxs, err := dnsLookups.mx(ctx, domain); err == nil {
		for _, m := range mxs {
			hosts = append(hosts, m.Host)
		}
	}
	txt, _ := dnsLookups.txt(ctx, domain)
	return techdetect.FromDNS(hosts, txt)
}
