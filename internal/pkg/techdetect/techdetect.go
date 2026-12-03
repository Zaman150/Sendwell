// Package techdetect names the shop, site and marketing technologies a home
// page's markup shows (Sendwell). The rules are this package's own, kept to the
// tools that matter when prospecting small businesses; they are not derived
// from any third-party fingerprint list.
package techdetect

import (
	"regexp"
	"sort"
	"strings"
)

// maxHTML bounds how much markup is scanned.
const maxHTML = 512 << 10

// rule is one technology and the markup that proves it. Any pattern matching is enough.
type rule struct {
	name     string
	category string
	patterns []*regexp.Regexp
}

func re(exprs ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(exprs))
	for i, e := range exprs {
		out[i] = regexp.MustCompile(e)
	}
	return out
}

// Categories a technology falls under.
const (
	CategoryShop      = "shop"
	CategorySite      = "site"
	CategoryAnalytics = "analytics"
	CategoryMarketing = "marketing"
	CategorySupport   = "support"
	CategoryBooking   = "booking"
	CategoryPayments  = "payments"
	CategoryReviews   = "reviews"
	CategoryConsent   = "consent"
)

// Patterns run on lowercased markup, so they are written in lower case.
var rules = []rule{
	// Shops.
	{"Shopify", CategoryShop, re(`cdn\.shopify\.com`, `shopify\.theme`, `myshopify\.com`)},
	{"WooCommerce", CategoryShop, re(`/plugins/woocommerce/`, `wc-ajax=`, `woocommerce-(js|no-js|page|cart|checkout)`, `wc-block-`)},
	{"Magento", CategoryShop, re(`mage/cookies`, `/static/version\d+/frontend/`, `text/x-magento-init`)},
	{"PrestaShop", CategoryShop, re(`/modules/ps_`, `var prestashop\s*=`)},
	{"Lightspeed", CategoryShop, re(`webshopapp\.com`, `cdn\.shoplightspeed\.com`, `lightspeedhq`)},
	{"CCV Shop", CategoryShop, re(`ccvshop\.(nl|be|eu|de)`, `ccv\.eu/shop`)},
	{"Mijnwebwinkel", CategoryShop, re(`mijnwebwinkel\.nl`)},
	{"Shopware", CategoryShop, re(`/bundles/storefront/`, `data-shopware`)},
	{"BigCommerce", CategoryShop, re(`cdn\d*\.bigcommerce\.com`)},
	// Site builders and CMSs.
	{"WordPress", CategorySite, re(`/wp-content/`, `/wp-includes/`, `<meta name="generator" content="wordpress`)},
	{"Wix", CategorySite, re(`static\.wixstatic\.com`, `wix\.com website builder`, `_wixcssimports`)},
	{"Squarespace", CategorySite, re(`static1\.squarespace\.com`, `squarespace-cdn\.com`, `<!-- this is squarespace`)},
	{"Webflow", CategorySite, re(`assets\.website-files\.com`, `webflow\.js`, `data-wf-site=`)},
	{"Jimdo", CategorySite, re(`jimdo(cdn|static)?\.com`, `jimstatic\.com`)},
	{"Joomla", CategorySite, re(`<meta name="generator" content="joomla`, `/media/jui/`)},
	{"Drupal", CategorySite, re(`<meta name="generator" content="drupal`, `/sites/default/files/`, `drupal-settings-json`)},
	{"HubSpot CMS", CategorySite, re(`hs-sites\.com`, `hubspotusercontent`)},
	{"Framer", CategorySite, re(`framerusercontent\.com`, `framer\.com/m/`)},
	// Analytics.
	{"Google Analytics", CategoryAnalytics, re(`google-analytics\.com/(analytics|ga)\.js`, `googletagmanager\.com/gtag/js`, `gtag\(['"]config['"],\s*['"](g|ua)-`)},
	{"Google Tag Manager", CategoryAnalytics, re(`googletagmanager\.com/gtm\.js`, `gtm-[a-z0-9]{4,}`)},
	{"Meta Pixel", CategoryAnalytics, re(`connect\.facebook\.net/[a-z_]+/fbevents\.js`, `fbq\(['"]init['"]`)},
	{"Hotjar", CategoryAnalytics, re(`static\.hotjar\.com`, `hjsetting`)},
	{"Microsoft Clarity", CategoryAnalytics, re(`clarity\.ms/tag`)},
	{"Matomo", CategoryAnalytics, re(`matomo\.(js|php)`, `piwik\.(js|php)`, `_paq\.push`)},
	{"Plausible", CategoryAnalytics, re(`plausible\.io/js`)},
	{"LinkedIn Insight", CategoryAnalytics, re(`snap\.licdn\.com/li\.lms-analytics`, `_linkedin_partner_id`)},
	{"TikTok Pixel", CategoryAnalytics, re(`analytics\.tiktok\.com`)},
	// Marketing and email.
	{"HubSpot", CategoryMarketing, re(`js\.hs-scripts\.com`, `js\.hsforms\.net`, `js\.hs-analytics\.net`)},
	{"Mailchimp", CategoryMarketing, re(`list-manage\.com`, `chimpstatic\.com`, `mc\.us\d+\.list-manage`)},
	{"Klaviyo", CategoryMarketing, re(`static\.klaviyo\.com`, `klaviyo\.com/onsite`)},
	{"ActiveCampaign", CategoryMarketing, re(`activehosted\.com`, `trackcmp\.net`)},
	{"Brevo", CategoryMarketing, re(`sibforms\.com`, `sib-conversations`, `brevo\.com/js`)},
	{"Leadinfo", CategoryMarketing, re(`cdn\.leadinfo\.net`)},
	// Chat and support.
	{"Intercom", CategorySupport, re(`widget\.intercom\.io`, `intercomsettings`)},
	{"Zendesk", CategorySupport, re(`static\.zdassets\.com`, `v2\.zopim\.com`)},
	{"Tawk.to", CategorySupport, re(`embed\.tawk\.to`)},
	{"Trengo", CategorySupport, re(`static\.widget\.trengo\.eu`, `trengo\.eu/widget`)},
	{"Tidio", CategorySupport, re(`code\.tidio\.co`)},
	{"WhatsApp chat", CategorySupport, re(`wa\.me/\d`, `api\.whatsapp\.com/send`)},
	// Booking.
	{"Calendly", CategoryBooking, re(`assets\.calendly\.com`, `calendly\.com/`)},
	{"Salonized", CategoryBooking, re(`salonized\.com`)},
	{"Treatwell", CategoryBooking, re(`treatwell\.(nl|com|be|de)`)},
	{"Planity", CategoryBooking, re(`planity\.com`)},
	{"SimplyBook", CategoryBooking, re(`simplybook\.(me|it|net)`)},
	// Payments.
	{"Stripe", CategoryPayments, re(`js\.stripe\.com`)},
	{"Mollie", CategoryPayments, re(`js\.mollie\.com`)},
	{"PayPal", CategoryPayments, re(`paypal\.com/sdk/js`, `paypalobjects\.com`)},
	// Reviews.
	{"Trustpilot", CategoryReviews, re(`widget\.trustpilot\.com`)},
	{"Kiyoh", CategoryReviews, re(`kiyoh\.com/(widget|v1)`, `widget\.kiyoh`)},
	{"Google Reviews widget", CategoryReviews, re(`elfsight\.com`, `trustindex\.io`)},
	// Cookie consent.
	{"Cookiebot", CategoryConsent, re(`consent\.cookiebot\.com`)},
	{"CookieYes", CategoryConsent, re(`cdn-cookieyes\.com`)},
	{"OneTrust", CategoryConsent, re(`cdn\.cookielaw\.org`, `otsdkstub`, `[a-z0-9-]+\.onetrust\.com/`)},
}

// Detect names the technologies the markup shows, sorted, at most limit of them (0 means all).
func Detect(html string, limit int) []string {
	if html == "" {
		return nil
	}
	if len(html) > maxHTML {
		html = html[:maxHTML]
	}
	page := strings.ToLower(html)
	var out []string
	for _, r := range rules {
		for _, p := range r.patterns {
			if p.MatchString(page) {
				out = append(out, r.name)
				break
			}
		}
	}
	sort.Strings(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Category is a detected technology's category, or "" for an unknown name.
func Category(name string) string {
	for _, r := range rules {
		if r.name == name {
			return r.category
		}
	}
	for _, r := range dnsRules {
		if r.name == name {
			return r.category
		}
	}
	return ""
}
