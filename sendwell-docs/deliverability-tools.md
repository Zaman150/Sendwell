# Public deliverability tools

Sendwell ships four free, no-login tools you can put on a public site as a lead magnet:

| Page | API | What it does |
|---|---|---|
| `/tools/domain-check` | `POST /v1/public/tools/domain-check` | SPF, DMARC, MX and STARTTLS on each mail server |
| `/tools/dkim-check` | `POST /v1/public/tools/dkim-check` | DKIM keys at the common selectors plus one you enter |
| `/tools/blacklist-check` | `POST /v1/public/tools/blacklist-check` | An IP, or a domain's mail servers, against public DNS blocklists |
| `/tools/spam-check` | `POST /v1/public/tools/spam-check` | A pasted email scored by Rspamd (or built-in content rules) |

`/tools` lists all four, and `GET /v1/public/tools/config` returns the branding the pages use.

The code lives in `internal/app/delivtools` (checks), `internal/api/handler/sendwell_delivtools.go` (HTTP) and `web/src/sendwell/tools/` (pages).

## What each tool checks

### Domain check

- **SPF**: finds the `v=spf1` record, flags more than one record, counts DNS-querying terms (`include`, `a`, `mx`, `ptr`, `exists`, `redirect`) through the whole include chain against the RFC 7208 limit of 10, counts empty ("void") lookups, detects include loops, flags `ptr`, and reads the `all` mechanism (`+all` is critical, `?all` a warning, `~all` and `-all` fine).
- **DMARC**: reads `_dmarc.<domain>`, falls back to the organizational domain the way receivers do, and reports the policy (`p`, `sp`), `pct`, `rua`, `ruf`, `adkim` and `aspf`. `p=none` is a warning (it meets the Gmail and Yahoo minimum but protects nothing), a missing `rua` is a warning, a missing or invalid `p` is critical.
- **MX**: lists up to five MX hosts, detects a null MX, hosts that do not resolve and hosts that point at private addresses.
- **STARTTLS**: on the first three MX hosts the server connects to port 25 of the already resolved public IP, sends `EHLO`, checks that `STARTTLS` is offered, performs the TLS handshake and reports the TLS version, issuer, expiry, whether the chain is trusted and whether the certificate names the host. Many networks block outbound port 25; when the connection fails the result says so as a note, never as a fault on the domain.

Every finding has a severity (`ok`, `info`, `warning`, `critical`), a plain-language title, and a fix. When a DNS lookup fails the report is marked `incomplete` instead of reporting the record as missing.

### DKIM check

Probes `google`, `selector1`, `selector2`, `default` and `k1`, plus one selector the visitor enters (validated as a single DNS label: letters, digits and hyphens, at most 63 characters). It also asks the existing `dnsauth` package which selectors the domain's mail provider is known to use, and adds any that answer. For each key it reports the key type, size, test mode (`t=y`) and revoked keys (empty `p=`). Keys under 1024 bits are critical, 1024-bit keys a warning. Selectors cannot be listed from DNS, so "nothing found" is reported as unverified, never as proof DKIM is missing.

### Blacklist check

Accepts a public IPv4 or IPv6 address, or a domain. For a domain it checks the public IPv4 addresses of up to three MX hosts (two addresses each) and the domain's own A record, at most six addresses. Private, loopback and reserved addresses are refused. Each list is queried through the system resolver with a 4 second timeout. A `127.0.0.x` answer is a listing; NXDOMAIN is clear; `127.0.0.1`, `127.255.255.x` and anything outside `127/8` are treated as a refused query, never as a listing. IPv6 targets are only sent to lists that support IPv6.

### Spam score

Takes a subject, a body (text or HTML) and an optional From address, builds a well-formed MIME message (Date, Message-ID, MIME-Version and a plain-text part for HTML bodies, so the score reflects the content and not missing headers) and sends it to Rspamd. The response shows the score, the threshold at which Rspamd would mark it as spam (`add header`), the action in plain words, the rules that added points with an explanation and fix for each, and the rules that helped. Sendwell's built-in content rules (`warmlint`) always run as well. When Rspamd is not configured, or does not answer, the page says so and scores with the content rules alone.

The Rspamd `hfilter` group is disabled for these checks, because a pasted message never arrived over SMTP and would always fail the hostname checks. SPF, DKIM and DMARC symbols on a pasted message are explained as such: it is not signed, so use the domain and DKIM tools for those.

## Blocklists

Each list was checked against its operator's own published terms on 2026-11-27, for a free public lookup tool run by a commercial company. The table is `Catalog` in `internal/app/delivtools/blocklists.go`; re-check the terms before changing it.

| List | Zone | Decision | Why | Source |
|---|---|---|---|---|
| SpamCop | `bl.spamcop.net` | Queried by default | Free; only an optional donation is asked, no commercial or volume limit | https://www.spamcop.net/fom-serve/cache/299.html |
| UCEPROTECT Level 1 | `dnsbl-1.uceprotect.net` | Queried by default | Data licensed "for any purpose with or without fee" | https://www.uceprotect.net/en/index.php?m=13&s=0 |
| PSBL | `psbl.surriel.com` | Queried by default | "Anybody is free to use PSBL." | https://psbl.org/howto/ |
| DroneBL | `dnsbl.dronebl.org` | Queried by default | "Free of charge for both commercial and non-commercial purposes" | https://dronebl.org/docs/howtouse |
| 0spam | `bl.0spam.org` | Queried by default | "Unlimited free dns queries for private or commercial use" | https://0spam.org/ |
| s5h.net | `all.s5h.net` | Queried by default | "Free of charge, currently without limit" | https://www.usenix.org.uk/content/rbl.html |
| JustSpam | `dnsbl.justspam.org` | Queried by default | Free "no matter you are using it commercial or noncommercial" | https://www.justspam.org/ |
| NordSpam | `bl.nordspam.com` | Queried by default | Free for commercial and non-commercial use; contact above 10,000 queries a day | https://www.nordspam.com/usage/ |
| UCEPROTECT Level 2 and 3 | `dnsbl-2/3.uceprotect.net` | Opt-in | Same licence, but they list whole provider ranges and networks, so innocent senders read as listed | https://www.uceprotect.net/en/index.php?m=13&s=0 |
| Mailspike | `bl.mailspike.net` | Opt-in | No usage terms published | https://mailspike.io/ip_verify |
| GBUdb Truncate | `truncate.gbudb.net` | Opt-in | No usage terms published, site looks unmaintained | http://www.gbudb.com/truncate/ |
| Blocklist.de | `bl.blocklist.de` | Opt-in | No DNS usage terms; lists attack sources, not spam | https://www.blocklist.de/en/rbldns.html |
| Barracuda BRBL | `b.barracudacentral.org` | Opt-in | Free, but the querying DNS servers must be registered first | https://www.barracudacentral.org/rbl/how-to-use |
| SpamEatingMonkey | `bl.spameatingmonkey.net` | Opt-in | Usage page could not be read, terms unverified | https://spameatingmonkey.com/usage |
| Spamhaus ZEN and DBL | `zen.dq.spamhaus.net`, `dbl.dq.spamhaus.net` | Only with `SPAMHAUS_DQS_KEY` | Public mirrors are non-commercial only and refuse public resolvers; commercial use needs a Data Query Service key | https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/ |
| Abusix Mail Intelligence | `combined.mail.abusix.zone`, `dblack.mail.abusix.zone` | Only with `ABUSIX_KEY` | Key required in the query name; Abusix offers free plans for public check pages on request | https://docs.abusix.com/docs/guardian-mail/blocklist-check-providers |
| Spamhaus public mirrors | `zen.spamhaus.org` | Never | Non-commercial only | https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/ |
| SpamRATS | `*.spamrats.com` | Never | Non-commercial free use only; commercial use needs a paid subscription and an API key on every query | https://www.spamrats.com/tos.php |
| Invaluement | subscriber zones | Never | Paid subscription only | https://www.invaluement.com/ |
| SORBS | `dnsbl.sorbs.net` | Never | Shut down in June 2024 | https://www.theregister.com/2024/06/07/sorbs_closed/ |
| Lashback UBL | `ubl.unsubscore.com` | Never | No longer answering | https://www.dnsbl.com/search/label/lashback |

Opt-in lists are not prohibited; they are off because their terms are unpublished or unverified, because they need registration, or because their results would mislead. Confirm the terms with the operator before enabling one.

### Choosing lists

`SENDWELL_TOOLS_BLOCKLISTS` overrides the default set. It is a comma-separated list of ids:

- empty or unset: every "Queried by default" list, plus Spamhaus and Abusix when their key is set
- `default`: expands to the same set, so `default,mailspike` adds one list
- `-id` removes a list: `default,-uceprotect1`

Ids: `spamcop`, `uceprotect1`, `uceprotect2`, `uceprotect3`, `psbl`, `dronebl`, `0spam`, `s5h`, `justspam`, `nordspam`, `mailspike`, `gbudb`, `blocklistde`, `barracuda`, `spameatingmonkey`, `spamhaus`, `spamhaus-dbl`, `abusix`, `abusix-dblack`. Lists marked "Never" cannot be enabled, and keyed lists are skipped while their key is unset. Keys never appear in responses.

### Resolver

Several lists refuse or mislabel queries that arrive through large public resolvers (8.8.8.8, 1.1.1.1, many cloud resolvers). For reliable results run the backend against your own recursive resolver (for example Unbound on the host) whose outbound IP has reverse DNS. Volume is low (one check is at most about 50 queries), well under every published cap.

## Rspamd setup

Run the official image next to the backend:

```sh
docker run -d --name rspamd -p 127.0.0.1:11333:11333 rspamd/rspamd:latest
```

and set `RSPAMD_URL=http://rspamd:11333` (or `http://127.0.0.1:11333`). The backend sends `POST /checkv2` to Rspamd's normal worker with the raw message and reads `score`, `required_score`, `action`, `thresholds` and `symbols`. The image works without Redis for this use; Bayes and fuzzy checks need Redis and their own configuration. Keep port 11333 private: it is never exposed through Sendwell, and the URL is operator configuration, never visitor input. Set `RSPAMD_PASSWORD` only if you point `RSPAMD_URL` at a password-protected controller.

Measured against the stock `rspamd/rspamd:latest` image (no Redis, so no Bayes or fuzzy checks): a deliberately spammy message (all-caps subject, a `bit.ly` link around an image, "FREE prize, 100% guaranteed") scored 1.58 against an `add header` (spam folder) threshold of 6, with action `no action`; the only rule that fired was `SUBJ_ALL_CAPS`. A plain, personal cold email scored 0.00. A stock Rspamd is lenient on wording, which is why the content rules always run too and the verdict shown is the worse of the two readings (the spammy message above scored 15 out of 100 on content and is shown as a problem). Give Rspamd Redis, Bayes training and working DNS for its URI blocklists to get a stricter score.

## Rate limits and safety

- The route group uses the shared Redis per-IP limiter (`PublicIPRateLimitMiddleware`, 600 requests per 15 minutes per address, `PUBLIC_IP_RATE_LIMIT`).
- Each tool also has its own in-process per-IP budget per 10 minutes: domain check 10 (it opens SMTP connections), DKIM and blacklist checks 30 combined, spam check 20. Over budget answers `429` with `Retry-After`.
- At most 8 SMTP probes run at once per backend, each bounded to 20 seconds; each request is bounded too (40 seconds for the domain check, 25 for DKIM and blacklist, 20 for spam).
- Bodies are capped (2 KB, 128 KB for the spam check) and decoded strictly: unknown fields, trailing data and invalid UTF-8 are refused with `400`. Errors carry a stable `code`: `invalid_body`, `body_too_large`, `invalid_domain`, `invalid_selector`, `invalid_target`, `invalid_message`, `invalid_from`, `rate_limit_exceeded`.
- Responses are JSON only. Nothing a visitor typed is rendered as HTML.
- No private, loopback, link-local or reserved address is ever dialled or queried, and the STARTTLS probe dials the IP it validated rather than resolving the name again.

## Branding

| Variable | Default | Effect |
|---|---|---|
| `SENDWELL_TOOLS_BRAND` | `Sendwell` | Name in the header and call to action (max 60 characters, no markup characters) |
| `SENDWELL_TOOLS_ACCENT` | `#F67F23` | Accent colour, `#rrggbb` only |
| `SENDWELL_TOOLS_CTA_URL` | unset | Call-to-action link (https only); without it no CTA is shown |

## All environment variables

| Variable | Purpose |
|---|---|
| `RSPAMD_URL` | Rspamd normal worker base URL; spam check uses content rules only when unset |
| `RSPAMD_PASSWORD` | Optional `Password` header for a protected controller |
| `SENDWELL_TOOLS_BLOCKLISTS` | Blocklist selection, see above |
| `SPAMHAUS_DQS_KEY` | Enables Spamhaus ZEN and DBL through the Data Query Service |
| `ABUSIX_KEY` | Enables Abusix Mail Intelligence |
| `SENDWELL_TOOLS_HELO_NAME` | Name sent in `EHLO` by the STARTTLS probe; set it to the backend's public hostname with matching reverse DNS |
| `SENDWELL_TOOLS_BRAND`, `SENDWELL_TOOLS_ACCENT`, `SENDWELL_TOOLS_CTA_URL` | Branding |

## Limits

The tools read public DNS and server responses at one moment. They do not and cannot guarantee inbox placement, and a clean result does not mean a provider will accept a given message.
