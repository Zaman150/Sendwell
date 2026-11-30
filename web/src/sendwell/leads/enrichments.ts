// The Clay-style enrichment columns of the lead table: what each one shows, what
// feeds it, the waterfall of sources it tries in order, and how a cell is run.
import type { Lead, LeadEmail, LeadEnrichRequest } from "@/lib/api/models/app/leads/Lead";

export type EnrichmentId = "site" | "signals" | "tech" | "fit" | "people" | "email" | "verify";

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
        steps: ["Website from the listing", "Name search for a missing website", "Site reader for sites that block bots (Crawl4AI or Jina)"],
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
        id: "people",
        label: "Decision makers",
        summary: "Owners and managers named on the site, up to your people-per-company limit.",
        needs: "Website read",
        steps: ["Team and about pages", "Schema.org people", "Imprint and legal pages"],
        run: (webSearch) => ({ people: true, verify: false, web_search: webSearch }),
    },
    {
        id: "email",
        label: "Work email",
        summary: "The best address to write to, tried source by source until one answers.",
        needs: "Website read",
        steps: ["Published on the website", "The company's address pattern applied to each person", "Web search (SearXNG or the configured search)"],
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
    if (l.enrichment_status === "queued") return "running";
    if (id === "verify") {
        if (!l.email) return l.enrichment_status === "none" ? "empty" : "blocked";
        const s = primaryEmail(l)?.status;
        return s ? "done" : "empty";
    }
    switch (l.enrichment_status) {
        case "none":
            return "empty";
        case "failed":
            return "failed";
        case "no_website":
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
