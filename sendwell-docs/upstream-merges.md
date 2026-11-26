# Upstream merges

Sendwell tracks `warmbly/warmbly` as the `upstream` remote. Merge it on a
branch, never straight into `main`.

```bash
git fetch upstream
git switch -c merge/upstream-YYYY-MM-DD main
git merge upstream/main
```

## Resolving conflicts

Most conflicts are on lines the rebrand rewrote. For those, take upstream's
side and let the script redo the rebrand:

```bash
git checkout --theirs path/to/file
scripts/sendwell/rebrand.sh
```

Files we own are named `sendwell*` or live in a `sendwell/` folder. The script
never touches them, and upstream has no copy of them, so they do not conflict.
A small number of upstream files carry a deliberate one-line hook into our
code; keep our side of those:

- `web/src/components/svg.tsx` (the `Logo` export)
- `admin/src/components/Logo.tsx`
- Warmbly Cloud hidden: `web/src/hooks/useCloudPool.ts`, `web/src/components/app/emails/domains/cloudServing.ts`, `web/src/components/app/emails/WarmupCoverageNotice.tsx`, `web/src/app/app/settings/sending/page.tsx` (two descriptions)
- Product tour off: `web/src/components/app/tour/ProductTour.tsx`, `ProductTourHost.tsx`, `web/src/components/layout/UserNav.tsx`
- Help links: `web/src/lib/helpLink.ts`
- App-name guard: `internal/app/oauth/naming.go`, `web/src/lib/displayName.ts`
- `internal/app/sendingdomain/reach.go` (tracking header names)
- `internal/pkg/mailcause/classify.go` (matches the Sendwell and Warmbly wording)
- `internal/app/auth/initial_password.go` keeps the iOS app's `Warmbly/` user agent
- `internal/notify/templates/base.go` (email mark)
- `internal/tasks/links.go` (UTM source)

## Before you push

```bash
scripts/sendwell/rebrand.sh --check
go test ./internal/sendwell/
make fmt && make lint
```

`go test ./internal/sendwell/` fails if any visible text still says Warmbly or
if a recipient-facing surface names it.

## Design hooks (Phase 3)

Upstream files with a small Sendwell hook into `web/src/sendwell/` or
`internal/pkg/tmplvars/sendwell_fallback.go`:

- `web/src/global.css` (imports `sendwell/theme.css`), `web/index.html` (`data-accent`), `web/src/lib/portalTheme.ts` (keeps the accent on)
- `web/src/components/layout/AppShell.tsx`, `AppNav.tsx`, `AppHeader.tsx`, `OrgSwitcher.tsx` (the sidebar)
- `web/src/router.tsx` and `routeLoaders.ts` (the Dashboard route)
- `web/src/app/app/emails/page.tsx` (cards view), `web/src/components/app/unibox/ScopeRail.tsx` (shortcut legend)
- `web/src/app/app/campaigns/[id]/steps/page.tsx` and `layout.tsx` (Sequence tab)
- `web/src/hooks/useHeaderBreadcrumbs.ts` (Mailboxes, Sequence)
- `internal/pkg/tmplvars/normalize.go` (expands `{{field|fallback}}` at each entry point)
