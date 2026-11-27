// Client for the HighLevel (GoHighLevel) sync endpoints (/integrations/gohighlevel).
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Request from "@/lib/api/client/Request";

export interface GHLSettings {
    location_id: string;
    auth_type: "private_token" | "oauth";
    has_token: boolean;
    /** The token's last four characters; the token itself never comes back. */
    token_hint: string;
    pipeline_id: string;
    pipeline_stage_id: string;
    tags: string[];
    interested_intents: string[];
    enabled: boolean;
    inbound_enabled: boolean;
    /** Empty until the settings are first saved. */
    inbound_url: string;
    inbound_secret: string;
    default_campaign_id?: string | null;
    last_error: string;
    last_pushed_at?: string | null;
    updated_at?: string | null;
}

export interface GHLSettingsInput {
    location_id?: string;
    token?: string;
    pipeline_id?: string;
    pipeline_stage_id?: string;
    tags?: string[];
    interested_intents?: string[];
    enabled?: boolean;
    inbound_enabled?: boolean;
    default_campaign_id?: string;
    clear_campaign?: boolean;
    rotate_inbound_secret?: boolean;
}

export interface GHLStage {
    id: string;
    name: string;
    position: number;
}

export interface GHLPipeline {
    id: string;
    name: string;
    stages: GHLStage[];
}

export interface GHLPush {
    id: string;
    contact_email: string;
    campaign_id?: string | null;
    intent: string;
    status: "pending" | "pushed" | "failed" | "skipped";
    attempts: number;
    ghl_contact_id: string;
    ghl_opportunity_id: string;
    last_error: string;
    pushed_at?: string | null;
    created_at: string;
}

/** Reply intents the inbox tagger and the reply classifier can produce, in the order the page offers them. */
export const GHL_INTENTS: { value: string; label: string }[] = [
    { value: "agreed", label: "Agreed to a next step" },
    { value: "wants_info", label: "Wants more information" },
    { value: "wants_pricing", label: "Asked about pricing" },
    { value: "scheduling", label: "Scheduling a call" },
    { value: "question_answered", label: "Answered our question" },
    { value: "in_progress", label: "Working on it" },
    { value: "not_now", label: "Not now" },
    { value: "positive", label: "Positive (basic classifier)" },
    { value: "question", label: "Question (basic classifier)" },
];

const BASE = "/integrations/gohighlevel";
const KEY = ["integrations", "gohighlevel", "settings"] as const;
const PUSHES_KEY = ["integrations", "gohighlevel", "pushes"] as const;

export const ghlSettingsQuery = queryOptions({
    queryKey: KEY,
    queryFn: () => Request<GHLSettings>({ method: "GET", url: `${BASE}/settings`, authorization: true }),
});

export const useGHLSettings = () => useQuery(ghlSettingsQuery);

export const ghlPushesQuery = queryOptions({
    queryKey: PUSHES_KEY,
    queryFn: () => Request<{ data: GHLPush[] }>({ method: "GET", url: `${BASE}/pushes`, params: { limit: 20 }, authorization: true }),
    // Pushes happen when replies arrive, which no dashboard event announces.
    refetchInterval: 60_000,
});

export const useGHLPushes = (enabled: boolean) => useQuery({ ...ghlPushesQuery, enabled });

export const useGHLPipelines = (enabled: boolean) =>
    useQuery({
        queryKey: ["integrations", "gohighlevel", "pipelines"],
        queryFn: () => Request<{ data: GHLPipeline[] }>({ method: "GET", url: `${BASE}/pipelines`, authorization: true }),
        enabled,
        retry: false,
        staleTime: 5 * 60_000,
    });

export function useGHLMutations() {
    const qc = useQueryClient();
    return {
        save: useMutation({
            mutationFn: (body: GHLSettingsInput) => Request<GHLSettings>({ method: "PUT", url: `${BASE}/settings`, data: body, authorization: true }),
            onSuccess: (next) => qc.setQueryData(KEY, next),
            onSettled: () => qc.invalidateQueries({ queryKey: ["integrations", "gohighlevel"] }),
        }),
        test: useMutation({
            mutationFn: (body: { location_id?: string; token?: string }) =>
                Request<{ ok: boolean; pipelines: GHLPipeline[] }>({ method: "POST", url: `${BASE}/test`, data: body, authorization: true }),
        }),
    };
}

/** Splits a comma separated tag list the way the server stores it: trimmed, lowercased, no repeats. */
export function parseTags(raw: string): string[] {
    const out: string[] = [];
    for (const part of raw.split(",")) {
        const t = part.trim().toLowerCase();
        if (t && !out.includes(t)) out.push(t);
    }
    return out;
}

/** Says what the sync still needs before it can be turned on, or null when nothing is missing. */
export function missingForSync(s: Pick<GHLSettings, "location_id" | "has_token" | "pipeline_id" | "pipeline_stage_id" | "interested_intents">): string | null {
    if (!s.location_id || !s.has_token) return "Connect a location first.";
    if (!s.pipeline_id || !s.pipeline_stage_id) return "Choose a pipeline and stage first.";
    if (s.interested_intents.length === 0) return "Choose at least one reply intent first.";
    return null;
}

export function describePush(p: GHLPush): string {
    switch (p.status) {
        case "pushed":
            return "Sent to HighLevel";
        case "pending":
            return p.attempts > 0 ? `Retrying (${p.attempts} attempts): ${p.last_error}` : "Queued";
        case "skipped":
            return p.last_error || "Skipped";
        default:
            return `Failed: ${p.last_error}`;
    }
}
