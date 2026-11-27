package delivtools

import "strings"

// SymbolHelp is a plain-language reading of one Rspamd symbol.
type SymbolHelp struct {
	Explain string
	Fix     string
}

// notSignedNote explains auth symbols on a pasted message, which no provider signed.
const notSignedNote = " A pasted message is never signed, so this says nothing about your real mail; run the domain and DKIM checks for that."

// symbolHelp maps common Rspamd symbols to an explanation and a fix.
var symbolHelp = map[string]SymbolHelp{
	"MISSING_MID":                {"The message has no Message-ID header.", "Send through a real mail client or provider; they add one automatically."},
	"MISSING_DATE":               {"The message has no Date header.", "Send through a real mail client or provider; they add one automatically."},
	"MISSING_SUBJECT":            {"The message has no subject.", "Write a short, specific subject line."},
	"EMPTY_SUBJECT":              {"The subject is empty.", "Write a short, specific subject line."},
	"MISSING_TO":                 {"The message has no To header.", "Address the message to a recipient directly."},
	"MISSING_FROM":               {"The message has no From header.", "Send from a real mailbox."},
	"MIME_HTML_ONLY":             {"The message is HTML with no plain-text version.", "Include a plain-text part, or send plain text; most cold email performs better as plain text."},
	"MIME_BAD_ATTACHMENT":        {"An attachment type is often used for malware.", "Do not attach executables or archives; link to a page instead."},
	"MIME_DOUBLE_BAD_EXTENSION":  {"An attachment hides its real type behind a double extension.", "Remove the attachment."},
	"SUBJ_ALL_CAPS":              {"The subject is mostly capital letters.", "Write the subject in normal sentence case."},
	"SUBJECT_ENDS_EXCLAIM":       {"The subject ends with an exclamation mark.", "Drop the exclamation mark."},
	"SUBJECT_HAS_EXCLAIM":        {"The subject contains an exclamation mark.", "Use a calm, specific subject without exclamation marks."},
	"SUBJECT_HAS_QUESTION":       {"The subject contains a question mark.", "Usually harmless; keep questions natural."},
	"SUBJECT_HAS_CURRENCY":       {"The subject mentions money or a currency symbol.", "Keep prices out of the subject line."},
	"SUBJ_EXCESS_QP":             {"The subject is encoded in an unusual way.", "Use plain characters in the subject."},
	"FREEMAIL_FROM":              {"The sender is a free webmail address (Gmail, Outlook.com, Yahoo).", "Send business outreach from your own domain."},
	"FREEMAIL_ENVFROM":           {"The envelope sender is a free webmail address.", "Send business outreach from your own domain."},
	"FREEMAIL_REPLYTO":           {"Replies go to a free webmail address.", "Use a Reply-To on your own domain, or none."},
	"FROM_NEQ_ENVFROM":           {"The From address differs from the envelope sender.", "Normal for some providers; make sure both are on domains you control."},
	"FORGED_SENDER":              {"The sender looks forged: From and envelope sender disagree.", "Send from the mailbox named in From."},
	"R_SPF_FAIL":                 {"SPF failed: the sending server is not allowed by the domain's SPF record." + notSignedNote, "Add your provider's include to the SPF record."},
	"R_SPF_SOFTFAIL":             {"SPF soft-failed for the sending server." + notSignedNote, "Add your provider's include to the SPF record."},
	"R_SPF_NA":                   {"No SPF result was available." + notSignedNote, "Publish an SPF record for your domain."},
	"R_SPF_PERMFAIL":             {"The domain's SPF record is broken (too many lookups or a syntax error).", "Run the domain check and fix the SPF record."},
	"R_DKIM_REJECT":              {"A DKIM signature did not verify.", "Make sure your provider signs with the key published in DNS."},
	"R_DKIM_NA":                  {"The message carries no DKIM signature." + notSignedNote, "Turn on DKIM signing at your mail provider."},
	"R_DKIM_PERMFAIL":            {"The DKIM key could not be used.", "Republish the DKIM key your provider gives you."},
	"DMARC_POLICY_REJECT":        {"The message fails DMARC and the domain asks receivers to reject it." + notSignedNote, "Make sure SPF or DKIM passes and aligns with the From domain."},
	"DMARC_POLICY_QUARANTINE":    {"The message fails DMARC and the domain asks receivers to junk it." + notSignedNote, "Make sure SPF or DKIM passes and aligns with the From domain."},
	"DMARC_POLICY_SOFTFAIL":      {"The message fails DMARC under a monitoring policy." + notSignedNote, "Make sure SPF or DKIM passes and aligns with the From domain."},
	"DMARC_NA":                   {"The sender's domain has no DMARC record.", "Publish a DMARC record (start with p=none and a rua address)."},
	"HTML_SHORT_LINK_IMG_1":      {"The HTML is very short and mostly an image or link.", "Write real text; avoid image-only emails."},
	"HTML_SHORT_LINK_IMG_2":      {"The HTML is short and dominated by images or links.", "Add more text and fewer images."},
	"HTML_SHORT_LINK_IMG_3":      {"The HTML is short and dominated by images or links.", "Add more text and fewer images."},
	"R_SUSPICIOUS_URL":           {"A link looks suspicious (an IP address, odd encoding or a deceptive host).", "Link to your own domain with a normal https URL."},
	"R_SUSPICIOUS_IMAGES":        {"The message relies heavily on images.", "Use text for the message and at most a small logo."},
	"REDIRECTOR_URL":             {"A link goes through a URL shortener or redirector.", "Link directly to your own domain; shorteners are a classic spam signal."},
	"PHISHING":                   {"A link's visible text points to a different site than its target.", "Make the link text match where it goes."},
	"BAYES_SPAM":                 {"The statistical filter thinks the wording resembles spam it has seen.", "Rewrite in plain, specific language; remove salesy phrases."},
	"BAYES_HAM":                  {"The statistical filter thinks the wording resembles normal mail.", ""},
	"MANY_INVISIBLE_PARTS":       {"The message has several parts a reader would not see.", "Remove hidden text and invisible sections."},
	"ZERO_FONT":                  {"The message hides text with a zero-size font.", "Remove hidden text."},
	"MULTIPLE_UNIQUE_HEADERS":    {"A header that must appear once appears more than once.", "Send through a standard mail client or provider."},
	"MIME_MA_MISSING_TEXT":       {"The message has an HTML part but no matching text part.", "Include a plain-text version."},
	"CTE_CASE":                   {"A transfer-encoding header uses unusual capitalisation.", "Send through a standard mail client or provider."},
	"FAKE_REPLY":                 {"The subject starts with Re: but the message is not a reply.", "Only use Re: on real replies."},
	"HAS_LIST_UNSUB":             {"The message has a List-Unsubscribe header.", ""},
	"HAS_X_PRIO_ONE":             {"The message is flagged as highest priority.", "Remove the high-priority flag."},
	"FROM_EXCESS_BASE64":         {"The sender name is encoded in an unusual way.", "Use a plain sender name."},
	"TO_DN_ALL":                  {"Every recipient has a display name.", ""},
	"ONCE_RECEIVED":              {"The message passed through only one server.", "Normal for a pasted message."},
	"RCVD_COUNT_ZERO":            {"The message has no Received headers.", "Normal for a pasted message."},
	"HFILTER_HOSTNAME_UNKNOWN":   {"The connecting server has no valid reverse DNS.", "Normal for a pasted message; your provider's servers handle this."},
	"SUSPICIOUS_RECIPS":          {"The recipient list looks unusual.", "Send to one recipient at a time."},
	"LEAKED_PASSWORD_SCAM":       {"The wording resembles a known extortion scam.", "Rewrite the message."},
	"FREEMAIL_FROM_DIFF_REPLYTO": {"Sender and reply address are different free webmail accounts.", "Use one address on your own domain."},
	"R_BAD_CTE_7BIT":             {"The message declares 7-bit encoding but contains 8-bit characters.", "Send through a standard mail client or provider."},
	"DATE_IN_FUTURE":             {"The Date header is in the future.", "Fix the sending clock."},
	"DATE_IN_PAST":               {"The Date header is far in the past.", "Fix the sending clock."},
	"INVALID_MSGID":              {"The Message-ID header is malformed.", "Send through a standard mail client or provider."},
	"ABUSE_SURBL":                {"A link points at a domain listed for abuse.", "Remove the link, or check the domain on the blocklist tool."},
	"CRACKED_SURBL":              {"A link points at a site listed as compromised.", "Remove the link."},
}

// symbolPrefixHelp covers families of symbols that share a meaning.
var symbolPrefixHelp = []struct {
	prefix string
	help   SymbolHelp
}{
	{"URIBL_", SymbolHelp{"A link in the message points at a domain on a URI blocklist.", "Remove that link, or use a clean domain you control."}},
	{"SURBL_", SymbolHelp{"A link in the message points at a domain on the SURBL blocklist.", "Remove that link, or use a clean domain you control."}},
	{"DBL_", SymbolHelp{"A link points at a domain on the Spamhaus domain blocklist.", "Remove that link, or use a clean domain you control."}},
	{"RBL_", SymbolHelp{"The sending IP is on a DNS blocklist.", "Check the sending IP with the blocklist tool."}},
	{"RCVD_IN_", SymbolHelp{"A server in the delivery path is on a reputation list.", "Normal for a pasted message unless it names your provider's servers."}},
	{"FUZZY_", SymbolHelp{"The content closely matches mail other Rspamd users reported.", "Rewrite the message instead of reusing a template others have reported."}},
	{"BAYES_SPAM", SymbolHelp{"The statistical filter thinks the wording resembles spam.", "Rewrite in plain, specific language."}},
	{"HTML_SHORT_LINK_IMG", SymbolHelp{"The HTML is short and dominated by images or links.", "Add more text and fewer images."}},
	{"PHISHED_", SymbolHelp{"A link matches a known phishing feed.", "Remove the link immediately."}},
	{"MIME_BAD", SymbolHelp{"An attachment or MIME part is a known risk.", "Remove the attachment."}},
}

// explainSymbol reads a symbol, falling back to Rspamd's own description.
func explainSymbol(name, description string) SymbolHelp {
	if h, ok := symbolHelp[name]; ok {
		return h
	}
	for _, p := range symbolPrefixHelp {
		if strings.HasPrefix(name, p.prefix) {
			return p.help
		}
	}
	if description != "" {
		return SymbolHelp{Explain: description}
	}
	return SymbolHelp{Explain: "Rspamd rule " + name + " matched."}
}

// actionText explains Rspamd's action in plain words.
func actionText(action string) string {
	switch action {
	case "no action":
		return "A typical server would accept this message normally."
	case "greylist":
		return "Servers that greylist would delay this message briefly before accepting it."
	case "add header":
		return "A typical server would mark this message as spam, so it would likely land in the junk folder."
	case "rewrite subject":
		return "A typical server would tag the subject as spam."
	case "soft reject":
		return "A typical server would temporarily refuse this message."
	case "reject":
		return "A typical server would reject this message outright."
	default:
		return "Rspamd returned the action \"" + action + "\"."
	}
}
