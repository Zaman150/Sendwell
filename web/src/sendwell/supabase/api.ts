// Client for the Supabase lead sync endpoints (/lead-sync/supabase/sources).
import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Request from "@/lib/api/client/Request";

export interface SupabaseSyncResult {
    read: number;
    skipped_status: number;
    skipped_invalid: number;
    skipped_suppressed: number;
    skipped_duplicate: number;
    imported?: { imported: number; updated: number; skipped: number; failed: number };
}

export interface SupabaseLeadSource {
    id: string;
    label: string;
    table_name: string;
    include_catch_all: boolean;
    include_unknown: boolean;
    target_campaign_id?: string | null;
    interval_minutes: number;
    enabled: boolean;
    status: "idle" | "running" | "error";
    next_run_at: string;
    last_synced_at?: string | null;
    last_error: string;
    last_result?: SupabaseSyncResult | null;
}

export interface SupabaseSourceInput {
    label?: string;
    table_name?: string;
    include_catch_all?: boolean;
    include_unknown?: boolean;
    target_campaign_id?: string;
    clear_campaign?: boolean;
    interval_minutes?: number;
    enabled?: boolean;
}

const KEY = ["lead-sync", "supabase", "sources"] as const;

export const supabaseSourcesQuery = queryOptions({
    queryKey: KEY,
    queryFn: () => Request<{ configured: boolean; data: SupabaseLeadSource[] }>({ method: "GET", url: "/lead-sync/supabase/sources", authorization: true }),
    // A run started by the schedule or by n8n shows up without a reload.
    refetchInterval: 30_000,
});

export const useSupabaseSources = () => useQuery(supabaseSourcesQuery);

export function useSupabaseSourceMutations() {
    const qc = useQueryClient();
    const done = () => qc.invalidateQueries({ queryKey: KEY });
    return {
        create: useMutation({
            mutationFn: (body: SupabaseSourceInput) => Request<SupabaseLeadSource>({ method: "POST", url: "/lead-sync/supabase/sources", data: body, authorization: true }),
            onSettled: done,
        }),
        update: useMutation({
            mutationFn: ({ id, body }: { id: string; body: SupabaseSourceInput }) => Request<SupabaseLeadSource>({ method: "PATCH", url: `/lead-sync/supabase/sources/${id}`, data: body, authorization: true }),
            // Turning a source on or off is predictable, so it shows at once and rolls back on failure.
            onMutate: async ({ id, body }) => {
                await qc.cancelQueries({ queryKey: KEY });
                const before = qc.getQueryData<{ configured: boolean; data: SupabaseLeadSource[] }>(KEY);
                if (before) qc.setQueryData(KEY, { ...before, data: before.data.map((s) => (s.id === id ? { ...s, ...body } : s)) });
                return { before };
            },
            onError: (_e, _v, ctx) => ctx?.before && qc.setQueryData(KEY, ctx.before),
            onSettled: done,
        }),
        remove: useMutation({
            mutationFn: (id: string) => Request<void>({ method: "DELETE", url: `/lead-sync/supabase/sources/${id}`, authorization: true }),
            onSettled: done,
        }),
        sync: useMutation({
            mutationFn: (id: string) => Request<SupabaseSyncResult>({ method: "POST", url: `/lead-sync/supabase/sources/${id}/sync`, authorization: true }),
            onSettled: done,
        }),
    };
}

/** One line saying what the last run did. */
export function describeResult(r?: SupabaseSyncResult | null): string {
    if (!r) return "Not run yet";
    const imported = r.imported?.imported ?? 0;
    const skipped = r.skipped_duplicate + r.skipped_suppressed + r.skipped_status + r.skipped_invalid;
    const parts = [`${imported} imported`, `${r.read} read`];
    if (skipped > 0) parts.push(`${skipped} skipped (${r.skipped_duplicate} already known, ${r.skipped_suppressed} suppressed)`);
    return parts.join(" · ");
}
