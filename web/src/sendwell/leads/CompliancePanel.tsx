// How the lead finder is built to stay within data-protection and source
// rules, each point with the official text it rests on. It describes what the
// code does; it is not legal advice, and the workspace stays the controller.
import { useState } from "react";
import { ExternalLinkIcon, ShieldCheckIcon } from "lucide-react";
import LeadDialog from "@/components/app/leads/LeadDialog";

interface Point {
    title: string;
    body: string;
    sources: { label: string; href: string }[];
    caution?: boolean;
}

const POINTS: Point[] = [
    {
        title: "Open data sources with their licences",
        body: "Businesses come from OpenStreetMap (Open Database License, attributed on the map), Wikidata (CC0) and the GLEIF register of legal entities (CC0). Optional sources (Google Places, Foursquare, Outscraper) are only used with a key you add, under that provider's own terms.",
        sources: [
            { label: "OpenStreetMap copyright and licence", href: "https://www.openstreetmap.org/copyright" },
            { label: "Wikidata licensing (CC0)", href: "https://www.wikidata.org/wiki/Wikidata:Licensing" },
            { label: "GLEIF open data licence (CC0)", href: "https://www.gleif.org/en/meta/lei-data-terms-of-use" },
            { label: "Google Maps Platform terms", href: "https://cloud.google.com/maps-platform/terms" },
        ],
    },
    {
        title: "Websites are read like a polite crawler",
        body: "Only a business's public pages are read (home, contact, about, team, legal), never anything behind a login. robots.txt is obeyed on every site and the crawler names itself in its user agent. A page robots.txt disallows is never fetched, not even through a reader service.",
        sources: [{ label: "RFC 9309: Robots Exclusion Protocol", href: "https://www.rfc-editor.org/rfc/rfc9309" }],
    },
    {
        title: "People found are business contacts in public sources",
        body: "Decision makers come from the business's own site, public register and directory pages, and public search results that link to profiles. LinkedIn is never logged into or scraped. Under the GDPR, B2B prospecting can rest on legitimate interests (Article 6(1)(f), Recital 47); you must tell people where you got their data within a month (Article 14) and honour objections, which Sendwell's unsubscribe and suppression list do.",
        sources: [
            { label: "GDPR (Regulation (EU) 2016/679), Articles 6, 14, 21 and Recital 47", href: "https://eur-lex.europa.eu/eli/reg/2016/679/oj" },
            { label: "UK ICO: legitimate interests", href: "https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/lawful-basis/legitimate-interests/" },
            { label: "UK ICO: direct marketing and PECR", href: "https://ico.org.uk/for-organisations/direct-marketing-and-privacy-and-electronic-communications/" },
        ],
    },
    {
        title: "Email verification sends no email",
        body: "An address is checked by its syntax, its domain's mail servers and, where the server allows, an SMTP RCPT check that stops before any message is sent. Nothing reaches the person's inbox, and suppressed addresses are never picked or added.",
        sources: [{ label: "RFC 5321: SMTP (RCPT and QUIT)", href: "https://www.rfc-editor.org/rfc/rfc5321" }],
    },
    {
        title: "Sending follows the anti-spam rules",
        body: "Sendwell honours opt-outs through the suppression list, skips suppressed addresses in every campaign and paces sending per mailbox. Your emails still need what the law asks of the sender: an unsubscribe option and, under CAN-SPAM, your postal address. Whether you may email a contact without consent depends on the country: corporate addresses are generally allowed in the UK under PECR and in the US under CAN-SPAM, while some EU countries require consent.",
        sources: [
            { label: "FTC: CAN-SPAM Act compliance guide", href: "https://www.ftc.gov/business-guidance/resources/can-spam-act-compliance-guide-business" },
            { label: "ePrivacy Directive 2002/58/EC, Article 13", href: "https://eur-lex.europa.eu/eli/dir/2002/58/oj" },
        ],
    },
    {
        title: "Two optional parts carry more risk",
        body: "The Google Maps scraper (gosom/google-maps-scraper) only runs when your operator starts it, and scraping Google Maps may breach Google's terms; the Places API is the sanctioned way to get Google ratings. The built-in keyless web search reads public search result pages, which search engines' terms may not allow; for strict use, set an official search API (Brave, Serper or Tavily) under Settings.",
        sources: [
            { label: "Google Maps terms of service", href: "https://maps.google.com/help/terms_maps/" },
            { label: "Brave Search API", href: "https://brave.com/search/api/" },
        ],
        caution: true,
    },
];

export default function CompliancePanel() {
    const [open, setOpen] = useState(false);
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
                width={640}
                icon={<ShieldCheckIcon className="size-3" />}
                eyebrow="Compliance"
                title="How finding, enriching and verifying leads stays within the rules"
                footer={
                    <button type="button" onClick={() => setOpen(false)} className="h-7 px-3 rounded-md bg-slate-900 text-white text-[12px] font-medium">
                        Done
                    </button>
                }
            >
                <div className="px-4 py-4 space-y-3 max-h-[70vh] overflow-y-auto">
                    {POINTS.map((p) => (
                        <section key={p.title} className={p.caution ? "rounded-lg border border-amber-200 bg-amber-50/60 p-3" : "rounded-lg border border-slate-200 p-3"}>
                            <h3 className="text-[12.5px] font-medium text-slate-900">{p.title}</h3>
                            <p className="mt-1 text-[12px] leading-relaxed text-slate-600">{p.body}</p>
                            <ul className="mt-2 space-y-0.5">
                                {p.sources.map((s) => (
                                    <li key={s.href}>
                                        <a href={s.href} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[11.5px] text-sky-700 hover:underline">
                                            {s.label}
                                            <ExternalLinkIcon className="size-3" />
                                        </a>
                                    </li>
                                ))}
                            </ul>
                        </section>
                    ))}
                    <p className="text-[11px] leading-relaxed text-slate-500">
                        This explains how Sendwell is built; it is not legal advice. Your workspace is the controller of the data it collects and decides who it contacts and
                        on which basis. Check the rules of each country you prospect in.
                    </p>
                </div>
            </LeadDialog>
        </>
    );
}
