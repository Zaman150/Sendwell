# Runbook: connecting a new client

The order matters: nothing can launch until the sender identity is complete,
and a mailbox should not send cold mail before its domain checks pass.

1. **Create the workspace.** Workspace switcher, New workspace, named after the
   client. One workspace per client keeps their mailboxes, leads, inbox and
   reports apart.

2. **Set the sender identity.** Settings > Compliance: company name, legal
   form, address, KvK number and contact, the data-source line, and whether the
   workspace emails people in the EU. A campaign cannot launch until this is
   complete. See [Compliance](compliance.md).

3. **Connect the mailboxes.** Mailboxes, Connect. Google and Microsoft sign in
   through this instance's OAuth apps; any other provider uses SMTP and IMAP.
   Each new mailbox starts on the new mailbox schedule (5 campaign emails a day
   in week one, then 10, 20 and 30). See
   [Warmup pool minimum and new mailboxes](warmup-and-new-mailboxes.md).

4. **Set a custom tracking domain.** Mailboxes > Sending domains: for each of
   the client's sending domains, add a tracking host on that domain (for example
   `t.client.nl`), create the CNAME it shows, and verify it. Links and opt-out
   pages then carry the client's own domain instead of the shared tracking host.
   Open tracking is off by default and is never in a first email.

5. **Check deliverability.** Mailboxes > Sending domains must show SPF, DKIM and
   DMARC passing for every domain; a domain that keeps failing is held from
   sending. Then run a placement test (Placement tests) and look at the
   Deliverability page. The public tools (`/tools` on the dashboard address) check a
   domain, DKIM, blocklists and a spam score.

6. **Ramp or warm up.** Every new mailbox follows the new mailbox schedule
   whether or not it warms. Turn warmup on per mailbox only if the instance's
   warmup pool is big enough to start conversations; the mailbox drawer says
   when it is waiting for the pool. Keep cold volume at the schedule's pace and
   add mailboxes rather than raising caps.

7. **Import leads.** Contacts, Import for a CSV, the lead finder (Leads) for
   discovery with buying signals, or a Supabase table on a schedule. Addresses
   are verified before the first email; guesses are never sent, and
   eenmanszaak, VOF, maatschap and CV leads are blocked. See
   [Lead generation](lead-generation.md) and [Supabase lead sync](supabase-sync.md).

8. **Approve the first campaign.** Build it in Campaigns, read its preflight and
   send plan, and launch. Emails wait in the Outbox for approval by default:
   read the first batch there, approve it, and watch the Inbox for replies.
   Share a client report (Reports) when it is running; it never shows lead
   names, addresses or subjects.

Nothing here is legal advice. Have a lawyer review how the client's leads are
collected and contacted.
