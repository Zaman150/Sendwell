# Changes in Sendwell

Sendwell is a modified fork of Warmbly (Apache-2.0). This file lists every
significant change made in the fork, newest first. Upstream's own history is in
git.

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
