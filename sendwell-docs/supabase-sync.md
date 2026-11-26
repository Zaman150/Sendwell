# Supabase lead sync

Sendwell imports enriched leads from a table in your Supabase project, every 15
minutes by default, and can write campaign events back onto the same rows.

## Set up the instance

On the backend, set:

```bash
SUPABASE_URL=https://<project-ref>.supabase.co
SUPABASE_SERVICE_ROLE_KEY=<service role key>
```

The key stays on the server. Without both, Settings > Supabase leads says the
instance is not set up and nothing runs.

## Connect a table

Settings > Supabase leads > Connect table. Each source has:

- **Which addresses.** Rows whose `email_status` is `valid` are always imported.
  Catch-all and unknown addresses are off by default; switch them on per source.
  Catch-all leads arrive as `risky`, so a campaign that refuses risky addresses
  still skips them.
- **Every (minutes).** 5 to 1440, default 15.
- **Add new leads to campaign.** Optional; new contacts are enrolled straight away.

Columns used, by default: `name`, `company`, `domain`, `email`, `email_status`,
`phone`, `socials`, `linkedin_url`, `source`, `scraped_at`. A table with other
column names can map them through the API (`columns`).

## What a run does

1. Reads rows from the last `scraped_at` it saw, oldest first, up to 10,000 a run.
2. Skips addresses that are not valid email, and statuses you did not allow.
3. Skips suppressed addresses and domains, and leads whose address, or whose
   domain plus name, already belongs to a contact.
4. Imports the rest as contacts with source `supabase_sync`, keeping `source`,
   `scraped_at`, `domain`, `linkedin_url` and `socials` as custom fields
   (provenance for GDPR requests). An existing contact is never changed, so a
   field someone edited in Sendwell is never overwritten.

Changing the table, the columns or which addresses qualify reads the table from
the start again; people already imported are skipped.

The cursor follows `scraped_at`. If your pipeline re-verifies a row and changes
its `email_status` without touching `scraped_at`, bump `scraped_at` too, or the
row is not read again.

## Trigger from n8n

`POST /v1/lead-sync/supabase/sources/<id>/sync` with an API key that has
`READ_CONTACTS` and `WRITE_CONTACTS`. A retry is safe: rows already imported are
skipped. `sendwell-integrations/n8n/trigger-supabase-sync.json` is a ready flow.

## Write campaign events back to Supabase

1. Run `sendwell-integrations/supabase/migration.sql` in the Supabase SQL editor
   (adds `outreach_*` columns, a `sendwell_events` table and a function).
2. Deploy the Edge Function:
   `supabase functions deploy sendwell-events --no-verify-jwt`
3. In Sendwell, Settings > Webhooks, add
   `https://<project-ref>.functions.supabase.co/sendwell-events` for
   `campaign.email_sent`, `campaign.email_opened`, `campaign.email_clicked`,
   `campaign.reply_received`, `campaign.email_bounced` and
   `campaign.unsubscribed`. Copy the signing secret it shows once.
4. `supabase secrets set SENDWELL_WEBHOOK_SECRET=<that secret>`, then press
   **Verify** on the webhook in Sendwell.

Each lead row then carries `outreach_status` (sent, opened, clicked, replied,
bounced or unsubscribed; it only moves forward), the time of each event and how
many emails it was sent. Every event is applied once, even when Sendwell retries
a delivery. Opens that arrive within seconds of sending are treated as security
scanners, not people, and are not reported.

`sendwell-integrations/n8n/supabase-push-back.json` does the same through n8n
instead of an Edge Function (needs `NODE_FUNCTION_ALLOW_BUILTIN=crypto`).
