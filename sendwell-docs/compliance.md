# Compliance (NL/EU)

Sendwell adds a set of checks for cold email under Dutch and EU rules. They are
a starting point, not legal advice: have a Dutch lawyer review how you collect
leads and what you send before you rely on them. The same note is shown in
Settings > Compliance and in every campaign's preflight report.

## Sender identity (required before launch)

Settings > Compliance holds the company the emails are sent for: name, legal
form, street address, postcode and city, KvK number, and optionally a VAT
number. Every campaign email carries it as one line above the opt-out line,
for example:

> Kindwell Solutions B.V. · Herengracht 1, 1015 BA Amsterdam · KvK 12345678

A campaign cannot launch until the name, address, postcode, city and KvK
number are filled in (`sender_identity_missing`). Dutch postcodes and 8-digit
KvK numbers are checked; outside the Netherlands any registration number is
accepted. The footer also appears in previews and test sends.

## Data-source line

Under the identity, each email says where the recipient's details were found,
followed by a link to your privacy policy:

> U ontvangt deze e-mail omdat uw zakelijke contactgegevens openbaar vermeld
> staan op bakkerij.nl. Privacyverklaring

`{source}` is the contact's `source` custom field (the Supabase sync and the
importers fill it), shortened to the website's name, or "uw bedrijfswebsite"
when it is empty. The wording, the privacy policy address and whether the line
is shown are set per workspace. Preflight warns while the privacy link is
missing.

## Recipient's language

The identity, data-source and opt-out lines are written in the recipient's
language: the contact's `language` field when set (nl or en), otherwise Dutch
for .nl and .be addresses and English for other country domains. Addresses on
.com, .eu and the like use the workspace's default footer language. Wording a
workspace wrote itself is used for readers of that language; readers of the
other language get the default text.

## Opt-out

- **EU recipients.** Settings > Compliance > "This workspace emails people in
  the EU" is on by default. Campaigns that follow the workspace setting then
  carry an unsubscribe link instead of the reply line, and a campaign cannot
  launch with the List-Unsubscribe header off (`list_unsubscribe_required`).
  The header always includes one-click unsubscribe.
- **Every email offers an opt-out.** A campaign cannot launch with its opt-out
  line turned off (`opt_out_required`).
- **Dutch opt-out wording.** Dutch readers get "Niet relevant? Laat het me
  weten, dan mail ik u niet meer." or, with a link, "Niet de juiste persoon of
  geen interesse? Afmelden". Wording the workspace wrote itself is kept.
- **Replies that opt out are honoured.** "afmelden", "uitschrijven", "schrijf
  me uit", "geen interesse meer" and the other phrases Sendwell recognises add
  the address to the suppression list and clear the contact's subscription.
  This upstream behaviour is on by default; Sendwell added "geen interesse
  meer". A plain "geen interesse" is read as a no, not as an opt-out.
- **"Acquisitie wordt niet op prijs gesteld".** The whole domain is suppressed
  (source "Refuses acquisition") when the notice appears on a page the lead
  finder reads, or in a reply, signature or auto-reply from a contact. A shared
  consumer domain such as gmail.com, ziggo.nl or kpnmail.nl is never suppressed
  whole. The Supabase import cannot check: its rows carry no page text. Leads
  read by the lead finder are checked.

## Eenmanszaak, VOF, maatschap and CV

These businesses have no legal personality: their owners are natural persons,
and cold email to natural persons needs their prior consent. Sendwell does not
email such leads:

- when the contact's `legal_form` custom field says so (eenmanszaak, VOF,
  vennootschap onder firma, maatschap, CV, zzp), or
- when the company name ends in VOF, V.O.F. or CV.

An eenmanszaak cannot be told from its name, so set `legal_form` (from KvK
data, for example). Blocked leads are counted in preflight, and the contact's
campaign panel says why they were not emailed. Other steps, such as LinkedIn,
are not affected.

## Named addresses

Preflight warns when leads use an address that names a person
(jan@bedrijf.nl, j.devries@bedrijf.nl) rather than a shared one (info@,
verkoop@). A named address is personal data under the GDPR: make sure you have
a legitimate interest, say where you found the person (the data-source line
does), and honour every objection.

## Audit trail

Contact panel > Activity > **Audit CSV** downloads one contact's record:

- what is held, and where it came from (source, scraped date)
- the legal-form and named-address findings
- the verification verdict
- any suppression or opt-out
- every event: emails sent, opens, clicks, replies, bounces, campaign changes and notes

`GET /v1/contacts/:id/audit.csv` does the same through the API (permission
`READ_CONTACTS`). Each export is recorded in the workspace audit log.

## API

| Endpoint | Permission | What it does |
|----------|------------|--------------|
| `GET /v1/compliance` | View campaigns / `READ_CAMPAIGNS` | The sender identity, whether it is complete, and the footer it produces |
| `PUT /v1/compliance` | Manage settings / `WRITE_CAMPAIGNS` | Save the sender identity |
| `GET /v1/contacts/:id/audit.csv` | View contacts / `READ_CONTACTS` | One contact's audit trail |

The settings live in the `organization_compliance` table (migration 000423)
and travel with a workspace export.
