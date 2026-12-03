# Licences

What Sendwell adds to upstream Warmbly, or runs beside it, and under which
licence. The rule: only MIT, Apache-2.0, BSD, ISC or Unlicense code is linked
into Sendwell or vendored into this repository. AGPL or GPL software runs only
as a separate, unmodified container that Sendwell talks to over HTTP.

Upstream's own dependencies are listed in its `go.mod`, the `package.json`
files and its Dockerfiles; this table covers what Sendwell changed.

## Linked or vendored

| Component | Licence | How Sendwell uses it | Status |
|---|---|---|---|
| Warmbly (the fork's base) | Apache-2.0 | Modified fork; `LICENSE` and `NOTICE` kept, changes in `CHANGES.md` | OK |
| Lead technology detection (`internal/pkg/techdetect`) | Sendwell's own | 53 rules written for this fork | OK. Replaced wappalyzergo, whose embedded fingerprint data is GPL-3.0 |
| libphonenumber for Go (`github.com/nyaruka/phonenumbers`) | MIT | Linked; the lead finder's offline phone check | OK |
| `scripts/sendwell/*`, `deploy/sendwell/*`, `sendwell-integrations/*` | Sendwell's own | Written for this fork | OK |

## Separate containers and services

| Component | Licence | How it runs | Status |
|---|---|---|---|
| PostgreSQL 16 | PostgreSQL License (permissive, BSD-style) | Bundled container | OK |
| Valkey 9.2 | BSD-3-Clause | Bundled container in place of Redis, set by `deploy/sendwell/install.sh` | OK |
| Redis 7.4 (`redis:7-alpine`) | RSALv2 or SSPLv1 | Only in upstream's `docker-compose.yml` for local development; not in a Sendwell deployment | Development only |
| NATS | Apache-2.0 | Bundled container | OK |
| Caddy | Apache-2.0 | Bundled container (HTTPS) | OK |
| Ollama | MIT | Optional sidecar | OK |
| Rspamd | Apache-2.0 | Optional sidecar | OK |
| SearXNG | AGPL-3.0 | Optional sidecar, unmodified, over HTTP | OK under the rule |
| jobspy-api (`rainmanjam/jobspy-api`, wrapping JobSpy) | MIT | Optional container, over HTTP | OK |
| People Data Labs free company dataset | PDL's terms ("may be used for any purpose"; Kaggle mirrors list CC0) | Optional data an operator downloads and loads with `warmblyctl companies import`; not shipped | Check PDL's current terms before loading |
| Enhetsregisteret (Norway) | NLOD 2.0 | Optional bulk file an operator loads; not shipped | OK, attribute Brønnøysundregistrene |
| Companies House BasicCompanyData (UK) | Open Government Licence v3.0 | Optional bulk file an operator loads; not shipped | OK, attribute Companies House |
| SIRENE StockUniteLegale (France) | Licence Ouverte 2.0 | Optional bulk file an operator loads; not shipped | OK, attribute INSEE |
| GLEIF LEI data | CC0 | Queried over GLEIF's public API, no key | OK |
| theHarvester | GPL-2.0 | Optional container you build from its repo, unmodified, over HTTP | OK under the rule |
| gosom/google-maps-scraper | MIT | Optional sidecar | Licence OK; scraping Google Maps may break Google's terms |
| n8n | Sustainable Use License | Not shipped; the flows are examples you import | Not a dependency |
| MCPHost | MIT | Used only to test the MCP server; not shipped | Not a dependency |

## AI models

A model is downloaded data, not code, but its licence decides whether a
business may use it.

| Model | Licence | Commercial use |
|---|---|---|
| `qwen3:4b-instruct` (recommended), `granite3.3:2b`, `qwen2.5:1.5b`, `qwen2.5:7b` | Apache-2.0 | Yes |
| `phi4-mini` | MIT | Yes |
| `llama3.1` (the code default) | Llama 3.1 Community License | Yes, under its conditions (attribution, acceptable use) |
| `qwen2.5:3b` | Qwen Research License | **No.** Do not use it |
