package techdetect

import (
	"sort"
	"strings"
)

// CategoryEmail is a company's mailbox provider; CategoryCRM its sales system.
const (
	CategoryEmail = "email"
	CategoryCRM   = "crm"
)

// dnsRule names a technology from the domain's own DNS: an SPF include or
// verification token in its TXT records, or an MX host. Values are lower case.
type dnsRule struct {
	name     string
	category string
	txt      []string
	mx       []string
}

// dnsRules are published by the domain's owner to let a service send as it or
// prove it owns the domain, so they hold even for sites that block readers.
var dnsRules = []dnsRule{
	{"Google Workspace", CategoryEmail, []string{"include:_spf.google.com"}, []string{"aspmx.l.google.com", ".googlemail.com", "smtp.google.com"}},
	{"Microsoft 365", CategoryEmail, []string{"include:spf.protection.outlook.com", "ms=ms"}, []string{".mail.protection.outlook.com"}},
	{"Zoho Mail", CategoryEmail, []string{"include:zoho.com", "include:zoho.eu", "include:one.zoho"}, []string{".zoho.com", ".zoho.eu"}},
	{"Proofpoint", CategoryEmail, []string{"include:spf.pphosted.com"}, []string{".pphosted.com"}},
	{"Mimecast", CategoryEmail, []string{"include:_netblocks.mimecast.com"}, []string{".mimecast.com"}},
	{"Salesforce", CategoryCRM, []string{"include:_spf.salesforce.com", "salesforce-domain-verification"}, nil},
	{"HubSpot", CategoryMarketing, []string{"hubspotemail.net", "hubspot-developer-verification", "hubspot-domain-verification"}, nil},
	{"Pardot", CategoryMarketing, []string{"include:aspmx.pardot.com", "pardot"}, nil},
	{"Marketo", CategoryMarketing, []string{"include:mktomail.com"}, nil},
	{"Mailchimp", CategoryMarketing, []string{"include:servers.mcsv.net"}, nil},
	{"Klaviyo", CategoryMarketing, []string{"klaviyo-site-verification", "include:send.klaviyo"}, nil},
	{"ActiveCampaign", CategoryMarketing, []string{"include:emsd1.com", "activecampaign"}, nil},
	{"Brevo", CategoryMarketing, []string{"include:spf.sendinblue.com", "include:spf.brevo.com", "brevo-code", "sendinblue-code"}, nil},
	{"SendGrid", CategoryMarketing, []string{"include:sendgrid.net"}, nil},
	{"Mailgun", CategoryMarketing, []string{"include:mailgun.org"}, nil},
	{"Amazon SES", CategoryMarketing, []string{"include:amazonses.com"}, nil},
	{"Zendesk", CategorySupport, []string{"include:mail.zendesk.com", "zendeskverification"}, nil},
	{"Freshdesk", CategorySupport, []string{"include:email.freshdesk.com", "freshdesk"}, nil},
	{"Intercom", CategorySupport, []string{"include:intercom.io", "intercom-domain-validation"}, nil},
	{"Atlassian", CategorySite, []string{"atlassian-domain-verification", "atlassian-sending-domain-verification"}, nil},
	{"Slack", CategorySite, []string{"slack-domain-verification"}, nil},
	{"Zoom", CategorySite, []string{"zoom-domain-verification", "zoom_verify"}, nil},
	{"DocuSign", CategorySite, []string{"docusign="}, nil},
	{"Stripe", CategoryPayments, []string{"stripe-verification"}, nil},
	{"Shopify", CategoryShop, []string{"include:shops.shopify.com"}, nil},
}

// FromDNS names the technologies a domain's MX hosts and TXT records show, sorted.
func FromDNS(mx, txt []string) []string {
	var hosts, records []string
	for _, h := range mx {
		hosts = append(hosts, strings.ToLower(strings.TrimSuffix(h, ".")))
	}
	for _, t := range txt {
		records = append(records, strings.ToLower(t))
	}
	var out []string
	for _, r := range dnsRules {
		if anyContains(records, r.txt) || anyContains(hosts, r.mx) {
			out = append(out, r.name)
		}
	}
	sort.Strings(out)
	return out
}

func anyContains(values, needles []string) bool {
	for _, v := range values {
		for _, n := range needles {
			if strings.Contains(v, n) {
				return true
			}
		}
	}
	return false
}

// Merge joins technology lists without repeats, sorted, at most limit (0 means all).
func Merge(limit int, lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range lists {
		for _, n := range l {
			if n != "" && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
