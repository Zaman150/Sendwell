-- Run once in the Supabase SQL editor of the project that holds your leads.
-- Replace enriched_leads with your table's name if it differs.

-- Where each lead stands in Sendwell, written by the sendwell-events function.
ALTER TABLE public.enriched_leads
    ADD COLUMN IF NOT EXISTS outreach_status        text,
    ADD COLUMN IF NOT EXISTS outreach_campaign_id   text,
    ADD COLUMN IF NOT EXISTS outreach_last_event    text,
    ADD COLUMN IF NOT EXISTS outreach_last_event_at timestamptz,
    ADD COLUMN IF NOT EXISTS outreach_sent_count    integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS outreach_opened_at     timestamptz,
    ADD COLUMN IF NOT EXISTS outreach_clicked_at    timestamptz,
    ADD COLUMN IF NOT EXISTS outreach_replied_at    timestamptz,
    ADD COLUMN IF NOT EXISTS outreach_bounced_at    timestamptz,
    ADD COLUMN IF NOT EXISTS outreach_unsubscribed_at timestamptz;

CREATE INDEX IF NOT EXISTS enriched_leads_email_lower ON public.enriched_leads (lower(email));

-- Every event once: Sendwell retries a delivery until it is acknowledged.
CREATE TABLE IF NOT EXISTS public.sendwell_events (
    id          uuid PRIMARY KEY,
    event_type  text NOT NULL,
    email       text,
    received_at timestamptz NOT NULL DEFAULT now()
);

-- The function writes with the service-role key; nothing else needs access.
ALTER TABLE public.sendwell_events ENABLE ROW LEVEL SECURITY;

-- Applies one event to the lead row in a single statement, so the sent counter never loses a concurrent update.
CREATE OR REPLACE FUNCTION public.sendwell_apply_event(p_email text, p_event text, p_campaign text, p_at timestamptz)
RETURNS integer LANGUAGE sql AS $$
    WITH updated AS (
        UPDATE public.enriched_leads SET
            outreach_last_event = p_event,
            outreach_last_event_at = p_at,
            outreach_campaign_id = COALESCE(p_campaign, outreach_campaign_id),
            outreach_sent_count = outreach_sent_count + CASE WHEN p_event = 'campaign.email_sent' THEN 1 ELSE 0 END,
            outreach_opened_at = CASE WHEN p_event = 'campaign.email_opened' THEN COALESCE(outreach_opened_at, p_at) ELSE outreach_opened_at END,
            outreach_clicked_at = CASE WHEN p_event = 'campaign.email_clicked' THEN COALESCE(outreach_clicked_at, p_at) ELSE outreach_clicked_at END,
            outreach_replied_at = CASE WHEN p_event = 'campaign.reply_received' THEN COALESCE(outreach_replied_at, p_at) ELSE outreach_replied_at END,
            outreach_bounced_at = CASE WHEN p_event = 'campaign.email_bounced' THEN COALESCE(outreach_bounced_at, p_at) ELSE outreach_bounced_at END,
            outreach_unsubscribed_at = CASE WHEN p_event = 'campaign.unsubscribed' THEN COALESCE(outreach_unsubscribed_at, p_at) ELSE outreach_unsubscribed_at END,
            -- The status only moves forward: unsubscribed and bounced outrank replied, which outranks clicked, opened and sent.
            outreach_status = CASE
                WHEN outreach_status IN ('unsubscribed', 'bounced') THEN outreach_status
                WHEN p_event = 'campaign.unsubscribed' THEN 'unsubscribed'
                WHEN p_event = 'campaign.email_bounced' THEN 'bounced'
                WHEN outreach_status = 'replied' OR p_event = 'campaign.reply_received' THEN 'replied'
                WHEN outreach_status = 'clicked' OR p_event = 'campaign.email_clicked' THEN 'clicked'
                WHEN outreach_status = 'opened' OR p_event = 'campaign.email_opened' THEN 'opened'
                ELSE 'sent'
            END
        WHERE lower(email) = lower(p_email)
        RETURNING 1
    )
    SELECT count(*)::integer FROM updated;
$$;
