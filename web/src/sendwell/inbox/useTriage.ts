// Data for the inbox Board and Triage views. Everything reads the same
// ["unibox","search"] cache the conversation list does, so a decision made in
// one view is already true in the others, and the realtime spine that refreshes
// the list (inbox events, unibox audit entries) refreshes these too.

import React from "react";
import {
    useMutation,
    useQuery,
    useQueryClient,
    type InfiniteData,
    type QueryClient,
} from "@tanstack/react-query";
import toast from "react-hot-toast/headless";

import useUniboxSearch from "@/lib/api/hooks/app/unibox/useUniboxSearch";
import useInboxDebouncedValue from "@/hooks/useBrowseDebouncedValue";
import type { UniboxListRow } from "@/lib/api/client/app/unibox/searchIncoming";
import type { UniboxSearchParams } from "@/lib/api/models/app/unibox/UniboxSearch";
import type User from "@/lib/api/models/auth/User";
import { overlapping, patchQueries, restoreQueries, type Snapshot } from "@/lib/api/hooks/optimistic";
import { errorMessage } from "@/lib/errors/message";
import { useAppStore } from "@/stores";
import { createBatcher } from "./batcher";
import {
    getTriageCategories,
    getTriageInsights,
    INSIGHTS_MAX_THREADS,
    setThreadCategory,
    toggleThreadStar,
} from "./triageApi";
import {
    applyCategory,
    CATEGORY_COLORS,
    DEFAULT_TRIAGE_CATEGORIES,
    inboxViewKey,
    labelForTitle,
    parseInboxView,
    STARRED_COLOR,
    STARRED_TITLE,
    toggleStarLabel,
    type InboxView,
    type IntentChip,
    type ThreadLabel,
    type TriageCategory,
} from "./triageModel";

interface SearchPage {
    data: UniboxListRow[];
    pagination: { has_more: boolean; next_cursor: string | null };
}

export const threadKey = (row: Pick<UniboxListRow, "id" | "thread_id">) => row.thread_id || row.id;

// ── Categories ──────────────────────────────────────────────────────────────

export function useTriageCategories(): TriageCategory[] {
    const q = useQuery({
        // Outside ["unibox"]: the list never changes at runtime, so inbox events need not refetch it.
        queryKey: ["sendwell", "triage", "categories"],
        queryFn: ({ signal }) => getTriageCategories(signal),
        staleTime: Infinity,
        gcTime: Infinity,
    });
    return q.data && q.data.length > 0 ? q.data : DEFAULT_TRIAGE_CATEGORIES;
}

// ── Intent chips ────────────────────────────────────────────────────────────

const insightsBatch = createBatcher<IntentChip[]>(getTriageInsights, {
    max: INSIGHTS_MAX_THREADS,
    wait: 16,
    fallback: [],
});

/**
 * Intent chips for one thread. Every mounted row asks for its own, and the
 * batcher turns a screenful into one request. `version` (the newest message's
 * time) re-reads the chips once a new reply lands in the thread.
 */
export function useThreadInsights(threadId: string | null | undefined, version?: number) {
    return useQuery({
        queryKey: ["unibox", "insights", threadId ?? null, version ?? null],
        queryFn: () => insightsBatch(threadId!),
        enabled: !!threadId,
        staleTime: 5 * 60_000,
        gcTime: 30 * 60_000,
    });
}

// ── Label patches shared by the category and star mutations ─────────────────

function patchThreadLabels(
    queryClient: QueryClient,
    threadId: string,
    update: (labels: ThreadLabel[]) => ThreadLabel[],
): Promise<Snapshot> {
    return patchQueries(
        queryClient,
        [["unibox", "thread", "labels", threadId], ["unibox", "search"]],
        (data, key) => {
            if (key[2] === "labels") return Array.isArray(data) ? update(data as ThreadLabel[]) : data;
            const list = data as InfiniteData<SearchPage> | undefined;
            if (!Array.isArray(list?.pages)) return data;
            let changed = false;
            const pages = list.pages.map((page) => ({
                ...page,
                data: (page.data ?? []).map((row) => {
                    if (threadKey(row) !== threadId) return row;
                    changed = true;
                    return { ...row, labels: update(row.labels ?? []) };
                }),
            }));
            return changed ? { ...list, pages } : data;
        },
    );
}

function settleLabels(queryClient: QueryClient, threadId: string, created: boolean) {
    queryClient.invalidateQueries({ queryKey: ["unibox", "search"] });
    queryClient.invalidateQueries({ queryKey: ["unibox", "thread", "labels", threadId] });
    queryClient.invalidateQueries({ queryKey: ["unibox", "overview"] });
    // The server created the label row on first use; the rail and the label menu read it from the user.
    if (created) queryClient.invalidateQueries({ queryKey: ["auth", "me"] });
}

type PatchContext = { snapshot: Snapshot; created: boolean } | undefined;

// ── Set category ────────────────────────────────────────────────────────────

export const SET_CATEGORY_KEY = ["unibox", "thread", "category"] as const;

export function useSetThreadCategory() {
    const queryClient = useQueryClient();
    const categories = useTriageCategories();
    return useMutation<ThreadLabel[], unknown, { threadId: string; key: string }, PatchContext>({
        mutationKey: SET_CATEGORY_KEY,
        mutationFn: ({ threadId, key }) => setThreadCategory(threadId, key),
        onMutate: async ({ threadId, key }) => {
            const cat = categories.find((c) => c.key === key);
            if (!cat) return undefined;
            const me = queryClient.getQueryData<User>(["auth", "me"]);
            const chosen = labelForTitle(cat.title, me?.categories, CATEGORY_COLORS[key] ?? "#64748b");
            const snapshot = await patchThreadLabels(queryClient, threadId, (labels) =>
                applyCategory(labels, chosen, categories),
            );
            return { snapshot, created: chosen.id.startsWith("pending:") };
        },
        onError: (err, _vars, ctx) => {
            restoreQueries(queryClient, ctx?.snapshot);
            toast.error(errorMessage(err, "Couldn't change the category"));
        },
        onSuccess: (labels, { threadId }) => {
            queryClient.setQueryData(["unibox", "thread", "labels", threadId], labels);
        },
        onSettled: (_data, _err, { threadId }, ctx) => {
            // A run of decisions resyncs once, after the last, so a refetch never undoes the next patch.
            if (overlapping(queryClient, SET_CATEGORY_KEY)) return;
            settleLabels(queryClient, threadId, !!ctx?.created);
        },
    });
}

// ── Star ────────────────────────────────────────────────────────────────────

export const STAR_KEY = ["unibox", "thread", "star"] as const;

export function useToggleStar() {
    const queryClient = useQueryClient();
    return useMutation<{ labels: ThreadLabel[]; starred: boolean }, unknown, { threadId: string }, PatchContext>({
        mutationKey: STAR_KEY,
        mutationFn: ({ threadId }) => toggleThreadStar(threadId),
        onMutate: async ({ threadId }) => {
            const me = queryClient.getQueryData<User>(["auth", "me"]);
            const star = labelForTitle(STARRED_TITLE, me?.categories, STARRED_COLOR);
            const snapshot = await patchThreadLabels(queryClient, threadId, (labels) => toggleStarLabel(labels, star));
            return { snapshot, created: star.id.startsWith("pending:") };
        },
        onError: (err, _vars, ctx) => {
            restoreQueries(queryClient, ctx?.snapshot);
            toast.error(errorMessage(err, "Couldn't update the star"));
        },
        onSuccess: ({ labels }, { threadId }) => {
            queryClient.setQueryData(["unibox", "thread", "labels", threadId], labels);
        },
        onSettled: (_data, _err, { threadId }, ctx) => {
            if (overlapping(queryClient, STAR_KEY)) return;
            settleLabels(queryClient, threadId, !!ctx?.created);
        },
    });
}

// ── Remembered view ─────────────────────────────────────────────────────────

function readView(key: string): InboxView {
    try {
        return parseInboxView(window.localStorage.getItem(key));
    } catch {
        return "list";
    }
}

/** List, Board or Triage, remembered per user in this browser. */
export function useInboxView(): [InboxView, (view: InboxView) => void] {
    const userId = useAppStore((s) => s.user?.id);
    const key = inboxViewKey(userId);
    const [state, setState] = React.useState(() => ({ key, view: readView(key) }));
    let view = state.view;
    if (state.key !== key) {
        view = readView(key);
        setState({ key, view });
    }
    const set = React.useCallback(
        (next: InboxView) => {
            setState({ key, view: next });
            try {
                window.localStorage.setItem(key, next);
            } catch {
                // Private windows and blocked storage keep the choice for this visit only.
            }
        },
        [key],
    );
    return [view, set];
}

// ── Rows ────────────────────────────────────────────────────────────────────

/**
 * The scope's conversations, with the same params (and so the same cache
 * entry) the conversation list uses, loading further pages until `minRows`
 * are on hand so a board or a triage queue is not just the first page.
 */
export function useInboxRows(
    params: UniboxSearchParams,
    search: string,
    scopeKey: string,
    minRows: number,
) {
    const debouncedSearch = useInboxDebouncedValue(search, scopeKey);
    const debouncedFrom = useInboxDebouncedValue(params.from, scopeKey);
    const merged = React.useMemo(() => {
        const next: UniboxSearchParams = { ...params, from: debouncedFrom?.trim() || undefined };
        if (debouncedSearch.trim()) next.query = debouncedSearch.trim();
        return next;
    }, [params, debouncedSearch, debouncedFrom]);
    const emptyScope = params.accountIds?.length === 0 || params.categoryIds?.length === 0;
    const q = useUniboxSearch(merged, scopeKey, !emptyScope);
    const rows = emptyScope ? [] : q.emails;

    const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = q;
    const count = rows.length;
    React.useEffect(() => {
        if (emptyScope || !hasNextPage || isFetchingNextPage || isFetchNextPageError) return;
        if (count >= minRows) return;
        void fetchNextPage();
    }, [emptyScope, hasNextPage, isFetchingNextPage, isFetchNextPageError, count, minRows, fetchNextPage]);

    return {
        rows,
        loading: !emptyScope && (q.isPending || (q.isPlaceholderData && rows.length === 0)),
        filling: !emptyScope && !!hasNextPage && count < minRows && !isFetchNextPageError,
        error: q.isError ? q.error : null,
        refetch: q.refetch,
        hasNextPage: !emptyScope && !!hasNextPage,
        isFetchingNextPage,
        fetchNextPage,
    };
}
