package emailverify

import (
	"net/netip"
	"regexp"
)

// Cloudflare's published proxy ranges (cloudflare.com/ips). A proxied record forwards
// web ports only, so a domain whose implicit MX lands here has no mail server.
var webProxyPrefixes = func() []netip.Prefix {
	out := []netip.Prefix{}
	for _, s := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
		"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
		"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
		"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
		"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// onlyWebProxy reports whether every address is a web proxy's, so none can take mail.
func onlyWebProxy(addrs []string) bool {
	if len(addrs) == 0 {
		return false
	}
	for _, a := range addrs {
		ip, err := netip.ParseAddr(a)
		if err != nil {
			return false
		}
		ip = ip.Unmap()
		hit := false
		for _, p := range webProxyPrefixes {
			if p.Contains(ip) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// mailboxFullReply matches a temporary refusal that names a full mailbox, which only an existing mailbox has.
var mailboxFullReply = regexp.MustCompile(`(?i)\b4\.2\.2\b|out of storage|mailbox (is )?full|over ?quota|quota exceeded|insufficient storage`)
