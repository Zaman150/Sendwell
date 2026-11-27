# Deploy on one VPS

Sendwell runs on a single Linux server with Docker Compose. Images are built
from this repository and pushed to your own registry. Caddy gives every
hostname HTTPS, a nightly job writes backup bundles, and updates run through
one script. Nothing updates itself.

The scripts live in `deploy/sendwell/`:

| Script | Runs on | What it does |
|---|---|---|
| `build-images.sh` | Your build machine | Builds the ten images and pushes them to your registry |
| `install.sh` | The VPS | Installs or reconfigures Sendwell, with HTTPS, backups, log rotation and sidecars |
| `restore-test.sh` | The VPS | Restores the newest backup into a throwaway database and checks it |
| `update.sh` | Both | Merges upstream on a branch and checks it, builds, then deploys with a backup first |

They wrap the bundled self-host installer (`site/public/install.sh`), so every
option that installer has still works.

## What you need

- A VPS with 4 vCPUs, 8 GB of memory and 80 GB of disk, running Ubuntu 24.04
  or Debian 12. Add 4 GB of memory if you run the local AI sidecar.
- Docker Engine with the compose plugin on the VPS.
- A registry you can push to, for example GitHub Container Registry.
- A domain. With `--host sendwell.example.com` these names must point at the
  VPS (A records) before HTTPS can work: `app.`, `api.`, `admin.`, `ws.`,
  `track.`, `forms.` and `portal.` in front of it.
- Firewall: inbound 80 and 443. Outbound 25 is needed only for the address
  checker's mailbox probe; many hosts block it, and the health page says so.

Use a separate registered domain for tracking links if you can (for example
`t.kindwell-mail.nl` instead of `track.sendwell.example.com`). Campaign links
and unsubscribe pages carry that host, so a blocklisting of it never reaches
your main domain. Pass it with `--tracking-domain` and point its A record at
the VPS; Caddy obtains its certificate on first use.

## 1. Build and push the images

On your build machine, from a clean checkout of the commit you want to run:

```bash
docker login ghcr.io
deploy/sendwell/build-images.sh --prefix ghcr.io/kindwell/sendwell --platform linux/amd64 --push
```

It prints the tag, `sendwell-<commit>`. Use `--platform linux/arm64` for an
ARM server. The first build downloads several gigabytes of base images.

Make the packages private in your registry, and on the VPS run `docker login`
with a token that can only read them.

## 2. Install

On the VPS, with a checkout of the same commit:

```bash
sudo deploy/sendwell/install.sh \
  --host sendwell.example.com \
  --email ops@example.com \
  --prefix ghcr.io/kindwell/sendwell \
  --tag sendwell-0cc0896c849f \
  --tracking-domain t.example-mail.nl \
  --sidecars ollama,rspamd --ai-model qwen3:4b-instruct \
  --smtp-host smtp.example.com --smtp-user sendwell@example.com --smtp-from noreply@example.com
```

Set `SENDWELL_SMTP_PASSWORD` in the environment first; it is never taken from
the command line. Without SMTP, platform mail (login codes, invitations) is
written to the backend log instead of sent.

It installs into `/opt/sendwell`, runs Valkey (BSD-3) as the cache in place of
Redis, schedules a backup every night into
`/var/backups/sendwell` keeping 14, turns the update check off, and starts
everything. Every option has a `SENDWELL_*` variable, so it runs unattended
from cloud-init or Ansible. `--dry-run` prints what it would write.

Run it again with different options to reconfigure. It keeps the existing
`.env`, never regenerates a secret and never moves data. On an install that
already ran Redis, Valkey starts on a fresh volume because it cannot read a
Redis 7.4 dump; Redis only held caches and rate-limit windows, which rebuild on
their own, and the old volume can be deleted.

### First sign-in

Print a single-use setup link and open it:

```bash
cd /opt/sendwell && docker compose exec backend warmblyctl setup-link
```

Set your password there and you are the instance owner. Then turn on a second
factor; the admin panel requires one. `docker compose exec backend warmblyctl
status` shows the instance and runs every health check from the command line.

### AI

AI features need a model. Either add the `ollama` sidecar with `--ai-model`, or
set `AI_PROVIDER` and `AI_API_KEY` for a hosted model in `.env`. With neither,
the health page warns that Ollama is not answering. The Ollama image is about
6 GB, and a model adds 1.5 to 5 GB. On a CPU-only server a draft can take a
minute or more, so Sendwell waits up to five minutes for a local model and
switches its reasoning off. See [Local AI](local-ai.md) for which models you
may use commercially and how fast they are.

### Secrets

`/opt/sendwell/.env` holds every secret, generated on the first run. Two of
them, `CREDENTIALS_ENCRYPTION_KEY` and `KMS_LOCAL_MASTER_KEY`, seal every
mailbox password. Losing them loses every connected mailbox, and a backup
cannot be restored without them. The installer also writes them to
`/opt/sendwell/keys-backup.txt` (mode 0600). Copy that file to a password
manager or another machine, then delete it from the VPS.

Never commit `.env`, and never paste it into a ticket or a chat.

### Connecting Google and Microsoft mailboxes

A self-hosted instance signs mailboxes in through its own OAuth apps. Register
one with Google and one with Microsoft and set `BOX_GOOGLE_CLIENT_ID`,
`BOX_GOOGLE_CLIENT_SECRET`, `BOX_OUTLOOK_CLIENT_ID` and
`BOX_OUTLOOK_CLIENT_SECRET` in `.env`, then `docker compose up -d`. SMTP and
IMAP mailboxes need nothing extra.

## 3. Backups and a tested restore

Every night `backup.sh` writes one bundle: the database, the stored mail
bodies and attachments, and the encryption keys. Run it by hand any time:

```bash
/opt/sendwell/backup.sh
```

A backup that only lives on the server it backs up is not a backup. Copy
`/var/backups/sendwell` off the server every day, for example with `rclone` or
`rsync` from a cron job, or run `install.sh` with
`WARMBLY_BACKUP_S3=s3://bucket/path` set and the AWS CLI installed, so each
bundle is copied there as it is written.

Prove the bundles restore:

```bash
deploy/sendwell/restore-test.sh --dir /opt/sendwell
```

It starts a throwaway Postgres next to the stack, restores the newest bundle
into it with the backend's own `warmblyctl`, compares the organizations, users
and mailboxes with the bundle's manifest, and removes it again. The live
database is never touched. Each result is appended to
`/opt/sendwell/restore-test.log`. Run it after the first backup and then
monthly.

To restore for real, on this server or a new one with the same keys in `.env`:

```bash
cd /opt/sendwell
docker compose cp /var/backups/sendwell/warmbly-YYYYMMDD-HHMMSS.tar.gz backend:/data/blobs/restore.tar.gz
docker compose exec backend warmblyctl restore --file /data/blobs/restore.tar.gz
docker compose restart
```

## 4. Logs

Every container logs to Docker's json-file driver with rotation at 20 MB,
keeping five files, so logs cannot fill the disk. Read them with:

```bash
cd /opt/sendwell
docker compose logs -f backend worker
docker compose logs --since 1h caddy
```

## 5. Updates

Upstream (`warmbly/warmbly`) is merged on a branch, checked, built and then
deployed. Never straight into `main`, and never on the VPS.

On the build machine:

```bash
deploy/sendwell/update.sh merge
```

It fetches upstream, creates `merge/upstream-<date>-<commit>`, merges, reapplies
the rebrand, and runs every check: the rebrand check, gofmt, the migration
check, golangci-lint, the Go tests, and the web and admin typecheck, lint and
tests. On a conflict it stops; resolve it as in
[Upstream merges](upstream-merges.md), commit, and run
`deploy/sendwell/update.sh check`. Review the branch, merge it into `main`, push,
then:

```bash
deploy/sendwell/update.sh build --prefix ghcr.io/kindwell/sendwell --platform linux/amd64
```

On the VPS:

```bash
deploy/sendwell/update.sh deploy --tag sendwell-<new commit> --dir /opt/sendwell
```

It takes a backup, switches the tag, pulls, restarts and waits for the backend
to report healthy. If the pull fails nothing restarts.

### Rolling back

Run `deploy` again with the previous tag. Migrations only go forward, so if the
new release changed the schema and the old one cannot run on it, restore the
backup the update took before it switched.

## Health checks

The admin panel's Setup and health page runs these on every load, with the exact fix in
each finding:

| Check | What it catches |
|---|---|
| Outbound port 25 is blocked | The address checker cannot reach mail servers; addresses stay unverified |
| The tracking domain did not answer | Opens and clicks are not recorded |
| The tracking domain has no working HTTPS | It answers over http only, so every pixel, click and unsubscribe link in campaign mail fails |
| API_PUBLIC_URL is not set, not https, private, unresolvable or not answering | Unsubscribe links, mailbox sign-in and webhook checks break |
| No worker has sent a heartbeat | Nothing sends or syncs |
| Campaign sends are failing | 10% or more of the last 24 hours' sends failed (an error at 50%) |
| Rspamd is not answering | The public spam-score tool cannot score |
| Ollama is not answering, or the AI model is not pulled | AI tagging, drafts and the assistant fail |

The server cannot look at itself from the internet, so the API check confirms
https, a public address, DNS and an answer from this server. Test the address
from another network too.

## Sidecars

Each optional service is a compose profile in
`/opt/sendwell/docker-compose.override.yml`, switched on with `--sidecars` or
`COMPOSE_PROFILES` in `.env`:

| Profile | Service | Licence | Sets |
|---|---|---|---|
| `ollama` | Local AI; pulls `AI_MODEL` on start (`--ai-model` is required, see [Local AI](local-ai.md) for models you may use commercially) | MIT | `AI_BASE_URL`, `AI_MODEL` |
| `rspamd` | Spam scores for the public tools | Apache-2.0 | `RSPAMD_URL` |
| `searxng` | Web search for research and the lead finder | AGPL-3.0, run unmodified as its own container | `SEARCH_SEARXNG_URL`, `LEAD_FINDER_SEARXNG_URL`, `SEARXNG_SECRET` |
| `gmaps` | Google Maps lead source (gosom/google-maps-scraper) | MIT | `LEAD_FINDER_GMAPS_SIDECAR_URL` |

The Google Maps source scrapes Google Maps, which may break Google's terms of
service; whether to run it is your decision. The images are pinned; change one
with `SENDWELL_OLLAMA_IMAGE`, `SENDWELL_RSPAMD_IMAGE`, `SENDWELL_SEARXNG_IMAGE` or
`SENDWELL_GMAPS_IMAGE` in `.env`.

To add one later:

```bash
sudo deploy/sendwell/install.sh <same options> --sidecars ollama,rspamd,searxng
```

## n8n

Ready flows are in `sendwell-integrations/n8n/`. Import one in n8n
(Workflows, Import from file), activate it, and set the variables it names on
the n8n instance. The flows read them with `$env`, so set
`N8N_BLOCK_ENV_ACCESS_IN_NODE=false`. The two reply flows check Sendwell's
signature in a Code node, which also needs `NODE_FUNCTION_ALLOW_BUILTIN=crypto`.
Tested on n8n 2.49.

| Flow | What it does | Needs |
|---|---|---|
| `trigger-supabase-sync.json` | Runs the Supabase lead import by hand or every hour | `SENDWELL_API_URL`, `SENDWELL_SUPABASE_SOURCE_ID`, an API key credential |
| `supabase-push-back.json` | Writes campaign events back to the lead rows | See [Supabase lead sync](supabase-sync.md) |
| `slack-replies.json` | Posts every human reply to Slack, with its intent; out-of-office and automated replies are skipped | `SLACK_WEBHOOK_URL`, `SENDWELL_APP_URL`, `SENDWELL_SLACK_WEBHOOK_SECRET` |
| `ghl-interested-replies.json` | Interested replies (agreed or scheduling) become a tagged HighLevel contact and an open opportunity | `GHL_TOKEN`, `GHL_LOCATION_ID`, `SENDWELL_GHL_WEBHOOK_SECRET`, optionally `GHL_PIPELINE_ID` and `GHL_STAGE_ID` |

For each reply flow, add its own webhook in Sendwell (Settings, Webhooks)
pointing at the flow's production URL (`/webhook/sendwell-replies` or
`/webhook/sendwell-ghl`) with the `campaign.reply_received` event, and put that
webhook's signing secret in the flow's own variable. Sendwell verifies the
address with a signed challenge, which the flow answers. To change a flow,
edit `generate.mjs` and run `node sendwell-integrations/n8n/generate.mjs
sendwell-integrations/n8n`. Sendwell's own HighLevel
integration (Settings, HighLevel) does the same as the HighLevel flow without
n8n; use one or the other, not both.

n8n itself is under the Sustainable Use License, not an open-source licence.
Sendwell does not ship or depend on it.

## Dashboards on Vercel (optional)

The dashboard and the admin panel are static apps and can be served from
Vercel instead of the VPS. Everything else (the API, workers, database, cache,
event bus, tracking, forms, portal and realtime) stays on the VPS; Vercel can
run none of them. `vercel.json` in the repository root defines the two Vercel
services:

| Service | Folder | Served on |
|---|---|---|
| `web` | `web/` | Every host except the admin one, e.g. `app.example.com` |
| `admin` | `admin/` | A host starting with `admin.`, e.g. `admin.example.com` |

Neither calls the other, so there are no service bindings: both call the API on
the VPS from the browser.

Project settings in Vercel:

- **Root Directory**: the repository root (empty), so Vercel reads `vercel.json`.
  A Root Directory of `web` or `admin`, or the Next.js preset, makes the build
  fail with "No Next.js version detected".
- **Framework Preset**: Other. Each service sets its own build.
- **Environment variables** (Production): `WARMBLY_API_URL=https://api.example.com`
  and `WARMBLY_APP_URL=https://app.example.com`. The build stops without
  `WARMBLY_API_URL`. Add `WARMBLY_TURNSTILE_KEY` if sign-in uses Turnstile.
  When realtime runs on its own host, add `WARMBLY_CSP_CONNECT_ORIGINS=wss://ws.example.com`
  so the dashboard may open its socket; the build also tries to read it from the
  API, which works when the VPS is up.
- **Domains**: add `app.example.com` and `admin.example.com` and point their DNS
  at Vercel as it shows. Keep `api.`, `ws.`, `track.`, `forms.` and `portal.`
  on the VPS.

Because the hostnames stay the same, the VPS `.env` needs no change: `APP_URL`
and the allowed origins already name them. Caddy on the VPS keeps a site block
for `app.` and `admin.` and logs a failed certificate renewal once their DNS
points elsewhere; that is harmless.

The build (`deploy/sendwell/vercel-build.sh`) renders `config.js` from those
variables, the same way the container does at start, and puts the dashboard's
content security policy in a meta tag, since Vercel cannot send a header
computed during the build. Changing a variable needs a redeploy.

Preview deployments on `*.vercel.app` load, but the API refuses their origin,
so sign-in only works on your own domains. The admin panel is only served on
its `admin.` host.
