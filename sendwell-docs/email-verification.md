# Email verification

Sendwell checks every contact's address before a campaign emails it. This page
covers what the check does, what Sendwell adds on top of the upstream verifier,
and the settings that control it.

## What a check does

The built-in check runs on the backend, never on a worker:

1. **Syntax.** An address that cannot be parsed is invalid.
2. **Disposable domains.** Throwaway mail services are invalid.
3. **Mail server (MX).** A domain with no mail server is invalid.
   When the mailbox probe below cannot run (no outbound port 25, as on most
   cloud hosts) or cannot tell, the address is looked up on Gravatar: one with
   a profile its owner confirmed is valid. A miss proves nothing and leaves the
   address unknown. `EMAIL_VERIFY_GRAVATAR=off` turns this off. "No such
   domain" is believed only when the server's DNS can find a known mail domain
   (gmail.com); a server whose DNS is broken or filtered answers "Unknown"
   instead, so good addresses are never thrown away for it.
4. **Mailbox probe.** Sendwell connects to the domain's mail server on port 25
   and asks whether it would accept mail for the address, without sending any.
   A clear "no such mailbox" makes the address invalid.
5. **Catch-all detection.** The same connection also asks about a random
   address on the domain. If that is accepted too, the domain accepts
   everything, so the address is marked **risky** (catch-all), not valid.

Microsoft 365, Outlook.com and Yahoo accept every address at this stage and
bounce later, so their addresses stay **unknown** without a probe. A paid
verification service (MillionVerifier or CleanMyList, under Integrations) can
judge those.

| Verdict | Campaigns |
|---------|-----------|
| Valid | Send |
| Unknown | Send |
| Risky (catch-all, role address) | Send only when the campaign allows risky addresses |
| Invalid | Never send; the address is added to suppression |

## Rechecked before the first email

A verdict gets old: people leave companies and mailboxes close. When a lead is
about to get its first email and its last check is older than
`EMAIL_VERIFY_MAX_AGE_DAYS` (default 30), Sendwell checks it again first. The
lead waits, usually for a minute or two, while the rest of the campaign keeps
sending. Follow-ups are not held; the first email already reached them.

The lead's campaign panel shows "Checking the address again before the first
email" while it waits. A verdict a member set by hand, and an address real
mail reached within the last 180 days, are not rechecked.

## Invalid addresses are suppressed

An address the check finds invalid is added to the workspace's suppression
list (Contacts > Suppression, source "Failed verification"), so no campaign,
import or sync emails it again. An existing entry, such as an unsubscribe, is
left as it is. If an address was wrongly refused, remove the entry and mark the
contact deliverable.

## Probe rate limits

Mail servers treat many probes in a short time as suspicious. Sendwell spaces
probes per receiving domain and across the instance:

| Setting | Default |
|---------|---------|
| `EMAIL_VERIFY_DOMAIN_PER_MINUTE` | 20 probes per minute per receiving domain |
| `EMAIL_VERIFY_PER_MINUTE` | 120 probes per minute in total |

A probe that would wait more than 20 seconds for its slot is left for the next
pass, a minute later. A large list on one domain therefore drains at that
domain's rate. Checks that need no probe (syntax, MX, disposable domains, known
catch-all domains) are not limited.

The limits apply within one backend process. Sendwell runs its verification
pass on one backend at a time, so on a single server they are exact.

## Port 25

Many cloud and home providers block outbound port 25. Sendwell checks at boot
and every 30 minutes by connecting to large public mail servers
(`EMAIL_VERIFY_PORT_CHECK_HOSTS` to override). When none answers:

- checks fall back to syntax, mail server and disposable domains, so most
  addresses stay unknown (and still send)
- the operator panel's health page shows "Outbound port 25 is blocked"
- Settings > Sending, under Address verification, explains why addresses stay unverified

Sending is not affected: mailboxes send through their own provider. To get
mailbox probes, ask your host to open outbound port 25, or connect a paid
verification service.

## Settings

| Variable | Default | What it does |
|----------|---------|--------------|
| `EMAIL_VERIFY_HELO_HOST` | host of `APP_URL` | Public hostname the probe introduces itself as. Without a real one the probe is off |
| `EMAIL_VERIFY_MAIL_FROM` | `verify@<HELO host>` | Sender address used in the probe |
| `EMAIL_VERIFY_MAX_AGE_DAYS` | `30` | Recheck before the first email when the verdict is older; `0` turns it off |
| `EMAIL_VERIFY_DOMAIN_PER_MINUTE` | `20` | Probes per receiving domain per minute |
| `EMAIL_VERIFY_PER_MINUTE` | `120` | Probes per minute in total |
| `EMAIL_VERIFY_PORT_CHECK_HOSTS` | Google and Microsoft MX | Servers used to test outbound port 25 |
| `EMAIL_VERIFY_MILLIONVERIFIER_API_KEY` | none | Instance-wide paid service for workspaces without their own key |

A check is an estimate, not a guarantee: a valid verdict can still bounce, and
an unknown one is often fine.
