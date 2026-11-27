// Triage: one reply at a time, oldest undecided first, with a decision rail.
//
// A decision files the reply under a category (optimistic, through the same
// mutation the Board and the T menu use) and slides the next one in. Decided
// replies stay in the session so K walks back to one; Skip sends a reply to the
// end of the queue. The reader is the real ThreadView, so replying, labels and
// the contact panel work here exactly as they do in the List.

import React from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
    ArchiveIcon,
    CheckIcon,
    ChevronLeftIcon,
    PanelLeftIcon,
    SkipForwardIcon,
    StarIcon,
} from "lucide-react";

import { ThreadView } from "@/components/app/unibox/ThreadView";
import { useConversationActions } from "@/hooks/useConversationActions";
import { useShortcutActions } from "@/hooks/useShortcutActions";
import { useScopeReadOnly } from "@/hooks/usePermission";
import type { UniboxListRow } from "@/lib/api/client/app/unibox/searchIncoming";
import type { UniboxSearchParams } from "@/lib/api/models/app/unibox/UniboxSearch";
import { cn } from "@/lib/utils";
import { useAppStore } from "@/stores";
import { CategoryDot, IntentChips } from "./TriageParts";
import {
    buildTriageQueue,
    categoryForDigit,
    categoryOf,
    currentTriageId,
    initialTriageState,
    isStarred,
    NEEDS_REVIEW_TITLE,
    suggestCategory,
    triageList,
    triageProgress,
    triageReducer,
    UNCATEGORIZED,
} from "./triageModel";
import {
    threadKey,
    useInboxRows,
    useSetThreadCategory,
    useThreadInsights,
    useToggleStar,
    useTriageCategories,
} from "./useTriage";

// How far back the queue reaches for the oldest undecided reply.
const TRIAGE_ROWS = 500;

const slide = {
    enter: (dir: number) => ({ x: dir * 48, opacity: 0 }),
    center: { x: 0, opacity: 1 },
    exit: (dir: number) => ({ x: dir * -48, opacity: 0 }),
};

interface TriageViewProps {
    scopeKey: string;
    scopeLabel: string;
    params: UniboxSearchParams;
    search: string;
    /** The thread in the URL, which the session starts on when it is undecided. */
    openThreadId: string | null;
    viewSwitch: React.ReactNode;
    onOpenScopeSheet?: () => void;
    onShowList: () => void;
}

export function TriageView({
    scopeKey,
    scopeLabel,
    params,
    search,
    openThreadId,
    viewSwitch,
    onOpenScopeSheet,
    onShowList,
}: TriageViewProps) {
    const readOnly = useScopeReadOnly("ACCESS_UNIBOX");
    const categories = useTriageCategories();
    const { rows, loading, filling, error, refetch } = useInboxRows(params, search, scopeKey, TRIAGE_ROWS);
    const setCategory = useSetThreadCategory();
    const star = useToggleStar();
    const actions = useConversationActions();
    const setSelectedThreadId = useAppStore((s) => s.setSelectedThreadId);
    const setSelectedAccountId = useAppStore((s) => s.setSelectedAccountId);

    const queue = React.useMemo(
        () =>
            buildTriageQueue(
                rows.map((r) => ({ id: threadKey(r), date: new Date(r.internal_date).getTime(), labels: r.labels, from: r.from_addr, subject: r.subject })),
                categories,
            ),
        [rows, categories],
    );
    const rowById = React.useMemo(() => new Map(rows.map((r) => [threadKey(r), r])), [rows]);
    // Decided replies can leave the list (archived, filtered out); they stay reachable with K.
    const [kept, setKept] = React.useState<Record<string, UniboxListRow>>({});

    const [state, dispatch] = React.useReducer(triageReducer, openThreadId, initialTriageState);
    // A new scope or search is a new queue.
    const sessionKey = `${scopeKey}\n${search}`;
    const [session, setSession] = React.useState(sessionKey);
    if (session !== sessionKey) {
        setSession(sessionKey);
        dispatch({ type: "reset" });
        setKept({});
    }

    // Wait for the older pages before choosing, so the first reply shown really is the oldest.
    const ready = !loading && !filling;
    const currentId = ready ? currentTriageId(queue, state) : null;
    const list = React.useMemo(() => triageList(queue, state), [queue, state]);
    const progress = triageProgress(queue, state);
    const row = currentId ? rowById.get(currentId) ?? kept[currentId] : undefined;
    const version = row ? new Date(row.internal_date).getTime() : undefined;
    const insights = useThreadInsights(currentId, version);
    const suggestion = row ? suggestCategory(row.labels, insights.data, categories) : null;
    const current = row ? categoryOf(row.labels, categories) : UNCATEGORIZED;

    const keep = React.useCallback((id: string, r: UniboxListRow | undefined) => {
        if (r) setKept((k) => (k[id] === r ? k : { ...k, [id]: r }));
    }, []);

    // Pin the reply on screen, so a page landing never swaps it mid-read. One
    // that got its category another way (the T menu in the reader, a teammate)
    // counts as decided rather than vanishing from the count.
    React.useEffect(() => {
        const shown = state.currentId;
        if (ready && shown && !state.decided.includes(shown) && !queue.includes(shown)) {
            const r = rowById.get(shown);
            if (r && categoryOf(r.labels, categories) !== UNCATEGORIZED) {
                keep(shown, r);
                dispatch({ type: "decide", id: shown, queue });
                return;
            }
        }
        if (currentId && shown !== currentId) dispatch({ type: "focus", id: currentId });
    }, [ready, currentId, state.currentId, state.decided, queue, rowById, categories, keep]);

    // The reader marks what it shows as read and the URL names it, as in the List.
    const accountRef = React.useRef<string | null>(null);
    accountRef.current = row?.email_id ?? null;
    React.useEffect(() => {
        if (!currentId) return;
        setSelectedThreadId(currentId);
        setSelectedAccountId(accountRef.current);
    }, [currentId, setSelectedThreadId, setSelectedAccountId]);

    const decide = React.useCallback(
        (key: string) => {
            if (!currentId || readOnly) return;
            keep(currentId, row);
            if (key !== current) setCategory.mutate({ threadId: currentId, key });
            dispatch({ type: "decide", id: currentId, queue });
        },
        [currentId, readOnly, keep, row, current, setCategory, queue],
    );

    const archive = React.useCallback(() => {
        if (!currentId || readOnly) return;
        keep(currentId, row);
        void actions.file([currentId], "archive");
        dispatch({ type: "decide", id: currentId, queue });
    }, [currentId, readOnly, keep, row, actions, queue]);

    const skip = React.useCallback(() => {
        if (currentId) dispatch({ type: "skip", id: currentId, queue });
    }, [currentId, queue]);

    const step = React.useCallback((delta: number) => dispatch({ type: "move", delta, queue }), [queue]);

    const accept = React.useCallback(() => {
        if (suggestion && suggestion !== current) decide(suggestion);
        else step(1);
    }, [suggestion, current, decide, step]);

    useShortcutActions({
        listMove: step,
        listEdge: (edge) => {
            const id = edge === "first" ? list[0] : list[list.length - 1];
            if (id) dispatch({ type: "focus", id });
        },
        triageAccept: accept,
        ...(readOnly
            ? {}
            : {
                  setCategory: (digit: string) => {
                      const cat = categoryForDigit(digit, categories);
                      if (cat) decide(cat.key);
                  },
                  toggleStar: () => {
                      if (currentId) star.mutate({ threadId: currentId });
                  },
                  listArchive: archive,
              }),
    });

    const decidedCount = state.decided.length;
    const done = ready && !currentId;
    const starred = isStarred(row?.labels);
    const needsReview = (row?.labels ?? []).some((l) => l.title.toLowerCase() === NEEDS_REVIEW_TITLE.toLowerCase());
    const suggestedTitle = suggestion ? categories.find((c) => c.key === suggestion)?.title : undefined;

    return (
        <div className="relative flex flex-col h-full min-w-0 bg-white">
            <div className="h-11 pl-3 pr-2 shrink-0 flex items-center gap-2 border-b border-slate-200">
                {onOpenScopeSheet && (
                    <button
                        type="button"
                        onClick={onOpenScopeSheet}
                        aria-label="Switch view"
                        className="lg:hidden size-7 -ml-1 rounded-md text-slate-500 hover:text-slate-900 hover:bg-slate-100 inline-flex items-center justify-center transition-colors shrink-0"
                    >
                        <PanelLeftIcon className="w-4 h-4" />
                    </button>
                )}
                <h1 className="text-[13.5px] font-semibold text-slate-900 shrink-0">Triage</h1>
                <span className="text-[12px] text-slate-400 truncate min-w-0">{scopeLabel}</span>
                <span className="flex-1" />
                {ready && list.length > 0 && (
                    <span className="flex items-center gap-2 shrink-0" aria-live="polite">
                        <span className="tabular-nums text-[11.5px] text-slate-500">
                            {done ? `${decidedCount} decided` : `${progress.position} of ${progress.total}`}
                        </span>
                        <span aria-hidden className="hidden sm:block w-20 h-1 rounded-full bg-slate-100 overflow-hidden">
                            <motion.span
                                className="block h-full rounded-full bg-sky-500"
                                animate={{ width: `${list.length ? (decidedCount / list.length) * 100 : 0}%` }}
                                transition={{ duration: 0.25 }}
                            />
                        </span>
                    </span>
                )}
                {viewSwitch}
            </div>

            <div className="flex-1 min-h-0 flex flex-col md:flex-row">
                <div className="relative flex-1 min-w-0 min-h-0 overflow-hidden">
                    {error && rows.length === 0 ? (
                        <Centered>
                            <p className="text-[12.5px] text-slate-900 font-medium mb-1">Couldn't load replies</p>
                            <p className="text-[11.5px] text-slate-500 mb-3">{error.message || "Request failed"}</p>
                            <button
                                type="button"
                                onClick={() => refetch()}
                                className="h-7 px-2.5 rounded-md bg-slate-900 hover:bg-slate-800 text-white text-[12px] font-medium transition-colors"
                            >
                                Try again
                            </button>
                        </Centered>
                    ) : !ready ? (
                        <Centered>
                            <p className="text-[12px] text-slate-400">Finding replies that need a decision</p>
                        </Centered>
                    ) : done ? (
                        <Centered>
                            <motion.div
                                initial={{ scale: 0.6, opacity: 0 }}
                                animate={{ scale: 1, opacity: 1 }}
                                transition={{ type: "spring", stiffness: 380, damping: 22 }}
                                className="mx-auto mb-3 size-9 rounded-full bg-emerald-50 text-emerald-600 inline-flex items-center justify-center"
                            >
                                <CheckIcon className="w-4 h-4" strokeWidth={2.25} />
                            </motion.div>
                            <p className="text-[12.5px] text-slate-700 font-medium mb-1">Nothing left to triage</p>
                            <p className="text-[11.5px] text-slate-400 max-w-[34ch] mx-auto leading-relaxed">
                                {decidedCount > 0
                                    ? `You decided ${decidedCount} ${decidedCount === 1 ? "reply" : "replies"}. New replies show up here as they arrive.`
                                    : "Every reply in this view has a category. New ones show up here as they arrive."}
                            </p>
                            <div className="mt-3 flex items-center justify-center gap-2">
                                {decidedCount > 0 && (
                                    <button
                                        type="button"
                                        onClick={() => step(-1)}
                                        className="h-7 px-2.5 rounded-md border border-slate-200 hover:border-slate-300 text-[11.5px] text-slate-700 inline-flex items-center gap-1 transition-colors"
                                    >
                                        <ChevronLeftIcon className="w-3 h-3" />
                                        Review the last one
                                    </button>
                                )}
                                <button
                                    type="button"
                                    onClick={onShowList}
                                    className="h-7 px-2.5 rounded-md bg-slate-900 hover:bg-slate-800 text-white text-[11.5px] font-medium transition-colors"
                                >
                                    Back to the list
                                </button>
                            </div>
                        </Centered>
                    ) : (
                        <AnimatePresence initial={false} custom={state.direction} mode="wait">
                            <motion.div
                                key={currentId}
                                custom={state.direction}
                                variants={slide}
                                initial="enter"
                                animate="center"
                                exit="exit"
                                transition={{ duration: 0.16, ease: [0.16, 1, 0.3, 1] }}
                                className="absolute inset-0 flex flex-col"
                            >
                                {currentId && <ThreadView threadId={currentId} />}
                            </motion.div>
                        </AnimatePresence>
                    )}
                </div>

                {!done && ready && currentId && (
                    <aside
                        aria-label="Decision"
                        className="shrink-0 md:w-72 border-t md:border-t-0 md:border-l border-slate-200 bg-slate-50/60 overflow-y-auto max-h-[45%] md:max-h-none"
                    >
                        <div className="p-3 space-y-4">
                            <section>
                                <h2 className="text-[10px] uppercase tracking-[0.14em] text-slate-400 font-medium mb-1.5">Signals</h2>
                                <div className="flex flex-wrap items-center gap-1 min-h-4">
                                    {needsReview && (
                                        <span className="inline-flex items-center h-4 px-1.5 rounded-sm border border-amber-200 bg-amber-50 text-[10px] font-medium text-amber-700">
                                            Needs review
                                        </span>
                                    )}
                                    <IntentChips chips={insights.data} max={6} />
                                    {!needsReview && (insights.data ?? []).length === 0 && (
                                        <span className="text-[11.5px] text-slate-400">
                                            {insights.isPending ? "Reading the reply" : "No intent signals"}
                                        </span>
                                    )}
                                </div>
                                {suggestedTitle && suggestion !== current && (
                                    <p className="mt-2 text-[11.5px] text-slate-500">
                                        Suggested: <span className="font-medium text-slate-800">{suggestedTitle}</span>
                                        <kbd className="ml-1.5 h-4 px-1 inline-flex items-center rounded border border-slate-200 bg-white font-mono text-[10px] text-slate-400">
                                            Enter
                                        </kbd>
                                    </p>
                                )}
                            </section>

                            <section>
                                <h2 className="text-[10px] uppercase tracking-[0.14em] text-slate-400 font-medium mb-1.5">Decide</h2>
                                <div className="grid grid-cols-2 md:grid-cols-1 gap-1">
                                    {categories.map((c) => {
                                        const chosen = c.key === current;
                                        const suggested = c.key === suggestion && !chosen;
                                        return (
                                            <button
                                                key={c.key}
                                                type="button"
                                                disabled={readOnly}
                                                aria-pressed={chosen}
                                                onClick={() => decide(c.key)}
                                                className={cn(
                                                    "h-8 px-2.5 rounded-md border text-left text-[12.5px] inline-flex items-center gap-2 transition-colors disabled:opacity-50",
                                                    chosen
                                                        ? "border-sky-300 bg-sky-50 text-sky-800 font-medium"
                                                        : suggested
                                                          ? "border-sky-300 bg-white text-slate-900 ring-2 ring-sky-100"
                                                          : "border-slate-200 bg-white text-slate-700 hover:border-slate-300 hover:text-slate-900",
                                                )}
                                            >
                                                <CategoryDot categoryKey={c.key} />
                                                <span className="flex-1 truncate">{c.title}</span>
                                                {chosen && <CheckIcon className="w-3 h-3 text-sky-600 shrink-0" />}
                                                <kbd className="hidden md:inline-flex h-4 px-1 items-center rounded border border-slate-200 bg-slate-50 font-mono text-[10px] text-slate-400 shrink-0">
                                                    {c.shortcut}
                                                </kbd>
                                            </button>
                                        );
                                    })}
                                </div>
                            </section>

                            <section className="grid grid-cols-4 md:grid-cols-2 gap-1">
                                <RailButton
                                    label={starred ? "Unstar" : "Star"}
                                    kbd="S"
                                    disabled={readOnly}
                                    onClick={() => star.mutate({ threadId: currentId })}
                                    icon={<StarIcon className={cn("w-3.5 h-3.5", starred && "text-amber-500")} fill={starred ? "currentColor" : "none"} />}
                                    pressed={starred}
                                />
                                <RailButton
                                    label="Archive"
                                    kbd="E"
                                    disabled={readOnly}
                                    onClick={archive}
                                    icon={<ArchiveIcon className="w-3.5 h-3.5" />}
                                />
                                <RailButton
                                    label="Previous"
                                    kbd="K"
                                    disabled={progress.position <= 1}
                                    onClick={() => step(-1)}
                                    icon={<ChevronLeftIcon className="w-3.5 h-3.5" />}
                                />
                                <RailButton label="Skip" kbd="J" onClick={skip} icon={<SkipForwardIcon className="w-3.5 h-3.5" />} />
                            </section>
                        </div>
                    </aside>
                )}
            </div>
        </div>
    );
}

function Centered({ children }: { children: React.ReactNode }) {
    return (
        <div className="absolute inset-0 flex items-center justify-center px-5">
            <div className="text-center">{children}</div>
        </div>
    );
}

function RailButton({
    label,
    kbd,
    icon,
    onClick,
    disabled,
    pressed,
}: {
    label: string;
    kbd: string;
    icon: React.ReactNode;
    onClick: () => void;
    disabled?: boolean;
    pressed?: boolean;
}) {
    return (
        <button
            type="button"
            onClick={onClick}
            disabled={disabled}
            aria-pressed={pressed}
            title={`${label} (${kbd.toLowerCase()})`}
            className="h-8 px-2 rounded-md border border-slate-200 bg-white text-[12px] text-slate-700 hover:border-slate-300 hover:text-slate-900 inline-flex items-center gap-1.5 transition-colors disabled:opacity-40 disabled:pointer-events-none"
        >
            <span className="text-slate-400 shrink-0">{icon}</span>
            <span className="truncate">{label}</span>
            <kbd className="ml-auto hidden md:inline-flex h-4 px-1 items-center rounded border border-slate-200 bg-slate-50 font-mono text-[10px] text-slate-400 shrink-0">
                {kbd}
            </kbd>
        </button>
    );
}
