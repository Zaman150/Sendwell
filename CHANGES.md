# Changes in Sendwell

Sendwell is a modified fork of Warmbly (Apache-2.0). This file lists every
significant change made in the fork, newest first. Upstream's own history is in
git.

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
- **n8n.** Slack replies and HighLevel interested-reply flows; the Supabase
  sync flow also runs hourly.
- **Licences.** wappalyzergo is gone: its embedded fingerprint data is GPL-3.0.
  Lead technologies now come from Sendwell's own rules (`internal/pkg/techdetect`),
  53 shop, site, analytics, marketing, chat, booking, payment, review and
  consent tools. `install.sh` runs Valkey (BSD-3) instead of Redis 7.4
  (RSAL/SSPL) on a fresh volume, because Valkey cannot read a Redis 7.4 dump.
  The local AI advice no longer names `qwen2.5:3b`, whose licence does not
  cover commercial use. `sendwell-docs/licences.md` lists every licence.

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
