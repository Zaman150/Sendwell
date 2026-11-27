package techdetect

import (
	"reflect"
	"strings"
	"testing"
)

func TestDetectNamesWhatTheMarkupShows(t *testing.T) {
	page := `<html><head>
<meta name="generator" content="WordPress 6.4">
<link rel="stylesheet" href="/wp-content/plugins/woocommerce/assets/css/woocommerce.css">
<script async src="https://www.googletagmanager.com/gtag/js?id=G-ABC123"></script>
<script src="https://connect.facebook.net/nl_NL/fbevents.js"></script>
<script src="https://static.klaviyo.com/onsite/js/klaviyo.js"></script>
</head><body><a href="https://wa.me/31612345678">WhatsApp</a>
<script src="https://widget.trustpilot.com/bootstrap/v5/tp.widget.bootstrap.min.js"></script></body></html>`
	want := []string{"Google Analytics", "Klaviyo", "Meta Pixel", "Trustpilot", "WhatsApp chat", "WooCommerce", "WordPress"}
	if got := Detect(page, 0); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestDetectShopsAndBuilders(t *testing.T) {
	for name, page := range map[string]string{
		"Shopify":     `<script src="https://cdn.shopify.com/s/files/1/theme.js"></script>`,
		"Wix":         `<img src="https://static.wixstatic.com/media/a.jpg">`,
		"Squarespace": `<link href="https://static1.squarespace.com/static/x.css">`,
		"Webflow":     `<html data-wf-site="123">`,
		"Lightspeed":  `<img src="https://cdn.webshopapp.com/shops/1/logo.png">`,
		"Salonized":   `<iframe src="https://widget.salonized.com/x"></iframe>`,
		"Mollie":      `<script src="https://js.mollie.com/v1/mollie.js"></script>`,
	} {
		if got := Detect(page, 0); len(got) == 0 || got[0] != name && !strings.Contains(strings.Join(got, ","), name) {
			t.Errorf("%s not found in %v", name, got)
		}
	}
}

func TestDetectIsQuietOnPlainPagesAndBounded(t *testing.T) {
	if Detect("", 0) != nil {
		t.Fatal("empty page detected something")
	}
	if got := Detect(`<html><body><h1>Bakkerij de Vries</h1><p>Welkom</p></body></html>`, 0); len(got) != 0 {
		t.Fatalf("a plain page detected %v", got)
	}
	everything := `wp-content cdn.shopify.com static.wixstatic.com static.hotjar.com clarity.ms/tag plausible.io/js js.stripe.com`
	if got := Detect(everything, 3); len(got) != 3 {
		t.Fatalf("limit ignored: %v", got)
	}
	if Category("Shopify") != CategoryShop || Category("Nope") != "" {
		t.Fatal("category lookup")
	}
}

func TestRuleNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range rules {
		if seen[r.name] {
			t.Fatalf("duplicate rule %s", r.name)
		}
		seen[r.name] = true
		for _, p := range r.patterns {
			if p.String() != strings.ToLower(p.String()) && !strings.Contains(p.String(), `\d`) {
				t.Errorf("%s: pattern %q must be lower case, the markup is lowercased", r.name, p)
			}
		}
	}
}

func TestDetectIgnoresMentionsInText(t *testing.T) {
	article := `<html><body><article><h1>Why we left Magento for WooCommerce</h1>
<p>We compared PrestaShop, Shopware and Jimdo, tried Mollie and Sendinblue, and read the OneTrust and Trengo docs.</p>
</article></body></html>`
	if got := Detect(article, 0); len(got) != 0 {
		t.Fatalf("names in prose were detected as installed: %v", got)
	}
}
