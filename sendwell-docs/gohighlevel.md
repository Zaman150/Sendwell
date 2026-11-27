# HighLevel (GoHighLevel) sync

Sendwell syncs with one HighLevel location per workspace, in both directions:

- **Sendwell to HighLevel.** When a prospect replies with interest, Sendwell upserts them as a HighLevel contact, adds your tags and opens an opportunity in the pipeline and stage you choose.
- **HighLevel to Sendwell.** A HighLevel workflow posts a contact to a Sendwell webhook, and Sendwell enrols that contact in a campaign.

The page is Settings > HighLevel and needs the Manage settings permission.

## Setup

1. In HighLevel, open the sub-account (location), then Settings > Private Integrations, and create a token. Give it these scopes:
   - `contacts.write` (upsert contacts, add tags)
   - `opportunities.readonly` (list pipelines)
   - `opportunities.write` (create opportunities)
2. Copy the location id (Settings > Business Profile, or the id in the location URL).
3. In Sendwell, paste the location id and token, press **Test connection**, then **Save connection**. The test lists the location's pipelines; nothing is written to HighLevel.
4. Choose a pipeline and a stage, check the tags (default `sendwell, interested`) and the reply intents that count as interested.
5. Turn the sync on.

The token is encrypted with the workspace's own data key before it is stored and is never sent back to the browser; the page only shows its last four characters. Leave the token field empty to keep the saved one.

## What syncs from Sendwell to HighLevel

A reply counts as interested when its intent is one you checked. Sendwell reads two signals on each campaign reply:

- the inbox tagger's intent (`agreed`, `wants_info`, `wants_pricing`, `scheduling`, `question_answered`, `in_progress`, `not_now`), used only when the tagger was confident;
- the basic reply classifier's intent (`positive`, `question`, and so on), which you can opt into.

The defaults are `agreed`, `wants_info`, `wants_pricing` and `scheduling`.

For an interested reply Sendwell:

1. upserts the contact by email with first name, last name, company and source `Sendwell` (HighLevel matches an existing contact by email or phone, so nothing is duplicated);
2. adds your tags. Tags the contact already has in HighLevel are kept;
3. opens an opportunity with status open in your pipeline and stage, named after the person and the campaign.

Each contact and campaign pair is pushed at most once. A second interested reply in the same campaign does not open a second opportunity. If HighLevel already holds an opportunity for the contact in that pipeline, Sendwell records that one instead of failing.

Pushes run in the background. A push that fails for a reason that can pass (HighLevel unreachable, a rate limit, a token that was just revoked) is retried with a growing delay, up to 8 attempts over a few hours. A push HighLevel refuses outright (for example an invalid address) is marked failed. The page lists the 20 most recent pushes and the last error.

## Enrolling contacts from a HighLevel workflow

Saving the connection creates a webhook URL and a secret for the workspace, shown on the page.

In a HighLevel workflow add the **Custom Webhook** action:

- Method: `POST`
- URL: the webhook URL from the page
- Header: `X-Sendwell-Secret` with the secret (or `Authorization: Bearer <secret>`)
- Body (JSON):

```json
{
  "email": "{{contact.email}}",
  "first_name": "{{contact.first_name}}",
  "last_name": "{{contact.last_name}}",
  "company": "{{contact.company_name}}",
  "campaign_id": "optional Sendwell campaign id"
}
```

`firstName`, `lastName`, `companyName`, `full_name` and the same keys under `customData` are accepted too, so HighLevel's standard Webhook action works as well. That action cannot set headers, so put the secret in its custom data as `secret`.

Then turn on **Enrol contacts from HighLevel** and pick a default campaign. A `campaign_id` in the body wins over the default, and must be a campaign of the same workspace.

What happens to each request:

| Situation | Answer |
| --- | --- |
| Unknown URL or wrong secret | `401 ghl_inbound_unauthorized` |
| Enrolment turned off | `403 ghl_inbound_off` |
| No valid email | `400 ghl_inbound_email` |
| No campaign, or a campaign from another workspace | `422 ghl_inbound_campaign` |
| Suppressed address or domain | `200` with `"status": "suppressed"`; nothing is written |
| Otherwise | `200` with `"status": "enrolled"`, the contact id and the campaign id |

The contact is created or updated by email through the normal contact path (source `crm_sync`), so plan limits, dedupe and campaign wake-ups behave as for any other contact. Sending the same contact twice is safe.

**New secret** replaces the secret at once; workflows using the old one get `401` until you update them.

## Rate limits

HighLevel allows 100 requests per 10 seconds and 200,000 per day for each location, and reports what is left in the `X-RateLimit-Max`, `X-RateLimit-Remaining`, `X-RateLimit-Interval-Milliseconds`, `X-RateLimit-Daily-Remaining` and `X-RateLimit-Daily-Reset` headers.

Sendwell:

- paces each location to at most 80 requests per 10 seconds in each backend process, and lowers that to the `X-RateLimit-Max` HighLevel reports when it is lower;
- pauses a location for the rest of the window when `X-RateLimit-Remaining` drops to 3 or fewer;
- on a `429`, waits for `Retry-After` when sent, otherwise for the burst window, and retries up to twice. When the daily limit is spent it does not wait; the push is retried after the daily reset.

A push uses three or four requests, so normal reply volume stays far below the limit.

## Security

- The token and the webhook secret are encrypted with the workspace's data key. The secret is compared against a stored SHA-256 digest in constant time.
- The webhook URL carries only a random hook id, not the secret, so the secret does not end up in access logs.
- Every inbound request is scoped to the workspace its hook belongs to, and a `campaign_id` from another workspace is refused.
- Suppressed addresses are never enrolled.

## Workspace export and import

The settings (token and secret re-encrypted for the destination) and the push history travel with a workspace export. The destination gets a new webhook URL, so update the HighLevel workflow after an import.

## Not yet supported

- HighLevel Marketplace (OAuth) installs. The code has a token-source seam for it; today only Private Integration tokens are accepted.
- Updating an opportunity's stage on later replies.
