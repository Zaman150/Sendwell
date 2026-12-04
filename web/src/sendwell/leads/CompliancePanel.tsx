// How the lead finder is built to stay within data-protection and source
// rules, each point with the official text it rests on. It describes what the
// code does; it is not legal advice, and the workspace stays the controller.
import { useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
  AlertTriangleIcon,
  BotIcon,
  CheckIcon,
  ChevronDownIcon,
  DatabaseIcon,
  ExternalLinkIcon,
  MailCheckIcon,
  SendIcon,
  ShieldCheckIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import LeadDialog from "@/components/app/leads/LeadDialog";

interface Point {
  id: string;
  icon: LucideIcon;
  step: string;
  title: string;
  summary: string;
  body: string;
  sources: { label: string; href: string }[];
  caution?: boolean;
}

const POINTS: Point[] = [
  {
    id: "sources",
    icon: DatabaseIcon,
    step: "Finding",
    title: "Open data sources with their licences",
    summary:
      "OpenStreetMap, Wikidata, GLEIF and the US NPI registry, used under their open licences.",
    body: "Businesses come from OpenStreetMap (Open Database License, attributed on the map), Wikidata (CC0), the GLEIF register of legal entities (CC0) and, for US healthcare, the CMS NPI registry (public data released under the Freedom of Information Act). Optional sources (Google Places, Foursquare, Outscraper) are only used with a key you add, under that provider's own terms.",
    sources: [
      {
        label: "OpenStreetMap licence",
        href: "https://www.openstreetmap.org/copyright",
      },
      {
        label: "Wikidata CC0",
        href: "https://www.wikidata.org/wiki/Wikidata:Licensing",
      },
      {
        label: "GLEIF CC0",
        href: "https://www.gleif.org/en/meta/lei-data-terms-of-use",
      },
      {
        label: "NPI registry",
        href: "https://npiregistry.cms.hhs.gov/",
      },
      {
        label: "Google Maps Platform terms",
        href: "https://cloud.google.com/maps-platform/terms",
      },
    ],
  },
  {
    id: "crawl",
    icon: BotIcon,
    step: "Enriching",
    title: "Websites are read like a polite crawler",
    summary: "Public pages only, robots.txt obeyed, nothing behind a login.",
    body: "Only a business's public pages are read (home, contact, about, team, legal), never anything behind a login. robots.txt is obeyed on every site and the crawler names itself in its user agent. A page robots.txt disallows is never fetched, not even through a reader service.",
    sources: [
      {
        label: "RFC 9309: robots.txt",
        href: "https://www.rfc-editor.org/rfc/rfc9309",
      },
    ],
  },
  {
    id: "people",
    icon: UsersIcon,
    step: "People",
    title: "People found are business contacts in public sources",
    summary:
      "B2B contacts from public pages; LinkedIn is never logged into or scraped.",
    body: "Decision makers come from the business's own site, public register and directory pages, and public search results that link to profiles. LinkedIn is never logged into or scraped. Under the GDPR, B2B prospecting can rest on legitimate interests (Article 6(1)(f), Recital 47); you must tell people where you got their data within a month (Article 14) and honour objections, which Sendwell's unsubscribe and suppression list do.",
    sources: [
      {
        label: "GDPR Art. 6, 14, 21, Recital 47",
        href: "https://eur-lex.europa.eu/eli/reg/2016/679/oj",
      },
      {
        label: "ICO: legitimate interests",
        href: "https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/lawful-basis/legitimate-interests/",
      },
      {
        label: "ICO: direct marketing and PECR",
        href: "https://ico.org.uk/for-organisations/direct-marketing-and-privacy-and-electronic-communications/",
      },
    ],
  },
  {
    id: "verify",
    icon: MailCheckIcon,
    step: "Verifying",
    title: "Email verification sends no email",
    summary:
      "Syntax, mail servers and an SMTP check that stops before sending.",
    body: "An address is checked by its syntax, its domain's mail servers and, where the server allows, an SMTP RCPT check that stops before any message is sent. Nothing reaches the person's inbox, and suppressed addresses are never picked or added.",
    sources: [
      {
        label: "RFC 5321: SMTP",
        href: "https://www.rfc-editor.org/rfc/rfc5321",
      },
    ],
  },
  {
    id: "sending",
    icon: SendIcon,
    step: "Sending",
    title: "Sending follows the anti-spam rules",
    summary:
      "Opt-outs honoured and paced sending; your emails still need an unsubscribe and address.",
    body: "Sendwell honours opt-outs through the suppression list, skips suppressed addresses in every campaign and paces sending per mailbox. Your emails still need what the law asks of the sender: an unsubscribe option and, under CAN-SPAM, your postal address. Whether you may email a contact without consent depends on the country: corporate addresses are generally allowed in the UK under PECR and in the US under CAN-SPAM, while some EU countries require consent.",
    sources: [
      {
        label: "FTC: CAN-SPAM guide",
        href: "https://www.ftc.gov/business-guidance/resources/can-spam-act-compliance-guide-business",
      },
      {
        label: "ePrivacy Directive, Art. 13",
        href: "https://eur-lex.europa.eu/eli/dir/2002/58/oj",
      },
    ],
  },
  {
    id: "risk",
    icon: AlertTriangleIcon,
    step: "Optional",
    title: "Two optional parts carry more risk",
    summary:
      "Keyless Google Maps ratings and the keyless web search. Prefer the official APIs.",
    body: "Without a Places key, a lead's Google rating is read from Google Maps without the API (and through gosom/google-maps-scraper when your operator runs it), which may breach Google's terms; the Places API is the sanctioned way to get Google ratings. Facebook and website ratings come from the Graph API and the site's own published data. The built-in keyless web search reads public search result pages, which search engines' terms may not allow; for strict use, set an official search API (Brave, Serper or Tavily) under Settings.",
    sources: [
      {
        label: "Google Maps terms",
        href: "https://maps.google.com/help/terms_maps/",
      },
      { label: "Brave Search API", href: "https://brave.com/search/api/" },
    ],
    caution: true,
  },
];

export default function CompliancePanel() {
  const [open, setOpen] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(null);
  const toggle = (id: string) => setExpanded((cur) => (cur === id ? null : id));

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        title="Compliance"
        aria-label="How the lead finder handles compliance"
        className="h-7 px-2 rounded-md border border-slate-200 text-[11.5px] text-slate-600 hover:text-slate-900 hover:bg-slate-50 inline-flex items-center gap-1"
      >
        <ShieldCheckIcon className="size-3.5 text-emerald-600" />
        <span className="hidden lg:inline">Compliance</span>
      </button>
      <LeadDialog
        open={open}
        onClose={() => setOpen(false)}
        width={600}
        icon={<ShieldCheckIcon className="size-3" />}
        eyebrow="Compliance"
        title="How leads are found, enriched and verified"
        footer={
          <>
            <p className="mr-auto text-[11px] leading-snug text-slate-500">
              Not legal advice. Your workspace decides who it contacts and on
              which basis.
            </p>
            <button
              type="button"
              onClick={() => setOpen(false)}
              className="h-7 px-3 rounded-md bg-slate-900 text-white text-[12px] font-medium shrink-0"
            >
              Done
            </button>
          </>
        }
      >
        <div className="px-4 pt-4 pb-3">
          <div className="flex items-start gap-3 rounded-lg bg-emerald-50/70 border border-emerald-100 px-3 py-2.5">
            <div className="size-7 rounded-md bg-white border border-emerald-100 text-emerald-600 flex items-center justify-center shrink-0">
              <ShieldCheckIcon className="size-4" />
            </div>
            <div className="min-w-0">
              <p className="text-[12.5px] font-medium text-slate-900">
                Built on open data, public pages and official rules
              </p>
              <p className="text-[11.5px] text-slate-600 leading-snug">
                Each point below links to the licence, RFC or regulation it
                rests on.
              </p>
            </div>
          </div>
          <div className="mt-3 grid grid-cols-3 sm:grid-cols-6 gap-1.5">
            {POINTS.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => {
                  setExpanded(p.id);
                  setTimeout(
                    () =>
                      document
                        .getElementById(`compliance-${p.id}`)
                        ?.scrollIntoView({
                          block: "nearest",
                          behavior: "smooth",
                        }),
                    200,
                  );
                }}
                className={`h-7 rounded-md border text-[11px] inline-flex items-center justify-center gap-1 transition-colors ${
                  p.caution
                    ? "border-amber-200 bg-amber-50 text-amber-800 hover:bg-amber-100"
                    : "border-slate-200 text-slate-600 hover:bg-slate-50 hover:text-slate-900"
                } ${expanded === p.id ? (p.caution ? "ring-2 ring-amber-100" : "ring-2 ring-sky-100 border-sky-300") : ""}`}
              >
                {p.caution ? (
                  <AlertTriangleIcon className="size-3" />
                ) : (
                  <CheckIcon className="size-3 text-emerald-600" />
                )}
                {p.step}
              </button>
            ))}
          </div>
        </div>
        <ul className="px-4 pb-4 space-y-1.5">
          {POINTS.map((p) => {
            const isOpen = expanded === p.id;
            const Icon = p.icon;
            return (
              <li
                key={p.id}
                id={`compliance-${p.id}`}
                className={`rounded-lg border transition-colors ${
                  p.caution
                    ? "border-amber-200 bg-amber-50/50"
                    : isOpen
                      ? "border-slate-300 bg-white"
                      : "border-slate-200 bg-white hover:border-slate-300"
                }`}
              >
                <button
                  type="button"
                  onClick={() => toggle(p.id)}
                  aria-expanded={isOpen}
                  className="w-full px-3 py-2.5 flex items-center gap-3 text-left"
                >
                  <div
                    className={`size-7 rounded-md flex items-center justify-center shrink-0 ${
                      p.caution
                        ? "bg-amber-100 text-amber-700"
                        : "bg-slate-100 text-slate-600"
                    }`}
                  >
                    <Icon className="size-3.5" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <p className="text-[12.5px] font-medium text-slate-900">
                      {p.title}
                    </p>
                    <p
                      className={`text-[11.5px] leading-snug ${p.caution ? "text-amber-800/80" : "text-slate-500"}`}
                    >
                      {p.summary}
                    </p>
                  </div>
                  <span className="hidden sm:inline text-[10.5px] text-slate-400 shrink-0">
                    {p.sources.length} source{p.sources.length === 1 ? "" : "s"}
                  </span>
                  <ChevronDownIcon
                    className={`size-3.5 text-slate-400 shrink-0 transition-transform ${isOpen ? "rotate-180" : ""}`}
                  />
                </button>
                <AnimatePresence initial={false}>
                  {isOpen && (
                    <motion.div
                      initial={{ height: 0, opacity: 0 }}
                      animate={{ height: "auto", opacity: 1 }}
                      exit={{ height: 0, opacity: 0 }}
                      transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
                      className="overflow-hidden"
                    >
                      <div className="pl-[52px] pr-3 pb-3">
                        <p className="text-[12px] leading-relaxed text-slate-600">
                          {p.body}
                        </p>
                        <div className="mt-2.5 flex flex-wrap gap-1.5">
                          {p.sources.map((s) => (
                            <a
                              key={s.href}
                              href={s.href}
                              target="_blank"
                              rel="noreferrer"
                              className="h-6 px-2 rounded-md border border-slate-200 bg-white text-[11px] text-sky-700 hover:bg-sky-50 hover:border-sky-200 inline-flex items-center gap-1"
                            >
                              {s.label}
                              <ExternalLinkIcon className="size-3" />
                            </a>
                          ))}
                        </div>
                      </div>
                    </motion.div>
                  )}
                </AnimatePresence>
              </li>
            );
          })}
        </ul>
      </LeadDialog>
    </>
  );
}
