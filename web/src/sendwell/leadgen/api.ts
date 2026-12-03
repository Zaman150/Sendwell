// Clients for the ideal customer profile (/icp) and the Approval Outbox (/outbox).
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Request from "@/lib/api/client/Request";

export interface ICPProfile {
    website_url: string;
    what_we_sell: string;
    who_buys: string;
    industries: string[];
    regions: string[];
    disqualifiers: string[];
    signals: string[];
    people_per_company: number;
    // Found first: owner, executive, manager, or words in a title ("marketing").
    decision_makers?: string[];
    // Title words that rule a person out ("intern", "assistant").
    exclude_titles?: string[];
    // The lead finder's AI columns: a question asked of every company.
    ai_columns?: ICPAIColumn[];
    // The company side of the profile; a missing or zero bound is no bound.
    companies?: ICPCompanyFilter;
    banned_phrases: string[];
    max_words: number;
    max_links: number;
    learned_at?: string | null;
    updated_at?: string | null;
}

export type AIColumnFormat = "text" | "yes_no" | "number";

export interface ICPAIColumn {
    // Empty on a new column; the server assigns one.
    id: string;
    name: string;
    prompt: string;
    format: AIColumnFormat;
    // "formula" computes the value in the table from the lead's fields; missing is an AI question.
    kind?: "ai" | "formula";
    formula?: string;
    // An AI column skips rows where this condition over the lead's fields is false.
    run_if?: string;
}

export type CompanyType = "private" | "public" | "partnership" | "self_employed" | "nonprofit" | "educational" | "government";

export interface ICPCompanyFilter {
    employees_min?: number;
    employees_max?: number;
    // US dollars a year.
    revenue_min?: number;
    revenue_max?: number;
    company_types?: CompanyType[];
    founded_min?: number;
    founded_max?: number;
    technologies?: string[];
    // Companies whose facts could not be found count as outside.
    exclude_unknown?: boolean;
}

export interface SignalDef {
    key: string;
    label: string;
    description: string;
}

export interface ICPState {
    profile: ICPProfile;
    signals: SignalDef[];
    ai_ready: boolean;
}

export interface ICPDraft {
    what_we_sell: string;
    who_buys: string;
    industries: string[];
    regions: string[];
    disqualifiers: string[];
    pages: string[];
}

const ICP_KEY = ["icp"] as const;

export const icpQuery = queryOptions({
    queryKey: ICP_KEY,
    queryFn: () => Request<ICPState>({ method: "GET", url: "/icp", authorization: true }),
});

export const useICP = () => useQuery(icpQuery);

export function useICPMutations() {
    const qc = useQueryClient();
    return {
        save: useMutation({
            mutationFn: (body: ICPProfile) => Request<ICPState>({ method: "PUT", url: "/icp", data: body, authorization: true }),
            onSuccess: (data) => qc.setQueryData(ICP_KEY, data),
        }),
        learn: useMutation({
            mutationFn: (website_url: string) => Request<ICPDraft>({ method: "POST", url: "/icp/learn", data: { website_url }, authorization: true }),
        }),
    };
}

/** Merges a drafted profile into the one being edited; lists keep what was already typed. */
export function applyDraft(p: ICPProfile, d: ICPDraft): ICPProfile {
    const merge = (a: string[], b: string[]) => {
        const seen = new Set(a.map((x) => x.toLowerCase()));
        return [...a, ...b.filter((x) => !seen.has(x.toLowerCase()))];
    };
    return {
        ...p,
        what_we_sell: d.what_we_sell || p.what_we_sell,
        who_buys: d.who_buys || p.who_buys,
        industries: merge(p.industries, d.industries ?? []),
        regions: merge(p.regions, d.regions ?? []),
        disqualifiers: merge(p.disqualifiers, d.disqualifiers ?? []),
    };
}

/** Splits a comma or newline separated field into trimmed, unique items. */
export function splitList(raw: string): string[] {
    const out: string[] = [];
    for (const part of raw.split(/[\n,]/)) {
        const v = part.trim();
        if (v && !out.some((x) => x.toLowerCase() === v.toLowerCase())) out.push(v);
    }
    return out;
}

export interface OutboxCampaign {
    campaign_id: string;
    campaign_name: string;
    status: string;
    autopilot: boolean;
    waiting: number;
    flagged: number;
}

export interface OutboxState {
    controls: {
        approval_default: boolean;
        paused_at?: string | null;
        paused_reason: string;
        instance_paused_at?: string | null;
        instance_paused_reason: string;
    };
    campaigns: OutboxCampaign[];
    reply_drafts: number;
}

const OUTBOX_KEY = ["outbox"] as const;

export const outboxQuery = queryOptions({
    queryKey: OUTBOX_KEY,
    queryFn: () => Request<OutboxState>({ method: "GET", url: "/outbox", authorization: true }),
    refetchInterval: 30_000,
});

export const useOutbox = () => useQuery(outboxQuery);

export function useUpdateOutbox() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (body: { approval_default?: boolean; paused?: boolean; paused_reason?: string }) =>
            Request<OutboxState>({ method: "PUT", url: "/outbox", data: body, authorization: true }),
        onSuccess: (data) => qc.setQueryData(OUTBOX_KEY, data),
    });
}

export function pushLeadsToSupabase(body: Record<string, unknown>) {
    return Request<{ pushed: number; skipped: number }>({ method: "POST", url: "/leads/push-supabase", data: body, authorization: true });
}

/** Answers one AI column for up to 25 leads; the list refreshes from the result. */
export function useRunAIColumn() {
    const qc = useQueryClient();
    return useMutation({
        mutationFn: (body: { column_id: string; lead_ids: string[] }) =>
            Request<{ data: unknown[] }>({ method: "POST", url: "/leads/ai-column", data: body, authorization: true }),
        onSettled: () => qc.invalidateQueries({ queryKey: ["leads"] }),
    });
}
