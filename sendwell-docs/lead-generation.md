# Lead generation

Sendwell finds companies, learns why they might buy, finds who decides,
verifies their addresses, writes to them in your voice, and holds everything
for approval until you trust it. This page covers the pipeline, the settings
and what each part does. Sellbird was a design reference only; none of its code
or text is used.

## The pipeline at a glance

| Stage | Where it lives | What Sendwell does |
|---|---|---|
| Train | Settings > Ideal customer | Who you sell to, drafted from your website or typed in |
| Discover | Lead finder | OpenStreetMap, Google Places, Foursquare, Outscraper, plus two optional sidecars: Google Maps and web search |
| Profile and signals | Lead finder, "Find people and emails" | Reads each site: platform, technologies, catalog, prices, hiring, booking, reviews, ads, legal form, and a fit score |
| Decision makers | Lead finder > People | People named on the site, up to your people-per-company limit (default 2), with addresses worked out |
| Verify | Lead finder and Settings > Sending | Each address is checked and labelled verified, risky, guess or invalid |
| Write | Campaigns, AI blocks | AI blocks write per contact from your profile and the contact's signals |
| Outbox | Outbox, campaign Review tab | New campaigns wait for approval; a pre-send check holds anything that breaks your rules |
| Send | Campaigns | Autopilot per campaign once you trust it; pause per workspace or instance |
| Replies | Inbox | Upstream's reply handling, opt-outs and AI reply drafts, which also wait in the Outbox |

## What existed and what was built

The recon the brief asked for, against the upstream code:

| Stage | Before Sendwell | Built for Sendwell |
|---|---|---|
| Train (ICP) | Partial: free-text product description and ICP notes read by AI prompts | Structured profile, "Draft from site", synced into the fields AI prompts read (`internal/app/icp`) |
| Signals | Partial: platform and site labels (`detectSite`) | Signal catalog, catalog size and prices from Shopify, hiring pages, reviews, Ad Library, detected technologies (`internal/pkg/techdetect`), fit score (`internal/pkg/buyingsignals`, `leadfinder/sendwell_signals.go`) |
| Discover | Exists: OSM, Google Places, Foursquare, Outscraper with cost shown | Google Maps and SearXNG sidecars (`leadfinder/sendwell_sidecars.go`) |
| Profile | Exists: site crawl with robots.txt, people extraction | Page text kept for signals and the ICP learner; "acquisitie" notices suppress the domain |
| Enrich | Exists: people, email patterns | People-per-company from the profile; optional KvK legal form (`leadfinder/sendwell_kvk.go`) |
| Verify | Exists: in-house verifier, guessed addresses | Four labels on every contact (`email_confidence`); guesses and invalid addresses are never sent |
| Write | Exists: AI blocks, write-ahead, per-lead edits | Profile and signals reach AI blocks through the contact and voice context |
| Outbox | Partial: per-campaign review of first emails, inbox agent drafts | Approval on by default, Outbox page, pre-send check, workspace and instance pause (`internal/pkg/presend`, migration 000426) |
| Provenance | Partial: contact source "lead_finder" | Source page, date found, generic or personal, confidence and signals on every contact |
| Output | Exists: CSV, XLSX, JSON export | Sequencer preset, push to Supabase |

## Searching

The lead finder's left side is the search. At its top, **Describe your leads**
takes the list in plain words and fills everything below (type, places or
country, hiring, company filters, decision makers) through the instance's AI
provider (`POST /leads/plan`); nothing runs until **Find leads**.

- **Type of company.** A category, or words such as "vegan bakery".
- **Location.** One or more cities, towns or regions, each searched within its
  own outline. No map is needed. OpenStreetMap searches up to 2,500 km² at a
  time; a state or province picked from the list is searched inside its own
  boundary. When every public Overpass server is busy, a city, state or
  country search answers its first page (up to 50) from Nominatim instead.
- **Company filters.** Clay's Find Companies filters: employees (1-10 up to
  10K+), annual revenue (under $500K up to $1B+), company type, founded years
  and technologies used. Pick neighbouring bands for a wider range. Saved to the
  ideal customer profile. See [Company filters](#company-filters).
- **Decision makers.** Owners and founders, executives, managers, or title
  words, plus titles to leave out ("intern", "assistant") and how many people
  per company. Saved to the ideal customer profile.
- **Enrich the first 10 after the search** (on by default) reads the first 10
  companies' websites, finds those people and checks their addresses, as a
  sample, the way Clay does. The rest stay empty until you run them from the
  table: a cell, a column's empty rows, or a selection.

The map is optional: the page opens on the table, and Map or Split shows it,
where you can also draw an area to search.

**No source picker.** The finder chooses: with places, the best map source the
workspace has (Google Places, Outscraper or Foursquare when connected, else
OpenStreetMap); with no place, the company directory, else Wikidata and GLEIF
together; with **Only companies that are hiring** on, the job boards.

### Searching without a location

Location is optional, the way it is in Clay. Leave it empty and optionally pick
a country under **No place? Search**, and the finder searches companies by the
words typed (an industry, a kind of business, a word in the name), with the
company filters applied inside the search:

| Source | What it holds | Needs |
|---|---|---|
| Company directory | The open company dataset you load: name, website, industry, size range, founding year, city, country, LinkedIn page. Searched in your own database, so it is fast and free | `warmblyctl companies import` (below) |
| Wikidata | Companies by industry with websites, head counts and founding years; strongest on larger companies | Nothing (`LEAD_FINDER_WIKIDATA=off` turns it off) |
| GLEIF | The global register of legal entities: registered name, address, legal form and registration year, by a word in the name | Nothing (`LEAD_FINDER_GLEIF=off` turns it off) |
| Web search, Hiring companies | Also search without a place: by country, or everywhere | Their containers |

These leads have no map position. Reading their websites fills in the rest as
usual, and a lead from the directory keeps the directory's head count and
founding year as company facts (source "company database").

### Loading the company directory

People Data Labs publishes a free company dataset (millions of companies, CSV
or JSON, refreshed quarterly; its documentation says it may be used for any
purpose). Download it from peopledatalabs.com (it asks for an email and sends
a download link), then load it either way:

- **Admin panel, Configuration > Company data.** Paste the download link and
  press **Import from link**: the backend downloads and imports it in the
  background and the page follows its progress. Or upload a file (best for
  smaller files; the page stays busy until it finishes). This works on any
  host, Railway included, with no shell access. Needs the **Manage platform
  settings** admin permission.
- **Command line**, where you can run commands on the server:

```bash
docker compose -p warmbly exec backend warmblyctl companies import --file /data/blobs/free_company_dataset.csv.gz
```

Official registers load the same way, from their published bulk files, and
leave out companies that have closed, gone bankrupt or are winding up:

- **Norway, Enhetsregisteret** (NLOD): the link
  `https://data.brreg.no/enhetsregisteret/api/enheter/lastned/csv` gives every
  company with its website, head count, industry, town and founding date.
- **UK, Companies House** (OGL): the BasicCompanyData `.zip` from
  download.companieshouse.gov.uk, with SIC industry, post town and
  incorporation date (no websites).
- **France, SIRENE** (Licence Ouverte): the StockUniteLegale `.zip` from
  data.gouv.fr, with NAF activity, head count band and creation date.

A `.zip` is saved to a temporary file and its largest CSV read; each register
is detected from its header and stored as its own source (`brreg`,
`companies_house`, `sirene`) with its country filled in.

"Only this country" in the panel, or `--country NL`, loads one country only,
which keeps the table small. Any other
dataset with a `name` column works too (`website` or `domain`, `industry`,
`size` such as `11-50` or `10001+`, `founded`, `locality`, `region`, `country`,
`linkedin_url`); give it its own `--source`. Importing again updates rows in
place. The panel, or `warmblyctl companies status`, shows what is loaded.
Admin API: `GET /admin/company-directory` (what is loaded and the running or
last import), `POST /admin/company-directory/import` (`url`, `source`,
`country`, `limit`; runs in the background) and
`POST /admin/company-directory/upload` (multipart `file` and the same fields). The directory is
instance data shared by every workspace and is included in backups.

**Find leads** is pinned below the search panel, so it is always in view, with
a line saying what it will search ("Real estate agents · in Amsterdam · then
enrich the first 10"). It never sits disabled: when something is missing it
scrolls to that field, outlines it and says what to add. A place typed but not
picked from the suggestions is looked up when the search runs, and a title word
or technology typed without pressing Enter is kept when the field loses focus.

## Company filters

Clay filters a database it already holds. Sendwell finds companies on maps and
the web, where size and revenue are not listed, so it learns them when it reads
each site and then compares them with your filters:

| Fact | Sources, in order |
|---|---|
| Employees | KvK registered head count (`KVK_API_KEY`), Wikidata, the site (schema.org, "25 medewerkers", "team of 12"), at least the people named on the site |
| Annual revenue | Wikidata, otherwise an estimate of $60K to $250K a person from the head count |
| Company type | KvK legal form, Wikidata (stock listing, nonprofit, school, government), legal-form words on the site (B.V., GmbH, Ltd, Stichting, VOF, eenmanszaak) |
| Founded | KvK start date, Wikidata, the site ("opgericht in 1998", schema.org) |
| Technologies | The tech stack read from the site |

Each company is then **Match** or **Outside** (with why: "5 employees",
"founded 2021"). A company the ICP search found matches unless a fact it was
found to have rules it out; a fact a filter uses that could not be found leaves
it a match, and hovering it says which ("company size not found"), because most
small businesses publish no size or revenue. Outside companies get no people
search, which saves the cost of finding and verifying people nobody will write
to, and are hidden from the table until "Hide companies outside your ICP" is
turned off in Filters. Turn on "Only companies proven to match" to count a
company with a fact not found as outside too. Changing a filter re-checks every company already
read; a company read before facts were collected needs its website read again.

The revenue estimate is deliberately wide and says so in the grid. Wikidata
mostly knows larger companies; for small Dutch businesses the KvK head count is
the reliable source. Wikidata is asked with the company's domain only and can be
turned off with `LEAD_FINDER_WIKIDATA=off`.

## The leads table

Lead finder > List (and the lower half of Split) is a spreadsheet in the style
of Clay: one row per company, data columns, and enrichment columns that fill
cell by cell.

- **Enrichment columns.** Website read, ICP match, Company size, Annual
  revenue, Company type, Founded, Phone check, Social profiles, Buying signals, Tech stack, Fit score,
  Decision makers, Work email and Email verification. The company columns fill
  from the same website read. Each header shows how many
  of the loaded rows it has filled.
- **Cells.** An empty cell has **Run**; a running one shows a spinner; a filled
  one shows the value. "No result" (or why: no website, the site blocks
  readers, no email to check) means it ran and found nothing. **Failed, retry**
  runs that row again.
- **Columns.** A header's menu runs the column on its empty rows, on the first
  10 rows (a cheap test before a full run), on the selected rows, or again on
  failed rows; it also hides the column. **Columns** in the toolbar shows or
  hides any column, remembered per browser.
- **Add enrichment.** Lists every enrichment with its input, its sources and
  its cost per row. Work email is a waterfall: the website, then the company's
  address pattern, then web search, stopping at the first that answers.
  Email verification runs the built-in check (syntax, disposable domains, MX,
  SMTP mailbox probe, catch-all), with no paid service; on a server whose
  outbound port 25 is blocked it can only answer "Unknown".

Every run is a normal enrichment run, so it shows in the progress banner and
costs what the toolbar's enrich action costs.

## Ideal customer

Settings > Ideal customer. Type the profile, or enter your website and press
**Draft from site**: Sendwell reads the site (robots.txt respected) and asks the
configured AI provider (`AI_PROVIDER`, Ollama included) for a draft. Nothing is
saved until you press Save.

- **What you sell, who buys it.** Saved into the product description and ICP
  notes every AI feature already reads, so AI blocks, research and the inbox
  agent write from it.
- **Industries, regions, not a fit.** Feed the fit score.
- **Buying signals that count.** Pick the signals that matter to you.
- **People per company.** How many decision makers per company get an address
  worked out. Default 2, up to 10.
- **Decision makers to find first.** Roles (owner, executive, manager) or
  words in a title ("marketing", "inkoop"). People who match are worked out
  first; others fill any places left. Also set from the lead finder.
- **Copy limits.** Most words (default 160), most links (default 2) and
  banned phrases, used by the pre-send check.

## Buying signals and fit score

Reading a site (Lead finder > Find people and emails) now also records,
without any AI call:

| Signal | From |
|---|---|
| Shopify, WooCommerce, WordPress, site builder | The page and Sendwell's own technology rules |
| Large catalog (100+), small catalog (25 or fewer) | Shopify `/meta.json` |
| Low prices (under 30), high prices (150+) | Shopify `/products.json`, typical price |
| Hiring | A jobs or vacatures page linked from the site |
| No online booking | No booking tool on the site |
| Few reviews | Fewer than 5 reviews on the map listing |
| Outdated site | Old copyright year, no HTTPS or not mobile friendly |
| No analytics | No analytics or ad pixel |
| Running ads | Meta Ad Library, when `META_AD_LIBRARY_TOKEN` is set |
| Recent news | A post in the last 90 days on the company's own RSS or Atom feed |
| Raised funding | A funding round announced in that feed in the last year |

The **fit score** (0 to 100) adds up to 30 for an industry match, 20 for a
region match and 50 for the share of your chosen signals the company shows. A
"not a fit" match scores 0. With nothing filled in, a company scores a neutral 50.

Signals and the score show in the lead drawer and travel to contacts as custom
fields (`buying_signals`, `fit_score`, `catalog_size`, `price_range`,
`hiring`, `legal_form`), usable in templates, segments and AI blocks.

## Discovery sources

| Source | Cost | Needs |
|---|---|---|
| OpenStreetMap | Free | Nothing |
| Google Places, Foursquare, Outscraper | Per page, shown before the search | A key |
| Google Maps (sidecar) | Free | `LEAD_FINDER_GMAPS_SIDECAR_URL`, a [google-maps-scraper](https://github.com/gosom/google-maps-scraper) container in web mode |
| Web search (SearXNG) | Free | `LEAD_FINDER_SEARXNG_URL`, a SearXNG container with the json format on |
| Hiring companies | Free | `LEAD_FINDER_JOBS_URL`, a [jobspy-api](https://github.com/rainmanjam/jobspy-api) container (JobSpy behind a REST API) |

The Google Maps sidecar scrapes Google Maps, which may break Google's terms of
service; whether to run it is your decision. `LEAD_FINDER_GMAPS_DEPTH` (default
5, about 100 places) sets how far each search scrolls.

**Hiring companies.** Type a job title or skill ("marketing manager") and a
place: the jobspy-api container searches LinkedIn, Indeed, Glassdoor and Google
Jobs (`LEAD_FINDER_JOBS_SITES`) for postings from the last two weeks
(`LEAD_FINDER_JOBS_HOURS_OLD`), and each company becomes one lead naming what it
hires for, with its own website when a posting gives it, its LinkedIn page, its
industry and any email in a posting. The country comes from the place you
searched. These leads count as hiring in the buying signals. Job boards forbid
scraping in their terms; whether to run it is your decision. A scrape takes a minute or more:
the first search starts it and **Load more** fetches the results once it is
done. Web search results have no map position, so they are placed at the
centre of the area you searched.

**Not built: Common Crawl CDX as a search.** The CDX index lists captures in
URL order and cannot search by keyword, so finding, say, Dutch bakeries means
scanning every .nl capture, far too slow for a search. The Google Maps sidecar
and web search cover the same need. Common Crawl is still used per domain:
theHarvester's `commoncrawl` source reads it when that container is set up.

## Decision makers and verification

People per company follows your profile. Every contact from the lead finder
carries `email_confidence`:

| Label | Meaning | Sent? |
|---|---|---|
| verified | A check confirmed the mailbox | Yes |
| risky | Published or accepted but not provable (catch-all, unknown) | Yes, if the campaign allows risky |
| guess | Worked out from the domain's pattern, not confirmed | No, until a check proves it |
| invalid | Failed verification | No |

With `KVK_API_KEY` set (a paid KvK API), Dutch companies get their legal form,
registered head count and start date from the Handelsregister, so an eenmanszaak or VOF is never cold-emailed. Company
officers are not available through the KvK APIs and are not fetched.

## AI columns

The in-app version of ScrapeGraphAI's "describe what you want" extraction, run
by the instance's own AI provider (`AI_PROVIDER`; a local Ollama model is free).
**AI column** in the leads table asks a question of every company, such as "Do
they sell to other businesses?" or "How many locations do they have?", answered
as short text, yes or no, or a number, from the company's listing and the text
of its website. "Unknown" means the facts do not say. Up to 10 per workspace,
saved on the ideal customer profile (`workspace_icp.ai_columns`, migration
`000434`); answers are kept on each lead and survive a later website read.
A column runs on the first 10 rows when added, and from its header on empty,
selected, failed or all rows, 25 at a time. AI usage is billed like other AI
work on a metered instance.

Not built: a ScrapeGraphAI or Botasaurus container. ScrapeGraphAI's extraction
is what AI columns do with the provider Sendwell already has; Botasaurus is a
framework for writing scrapers, and the filters it is known for (minimum
reviews, category, has website) are already in Filters. The omkarcloud Google
Maps scraper now charges per search beyond 200 a month, so the free gosom
sidecar stays the Google Maps source. linkedin-leads-discover needs a paid
LinkdAPI key, so it is not built either.

## Facebook and Instagram

Everything here goes through Meta's official APIs, is off until configured, and
asks at most once a second. It reads business pages and business profiles only:
never personal profiles, group members or private data.

- **Ads running.** With `META_AD_LIBRARY_TOKEN`, the Ad Library API says whether
  a company has ads live.
- **Facebook page.** With `META_PAGES_TOKEN` (a token from a Meta app with Page
  Public Metadata Access), the company's public page gives its email, phone,
  website, category and followers. A listing with no website but a Facebook
  page gets its website from there, and the site is then read as usual.
- **Instagram business profile.** With `INSTAGRAM_ACCESS_TOKEN` and
  `INSTAGRAM_BUSINESS_ACCOUNT_ID` (your own Instagram business account),
  Business Discovery returns the profile's bio, website, followers and post
  count. An email in the bio is picked up. Personal accounts are not visible to
  Business Discovery and are skipped.

Pages and profiles are found from the links on the company's website or
listing; Sendwell does not search Facebook or Instagram by name. The **Social
profiles** column and the lead drawer show what was read, and addresses found
there are labelled "Facebook" or "Instagram".

Not built, on purpose: scraping Facebook or Instagram pages without an API (both
forbid it in robots.txt and their terms), exporting group members, and Sherlock
or Maigret username searches, which find individuals' personal accounts rather
than businesses.

## Dutch websites

The website reader follows Dutch about and team pages ("over ons", "ons team",
"wie zijn wij", "medewerkers") as well as English, German, French, Italian and
Spanish ones, and recognises Dutch titles: eigenaar, mede-eigenaar, oprichter,
vennoot and directeur-eigenaar as owners, algemeen directeur and DGA as
executives, bedrijfsleider, teamleider, afdelingshoofd and filiaalmanager as
managers.

## Phone check

Every number a lead has is parsed offline with libphonenumber, the same rules
PhoneInfoga's local scan uses, with no network call: valid or not, the number in
international format (+31612345678), its country, and its line type (mobile,
landline, VoIP, toll-free, premium). Mobile numbers are the ones WhatsApp can
reach. The **Phone check** column shows it, and contacts get `phone_e164` and
`phone_type` custom fields.

## Built-in, keyless lookups

Every column fills on an instance with no keys and no extra services. When a
lead has no website, it is looked for in this order, and each candidate is read
and kept only when the page names the business:

1. The company's name: Clearbit's free autocomplete and Wikidata's official
   websites.
2. Web search: the configured search, else a built-in search over DuckDuckGo's
   and Mojeek's result pages (the engines the MIT-licensed ddgs metasearch
   library reads without a key). An engine that challenges is left alone for
   ten minutes and the other is used. Quotes are dropped before asking (these
   engines challenge or find nothing for a quoted phrase), and an engine whose
   results share no word with the question (a soft block that answers with
   popular pages) is skipped like one that refused.
3. Domains built from the name.

The same search finds addresses at the domain ("@domain") and, for a lead with
no number, a phone number in a result that names the business. It also fills
what the website left out:

- **Decision makers**, the way CrossLinked (GPL-3.0; the technique, not its
  code) does it: public LinkedIn profile results for the company
  (`site:linkedin.com/in "Company"`), read from their titles ("Jan de Vries -
  Eigenaar - Kasteel Oudaen"), with no LinkedIn login, plus results that put a
  role next to a name ("eigenaar Henk van den Berg"). Their addresses are then
  worked out from the domain's pattern like any other person's.
- **Company size, founded and type** from results that name the company: its
  LinkedIn page ("11-50 employees"), "opgericht in 2009", and registers that
  give the legal form ("Besloten Vennootschap", "Eenmanszaak"). Revenue is then
  estimated from the size. These show "web search" as their source. Every phone
number is checked offline as soon as the lead has one, so the Phone check
column fills without a website read. `LEAD_FINDER_KEYLESS=off` turns these
lookups off.

## Email sources, in order

The **Work email** waterfall tries, stopping at the first that answers:

1. Addresses published on the website.
2. The Facebook page and the Instagram bio, when configured.
3. Each decision maker's address from the domain's pattern, checked by SMTP.
4. Web search for "@domain" (SearXNG or the configured search).
5. theHarvester, when `LEAD_FINDER_HARVESTER_URL` points at a theHarvester
   container. Only its passive sources that need no key are used, and only
   addresses under the company's own domain are kept.
6. On Microsoft 365 domains, where the mail server accepts any address so SMTP
   cannot tell, the OneDrive check (`LEAD_FINDER_M365_CHECK=on`, off by
   default). A worked-out address whose OneDrive exists is marked verified. It
   asks Microsoft's public SharePoint host, the way email-sleuth does; leave it
   off if you would rather not.

### Running theHarvester

theHarvester is GPL-2.0, so it runs as its own unmodified container that
Sendwell calls over HTTP. It publishes no prebuilt image: clone
[laramies/theHarvester](https://github.com/laramies/theHarvester), create its
API key file, and `docker compose up --build -d` as its README describes. Put
the container on Sendwell's Docker network (or reach it on the host), then set
`LEAD_FINDER_HARVESTER_URL` (its internal port is 8000) and
`LEAD_FINDER_HARVESTER_API_KEY`. A run takes up to a minute, so it only runs for
companies where nothing earlier found an address.

## LinkedIn people at a company

The lead drawer's **People on LinkedIn** opens the LinkedIn finder searching for
that company's name, with your connected LinkedIn account and the filters
LinkedIn offers (title, seniority, function, location). This is what StaffSpy
does, through the account you connected rather than a scraper. **Paste a search
URL** in the LinkedIn finder runs a Sales Navigator or Recruiter search exactly
as you built it on LinkedIn, which is what ArthurVerrez's tools do.

## Outbox and the pre-send check

- **Approval by default.** New campaigns start in approval mode: each lead's
  emails, written out in full, wait in the campaign's Review tab until a member
  approves them. Switch this off for the workspace in the Outbox. Turning a
  campaign's review off is its **Autopilot**.
- **Outbox page.** Every campaign with leads waiting, how many the pre-send
  check held, and the AI reply drafts waiting in the inbox.
- **Pause.** "Pause all sending" in the Outbox stops campaign sending for the
  workspace; the admin panel's overview has the same switch for the whole
  instance. Campaigns stay active and continue when resumed.
- **Pre-send check.** Every email is checked as it is about to go out:
  - a merge tag or AI block that did not fill
  - a banned phrase
  - more words or links than your limits allow
  - a link to a domain you do not own (your mailbox domains, website, privacy
    page and tracking domain)
  - an undeliverable or guessed address
  - a missing sender footer

  An email that fails is not sent: the lead goes back to the Review tab with
  the reasons, where you can edit that lead's copy and approve it again. The
  same findings show on each step in the Review tab before you approve.

## Provenance

Every contact from the lead finder records where it came from: `source` (the
page the address was found on), `found_at`, `data_provider`, `email_kind`
(generic or personal) and `email_confidence`. The data-source line in each
email and the contact's audit trail read these.

## Output

- **Export > Sequencer** sets one row per person with the columns other
  sequencers import (email, names, title, company, website, fit, signals,
  confidence, source).
- **Push to Supabase** (selection bar, More) upserts the selected leads and
  their people into a Supabase table, on email, in the shape the Supabase lead
  sync reads. Guessed and invalid addresses stay out. The table needs a unique
  constraint on `email`.

## Settings

| Variable | What it does |
|---|---|
| `LEAD_FINDER_GMAPS_SIDECAR_URL` | Turns on the Google Maps sidecar source |
| `LEAD_FINDER_SEARXNG_URL` | Turns on the web search source |
| `META_AD_LIBRARY_TOKEN` | Turns on the ads-running signal |
| `KVK_API_KEY` | Turns on the KvK legal form, head count and start date |
| `LEAD_FINDER_WIKIDATA` | `off` stops company facts being looked up on Wikidata |
| `META_PAGES_TOKEN` | Turns on Facebook page reading (Graph API, Page Public Metadata Access) |
| `INSTAGRAM_ACCESS_TOKEN`, `INSTAGRAM_BUSINESS_ACCOUNT_ID` | Turn on Instagram business profile reading (Business Discovery) |
| `LEAD_FINDER_HARVESTER_URL`, `LEAD_FINDER_HARVESTER_API_KEY` | Turn on theHarvester in the email waterfall |
| `LEAD_FINDER_M365_CHECK` | `on` turns on the Microsoft 365 OneDrive address check |

## Import your own list

**Import list** in the lead finder's header (`POST /leads/import`) turns a list
the workspace already has into leads: pasted CSV with a header row, one website,
email or company per line, or a CSV file, up to 2,000 rows. Rows are stored
under the `import` provider and one saved search, deduplicated by domain (or by
name, town and country without one), placed on the map by town, and enriched
straight away unless turned off. This is Clay's "bring your own table" step.

## Open roles and DNS tech

Reading a site also follows a careers link to a Greenhouse, Lever, Ashby,
Workable, Recruitee or SmartRecruiters board and lists the open roles from
that board's public, keyless API (`site.open_roles`, `site.job_board`), which
sets the hiring signal with evidence. The domain's MX and TXT records add tech
the markup cannot show (`internal/pkg/techdetect/dns.go`): the mailbox provider
(Google Workspace, Microsoft 365, Zoho), and the services in its SPF record or
verified on it (HubSpot, Salesforce, Zendesk, Mailchimp, SendGrid, Atlassian
and others), including for sites that block readers.

## Formula columns, conditions and scheduled refresh

- **Formula columns** sit with the AI columns (`ai_columns` entries with
  `kind: "formula"` and a `formula`), so they need no storage of their own and
  travel with the workspace. They are evaluated in the dashboard by a small
  parser in `web/src/sendwell/leads/formula.ts` (no `eval`): fields such as
  `fit`, `employees`, `tech`, `signals`, `open_roles`, `has_email`,
  operators, `if`, `contains`, `concat` and the rest, and `ai("Column")` for
  an AI column's answer.
- **Only run if** (`run_if` on an AI column) uses the same language; the grid
  sends only rows where it is true and shows the rest as skipped.
- **Scheduled refresh** (migration `000438`, `lead_searches.refresh_interval`
  and `next_refresh_at`): `PATCH /leads/searches/:id` with `refresh` set to
  `daily`, `weekly`, `monthly` or `off`. A backend loop
  (`lead_search_refresh`, every 15 minutes) claims due searches with `FOR
  UPDATE SKIP LOCKED`, re-runs their first page, enriches up to 50 new leads
  and notifies the search's creator under Team activity.
- **News** comes from the company's own feed only (`site.news`); GDELT was
  tried and refuses automated callers too often to rely on.
