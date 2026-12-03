-- Removes people and addresses the lead finder read off a site's bot-check page instead of the site.
DELETE FROM lead_people
WHERE name ILIKE '%security checkpoint%' OR title ILIKE 'website owner? click here to fix%';

UPDATE leads l SET
    emails = kept.emails,
    email = CASE WHEN l.email ILIKE 'vercel.checkpoint@%' THEN COALESCE(kept.emails -> 0 ->> 'email', '') ELSE l.email END,
    updated_at = NOW()
FROM (
    SELECT id, COALESCE((SELECT jsonb_agg(e) FROM jsonb_array_elements(emails) e
        WHERE e ->> 'email' NOT ILIKE 'vercel.checkpoint@%'), '[]'::jsonb) AS emails
    FROM leads
    WHERE email ILIKE 'vercel.checkpoint@%' OR emails::text ILIKE '%vercel.checkpoint@%'
) kept
WHERE l.id = kept.id;
