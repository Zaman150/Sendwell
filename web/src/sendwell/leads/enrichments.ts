// The Clay-style enrichment columns of the lead table: what each one shows, what
// feeds it, the waterfall of sources it tries in order, and how a cell is run.
import type { Lead, LeadEmail, LeadEnrichRequest } from "@/lib/api/models/app/leads/Lead";

export type EnrichmentId = "site" | "signals" | "tech" | "fit" | "icp" | "size" | "revenue" | "ctype" | "founded" | "phone" | "social" | "people" | "email" | "verify";

export interface Enrichment {
    id: EnrichmentId;
    label: string;
    summary: string;
    needs: string;
    // Sources tried in order; the first that answers fills the cell.
    steps: string[];
    // What a run of this column asks the backend for.
    run: (webSearch: boolean) => Omit<LeadEnrichRequest, "lead_ids" | "all" | "filter">;
}

export const ENRICHMENTS: Enrichment[] = [
    {
        id: "site",
        label: "Website read",
        summary: "Finds the company's website when the listing has none and reads its pages.",
        needs: "Company name or website",
        steps: [
            "Website from the listing",
            "The company's name: Clearbit autocomplete and Wikidata",
            "Web search: the configured search, else built-in DuckDuckGo and Mojeek",
            "Domains built from the name",
            "Each candidate read and kept only when it names the business",
            "Site reader for sites that block bots (Crawl4AI or Jina)",
        ],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "signals",
        label: "Buying signals",
        summary: "Why this company might buy: catalog size and prices, hiring, booking, ads, an outdated site.",
        needs: "Website read",
        steps: ["Shopify catalog and prices (/meta.json, /products.json)", "Jobs or vacatures page", "Booking tool on the site", "Meta Ad Library, when a token is set"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "tech",
        label: "Tech stack",
        summary: "Shop platform, analytics, marketing, chat, booking, payment and review tools on the site.",
        needs: "Website read",
        steps: ["Sendwell technology rules (53 tools, HTML and headers)"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "fit",
        label: "Fit score",
        summary: "0 to 100 against your ideal customer profile: industry, region and the signals you chose.",
        needs: "Website read and Settings > Ideal customer",
        steps: ["Industry and region match", "Share of your chosen buying signals"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "icp",
        label: "ICP match",
        summary: "Whether the company is inside your company filters: size, revenue, type, founded and technologies.",
        needs: "Website read and company filters",
        steps: ["Your company filters against the facts found", "A match unless a found fact rules it out; facts not found are listed on hover"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "size",
        label: "Company size",
        summary: "How many people work there: a registered count, a published one, or at least the people named on the site.",
        needs: "Website read",
        steps: ["KvK Handelsregister, when a key is set", "Wikidata by the company's website (free)", "The company database, when loaded", "The company's own pages", "Search results: its LinkedIn page and registers"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "revenue",
        label: "Annual revenue",
        summary: "Yearly revenue in US dollars where it is published, otherwise a wide estimate from the head count.",
        needs: "Website read",
        steps: ["Wikidata by the company's website (free)", "Estimate from company size ($60K to $250K a person), once any source gives the size"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "ctype",
        label: "Company type",
        summary: "Privately held, public, partnership, self-employed, nonprofit, educational or government.",
        needs: "Website read",
        steps: ["KvK Handelsregister, when a key is set", "Wikidata by the company's website (free)", "Legal form on the company's own pages (B.V., GmbH, Ltd, Stichting)", "Legal form in register search results"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "founded",
        label: "Founded",
        summary: "The year the company started.",
        needs: "Website read",
        steps: ["KvK Handelsregister, when a key is set", "Wikidata by the company's website (free)", "The company database, when loaded", "The company's own pages", "Search results: its LinkedIn page and registers"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "phone",
        label: "Phone check",
        summary: "Whether the main number is valid, in international format, its country and whether it is a mobile (WhatsApp) or fixed line.",
        needs: "A phone number",
        steps: ["The listing's number, checked as soon as the lead is found", "Numbers on the website", "The Facebook page", "Search results about the business", "Offline number rules (libphonenumber), no network call"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "social",
        label: "Social profiles",
        summary: "The company's Facebook page and Instagram business profile: followers, category and any email, phone or website they publish.",
        needs: "A Facebook or Instagram link, and Meta's APIs set up",
        steps: ["Facebook Graph API (page public metadata)", "Instagram Business Discovery", "Email in the Instagram bio"],
        run: (webSearch) => ({ people: false, verify: false, web_search: webSearch }),
    },
    {
        id: "people",
        label: "Decision makers",
        summary: "Owners and managers named on the site, up to your people-per-company limit.",
        needs: "Website read",
        steps: ["Team and about pages", "Schema.org people", "Imprint and legal pages", "Search results naming an owner or founder", "Public LinkedIn profiles of the company (found by web search, no login)"],
        run: (webSearch) => ({ people: true, verify: false, web_search: webSearch }),
    },
    {
        id: "email",
        label: "Work email",
        summary: "The best address to write to, tried source by source until one answers.",
        needs: "Website read",
        steps: [
            "Published on the website",
            "Facebook page or Instagram bio",
            "The company's address pattern applied to each person",
            "Web search (the configured search, else built-in DuckDuckGo and Mojeek)",
            "theHarvester's public sources, when its container is set up",
            "Microsoft 365 OneDrive check for catch-all domains, when switched on",
        ],
        run: (webSearch) => ({ people: true, verify: false, web_search: webSearch }),
    },
    {
        id: "verify",
        label: "Email verification",
        summary: "Whether the address will deliver, checked from your own server with no paid service.",
        needs: "Work email",
        steps: ["Syntax", "Disposable domain list", "Mail server (MX) lookup", "SMTP mailbox probe on port 25", "Catch-all detection"],
        run: (webSearch) => ({ people: true, verify: true, web_search: webSearch }),
    },
];

export const ENRICHMENT_BY_ID = Object.fromEntries(ENRICHMENTS.map((e) => [e.id, e])) as Record<EnrichmentId, Enrichment>;

// A cell's state, as Clay shows it: not run, running, a value, nothing found,
// its input missing, or failed.
export type CellState = "empty" | "running" | "done" | "none" | "blocked" | "failed";

export function primaryEmail(l: Lead): LeadEmail | undefined {
    return l.emails.find((e) => e.email === l.email);
}

export function cellState(id: EnrichmentId, l: Lead): CellState {
    // A phone is checked as soon as the lead has one; it never needs the website.
    if (id === "phone") {
        if (l.site.phone_check) return "done";
        if (l.enrichment_status === "queued") return "running";
        return l.enrichment_status === "none" ? "empty" : "none";
    }
    if (l.enrichment_status === "queued") return "running";
    if (id === "verify") {
        if (!l.email) return l.enrichment_status === "none" ? "empty" : "blocked";
        const s = primaryEmail(l)?.status;
        return s ? "done" : "empty";
    }
    // People and addresses are searched for even when the site could not be read or there is none.
    // So are company facts (registers, Wikidata, search results) and social profiles.
    const offSite = ["people", "email", "icp", "size", "revenue", "ctype", "founded", "social"].includes(id);
    switch (l.enrichment_status) {
        case "none":
            return "empty";
        case "failed":
            if (offSite) break;
            return "failed";
        case "no_website":
            if (offSite) break;
            return id === "site" ? "none" : "blocked";
    }
    switch (id) {
        case "site":
            return "done";
        case "signals":
            return l.site.buying_signals?.length ? "done" : "none";
        case "tech":
            return l.site.tech?.length ? "done" : "none";
        case "fit":
            return l.site.fit_score != null ? "done" : "none";
        case "icp":
            return l.site.firmographics?.icp_match ? "done" : "none";
        case "size":
            return l.site.firmographics?.employees_source ? "done" : "none";
        case "revenue":
            return l.site.firmographics?.revenue_source ? "done" : "none";
        case "ctype":
            return l.site.firmographics?.company_type ? "done" : "none";
        case "founded":
            return l.site.firmographics?.founded ? "done" : "none";
        case "social":
            return l.site.facebook || l.site.instagram ? "done" : "none";
        case "people":
            return l.people_count > 0 ? "done" : "none";
        case "email":
            return l.email ? "done" : "none";
    }
    return "none";
}

// Rows a column-wide run should touch.
export function rowsToRun(id: EnrichmentId, leads: Lead[], which: "empty" | "failed" | "first10"): Lead[] {
    if (which === "first10") return leads.slice(0, 10);
    return leads.filter((l) => cellState(id, l) === (which === "empty" ? "empty" : "failed"));
}

// Mirrors internal/pkg/buyingsignals.
const SIGNAL_LABEL: Record<string, string> = {
    shopify: "Shopify",
    woocommerce: "WooCommerce",
    wordpress: "WordPress",
    wix: "Wix or Squarespace",
    large_catalog: "Large catalog",
    small_catalog: "Small catalog",
    low_prices: "Low prices",
    high_prices: "High prices",
    ads_running: "Running ads",
    hiring: "Hiring",
    no_online_booking: "No online booking",
    missing_reviews: "Few reviews",
    outdated_site: "Outdated site",
    no_analytics: "No analytics",
};

export function signalLabel(s: string): string {
    return SIGNAL_LABEL[s] ?? s.replace(/_/g, " ").replace(/^\w/, (c) => c.toUpperCase());
}

export const LINE_TYPE_LABEL: Record<string, string> = {
    mobile: "Mobile",
    fixed: "Landline",
    fixed_or_mobile: "Landline or mobile",
    voip: "VoIP",
    toll_free: "Toll-free",
    premium: "Premium rate",
    business: "Business number",
    unknown: "Unknown type",
};

export const COMPANY_TYPE_LABEL: Record<string, string> = {
    private: "Privately held",
    public: "Public company",
    partnership: "Partnership",
    self_employed: "Self-employed",
    nonprofit: "Nonprofit",
    educational: "Educational",
    government: "Government",
};

export const FIRMO_SOURCE_LABEL: Record<string, string> = {
    kvk: "KvK",
    wikidata: "Wikidata",
    website: "website",
    team_page: "named on site",
    estimate: "estimate",
    dataset: "company database",
    web_search: "web search",
};

// compactNumber writes 1200 as 1.2K and 3500000 as 3.5M.
export function compactNumber(n: number): string {
    if (n >= 1e9) return `${+(n / 1e9).toFixed(1)}B`;
    if (n >= 1e6) return `${+(n / 1e6).toFixed(1)}M`;
    if (n >= 1e4) return `${Math.round(n / 1e3)}K`;
    if (n >= 1e3) return `${+(n / 1e3).toFixed(1)}K`;
    return String(n);
}

// rangeText writes a known range; a missing maximum is open ("50+").
export function rangeText(min: number | undefined, max: number | undefined, unit = ""): string {
    const lo = min ?? 0;
    const hi = max ?? 0;
    if (!hi) return `${unit}${compactNumber(lo)}+`;
    if (lo === hi) return `${unit}${compactNumber(lo)}`;
    return `${unit}${compactNumber(lo)} to ${unit}${compactNumber(hi)}`;
}
