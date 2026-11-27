// Board: the scope's replies in one column per category plus Uncategorized.
//
// A card moves by dragging it to another column, by its "Correct category"
// menu, or from the keyboard (J/K within a column, H/L across, 1-6 or T on the
// focused card). Every move is optimistic over the shared list cache, so the
// List view and the thread header agree the moment the card lands.

import React from "react";
import { LayoutGroup, motion } from "framer-motion";
import { ChevronLeftIcon, PanelLeftIcon } from "lucide-react";

import { ThreadView } from "@/components/app/unibox/ThreadView";
import ComposeButton from "@/components/app/unibox/compose/ComposeButton";
import { SearchInput } from "@/components/ui/field";
import { useConversationActions } from "@/hooks/useConversationActions";
import { useShortcutActions } from "@/hooks/useShortcutActions";
import { useScopeReadOnly } from "@/hooks/usePermission";
import type { UniboxListRow } from "@/lib/api/client/app/unibox/searchIncoming";
import type { UniboxSearchParams } from "@/lib/api/models/app/unibox/UniboxSearch";
import { bareEmail, nameFromAddr } from "@/lib/helper/emailAddress";
import { cn } from "@/lib/utils";
import { useAppStore } from "@/stores";
import { ThreadDrawer } from "./ThreadDrawer";
import { CategoryDot, CategoryMenu, IntentChips, StarButton } from "./TriageParts";
import {
    boardColumns,
    boardMove,
    categoryForDigit,
    isStarred,
    NEEDS_REVIEW_TITLE,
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

// Enough pages that a board is a board and not the newest fifty.
const BOARD_ROWS = 200;

function relative(d: Date): string {
    const diff = Date.now() - d.getTime();
    const m = Math.floor(diff / 60_000);
    if (m < 1) return "now";
    if (m < 60) return `${m}m`;
    const h = Math.floor(m / 60);
    if (h < 24) return `${h}h`;
    const days = Math.floor(h / 24);
    if (days < 7) return `${days}d`;
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

interface BoardViewProps {
    scopeKey: string;
    scopeLabel: string;
    params: UniboxSearchParams;
    search: string;
    setSearch: (value: string) => void;
    /** The conversation open in the drawer (from the URL). */
    openThreadId: string | null;
    onCloseThread: () => void;
    viewSwitch: React.ReactNode;
    onOpenScopeSheet?: () => void;
}

export function BoardView({
    scopeKey,
    scopeLabel,
    params,
    search,
    setSearch,
    openThreadId,
    onCloseThread,
    viewSwitch,
    onOpenScopeSheet,
}: BoardViewProps) {
    const readOnly = useScopeReadOnly("ACCESS_UNIBOX");
    const categories = useTriageCategories();
    const { rows, loading, filling, error, refetch, hasNextPage, isFetchingNextPage, fetchNextPage } =
        useInboxRows(params, search, scopeKey, BOARD_ROWS);
    const setCategory = useSetThreadCategory();
    const star = useToggleStar();
    const actions = useConversationActions();
    const setSelectedThreadId = useAppStore((s) => s.setSelectedThreadId);
    const setSelectedAccountId = useAppStore((s) => s.setSelectedAccountId);

    const columns = React.useMemo(
        () => boardColumns(rows.map((row) => ({ id: threadKey(row), labels: row.labels, row })), categories),
        [rows, categories],
    );
    const columnIds = React.useMemo(() => columns.map((c) => c.rows.map((r) => r.id)), [columns]);
    const rowById = React.useMemo(() => new Map(rows.map((r) => [threadKey(r), r])), [rows]);
    const titleOf = React.useCallback(
        (key: string) => (key === UNCATEGORIZED ? "Uncategorized" : categories.find((c) => c.key === key)?.title ?? key),
        [categories],
    );

    const [focusId, setFocusId] = React.useState<string | null>(openThreadId);
    const [menuFor, setMenuFor] = React.useState<string | null>(null);
    const [dragId, setDragId] = React.useState<string | null>(null);
    const [overCol, setOverCol] = React.useState<string | null>(null);
    const [announcement, setAnnouncement] = React.useState("");

    // The open conversation is the focused one, so keys act on what is on screen.
    const [seenOpen, setSeenOpen] = React.useState(openThreadId);
    if (seenOpen !== openThreadId) {
        setSeenOpen(openThreadId);
        if (openThreadId) setFocusId(openThreadId);
    }

    const focusCard = React.useCallback(
        (id: string | null, takeFocus = true) => {
            setFocusId(id);
            if (!id) return;
            requestAnimationFrame(() => {
                const el = document.querySelector<HTMLElement>(`[data-card-id="${CSS.escape(id)}"]`);
                if (!el) return;
                if (takeFocus) el.focus({ preventScroll: true });
                el.scrollIntoView?.({ block: "nearest", inline: "nearest" });
            });
        },
        [],
    );

    const open = React.useCallback(
        (id: string) => {
            setFocusId(id);
            setSelectedThreadId(id);
            setSelectedAccountId(rowById.get(id)?.email_id ?? null);
        },
        [rowById, setSelectedThreadId, setSelectedAccountId],
    );

    // Keys move the drawer along with the focus, the way j/k move the List's reader.
    const go = React.useCallback(
        (id: string | null) => {
            if (!id) return;
            focusCard(id, !openThreadId);
            if (openThreadId && id !== openThreadId) open(id);
        },
        [focusCard, open, openThreadId],
    );

    const move = React.useCallback(
        (id: string, key: string) => {
            if (readOnly || key === UNCATEGORIZED) return;
            const row = rowById.get(id);
            if (!row) return;
            const title = titleOf(key);
            if (columns.find((c) => c.key === key)?.rows.some((r) => r.id === id)) return;
            setCategory.mutate({ threadId: id, key });
            setAnnouncement(`Moved to ${title}`);
        },
        [readOnly, rowById, titleOf, columns, setCategory],
    );

    const archive = React.useCallback(
        (id: string) => {
            const col = columnIds.find((c) => c.includes(id)) ?? [];
            const at = col.indexOf(id);
            const next = col[at + 1] ?? col[at - 1] ?? null;
            if (openThreadId === id) onCloseThread();
            void actions.file([id], "archive");
            focusCard(next);
        },
        [actions, columnIds, focusCard, onCloseThread, openThreadId],
    );

    useShortcutActions(
        {
            listMove: (delta) => go(boardMove(columnIds, focusId, delta > 0 ? "down" : "up")),
            listEdge: (edge) => {
                const col = columnIds.find((c) => focusId && c.includes(focusId)) ?? columnIds.find((c) => c.length > 0);
                if (col) go(edge === "first" ? col[0] : col[col.length - 1]);
            },
            listOpen: () => {
                if (focusId) open(focusId);
                else go(boardMove(columnIds, null, "down"));
            },
            listDeselect: () => setFocusId(null),
            boardColumn: (delta) => go(boardMove(columnIds, focusId, delta > 0 ? "right" : "left")),
            ...(readOnly
                ? {}
                : {
                      listArchive: () => {
                          if (focusId) archive(focusId);
                      },
                      toggleStar: () => {
                          if (focusId) star.mutate({ threadId: focusId });
                      },
                      correctCategory: () => {
                          if (!focusId) return;
                          focusCard(focusId, false);
                          setMenuFor(focusId);
                      },
                      setCategory: (digit: string) => {
                          const cat = categoryForDigit(digit, categories);
                          if (cat && focusId) {
                              move(focusId, cat.key);
                              focusCard(focusId, !openThreadId);
                          }
                      },
                  }),
        },
        { suspended: !!menuFor },
    );

    const acceptsDrop = (key: string) => !readOnly && !!dragId && key !== UNCATEGORIZED;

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
                <h1 className="text-[13.5px] font-semibold text-slate-900 truncate min-w-0">{scopeLabel}</h1>
                {rows.length > 0 && (
                    <span className="tabular-nums text-[11.5px] text-slate-400 shrink-0">
                        {rows.length}
                        {hasNextPage ? "+" : ""}
                    </span>
                )}
                {hasNextPage && !filling && (
                    <button
                        type="button"
                        onClick={() => fetchNextPage()}
                        disabled={isFetchingNextPage}
                        className="h-6 px-2 rounded-md text-[11.5px] text-slate-500 hover:text-slate-900 hover:bg-slate-100 transition-colors shrink-0 disabled:opacity-50"
                    >
                        {isFetchingNextPage ? "Loading" : "Load more"}
                    </button>
                )}
                <span className="flex-1" />
                <SearchInput
                    value={search}
                    onChange={setSearch}
                    placeholder={`Search ${scopeLabel.toLowerCase()}`}
                    className="hidden sm:flex w-56"
                    onKeyDown={(e) => {
                        if (e.key === "Escape") e.currentTarget.blur();
                    }}
                />
                {viewSwitch}
                {!readOnly && <ComposeButton />}
            </div>

            <div className="sr-only" aria-live="polite">
                {announcement}
            </div>

            {error && rows.length === 0 ? (
                <div className="flex-1 flex items-center justify-center px-5 text-center">
                    <div>
                        <p className="text-[12.5px] text-slate-900 font-medium mb-1">Couldn't load the board</p>
                        <p className="text-[11.5px] text-slate-500 mb-3">{error.message || "Request failed"}</p>
                        <button
                            type="button"
                            onClick={() => refetch()}
                            className="h-7 px-2.5 rounded-md bg-slate-900 hover:bg-slate-800 text-white text-[12px] font-medium transition-colors"
                        >
                            Try again
                        </button>
                    </div>
                </div>
            ) : (
                <LayoutGroup id={`board:${scopeKey}`}>
                    <div className="flex-1 min-h-0 overflow-x-auto overflow-y-hidden">
                        <div className="h-full flex gap-3 p-3 w-max">
                            {columns.map((col) => {
                                const cat = categories.find((c) => c.key === col.key);
                                const over = overCol === col.key && acceptsDrop(col.key);
                                return (
                                    <section
                                        key={col.key}
                                        aria-label={`${titleOf(col.key)}, ${col.rows.length} ${col.rows.length === 1 ? "reply" : "replies"}`}
                                        onDragOver={(e) => {
                                            if (!acceptsDrop(col.key)) return;
                                            e.preventDefault();
                                            e.dataTransfer.dropEffect = "move";
                                            if (overCol !== col.key) setOverCol(col.key);
                                        }}
                                        onDragLeave={(e) => {
                                            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOverCol(null);
                                        }}
                                        onDrop={(e) => {
                                            e.preventDefault();
                                            const id = e.dataTransfer.getData("text/plain") || dragId;
                                            setOverCol(null);
                                            setDragId(null);
                                            if (id) move(id, col.key);
                                        }}
                                        className={cn(
                                            "w-[272px] shrink-0 h-full flex flex-col rounded-lg border transition-colors",
                                            over ? "border-sky-300 bg-sky-50/70" : "border-slate-200 bg-slate-50/70",
                                        )}
                                    >
                                        <header className="h-9 px-3 shrink-0 flex items-center gap-2">
                                            <CategoryDot categoryKey={col.key} />
                                            <h2 className="text-[12.5px] font-medium text-slate-900 truncate">{titleOf(col.key)}</h2>
                                            <span className="text-[11px] tabular-nums text-slate-400">{col.rows.length}</span>
                                            {cat && (
                                                <kbd className="ml-auto hidden md:inline-flex h-4 px-1 items-center rounded border border-slate-200 bg-white font-mono text-[10px] text-slate-400">
                                                    {cat.shortcut}
                                                </kbd>
                                            )}
                                        </header>
                                        <div className="flex-1 min-h-0 overflow-y-auto px-2 pb-2 space-y-1.5">
                                            {loading ? (
                                                <CardSkeletons />
                                            ) : col.rows.length === 0 ? (
                                                <p className="px-2 py-6 text-center text-[11.5px] text-slate-400">
                                                    {col.key === UNCATEGORIZED || readOnly ? "No replies" : "Drop a reply here"}
                                                </p>
                                            ) : (
                                                col.rows.map(({ id, row }) => (
                                                    <motion.div key={id} layout="position" layoutId={`card:${id}`} transition={{ duration: 0.22, ease: [0.16, 1, 0.3, 1] }}>
                                                        <BoardCard
                                                            id={id}
                                                            row={row}
                                                            focused={focusId === id}
                                                            opened={openThreadId === id}
                                                            dragging={dragId === id}
                                                            readOnly={readOnly}
                                                            menuOpen={menuFor === id}
                                                            onMenuOpenChange={(o) => setMenuFor(o ? id : null)}
                                                            onOpen={() => open(id)}
                                                            onFocus={() => setFocusId(id)}
                                                            onDragStart={() => setDragId(id)}
                                                            onDragEnd={() => {
                                                                setDragId(null);
                                                                setOverCol(null);
                                                            }}
                                                        />
                                                    </motion.div>
                                                ))
                                            )}
                                        </div>
                                    </section>
                                );
                            })}
                        </div>
                    </div>
                </LayoutGroup>
            )}

            <ThreadDrawer open={!!openThreadId} onClose={onCloseThread}>
                {/* The reader's own close button is desktop-only; on a phone the drawer is the whole screen. */}
                <button
                    type="button"
                    onClick={onCloseThread}
                    className="md:hidden flex items-center gap-1 px-3 h-10 shrink-0 border-b border-slate-200 text-[12.5px] font-medium text-slate-600 hover:text-slate-900 active:bg-slate-50"
                >
                    <ChevronLeftIcon className="w-4 h-4 shrink-0" />
                    <span className="truncate">Board</span>
                </button>
                <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
                    {openThreadId && <ThreadView key={openThreadId} threadId={openThreadId} onClose={onCloseThread} />}
                </div>
            </ThreadDrawer>
        </div>
    );
}

function BoardCard({
    id,
    row,
    focused,
    opened,
    dragging,
    readOnly,
    menuOpen,
    onMenuOpenChange,
    onOpen,
    onFocus,
    onDragStart,
    onDragEnd,
}: {
    id: string;
    row: UniboxListRow;
    focused: boolean;
    opened: boolean;
    dragging: boolean;
    readOnly: boolean;
    menuOpen: boolean;
    onMenuOpenChange: (open: boolean) => void;
    onOpen: () => void;
    onFocus: () => void;
    onDragStart: () => void;
    onDragEnd: () => void;
}) {
    const date = new Date(row.internal_date);
    const insights = useThreadInsights(id, date.getTime());
    const from = row.from_addr?.[0] ?? "";
    const name = from ? nameFromAddr(from) : "Unknown sender";
    const address = from ? bareEmail(from) : "";
    const needsReview = (row.labels ?? []).some((l) => l.title.toLowerCase() === NEEDS_REVIEW_TITLE.toLowerCase());
    const starred = isStarred(row.labels);
    const unread = row.has_unread;

    return (
        <div
            role="button"
            tabIndex={0}
            data-card-id={id}
            draggable={!readOnly}
            aria-current={opened ? "true" : undefined}
            onClick={onOpen}
            onFocus={(e) => {
                if (e.target === e.currentTarget) onFocus();
            }}
            onKeyDown={(e) => {
                if (e.target !== e.currentTarget) return;
                if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onOpen();
                }
            }}
            onDragStart={(e) => {
                e.dataTransfer.setData("text/plain", id);
                e.dataTransfer.effectAllowed = "move";
                onDragStart();
            }}
            onDragEnd={onDragEnd}
            className={cn(
                "group relative rounded-md border bg-white px-2.5 py-2 cursor-pointer outline-none transition-[border-color,box-shadow,opacity]",
                "focus-visible:ring-2 focus-visible:ring-sky-100",
                opened ? "border-sky-400" : focused ? "border-sky-300 ring-2 ring-sky-100" : "border-slate-200 hover:border-slate-300",
                dragging && "opacity-50",
            )}
        >
            <div className="flex items-center gap-2 min-w-0">
                {unread && <span aria-hidden className="size-1.5 rounded-full bg-sky-500 shrink-0" />}
                <span className={cn("text-[12.5px] truncate min-w-0", unread ? "font-semibold text-slate-900" : "font-medium text-slate-800")}>
                    {name}
                </span>
                <span className={cn("ml-auto text-[11px] tabular-nums shrink-0", unread ? "text-sky-700" : "text-slate-400")}>
                    {relative(date)}
                </span>
            </div>
            {address && address !== name && <div className="text-[11px] text-slate-400 truncate">{address}</div>}
            <div className="mt-0.5 text-[12px] text-slate-700 truncate">{row.subject || "(no subject)"}</div>
            <p className="mt-0.5 text-[11.5px] leading-snug text-slate-500 line-clamp-2 break-words">
                {(row.snippet ?? "").replace(/\s+/g, " ") || "(no preview)"}
            </p>
            <div className="mt-1.5 flex items-center gap-1 min-h-6">
                <span className="flex-1 min-w-0 inline-flex flex-wrap items-center gap-1">
                    {needsReview && (
                        <span className="inline-flex items-center h-4 px-1.5 rounded-sm border border-amber-200 bg-amber-50 text-[10px] font-medium text-amber-700">
                            Needs review
                        </span>
                    )}
                    <IntentChips chips={insights.data} max={2} />
                </span>
                {!readOnly && (
                    <span
                        className={cn(
                            "shrink-0 inline-flex items-center transition-opacity",
                            menuOpen || starred
                                ? "opacity-100"
                                : "opacity-100 md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100",
                        )}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <StarButton threadId={id} labels={row.labels} size="sm" />
                        <CategoryMenu
                            threadId={id}
                            labels={row.labels}
                            open={menuOpen}
                            onOpenChange={onMenuOpenChange}
                            variant="small"
                        />
                    </span>
                )}
            </div>
        </div>
    );
}

function CardSkeletons() {
    return (
        <div className="space-y-1.5" aria-hidden>
            {[0, 1, 2].map((i) => (
                <div key={i} className="rounded-md border border-slate-200 bg-white px-2.5 py-2 space-y-1.5">
                    <div className="h-2.5 w-1/2 rounded bg-slate-100 animate-pulse" />
                    <div className="h-2.5 w-3/4 rounded bg-slate-100 animate-pulse" />
                    <div className="h-2.5 w-2/3 rounded bg-slate-100/80 animate-pulse" />
                </div>
            ))}
        </div>
    );
}
