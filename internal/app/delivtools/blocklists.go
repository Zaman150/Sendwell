package delivtools

import (
	"slices"
	"strings"
)

// Policy is why a blocklist is or is not queried. Each decision below was
// made from the operator's own published terms (checked 2026-11-27) for a free
// public lookup tool run by a commercial company. Re-check before changing.
type Policy string

const (
	// PolicyDefault lists publish terms that allow free commercial queries.
	PolicyDefault Policy = "default"
	// PolicyOptIn lists publish no terms, need registration, or are noisy;
	// an operator may enable them with SENDWELL_TOOLS_BLOCKLISTS.
	PolicyOptIn Policy = "opt_in"
	// PolicyKey lists are queried only through a paid or registered key.
	PolicyKey Policy = "key"
	// PolicyExcluded lists are never queried (paid only, forbidden or closed).
	PolicyExcluded Policy = "excluded"
)

// Target kinds a list answers for.
const (
	KindIP     = "ip"
	KindDomain = "domain"
)

// BlocklistKeys are the operator's keys for keyed lists.
type BlocklistKeys struct {
	SpamhausDQS string
	Abusix      string
}

// Blocklist is one DNS blocklist and the decision about querying it.
type Blocklist struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Zone   string `json:"zone"`
	Kind   string `json:"kind"`
	Policy Policy `json:"policy"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Delist string `json:"delist,omitempty"`
	// IPv6 marks lists that answer nibble-format IPv6 queries.
	IPv6 bool `json:"ipv6"`
	// keyedZone builds the private query zone; the key never leaves the server.
	keyedZone func(BlocklistKeys) string
}

// queryZone is the zone actually queried, empty when a needed key is absent.
func (b Blocklist) queryZone(k BlocklistKeys) string {
	if b.keyedZone != nil {
		return b.keyedZone(k)
	}
	return b.Zone
}

func keyed(key func(BlocklistKeys) string, zone string) func(BlocklistKeys) string {
	return func(k BlocklistKeys) string {
		v := key(k)
		if v == "" || !labelRe.MatchString(strings.ToLower(v)) {
			return ""
		}
		return v + "." + zone
	}
}

// Catalog is every list considered, with the decision, reason and source.
var Catalog = []Blocklist{
	// Allowed by default: the operator's terms explicitly permit free commercial use.
	{ID: "spamcop", Name: "SpamCop", Zone: "bl.spamcop.net", Kind: KindIP, Policy: PolicyDefault,
		Reason: "Free; the FAQ only invites an optional donation and sets no commercial or volume limit.",
		Source: "https://www.spamcop.net/fom-serve/cache/299.html", Delist: "https://www.spamcop.net/bl.shtml"},
	{ID: "uceprotect1", Name: "UCEPROTECT Level 1", Zone: "dnsbl-1.uceprotect.net", Kind: KindIP, Policy: PolicyDefault,
		Reason: "Data licensed for use \"for any purpose with or without fee\"; rsync suggested above 100,000 queries a day.",
		Source: "https://www.uceprotect.net/en/index.php?m=13&s=0", Delist: "https://www.uceprotect.net/en/rblcheck.php"},
	{ID: "psbl", Name: "PSBL (Passive Spam Block List)", Zone: "psbl.surriel.com", Kind: KindIP, Policy: PolicyDefault,
		Reason: "\"Anybody is free to use PSBL.\"",
		Source: "https://psbl.org/howto/", Delist: "https://psbl.org/"},
	{ID: "dronebl", Name: "DroneBL", Zone: "dnsbl.dronebl.org", Kind: KindIP, Policy: PolicyDefault,
		Reason: "\"Free of charge for both commercial and non-commercial purposes.\" Lists compromised hosts and proxies.",
		Source: "https://dronebl.org/docs/howtouse", Delist: "https://dronebl.org/lookup"},
	{ID: "0spam", Name: "0spam", Zone: "bl.0spam.org", Kind: KindIP, Policy: PolicyDefault,
		Reason: "\"Unlimited free dns queries for private or commercial use\", up to 4000 requests per 5 seconds.",
		Source: "https://0spam.org/", Delist: "https://0spam.org/"},
	{ID: "s5h", Name: "s5h.net RBL", Zone: "all.s5h.net", Kind: KindIP, Policy: PolicyDefault,
		Reason: "\"You may use this RBL list free of charge, currently without limit.\"",
		Source: "https://www.usenix.org.uk/content/rbl.html", Delist: "https://www.usenix.org.uk/content/rbl.html"},
	{ID: "justspam", Name: "JustSpam", Zone: "dnsbl.justspam.org", Kind: KindIP, Policy: PolicyDefault,
		Reason: "\"Free of charge no matter you are using it commercial or noncommercial.\"",
		Source: "https://www.justspam.org/", Delist: "https://www.justspam.org/"},
	{ID: "nordspam", Name: "NordSpam", Zone: "bl.nordspam.com", Kind: KindIP, Policy: PolicyDefault,
		Reason: "Free \"for both commercial and non-commercial purposes\"; contact them above 10,000 queries a day.",
		Source: "https://www.nordspam.com/usage/", Delist: "https://www.nordspam.com/"},

	// Opt-in: usable, but an operator has to decide.
	{ID: "uceprotect2", Name: "UCEPROTECT Level 2", Zone: "dnsbl-2.uceprotect.net", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "Same licence as level 1, but it lists whole provider ranges, so innocent senders read as listed.",
		Source: "https://www.uceprotect.net/en/index.php?m=13&s=0"},
	{ID: "uceprotect3", Name: "UCEPROTECT Level 3", Zone: "dnsbl-3.uceprotect.net", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "Same licence as level 1, but it lists entire networks by ASN.",
		Source: "https://www.uceprotect.net/en/index.php?m=13&s=0"},
	{ID: "mailspike", Name: "Mailspike", Zone: "bl.mailspike.net", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "Describes itself as free and community oriented but publishes no usage terms.",
		Source: "https://mailspike.io/ip_verify", Delist: "https://mailspike.io/ip_verify"},
	{ID: "gbudb", Name: "GBUdb Truncate", Zone: "truncate.gbudb.net", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "No usage terms published; provided as-is and the site looks unmaintained.",
		Source: "http://www.gbudb.com/truncate/"},
	{ID: "blocklistde", Name: "Blocklist.de", Zone: "bl.blocklist.de", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "No DNS usage terms published; lists attack sources, not spam senders.",
		Source: "https://www.blocklist.de/en/rbldns.html"},
	{ID: "barracuda", Name: "Barracuda BRBL", Zone: "b.barracudacentral.org", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "Free, but the DNS servers that query it must be registered with Barracuda first.",
		Source: "https://www.barracudacentral.org/rbl/how-to-use", Delist: "https://www.barracudacentral.org/rbl/removal-request"},
	{ID: "spameatingmonkey", Name: "SpamEatingMonkey", Zone: "bl.spameatingmonkey.net", Kind: KindIP, Policy: PolicyOptIn,
		Reason: "Answers queries, but its usage page could not be read, so the terms are unverified.",
		Source: "https://spameatingmonkey.com/usage"},

	// Keyed: queried only with the operator's own key.
	{ID: "spamhaus", Name: "Spamhaus ZEN (DQS)", Zone: "zen.dq.spamhaus.net", Kind: KindIP, Policy: PolicyKey,
		Reason: "Public mirrors are free only for non-commercial use and refuse public resolvers; commercial use needs a Data Query Service key (SPAMHAUS_DQS_KEY).",
		Source: "https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/", Delist: "https://check.spamhaus.org/", IPv6: true,
		keyedZone: keyed(func(k BlocklistKeys) string { return k.SpamhausDQS }, "zen.dq.spamhaus.net")},
	{ID: "spamhaus-dbl", Name: "Spamhaus DBL (DQS)", Zone: "dbl.dq.spamhaus.net", Kind: KindDomain, Policy: PolicyKey,
		Reason: "Domain list, same terms as ZEN; queried only with SPAMHAUS_DQS_KEY.",
		Source: "https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/", Delist: "https://check.spamhaus.org/",
		keyedZone: keyed(func(k BlocklistKeys) string { return k.SpamhausDQS }, "dbl.dq.spamhaus.net")},
	{ID: "abusix", Name: "Abusix Mail Intelligence", Zone: "combined.mail.abusix.zone", Kind: KindIP, Policy: PolicyKey,
		Reason: "Needs a free or paid key in the query name (ABUSIX_KEY); Abusix offers free plans for public check pages on request.",
		Source: "https://docs.abusix.com/docs/guardian-mail/blocklist-check-providers", Delist: "https://lookup.abusix.com/", IPv6: true,
		keyedZone: keyed(func(k BlocklistKeys) string { return k.Abusix }, "combined.mail.abusix.zone")},
	{ID: "abusix-dblack", Name: "Abusix domain blocklist", Zone: "dblack.mail.abusix.zone", Kind: KindDomain, Policy: PolicyKey,
		Reason: "Domain list, same terms as the Abusix IP list; queried only with ABUSIX_KEY.",
		Source: "https://docs.abusix.com/docs/guardian-mail/blocklist-check-providers", Delist: "https://lookup.abusix.com/",
		keyedZone: keyed(func(k BlocklistKeys) string { return k.Abusix }, "dblack.mail.abusix.zone")},

	// Excluded: never queried.
	{ID: "spamhaus-public", Name: "Spamhaus public mirrors", Zone: "zen.spamhaus.org", Kind: KindIP, Policy: PolicyExcluded,
		Reason: "Free only for non-commercial use, and queries through public resolvers are refused.",
		Source: "https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/"},
	{ID: "spamrats", Name: "SpamRATS", Zone: "spam.spamrats.com", Kind: KindIP, Policy: PolicyExcluded,
		Reason: "Free only for non-commercial use; commercial use needs a paid subscription and every query an API key.",
		Source: "https://www.spamrats.com/tos.php"},
	{ID: "invaluement", Name: "Invaluement", Zone: "", Kind: KindIP, Policy: PolicyExcluded,
		Reason: "Paid subscription only.", Source: "https://www.invaluement.com/"},
	{ID: "sorbs", Name: "SORBS", Zone: "dnsbl.sorbs.net", Kind: KindIP, Policy: PolicyExcluded,
		Reason: "Shut down by Proofpoint in June 2024.", Source: "https://www.theregister.com/2024/06/07/sorbs_closed/"},
	{ID: "lashback", Name: "Lashback UBL", Zone: "ubl.unsubscore.com", Kind: KindIP, Policy: PolicyExcluded,
		Reason: "The zone no longer answers and is reported offline.", Source: "https://www.dnsbl.com/search/label/lashback"},
}

// SelectBlocklists resolves SENDWELL_TOOLS_BLOCKLISTS against the catalog.
// Empty means every default list plus each keyed list whose key is set.
// Otherwise it is a comma list of ids; "default" expands to the defaults and
// "-id" removes one. Excluded lists and keyed lists without a key never pass.
func SelectBlocklists(spec string, keys BlocklistKeys) []Blocklist {
	want := map[string]bool{}
	addDefaults := func() {
		for _, b := range Catalog {
			if b.Policy == PolicyDefault || (b.Policy == PolicyKey && b.queryZone(keys) != "") {
				want[b.ID] = true
			}
		}
	}
	spec = strings.TrimSpace(strings.ToLower(spec))
	if spec == "" {
		addDefaults()
	}
	for _, tok := range strings.Split(spec, ",") {
		tok = strings.TrimSpace(tok)
		switch {
		case tok == "":
		case tok == "default":
			addDefaults()
		case strings.HasPrefix(tok, "-"):
			delete(want, strings.TrimPrefix(tok, "-"))
		default:
			want[tok] = true
		}
	}
	var out []Blocklist
	for _, b := range Catalog {
		if !want[b.ID] || b.Policy == PolicyExcluded || b.queryZone(keys) == "" {
			continue
		}
		out = append(out, b)
	}
	return out
}

// BlocklistByID finds a catalog entry.
func BlocklistByID(id string) (Blocklist, bool) {
	i := slices.IndexFunc(Catalog, func(b Blocklist) bool { return b.ID == id })
	if i < 0 {
		return Blocklist{}, false
	}
	return Catalog[i], true
}
