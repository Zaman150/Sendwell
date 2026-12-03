# Changes in Sendwell

Sendwell is a modified fork of Warmbly (Apache-2.0). This file lists every
significant change made in the fork, newest first. Upstream's own history is in
git.

## Phase 25: formulas, conditions, scheduled refresh, news and registers

- **Formula columns** in the lead finder's table, computed from each lead's
  fields in the dashboard (`if`, `contains`, `concat`, comparisons and more),
  stored with the AI columns.
- **Only run if** on AI columns: rows where the condition is false are
  skipped and never sent to the AI.
- **Scheduled refresh** of saved searches, daily, weekly or monthly
  (migration `000438`): new companies are added, up to 50 enriched, and the
  search's creator is notified.
- **Recent news** and **Raised funding** signals from the company's own RSS or
  Atom feed, with the latest posts in the lead drawer.
- The company database loads official registers too: Norway's
  Enhetsregisteret, the UK's Companies House and France's SIRENE (zip archives
  supported), leaving closed companies out.
- The Import list dialog's messages now show (they used a toast library the
  dashboard does not render).

## Phase 24: bring your own list, open roles, DNS tech, faster enrichment

- **Import list** in the lead finder (`POST /leads/import`, migration
  `000437` adds the `import` provider): a pasted CSV, a column of websites or
  emails, or a CSV file of up to 2,000 rows becomes a saved search of leads,
  enriched straight away unless turned off.
- Open roles from the company's Greenhouse, Lever, Ashby, Workable, Recruitee
  or SmartRecruiters board (public APIs, no key) set the hiring signal and show
  in the lead drawer.
- Tech stack from DNS: the mailbox provider from MX, and SPF includes and
  verification records for HubSpot, Salesforce, Zendesk, Mailchimp and others.
- Enrichment is faster: the keyless search never reserves an engine slot its
  caller cannot reach before its deadline (10 leads without a website went from
  all hitting the 2 minute limit to 39 to 96 seconds, with no search timing
  out), the company-size search uses the country's own words, and the BBB is
  only searched for US and Canadian companies.

## Phase 23: lead finder QA fixes

- OpenStreetMap: a busy Overpass now falls back to Nominatim for state and
  country searches as well as city ones, inside a 35 second Overpass budget so
  the fallback has time to answer. Pins named only for their kind ("Dentist")
  are left out.
- Location search puts countries, states, counties and cities named exactly
  what was typed first ("Texas" is the US state, not a Queensland district).
- Wikidata matches a country's ISO code at any rank, so the Netherlands (whose
  "NL" is not the truthy value) returns its companies: 64 software companies
  instead of 1.
- Web search: list and directory pages are recognised by more title words, by
  their host and by the searched kind in the plural; the keyless phrasings no
  longer ask for "best" or "directory" pages; a result whose title is only the
  searched words and the place is named after its domain.
- The keyless search drops quotes (DuckDuckGo challenged and Yahoo found
  nothing for them, leaving Bing's unrelated pages) and skips an engine whose
  results share no word with the question, so a listing without a website
  finds it again.
- A listing's website is confirmed on a slightly different spelling of the
  name when the page carries both its street and its postcode; postcodes match
  with or without a space, and streets without their house number.
- Bot checks (Vercel, Cloudflare and similar) are never read as the site, so
  no person or address is taken from one; migration `000436` removes the ones
  already taken.
- Enrichment progress is saved as leads finish, every two seconds at most,
  instead of once per 24.
- Page headings are no longer read as people: service and FAQ words ("Oral
  Surgery", "Frequently Asked Questions") are not names, and a name containing
  the business's own town ("Invisalign Dallas") is dropped.

## Phase 22: describe your leads

- **Describe your leads** at the top of the lead finder: a sentence about the
  list you want fills the search (type of company, places or country, hiring,
  company filters, decision makers) through the instance's AI provider, for
  review before **Find leads**. `POST /leads/plan`.

## Phase 21: load the company database from the admin panel

- `ADMIN_URL` is always an allowed CORS origin, so the admin panel can be added
  to a deployment without restating `CORS_ALLOW_ORIGINS`.
- `admin/railway.Dockerfile`, the admin panel image without BuildKit secret
  mounts so Railway's builder can build it, checked by `check-dockerfiles`.

- **Configuration > Company data** in the admin panel loads an open company
  dataset from a download link (in the background, with progress) or an
  uploaded file, so the company database works on hosts without shell access
  such as Railway. `GET /admin/company-directory`,
  `POST /admin/company-directory/import` and `/upload`, behind the manage
  platform settings permission. The import itself moved to
  `internal/app/companydir`, shared with `warmblyctl companies import`.

## Phase 20: ICP match and grid fixes

- **ICP match**: a company the ICP search found is a **Match** unless a fact
  found about it rules it out; facts that could not be found are listed on hover
  (`icp_unconfirmed`) instead of showing "Unknown". "Only companies proven to
  match" still counts them as outside.
- **Grid**: pinned columns stay opaque on selected rows, so scrolled columns no
  longer show through them, and a checked row shows its checkbox without its
  row number underneath.

## Phase 19: decision makers, company facts and verification without port 25

- Decision makers from public LinkedIn profile search results and from results
  that name an owner or founder (CrossLinked's technique, no login), when the
  website names too few.
- Company size, founded and legal form from search results that name the
  company (its LinkedIn page, registers); revenue is estimated from the size.
- Email verification asks Gravatar when the SMTP probe cannot run or cannot
  tell, so some addresses are settled without outbound port 25
  (`EMAIL_VERIFY_GRAVATAR=off` turns it off).
- Empty enrichment cells show **Run** without hovering.

## Phase 18: keyless waterfall

- Built-in, keyless lookups so every column fills with no keys or services: a
  website from the company's name (Clearbit's free autocomplete, Wikidata), and
  web search over DuckDuckGo and Mojeek when no search provider is configured,
  used for the website, addresses at the domain and a phone number for leads
  with none (`LEAD_FINDER_KEYLESS=off` turns them off).
- The Phone check column fills as soon as a lead has a number and says "No
  number" rather than "No website"; company facts are looked up for leads
  without a website too.

## Phase 17: enrich a sample

- A search enriches only its first 10 leads by itself (was every lead found, up
  to 5,000); the rest are run from the table by cell, column or selection, the
  way Clay does. The toggle reads **Enrich the first 10 after the search**.

## Phase 16: search without a location

- **No source picker.** The lead finder chooses the source: the best map source
  for places, the company directory (else Wikidata and GLEIF) without a place,
  job boards with **Only companies that are hiring**.
- **Location is optional.** A search without one looks for companies by words
  and an optional country, with the company filters (head count, founding
  years) applied in the search. Sources: `directory`, an open company dataset
  loaded with `warmblyctl companies import` (People Data Labs' free dataset by
  default) into the instance-wide `company_directory` table; `gleif`; and
  `wikidata`. Web search and hiring companies also work without a place.
  Migration `000435` (`lead_searches.country`, the provider checks, the table).
- **Search people on LinkedIn instead** is a link at the end of the panel.

## Phase 15: search panel

- **Find leads** is pinned below the search panel with a one-line summary of
  the search, and points at the missing field (outlined, scrolled to, focused)
  instead of sitting disabled. Its label no longer mentions the map when the map
  is hidden.
- A typed place is looked up on search without picking a suggestion; typed title
  words and technologies are kept when their field loses focus.

## Phase 14: hiring companies, AI columns and QA fixes

- **Hiring companies** as a lead source through a jobspy-api container
  (`LEAD_FINDER_JOBS_URL`): companies with open jobs matching a title, one lead
  per company, counted as hiring. `jobs` added to the provider checks
  (migration `000433`).
- **AI columns**: a question asked of every company from its website by the
  instance's AI provider, answered as text, yes or no, or a number
  (`workspace_icp.ai_columns`, migration `000434`; `POST /leads/ai-column`).
- **Google Maps depth**: the sidecar scrolls further (`LEAD_FINDER_GMAPS_DEPTH`,
  default 5, about 100 places, was about 20).
- **Export** has company size, annual revenue, company type, founded, ICP match,
  phone in international format and phone type.
- QA fixes: Dutch about and team pages are read and Dutch titles (eigenaar,
  oprichter, bedrijfsleider) recognised; company facts survive a website read
  that fails; employee counts in page metadata are read; one hiring company is
  one lead; a source the operator runs says so instead of pointing at
  Integrations; the email check answers "Unknown" instead of "invalid" when the
  server's own DNS is broken.

## Phase 13: more lead sources

- **Phone check.** Every lead number is parsed offline (libphonenumber, MIT):
  valid, international format, country and line type, so mobiles are known.
  New Phone check column; `phone_e164` and `phone_type` contact fields.
- **Facebook pages and Instagram business profiles** through Meta's official
  APIs (`META_PAGES_TOKEN`; `INSTAGRAM_ACCESS_TOKEN` and
  `INSTAGRAM_BUSINESS_ACCOUNT_ID`): email, phone, website, category and
  followers; a bio email is picked up; a missing website is taken from the
  page. New Social profiles column.
- **theHarvester** as an optional container in the email waterfall
  (`LEAD_FINDER_HARVESTER_URL`), keyless passive sources only.
- **Microsoft 365 OneDrive check** for worked-out addresses on catch-all M365
  domains, opt-in (`LEAD_FINDER_M365_CHECK=on`).
- **People on LinkedIn** in the lead drawer opens the LinkedIn finder on the
  company.
- Contacts also get `company_size` and `company_type`.

## Phase 12: company filters

- **Clay-style company filters.** The lead finder's search has Company filters:
  employees and annual revenue in Clay's bands, company type (privately held,
  public, partnership, self-employed, nonprofit, educational, government),
  founded years, technologies used, and "only companies proven to match".
  Saved to the ideal customer profile (`workspace_icp.company_filter`, migration
  `000432`). A company outside them gets no people search and is hidden from the
  table unless "Hide companies outside your ICP" is turned off.
- **Firmographics enrichment.** Reading a site now records company size,
  revenue, type and founding year with their source: the KvK (head count, start
  date, legal form; `KVK_API_KEY`, now wired), Wikidata by website (free, no
  key; `LEAD_FINDER_WIKIDATA=off` turns it off), then the site's own pages
  (schema.org, "25 medewerkers", "opgericht in 1998", legal-form suffixes).
  Revenue with no published figure is a wide estimate from head count, marked
  as such. New grid columns: ICP match, Company size, Annual revenue, Company
  type, Founded.
- **Titles to leave out.** "Never these titles" (`workspace_icp.exclude_titles`)
  drops matching people before addresses are worked out.

## Phase 11: leads table

- **Clay-style leads table.** The lead finder's list is a spreadsheet grid with
  enrichment columns (website read, buying signals, tech stack, fit score,
  decision makers, work email waterfall, email verification) that run per cell
  or per column, an Add enrichment panel showing each column's inputs, sources
  in order and cost, and per-browser column choice. Built on the existing
  enrichment run API; no schema change.
- **Search from filters, map optional.** Type of company, one or more
  locations searched by their own outlines, decision makers by role or title
  word (`workspace_icp.decision_makers`, migration `000431`; matching people are
  worked out first), people per company, and find-and-verify after the search.
  The page opens on the table until the map is picked.

## Phase 10: production deployment

- **Deploy kit** (`deploy/sendwell/`). `build-images.sh` builds and pushes our
  ten images; `install.sh` runs the bundled installer with our registry, Caddy
  HTTPS, nightly backups and no update check, then adds log rotation, SMTP and
  the sidecars; `restore-test.sh` restores the newest bundle into a throwaway
  database and checks it; `update.sh` merges upstream on a branch, checks,
  builds and deploys with a backup first.
- **Health checks.** Tracking HTTPS, a public `API_PUBLIC_URL`, failed sends,
  Rspamd and Ollama, next to the existing port 25 and worker checks.
- **Sidecars** as compose profiles: Ollama, Rspamd, SearXNG, Google Maps scraper.
- **n8n.** Slack replies and HighLevel interested-reply flows, each with its own
  signing secret variable, generated by `sendwell-integrations/n8n/generate.mjs`
  and tested on n8n 2.49 against real Sendwell webhook deliveries; the Supabase
  sync flow also runs hourly.
- **Licences.** wappalyzergo is gone: its embedded fingerprint data is GPL-3.0.
  Lead technologies now come from Sendwell's own rules (`internal/pkg/techdetect`),
  53 shop, site, analytics, marketing, chat, booking, payment, review and
  consent tools. `install.sh` runs Valkey (BSD-3) instead of Redis 7.4
  (RSAL/SSPL) on a fresh volume, because Valkey cannot read a Redis 7.4 dump.
  The local AI advice no longer names `qwen2.5:3b`, whose licence does not
  cover commercial use. `sendwell-docs/licences.md` lists every licence.

### Found by the first end-to-end install

A full install from our own images (Caddy HTTPS, Valkey, all four sidecars),
a backup and tested restore, an update, a failed update and a rollback, n8n
2.49 against real Sendwell webhook deliveries, and MCPHost with a local model
turned up these, now fixed:

- **Boot.** The backend refused to start without `GEODB_PATH` (an upstream bug:
  GeoIP is meant to be optional) or without `EMAIL_NAME`; neither is set by the
  installer. A missing GeoIP path now means no city labels, and the platform
  mail sender name falls back to the brand name.
- **Installer re-run on macOS.** `merge_env` passed a multi-line value to
  `awk -v`, which BSD awk refuses; it now goes through `ENVIRON`. Checksum
  regenerated, `make installer-check` passes.
- **Local AI.** Ollama calls send `reasoning_effort: "none"` (one tagging call
  went from 39 seconds to under one), local providers get five minutes instead
  of 90 seconds, and the Ollama sidecar starts with a 16,384-token context
  because the tool list alone exceeds the 4,096 default. Recommended model:
  `qwen3:4b-instruct` (Apache-2.0), measured beside `granite3.3:2b`.
- **n8n.** Each webhook flow reads its own signing secret, the Slack step reads
  Slack's plain-text answer instead of failing after posting, and the
  HighLevel base URL can be overridden.
- **Docs links.** Health findings that pointed at inherited pages now open the
  page's source instead of a missing path, in the CLI and the admin panel.
- **Compliance sources.** A root-level `compliance/` ignore rule (meant for the
  CASA evidence pack) also matched `internal/app/compliance` and
  `web/src/sendwell/compliance`, so neither was ever committed and a clean
  checkout could not build. The rule is now anchored to the repository root and
  both are in the tree: the sender identity service, footer, launch gate,
  preflight checks and audit CSV, and the Settings > Compliance page.

## Phase 9: warmup pool minimum and new mailbox schedule

- **New mailbox schedule.** Every mailbox is capped at 5, 10, 20, then 30
  campaign emails a day by week from the day it is connected, in every
  campaign and whether or not it warms; a bounce, complaint or spam placement
  pauses the climb for 3 days. Shown in the mailbox drawer, the send plan and
  campaign estimates.
- **Warmup pool minimum.** New warmup conversations wait until the pool has 30
  mailboxes, 3 workspaces, 5 domains and both Google and Microsoft; warmup
  ramps count from the day the pool first opened (migration `000430`).
- **Admin.** A Warmup pools card shows each pool's makeup and edits both
  settings; `GET /admin/warmup/pool-gate`.

## Phase 8: FoxReach parity

- **Local AI.** With no `AI_PROVIDER` and no key, AI runs on a local Ollama;
  `AI_FALLBACK_*` adds a hosted model used when the local one fails.
- **Inbox.** Board and Triage views, intent chips, star (S), correct category
  (T, or 1 to 6); a correction also corrects the stored classification and clears "Needs review".
  AI drafts are never written for opt-outs, auto-replies, out-of-office or
  bounces, and wait for tagging instead of drafting before it.
- **Tracking.** New campaigns start with open tracking off, and the open pixel
  is never in a contact's first email.
- **Sender health.** One score (7-day inbox rate at the big three), refreshed
  hourly; bands green 90+, amber 70 to 89, red below 70, "building data" under
  20 emails; email and Slack alert after a drop of 10+ points below 70
  (migration `000428`).
- **MCP.** Every write tool asks for confirmation with a one-time token, after
  its arguments pass the tool's schema.
- **AI benchmark.** `scripts/sendwell/ai-bench.sh` times an Ollama model on
  tagging and drafting on the server that will run it.
- **GoHighLevel.** Interested replies become HighLevel contacts with tags and
  an opportunity; a HighLevel workflow webhook enrols contacts into a campaign
  (migration `000429`).
- **Deliverability tools.** Public, rate-limited domain, DKIM, blocklist and
  spam-score pages.
- **Client reports.** Shared reports never show lead names, addresses or
  subjects.

## Phase 7: lead generation

- **Ideal customer.** Settings > Ideal customer (`/v1/icp`), drafted from the
  workspace's website through the AI provider and synced into the fields AI
  prompts read. Migration `000425` (`workspace_icp`).
- **Buying signals and fit score.** Catalog size and prices from Shopify,
  hiring pages, reviews, technologies (replaced in Phase 10, see there), Meta Ad Library (optional)
  and a 0 to 100 fit score, on leads and as contact fields.
- **Discovery.** Google Maps and SearXNG sidecar sources (migration `000427`).
- **Decision makers and verification.** People per company from the profile
  (default 2); optional KvK legal form; `email_confidence` on every contact, and
  guessed or invalid addresses are never sent.
- **Outbox.** New campaigns start in approval mode (migration `000426`); Outbox
  page; workspace and instance sending pause; a pre-send check that holds any
  email breaking the workspace's rules and shows its findings in the Review tab.
- **Provenance and output.** Source page, date, kind and confidence on each
  contact; sequencer export preset; push to Supabase.

## Phase 6: NL/EU compliance

- **Sender identity.** Settings > Compliance (`/v1/compliance`) holds the
  company name, address and KvK number every campaign email carries above its
  opt-out line; a campaign cannot launch without it.
- **Data-source line.** Each email says where the recipient's details were found,
  from the contact's `source` field.
- **Opt-outs.** A campaign cannot launch with its opt-out line off. "geen
  interesse meer" joins the Dutch opt-out phrases. "Acquisitie wordt niet op
  prijs gesteld" in a reply or auto-reply suppresses the sender's domain
  (never a consumer domain).
- **Eenmanszaak, VOF, maatschap, CV.** Leads owned by natural persons are not
  emailed (from `legal_form`, or VOF/CV in the company name).
- **Preflight** reports the identity, the opt-out, blocked leads, named
  addresses and a note to have a Dutch lawyer review the setup.
- **Audit trail.** One contact's record and history as CSV
  (`/v1/contacts/:id/audit.csv`, contact panel > Activity).
- **Corrections against the brief.** The data-source line links to a privacy
  policy; footer and opt-out follow the recipient's language; an EU-targeting
  workspace (on by default) sends an unsubscribe link and requires the
  List-Unsubscribe header; the lead finder's site read also detects "acquisitie
  wordt niet op prijs gesteld". Migration `000424` adds `privacy_policy_url`
  and `eu_targeting`.
- Migration `000423` adds `organization_compliance` (in workspace export).

## Phase 5: email verification

- **Recheck before the first email.** A lead whose verdict is older than
  `EMAIL_VERIFY_MAX_AGE_DAYS` (default 30) is checked again before its first
  email; the rest of the campaign keeps sending meanwhile.
- **Invalid addresses are suppressed.** An address a check finds invalid joins
  the suppression list (source "Failed verification"). Catch-all domains were
  already marked risky upstream.
- **Probe rate limits.** SMTP probes are spaced per receiving domain (20 a
  minute) and across the instance (120 a minute).
- **Port 25.** Outbound port 25 is checked at boot and every 30 minutes. When it
  is blocked, checks fall back to syntax, MX and disposable domains, and the
  operator health page and the workspace's verification settings say so.
- New settings: `EMAIL_VERIFY_MAX_AGE_DAYS`, `EMAIL_VERIFY_DOMAIN_PER_MINUTE`,
  `EMAIL_VERIFY_PER_MINUTE`, `EMAIL_VERIFY_PORT_CHECK_HOSTS`. No migration.

## Phase 4: Supabase lead sync

- **Import.** Workspaces connect Supabase tables of enriched leads
  (Settings > Supabase leads, `/v1/lead-sync/supabase/sources`), read every 15
  minutes by default and on demand from n8n. Only `valid` addresses unless a
  source allows catch-all or unknown; suppressed addresses and domains and
  people already known (by address, or by domain and name) are skipped; existing
  contacts are never changed. Each contact keeps `source` and `scraped_at`.
- **Push-back.** A Supabase Edge Function and an n8n flow
  (`sendwell-integrations/`) record campaign events on the lead row from the
  existing signed webhooks, once per event.
- **Data.** Migration `000422` adds `supabase_lead_sources` (in workspace
  export) and the contact source `supabase_sync`. New settings:
  `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`.

## Phase 3: design

- **Design tokens.** `web/src/sendwell/theme.css` lays the Kindwell palette
  (sampled from the Sendwell UI design) over the dashboard's own colour
  variables, in light and dark: orange accent, warm neutrals, Manrope headings.
  Filled accent buttons carry dark text, because white on the orange is 2.6:1.
- **Shell.** A full-height dark sidebar with the design's items (Dashboard,
  Inbox, Campaigns, Leads, Mailboxes, Lead finder, Analytics) and every other
  section under More; the workspace switcher and an Ask Sendwell AI card live
  in it. A slim bar above the page keeps search, notifications and presence.
- **Dashboard.** A new home at `/app/dashboard` (and `/app`): this week's sends,
  replies, interested replies and bounce rate with week-over-week change, a
  replies chart against the previous period, drafts waiting for approval,
  campaigns and mailbox health. Every number comes from existing endpoints.
- **Mailboxes.** A summary card, a domains card with SPF, DKIM and DMARC, and a
  card per mailbox, with a Cards/Table switch; the table stays for bulk work.
- **Inbox.** The design's shortcut legend under the rail, listing real keys.
- **Campaign editor.** The Sequence tab is a linear list of steps with the step
  composer beside it, a stats row and a Before it sends check. An Advanced flow
  switch opens the branching flow builder; campaigns with branches open there.
- **Merge shorthand.** `{{firstName|there}}` works as `{{.FirstName | default
  "there"}}` and is stored in the long form, so an older release renders it.

## Phase 2: rebrand

- **Product name.** Visible text says Sendwell instead of Warmbly in the
  dashboard, the operator panel, system and campaign emails, Slack and CRM
  labels, the authenticator app issuer, the passkey prompt and API messages.
  `scripts/sendwell/rebrand.sh` makes the change and is re-run after every
  upstream merge; `internal/sendwell` fails the build while any visible text
  still says Warmbly.
- **What stays.** Go module paths, package names, `WARMBLY_*` and other env
  vars, `X-Warmbly-*` webhook and internal headers, user agents, the
  `warmblyctl` command, the embed loader's `data-warmbly-*` attributes and code
  comments are plumbing and keep their names.
- **Logo, favicons and app icons.** A new Sendwell mark (paper plane on the
  Kindwell accent tile) replaces the Warmbly mark in the dashboard, the operator
  panel, the system email header, favicons and web app icons.
- **Warmbly Cloud hidden.** The upstream vendor's hosted pool, store, OAuth
  relay, plan upsells and community link are hidden
  (`web/src/sendwell/brand.ts`, `UPSTREAM_CLOUD_ENABLED`). The product tour no
  longer ends on the vendor's hosted plans.
- **Product tour off.** The tour plays screenshots of the upstream app, so it
  no longer opens on first sign-in and "Take the tour" is gone from the profile
  menu (`PRODUCT_TOUR_ENABLED`) until it is re-shot on the Sendwell design.
- **App names may not pass for Sendwell.** OAuth and MCP apps registered on an
  instance may not be named after Sendwell (or Warmbly), including look-alike
  spellings such as `5endwe11`, in the backend and the dashboard alike.
- **Tracking response headers.** The tracking service now answers with
  `X-Tracking-Service` and `X-Tracking-Host`. The backend's redirect check
  still reads the old `X-Warmbly-Service` and `X-Warmbly-Host` from a tracking
  service that has not been updated yet.
- **Defaults.** UTM source defaults to `sendwell`, warmup mail is filed in a
  `Sendwell` folder, platform mail is sent as `Sendwell`, and the product name
  (`EMAIL_BRAND_NAME`) defaults to `Sendwell`. A mailbox that already has a
  `Warmbly` folder keeps it; new warmup mail goes to `Sendwell`.
- **Docs.** UI links that pointed at docs.warmbly.com now open the Sendwell
  docs in `sendwell-docs/`.
- **NOTICE.** Added, naming the upstream project and its copyright holder.

## Phase 1: local development

- Removed `forms/src/turnstile.ts`, an unused copy of `turnstileScript.ts`
  that broke the forms build on case-insensitive file systems (macOS).
