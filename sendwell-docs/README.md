# Sendwell docs

Sendwell is Kindwell Solutions' self-hosted cold email platform: campaigns sent
from mailboxes you connect, a shared inbox for replies, warmup, deliverability
checks and lead tools. It is a modified fork of the open-source Warmbly project
(Apache-2.0); see `NOTICE` and `CHANGES.md` in the repository root.

These pages cover what is specific to Sendwell. Deeper reference material for
features Sendwell inherits unchanged still lives in the upstream source tree
under `docs/content/docs/`, which is not published.

| Page | What it covers |
|------|----------------|
| [Getting started](getting-started.md) | Run Sendwell locally and sign in |
| [Deploy on one VPS](deploy.md) | Build images, install with HTTPS, backups and a tested restore, logs, updates, health checks, sidecars and n8n |
| [Runbook: new client](runbook-new-client.md) | The eight steps from a new workspace to an approved first campaign |
| [Licences](licences.md) | What Sendwell links, vendors or runs beside it, and the open licence issues |
| [Branding](branding.md) | Where the name, logo and colours come from, and how to change them |
| [Upstream merges](upstream-merges.md) | How to bring in upstream changes without losing the rebrand |
| [What recipients see](recipient-facing.md) | The surfaces a lead sees, and the check that keeps them clean |
| [Supabase lead sync](supabase-sync.md) | Import leads from Supabase and write campaign events back |
| [Compliance (NL/EU)](compliance.md) | Sender identity, data-source line, opt-outs, eenmanszaak/VOF block and the audit trail |
| [Lead generation](lead-generation.md) | Ideal customer, discovery, buying signals, verification labels, Outbox and pre-send check |
| [Local AI](local-ai.md) | Ollama by default, the hosted fallback and model sizing |
| [Sender health](sender-health.md) | The hourly score, its colours and drop alerts |
| [MCP server](mcp.md) | Confirmation before any write |
| [GoHighLevel](gohighlevel.md) | Interested replies to HighLevel, workflow webhooks in |
| [Deliverability tools](deliverability-tools.md) | Public domain, DKIM, blocklist and spam-score pages |
| [Email verification](email-verification.md) | How addresses are checked, rechecked and suppressed, and the port 25 fallback |
| [Inbox Board and Triage](inbox.md) | Board and Triage views, categories, intent chips and keyboard shortcuts |
| [Warmup pool minimum and new mailboxes](warmup-and-new-mailboxes.md) | The campaign schedule every new mailbox follows, and why warmup waits for a big enough pool |

Nothing in Sendwell or in these docs is legal advice. Have a lawyer review how
you collect leads and send cold email before you rely on it.
