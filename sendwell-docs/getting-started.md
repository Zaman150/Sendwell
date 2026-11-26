# Getting started

## What you need

- Docker (Docker Desktop on a Mac)
- Go, Node 22 or newer and pnpm (`corepack enable`)
- For installer checks only: `dash`, `shellcheck`

## Run it locally

```bash
make dev
```

This starts Postgres, Redis, NATS and Mailpit in Docker, applies migrations,
loads demo data, builds the tracking and realtime containers, and runs the
backend, consumer, worker, dashboard and operator panel on your machine.

- Dashboard: http://localhost:5173, sign in as `dev@warmbly.com` with
  `password123`. The emailed login code is in Mailpit at http://localhost:18025.
- Operator panel: http://localhost:5174

The demo accounts keep their upstream addresses; they exist only in the local
database.

## Test a campaign end to end

Start the local IMAP server once:

```bash
docker compose -p warmbly --profile sandbox up -d dovecot
```

Connect a mailbox with SMTP `localhost:11025` (security none) and IMAP
`localhost:10993` (TLS, certificate not verified, password `sandbox`). Mail it
sends lands in Mailpit; mail placed in its Dovecot inbox is synced back as
replies.

New mailboxes keep human working hours (about 09:00 to 18:00 with a lunch
break). Turn that off under the mailbox's sending behaviour if you want a test
campaign to send outside those hours.
