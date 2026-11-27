// Board and Triage endpoints.
// GET  /unibox/triage/categories
// POST /unibox/triage/insights { thread_ids }   (at most 200)
// PUT  /unibox/thread/category { thread_id, category }
// POST /unibox/thread/star     { thread_id }

import Request from "@/lib/api/client/Request";
import type { IntentChip, ThreadLabel, TriageCategory } from "./triageModel";

export const INSIGHTS_MAX_THREADS = 200;

export async function getTriageCategories(signal?: AbortSignal): Promise<TriageCategory[]> {
    const res = await Request<{ categories?: TriageCategory[] }>({
        method: "GET",
        url: "/unibox/triage/categories",
        authorization: true,
        signal,
    });
    return Array.isArray(res?.categories) ? res.categories : [];
}

export async function getTriageInsights(threadIds: string[]): Promise<Record<string, IntentChip[]>> {
    const res = await Request<{ insights?: Record<string, IntentChip[] | null> }>({
        method: "POST",
        url: "/unibox/triage/insights",
        data: { thread_ids: threadIds },
        authorization: true,
    });
    const out: Record<string, IntentChip[]> = {};
    for (const [id, chips] of Object.entries(res?.insights ?? {})) out[id] = chips ?? [];
    return out;
}

export async function setThreadCategory(threadId: string, category: string): Promise<ThreadLabel[]> {
    const res = await Request<{ labels?: ThreadLabel[] }>({
        method: "PUT",
        url: "/unibox/thread/category",
        data: { thread_id: threadId, category },
        authorization: true,
    });
    return res?.labels ?? [];
}

export async function toggleThreadStar(threadId: string): Promise<{ labels: ThreadLabel[]; starred: boolean }> {
    const res = await Request<{ labels?: ThreadLabel[]; starred?: boolean }>({
        method: "POST",
        url: "/unibox/thread/star",
        data: { thread_id: threadId },
        authorization: true,
    });
    return { labels: res?.labels ?? [], starred: !!res?.starred };
}
