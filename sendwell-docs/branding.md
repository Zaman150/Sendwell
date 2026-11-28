# Branding

## Product name

The name comes from `EMAIL_BRAND_NAME` and defaults to `Sendwell`. It is used
in system emails (login codes, invitations, resets), on the sign-in screen and
in shared report cards. The sender name of platform mail is `EMAIL_NAME`, also
`Sendwell` by default.

Text written into the code (dashboard copy, API messages, Slack and CRM labels)
is rewritten by `scripts/sendwell/rebrand.sh`. See
[Upstream merges](upstream-merges.md).

## Logo and icons

| Where | File |
|-------|------|
| Dashboard mark | `web/src/sendwell/SendwellLogo.tsx` |
| Operator panel mark | `admin/src/sendwell/SendwellLogo.tsx` |
| System email header | `internal/notify/templates/base.go` |
| Favicons and app icons | `web/public/`, `admin/public/` |

The current mark is a placeholder drawn from the Sendwell UI design (a white
paper plane on an orange tile). Replace these files when the final logo is
ready.

## Colours

Every colour is a token in `web/src/sendwell/theme.css`, for light and dark
mode, taken from the Sendwell UI design: accent `#F26A1B` (white text on it, as
the design draws buttons), link and label orange `#B4480C`, ink and sidebar
`#161412`, page `#F6F4F1`, borders `#E8E4DF` and success `#1A7A43`. Replace the
values there if the brand hex codes change.

## What a workspace can brand itself

Unsubscribe pages show the sending workspace's own name and accent, never
Sendwell's. Agencies can brand their client portal under Agency > Branding.

## Warmbly Cloud

Upstream offers a hosted warmup pool, mailbox store and sign-in relay called
Warmbly Cloud. Sendwell never links to it, so those screens are hidden
(`UPSTREAM_CLOUD_ENABLED` in `web/src/sendwell/brand.ts`).
