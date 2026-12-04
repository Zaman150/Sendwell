// The lead table as a Clay-style grid: data columns, enrichment columns whose
// cells run one by one or a column at a time, and an Add enrichment panel.
import { memo, useEffect, useMemo, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import toast from "react-hot-toast/headless";
import {
    AlertCircleIcon,
    ArrowDownWideNarrowIcon,
    CheckIcon,
    ChevronDownIcon,
    Columns3Icon,
    GlobeIcon,
    Loader2Icon,
    MailIcon,
    MinusIcon,
    PhoneIcon,
    PlayIcon,
    PlusIcon,
    RotateCwIcon,
    SearchXIcon,
    SparklesIcon,
    StarIcon,
    UserCheckIcon,
    ZapIcon,
    FunctionSquareIcon,
} from "lucide-react";
import { Checkbox } from "@/components/ui/checkbox";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuLabel, PopoverMenuSeparator, PopoverMenuTrigger } from "@/components/ui/popover-menu";
import { StatusBadge } from "@/components/app/leads/badges";
import { emailVerdict, likelyValid, verdictHint } from "@/components/app/leads/verdict";
import { useEnrichLeads } from "@/lib/api/hooks/app/leads/useLeads";
import { useMediaQuery } from "@/hooks/useMediaQuery";
import type { Lead, LeadFinderConfig, LeadSelection, LeadSort } from "@/lib/api/models/app/leads/Lead";
import type { AppError } from "@/lib/api/client/normalizeError";
import buildError from "@/lib/helper/buildError";
import { cn } from "@/lib/utils";
import EnrichmentPanel from "./EnrichmentPanel";
import AIColumnPanel from "./AIColumnPanel";
import { display, leadContext, run as runFormula, truthy, type Value } from "./formula";
import { useICP, useRunAIColumn, type ICPAIColumn } from "../leadgen/api";
import {
    COMPANY_TYPE_LABEL,
    ENRICHMENTS,
    LINE_TYPE_LABEL,
    compactNumber,
    ENRICHMENT_BY_ID,
    FIRMO_SOURCE_LABEL,
    cellState,
    checkedEmail,
    primaryEmail,
    rangeText,
    rowsToRun,
    signalLabel,
    type CellState,
    type EnrichmentId,
} from "./enrichments";

const SORTS: { id: LeadSort; label: string }[] = [
    { id: "score", label: "Best leads first" },
    { id: "recent", label: "Most recently found" },
    { id: "rating", label: "Highest rated" },
    { id: "reviews", label: "Most reviewed" },
    { id: "name", label: "Name A to Z" },
];

type DataColumn = "website" | "phone" | "location" | "rating" | "status";
type ColumnId = DataColumn | EnrichmentId;

const DATA_COLUMNS: { id: DataColumn; label: string; width: number }[] = [
    { id: "website", label: "Website", width: 170 },
    { id: "phone", label: "Phone", width: 140 },
    { id: "location", label: "Location", width: 150 },
    { id: "rating", label: "Rating", width: 90 },
    { id: "status", label: "Status", width: 96 },
];

const ENRICH_WIDTH: Record<EnrichmentId, number> = {
    site: 170,
    signals: 230,
    tech: 210,
    fit: 150,
    icp: 170,
    size: 150,
    revenue: 160,
    ctype: 150,
    founded: 110,
    phone: 190,
    social: 210,
    people: 200,
    email: 250,
    verify: 190,
};
const DEFAULT_COLUMNS: ColumnId[] = ["website", "phone", "location", "rating", "site", "icp", "size", "revenue", "signals", "fit", "people", "email", "verify", "status"];
const STORE_KEY = "sendwell.leadGrid.columns";
const ROW_NUM_W = 44;
const AI_W = 220;
// One AI request carries at most this many rows.
const AI_BATCH = 25;
// h-9 plus the row's bottom border.
const ROW_H = 37;
const COMPANY_W = 240;

function loadColumns(): ColumnId[] {
    try {
        const raw = localStorage.getItem(STORE_KEY);
        const parsed = raw ? (JSON.parse(raw) as ColumnId[]) : null;
        // Company type is no longer a column; a layout saved with it drops it.
        if (Array.isArray(parsed) && parsed.length) return parsed.filter((c) => (c as string) !== "ctype");
    } catch {
        // Storage can be unavailable (private window); the defaults stand.
    }
    return DEFAULT_COLUMNS;
}

function saveColumns(cols: ColumnId[]) {
    try {
        localStorage.setItem(STORE_KEY, JSON.stringify(cols));
    } catch {
        // Not remembered this time; nothing else depends on it.
    }
}

const isEnrichment = (c: ColumnId): c is EnrichmentId => c in ENRICHMENT_BY_ID;
const widthOf = (c: ColumnId) => (isEnrichment(c) ? ENRICH_WIDTH[c] : DATA_COLUMNS.find((d) => d.id === c)!.width);
const labelOf = (c: ColumnId) => (isEnrichment(c) ? ENRICHMENT_BY_ID[c].label : DATA_COLUMNS.find((d) => d.id === c)!.label);

export default function LeadGrid({
    leads,
    total,
    hiddenOutsideICP = 0,
    onShowOutsideICP,
    loading,
    error,
    onRetry,
    hasMore,
    loadingMore,
    onMore,
    sort,
    onSort,
    selected,
    allMatching,
    selection,
    selectedCount,
    onToggle,
    onTogglePage,
    onSelectAllMatching,
    activeId,
    onOpen,
    onHover,
    banner,
    config,
    webSearch,
    onWebSearchChange,
}: {
    leads: Lead[];
    total: number;
    hiddenOutsideICP?: number;
    onShowOutsideICP?: () => void;
    loading: boolean;
    error?: string | null;
    onRetry?: () => void;
    hasMore: boolean;
    loadingMore: boolean;
    onMore: () => void;
    sort: LeadSort;
    onSort: (s: LeadSort) => void;
    selected: Set<string>;
    allMatching: boolean;
    selection: LeadSelection;
    selectedCount: number;
    onToggle: (id: string, range: boolean) => void;
    onTogglePage: (on: boolean) => void;
    onSelectAllMatching: () => void;
    activeId: string | null;
    onOpen: (id: string) => void;
    onHover: (id: string | null) => void;
    banner?: React.ReactNode;
    config: LeadFinderConfig;
    webSearch: boolean;
    onWebSearchChange?: (on: boolean) => void;
}) {
    const [columns, setColumns] = useState<ColumnId[]>(loadColumns);
    const [panel, setPanel] = useState<{ open: boolean; focus: EnrichmentId | null }>({ open: false, focus: null });
    const enrich = useEnrichLeads();
    const icp = useICP();
    const runAI = useRunAIColumn();
    const savedAIColumns = icp.data?.profile.ai_columns;
    const aiColumns = useMemo(() => savedAIColumns ?? [], [savedAIColumns]);
    const [aiPanel, setAiPanel] = useState<{ open: boolean; editing: ICPAIColumn | null }>({ open: false, editing: null });
    const [aiRunning, setAiRunning] = useState<Set<string>>(() => new Set());
    const scroller = useRef<HTMLDivElement>(null);
    const sentinel = useRef<HTMLDivElement>(null);
    // Phones get a list of cards: a spreadsheet narrower than its first column is unreadable.
    const wide = useMediaQuery("(min-width: 40rem)");

    useEffect(() => {
        const el = sentinel.current;
        if (!el || !hasMore) return;
        const io = new IntersectionObserver((e) => e[0]?.isIntersecting && !loadingMore && onMore(), { root: scroller.current, rootMargin: "240px" });
        io.observe(el);
        return () => io.disconnect();
    }, [hasMore, loadingMore, onMore]);

    const setCols = (next: ColumnId[]) => {
        setColumns(next);
        saveColumns(next);
    };
    const showColumn = (c: ColumnId) => {
        if (columns.includes(c)) return;
        // Enrichment columns join before Status, which stays last.
        const at = columns.indexOf("status");
        setCols(at < 0 ? [...columns, c] : [...columns.slice(0, at), c, ...columns.slice(at)]);
    };

    const runEnrichment = async (id: EnrichmentId, sel: LeadSelection, count: number) => {
        if (!count) {
            toast("Nothing to run in this column");
            return;
        }
        try {
            await enrich.mutateAsync({ ...sel, ...ENRICHMENT_BY_ID[id].run(webSearch) });
            toast.success(`Running ${ENRICHMENT_BY_ID[id].label.toLowerCase()} on ${count.toLocaleString()} row${count === 1 ? "" : "s"}`);
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };
    const runRows = (id: EnrichmentId, rows: Lead[]) => runEnrichment(id, { lead_ids: rows.map((r) => r.id) }, rows.length);

    // Runs an AI column in batches, one after another, marking each row while it runs.
    const runAIRows = async (col: ICPAIColumn, all: Lead[]) => {
        if (col.kind === "formula") return;
        // "Only run if": rows whose condition is false are never sent to the AI.
        const rows = col.run_if ? all.filter((r) => truthy(runFormula(col.run_if!, leadContext(r, aiColumns)).value)) : all;
        if (rows.length < all.length) toast(`${(all.length - rows.length).toLocaleString()} row${all.length - rows.length === 1 ? "" : "s"} skipped by the column's condition`);
        if (!rows.length) {
            toast("Nothing to run in this column");
            return;
        }
        const keys = rows.map((r) => `${col.id}:${r.id}`);
        setAiRunning((prev) => new Set([...prev, ...keys]));
        try {
            for (let i = 0; i < rows.length; i += AI_BATCH) {
                await runAI.mutateAsync({ column_id: col.id, lead_ids: rows.slice(i, i + AI_BATCH).map((r) => r.id) });
            }
        } catch (e) {
            toast.error(buildError(e as AppError));
        } finally {
            setAiRunning((prev) => {
                const next = new Set(prev);
                keys.forEach((k) => next.delete(k));
                return next;
            });
        }
    };

    const template = useMemo(
        () => [ROW_NUM_W, COMPANY_W, ...columns.map(widthOf), ...aiColumns.map(() => AI_W), 140].map((w) => `${w}px`).join(" "),
        [columns, aiColumns],
    );
    // Rows get stable handlers that read the latest props, so a memoized row re-renders only when its own data changes.
    const latest = useRef({ onToggle, onOpen, onHover, runRows, runAIRows });
    latest.current = { onToggle, onOpen, onHover, runRows, runAIRows };
    const rowHandlers = useMemo<RowHandlers>(
        () => ({
            toggle: (id, range) => latest.current.onToggle(id, range),
            open: (id) => latest.current.onOpen(id),
            hover: (id) => latest.current.onHover(id),
            runCell: (lead, id) => void latest.current.runRows(id, [lead]),
            runAI: (lead, col) => void latest.current.runAIRows(col, [lead]),
        }),
        [],
    );
    // Only the rows on screen (and a margin) are in the page; the rest are spacers.
    const virtual = useVirtualizer({ count: wide ? leads.length : 0, getScrollElement: () => scroller.current, estimateSize: () => ROW_H, overscan: 12 });
    const items = virtual.getVirtualItems();
    const padTop = items[0]?.start ?? 0;
    const padBottom = items.length ? virtual.getTotalSize() - items[items.length - 1].end : 0;
    const pageAll = leads.length > 0 && leads.every((l) => selected.has(l.id));
    const pageSome = leads.some((l) => selected.has(l.id));
    const running = leads.filter((l) => l.enrichment_status === "queued").length;

    return (
        <div className="relative flex h-full min-h-0 flex-col bg-white">
            <div className="shrink-0 h-10 px-3 flex items-center gap-2 border-b border-slate-200">
                <span className="whitespace-nowrap text-[12px] text-slate-500 tabular-nums">
                    {loading ? "Loading…" : `${total.toLocaleString()} row${total === 1 ? "" : "s"}`}
                    {selectedCount > 0 && <span className="text-slate-900"> · {selectedCount.toLocaleString()} selected</span>}
                </span>
                {!loading && hiddenOutsideICP > 0 && onShowOutsideICP && (
                    <button
                        type="button"
                        onClick={onShowOutsideICP}
                        title="Companies an enrichment found outside your ideal customer profile are hidden. Show them."
                        className="whitespace-nowrap text-[11.5px] text-slate-500 hover:text-sky-700 hover:underline tabular-nums"
                    >
                        {hiddenOutsideICP.toLocaleString()} <span className="hidden sm:inline">outside ICP </span>hidden
                    </button>
                )}
                {pageAll && !allMatching && total > leads.length && (
                    <button type="button" onClick={onSelectAllMatching} className="text-[11.5px] text-sky-700 hover:underline">
                        Select all {Math.min(total, 5000).toLocaleString()} matching
                    </button>
                )}
                {running > 0 && (
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-sky-50 px-2 h-6 text-[11px] font-medium text-sky-700">
                        <Loader2Icon className="size-3 animate-spin" />
                        Enriching {running} row{running === 1 ? "" : "s"}
                    </span>
                )}
                <div className="ml-auto flex items-center gap-1.5">
                    <PopoverMenu align="end">
                        <PopoverMenuTrigger asChild>
                            <button type="button" title="Sort" aria-label="Sort" className="h-7 px-2 rounded-md text-[12px] text-slate-600 hover:text-slate-900 hover:bg-slate-100 inline-flex items-center gap-1.5">
                                <ArrowDownWideNarrowIcon className="size-3.5" />
                                <span className="hidden lg:inline whitespace-nowrap">{SORTS.find((s) => s.id === sort)?.label}</span>
                            </button>
                        </PopoverMenuTrigger>
                        <PopoverMenuContent minWidth={190}>
                            {SORTS.map((s) => (
                                <PopoverMenuItem key={s.id} onSelect={() => onSort(s.id)} trailing={s.id === sort ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}>
                                    {s.label}
                                </PopoverMenuItem>
                            ))}
                        </PopoverMenuContent>
                    </PopoverMenu>
                    <PopoverMenu align="end">
                        <PopoverMenuTrigger asChild>
                            <button type="button" title="Columns" aria-label="Columns" className="h-7 px-2 rounded-md text-[12px] text-slate-600 hover:text-slate-900 hover:bg-slate-100 inline-flex items-center gap-1.5">
                                <Columns3Icon className="size-3.5" />
                                <span className="hidden lg:inline">Columns</span>
                            </button>
                        </PopoverMenuTrigger>
                        <PopoverMenuContent minWidth={220}>
                            <PopoverMenuLabel>Data</PopoverMenuLabel>
                            {DATA_COLUMNS.map((d) => (
                                <PopoverMenuItem
                                    key={d.id}
                                    closeOnSelect={false}
                                    onSelect={() => (columns.includes(d.id) ? setCols(columns.filter((c) => c !== d.id)) : showColumn(d.id))}
                                    trailing={columns.includes(d.id) ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}
                                >
                                    {d.label}
                                </PopoverMenuItem>
                            ))}
                            <PopoverMenuSeparator />
                            <PopoverMenuLabel>Enrichments</PopoverMenuLabel>
                            {ENRICHMENTS.map((e) => (
                                <PopoverMenuItem
                                    key={e.id}
                                    closeOnSelect={false}
                                    onSelect={() => (columns.includes(e.id) ? setCols(columns.filter((c) => c !== e.id)) : showColumn(e.id))}
                                    trailing={columns.includes(e.id) ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}
                                >
                                    {e.label}
                                </PopoverMenuItem>
                            ))}
                        </PopoverMenuContent>
                    </PopoverMenu>
                    <button
                        type="button"
                        onClick={() => setAiPanel({ open: true, editing: null })}
                        title="AI column"
                        aria-label="AI column"
                        className="h-7 px-2.5 rounded-md border border-violet-200 bg-violet-50 text-violet-700 text-[12px] font-semibold inline-flex items-center gap-1.5 hover:bg-violet-100"
                    >
                        <SparklesIcon className="size-3.5" />
                        <span className="hidden lg:inline whitespace-nowrap">AI column</span>
                    </button>
                    <button
                        type="button"
                        onClick={() => setPanel({ open: true, focus: null })}
                        className="h-7 px-2.5 rounded-md bg-sky-600 text-white text-[12px] font-semibold inline-flex items-center gap-1.5 whitespace-nowrap hover:bg-sky-700"
                    >
                        <ZapIcon className="size-3.5" />
                        <span className="sm:hidden">Enrich</span>
                        <span className="hidden sm:inline">Add enrichment</span>
                    </button>
                </div>
            </div>
            {banner}
            <div ref={scroller} className="flex-1 min-h-0 overflow-auto overscroll-contain">
                {loading ? (
                    <div className="divide-y divide-slate-100" aria-busy="true" aria-label="Loading leads">
                        {Array.from({ length: 12 }).map((_, i) => (
                            <div key={i} className="h-9 px-3 flex items-center gap-3 animate-pulse" style={{ animationDelay: `${i * 60}ms` }}>
                                <div className="size-4 rounded bg-slate-100" />
                                <div className="size-5 rounded bg-slate-100" />
                                <div className="h-2.5 rounded bg-slate-100" style={{ width: `${18 + ((i * 37) % 22)}%` }} />
                                <div className="ml-6 h-2.5 w-[14%] rounded bg-slate-100" />
                                <div className="h-2.5 w-[10%] rounded bg-slate-100" />
                                <div className="h-2.5 w-[12%] rounded bg-slate-100" />
                            </div>
                        ))}
                    </div>
                ) : error ? (
                    <Empty title="Leads did not load" detail={error} onRetry={onRetry} />
                ) : leads.length === 0 ? (
                    <Empty title="No leads here yet" detail="Open Find businesses, say what kind of company and where, then press Find leads. If you filtered the table, loosen the filters above." />
                ) : !wide ? (
                    <div role="list" aria-label="Leads" className={cn(selectedCount > 0 && "pb-28")}>
                        {leads.map((l) => (
                            <LeadCard
                                key={l.id}
                                lead={l}
                                checked={allMatching || selected.has(l.id)}
                                active={l.id === activeId}
                                onToggle={() => onToggle(l.id, false)}
                                onOpen={() => onOpen(l.id)}
                            />
                        ))}
                    </div>
                ) : (
                    <div role="table" aria-label="Leads" className="min-w-max text-[12px]">
                        <div
                            role="row"
                            className="sticky top-0 z-20 grid border-b border-slate-200 bg-slate-50/95 backdrop-blur-sm shadow-[0_1px_2px_rgba(15,23,42,0.04)]"
                            style={{ gridTemplateColumns: template }}
                        >
                            <div role="columnheader" className="sticky left-0 z-10 h-9 flex items-center justify-center border-r border-slate-200 bg-slate-50">
                                <Checkbox
                                    aria-label="Select every lead on screen"
                                    checked={pageAll || allMatching}
                                    ref={(el) => {
                                        if (el) el.indeterminate = !pageAll && pageSome && !allMatching;
                                    }}
                                    onChange={(e) => onTogglePage(e.target.checked)}
                                />
                            </div>
                            <div role="columnheader" className="sticky z-10 h-9 px-2.5 flex items-center border-r border-slate-200 bg-slate-50 font-medium text-slate-700" style={{ left: ROW_NUM_W }}>
                                Company
                            </div>
                            {columns.map((c) =>
                                isEnrichment(c) ? (
                                    <EnrichmentHeader
                                        key={c}
                                        id={c}
                                        leads={leads}
                                        selectedCount={selectedCount}
                                        onRunRows={(rows) => runRows(c, rows)}
                                        onRunSelected={() => runEnrichment(c, selection, selectedCount)}
                                        onAbout={() => setPanel({ open: true, focus: c })}
                                        onHide={() => setCols(columns.filter((x) => x !== c))}
                                    />
                                ) : (
                                    <div key={c} role="columnheader" className="h-9 px-2.5 flex items-center border-r border-slate-200 font-medium text-slate-700">
                                        {labelOf(c)}
                                    </div>
                                ),
                            )}
                            {aiColumns.map((col) => (
                                <AIHeader
                                    key={col.id}
                                    column={col}
                                    leads={leads}
                                    selectedRows={leads.filter((l) => allMatching || selected.has(l.id))}
                                    onRun={(rows) => void runAIRows(col, rows)}
                                    onEdit={() => setAiPanel({ open: true, editing: col })}
                                />
                            ))}
                            <button
                                type="button"
                                onClick={() => setPanel({ open: true, focus: null })}
                                className="h-9 px-2.5 flex items-center gap-1.5 text-slate-500 hover:text-slate-900 hover:bg-slate-100"
                            >
                                <PlusIcon className="size-3.5" />
                                Add column
                            </button>
                        </div>
                        {padTop > 0 && <div aria-hidden style={{ height: padTop }} />}
                        {items.map((v) => {
                            const l = leads[v.index];
                            if (!l) return null;
                            return (
                                <GridRow
                                    key={l.id}
                                    index={v.index + 1}
                                    lead={l}
                                    columns={columns}
                                    template={template}
                                    checked={allMatching || selected.has(l.id)}
                                    active={l.id === activeId}
                                    handlers={rowHandlers}
                                    aiColumns={aiColumns}
                                    aiRunning={aiRunning}
                                />
                            );
                        })}
                        {padBottom > 0 && <div aria-hidden style={{ height: padBottom }} />}
                    </div>
                )}
                <div ref={sentinel} />
                {loadingMore && (
                    <div className="py-3 flex justify-center">
                        <Loader2Icon className="size-4 animate-spin text-slate-400" />
                    </div>
                )}
            </div>
            <AIColumnPanel
                open={aiPanel.open}
                editing={aiPanel.editing}
                onClose={() => setAiPanel({ open: false, editing: null })}
                onSaved={(col, isNew) => {
                    if (isNew) void runAIRows(col, leads.slice(0, 10));
                }}
            />
            <EnrichmentPanel
                open={panel.open}
                focus={panel.focus}
                onClose={() => setPanel({ open: false, focus: null })}
                visible={columns.filter(isEnrichment)}
                config={config}
                webSearch={webSearch}
                onWebSearchChange={onWebSearchChange}
                emptyCount={(id) => rowsToRun(id, leads, "empty").length}
                onAdd={(id, run) => {
                    showColumn(id);
                    if (run === "first10") void runRows(id, rowsToRun(id, leads, "first10"));
                    if (run === "empty") void runRows(id, rowsToRun(id, leads, "empty"));
                    setPanel({ open: false, focus: null });
                }}
            />
        </div>
    );
}

function Empty({ title, detail, onRetry }: { title: string; detail: string; onRetry?: () => void }) {
    return (
        <div className="px-6 py-14 text-center">
            <SearchXIcon className="mx-auto size-6 text-slate-300" />
            <p className="mt-2 text-[12.5px] font-medium text-slate-900">{title}</p>
            <p className="mt-0.5 text-[11.5px] text-slate-400">{detail}</p>
            {onRetry && (
                <button
                    type="button"
                    onClick={onRetry}
                    className="mt-3 h-7 px-3 rounded-md border border-slate-200 text-[12px] text-slate-700 hover:border-slate-300 hover:text-slate-900 inline-flex items-center gap-1.5"
                >
                    <RotateCwIcon className="size-3.5" />
                    Try again
                </button>
            )}
        </div>
    );
}

function EnrichmentHeader({
    id,
    leads,
    selectedCount,
    onRunRows,
    onRunSelected,
    onAbout,
    onHide,
}: {
    id: EnrichmentId;
    leads: Lead[];
    selectedCount: number;
    onRunRows: (rows: Lead[]) => void;
    onRunSelected: () => void;
    onAbout: () => void;
    onHide: () => void;
}) {
    const empty = rowsToRun(id, leads, "empty");
    const failed = rowsToRun(id, leads, "failed");
    const done = leads.filter((l) => cellState(id, l) === "done").length;
    return (
        <PopoverMenu align="start">
            <PopoverMenuTrigger asChild>
                <button
                    type="button"
                    role="columnheader"
                    className="h-9 px-2.5 flex items-center gap-1.5 border-r border-slate-200 text-left font-medium text-slate-700 hover:bg-slate-100"
                >
                    <ZapIcon className="size-3.5 shrink-0 text-sky-600" />
                    <span className="truncate">{ENRICHMENT_BY_ID[id].label}</span>
                    <span className="ml-auto shrink-0 text-[10.5px] font-normal tabular-nums text-slate-400">
                        {done}/{leads.length}
                    </span>
                    <ChevronDownIcon className="size-3 shrink-0 text-slate-400" />
                </button>
            </PopoverMenuTrigger>
            <PopoverMenuContent minWidth={240}>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} disabled={!empty.length} onSelect={() => onRunRows(empty)}>
                    Run on empty rows ({empty.length})
                </PopoverMenuItem>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} onSelect={() => onRunRows(rowsToRun(id, leads, "first10"))}>
                    Run on the first 10 rows
                </PopoverMenuItem>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} disabled={!selectedCount} onSelect={onRunSelected}>
                    Run on selected rows ({selectedCount})
                </PopoverMenuItem>
                <PopoverMenuItem icon={<RotateCwIcon className="size-3.5" />} disabled={!failed.length} onSelect={() => onRunRows(failed)}>
                    Re-run failed rows ({failed.length})
                </PopoverMenuItem>
                <PopoverMenuSeparator />
                <PopoverMenuItem onSelect={onAbout}>How this column is filled</PopoverMenuItem>
                <PopoverMenuItem onSelect={onHide}>Hide column</PopoverMenuItem>
            </PopoverMenuContent>
        </PopoverMenu>
    );
}

interface RowHandlers {
    toggle: (id: string, range: boolean) => void;
    open: (id: string) => void;
    hover: (id: string | null) => void;
    runCell: (lead: Lead, id: EnrichmentId) => void;
    runAI: (lead: Lead, col: ICPAIColumn) => void;
}

const GridRow = memo(function GridRow({
    index,
    lead,
    columns,
    template,
    checked,
    active,
    handlers,
    aiColumns,
    aiRunning,
}: {
    index: number;
    lead: Lead;
    columns: ColumnId[];
    template: string;
    checked: boolean;
    active: boolean;
    handlers: RowHandlers;
    aiColumns: ICPAIColumn[];
    aiRunning: Set<string>;
}) {
    const onToggle = (range: boolean) => handlers.toggle(lead.id, range);
    const onOpen = () => handlers.open(lead.id);
    const onHover = handlers.hover;
    const onRunCell = (id: EnrichmentId) => handlers.runCell(lead, id);
    const onRunAI = (col: ICPAIColumn) => handlers.runAI(lead, col);
    // Opaque on purpose: the pinned cells sit over the columns scrolling under them.
    const bg = active ? "bg-sky-100" : checked ? "bg-sky-50" : "bg-white group-hover:bg-slate-50";
    const fade = "transition-colors duration-150 ease-out";
    // The lead's fields as formulas and conditions read them, built once per row and only when asked.
    let cached: Record<string, Value> | null = null;
    const ctx = () => (cached ??= leadContext(lead, aiColumns));
    return (
        <div
            role="row"
            onClick={onOpen}
            onMouseEnter={() => onHover(lead.id)}
            onMouseLeave={() => onHover(null)}
            data-active={active || undefined}
            className={cn("group grid cursor-pointer border-b border-slate-100", bg, fade)}
            style={{ gridTemplateColumns: template }}
        >
            <div
                role="cell"
                onClick={(e) => e.stopPropagation()}
                className={cn(
                    "sticky left-0 z-10 h-9 flex items-center justify-center gap-1 border-r border-slate-100",
                    bg,
                    fade,
                    active && "shadow-[inset_3px_0_0_var(--color-sky-500)]",
                )}
            >
                {!checked && <span className="w-4 text-right text-[10.5px] tabular-nums text-slate-400 group-hover:hidden [@media(hover:none)]:hidden">{index}</span>}
                <span className={cn("hidden group-hover:inline-flex", !checked && "[@media(hover:none)]:inline-flex")}>
                    <Checkbox aria-label={`Select ${lead.name}`} checked={checked} onChange={() => undefined} onClick={(e) => onToggle((e as React.MouseEvent).shiftKey)} />
                </span>
                {checked && (
                    <span className="inline-flex group-hover:hidden">
                        <Checkbox aria-label={`Select ${lead.name}`} checked onChange={() => undefined} onClick={(e) => onToggle((e as React.MouseEvent).shiftKey)} />
                    </span>
                )}
            </div>
            <div role="cell" className={cn("sticky z-10 h-9 px-2.5 flex items-center gap-2 border-r border-slate-100 min-w-0", bg, fade)} style={{ left: ROW_NUM_W }}>
                <span
                    className={cn(
                        "size-5 shrink-0 rounded text-[10px] font-semibold flex items-center justify-center transition-colors duration-150",
                        active ? "bg-sky-600 text-white" : "bg-slate-100 text-slate-500 group-hover:bg-slate-200",
                    )}
                >
                    {lead.name.slice(0, 1).toUpperCase()}
                </span>
                <span className="min-w-0">
                    <span className={cn("block truncate font-medium transition-colors duration-150", active ? "text-sky-900" : "text-slate-900 group-hover:text-sky-800")}>{lead.name}</span>
                    {lead.category && <span className="block truncate text-[10.5px] leading-tight text-slate-400">{lead.category}</span>}
                </span>
                {lead.contact_id && (
                    <span title="Already a contact" className="ml-auto shrink-0 text-emerald-600">
                        <UserCheckIcon className="size-3.5" />
                    </span>
                )}
            </div>
            {columns.map((c) => (
                <div key={c} role="cell" className="h-9 px-2.5 flex items-center border-r border-slate-100 min-w-0 overflow-hidden">
                    {isEnrichment(c) ? <EnrichmentCell id={c} lead={lead} onRun={() => onRunCell(c)} /> : <DataCell id={c} lead={lead} />}
                </div>
            ))}
            {aiColumns.map((col) => (
                <div key={col.id} role="cell" className="h-9 px-2.5 flex items-center border-r border-slate-100 min-w-0 overflow-hidden">
                    {col.kind === "formula" ? (
                        <FormulaCell formula={col.formula ?? ""} ctx={ctx()} />
                    ) : (
                        <AICell
                            lead={lead}
                            column={col}
                            running={aiRunning.has(`${col.id}:${lead.id}`)}
                            skipped={!!col.run_if && !truthy(runFormula(col.run_if, ctx()).value)}
                            onRun={() => onRunAI(col)}
                        />
                    )}
                </div>
            ))}
            <div role="cell" className="h-9" />
        </div>
    );
});

function LeadCard({ lead, checked, active, onToggle, onOpen }: { lead: Lead; checked: boolean; active: boolean; onToggle: () => void; onOpen: () => void }) {
    const where = [lead.category, lead.city].filter(Boolean).join(" · ");
    return (
        <div
            role="listitem"
            onClick={onOpen}
            data-active={active || undefined}
            className={cn("flex cursor-pointer gap-3 border-b border-slate-100 px-3 py-3 active:bg-slate-50", active ? "bg-sky-50" : checked ? "bg-sky-50/60" : "bg-white")}
        >
            <span onClick={(e) => e.stopPropagation()} className="pt-0.5">
                <Checkbox aria-label={`Select ${lead.name}`} checked={checked} onChange={onToggle} />
            </span>
            <div className="min-w-0 flex-1">
                <div className="flex items-start gap-2">
                    <span className="min-w-0 flex-1">
                        <span className="block truncate text-[13.5px] font-medium text-slate-900">{lead.name}</span>
                        {where && <span className="block truncate text-[12px] text-slate-500">{where}</span>}
                    </span>
                    {lead.contact_id && <UserCheckIcon aria-label="Already a contact" className="mt-0.5 size-3.5 shrink-0 text-emerald-600" />}
                    {lead.status !== "new" && <StatusBadge status={lead.status} />}
                </div>
                <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-slate-600">
                    {lead.email ? (
                        <span className="inline-flex min-w-0 max-w-full items-center gap-1">
                            <MailIcon className="size-3 shrink-0 text-slate-400" />
                            <span className="truncate">{lead.email}</span>
                        </span>
                    ) : (
                        lead.domain && (
                            <span className="inline-flex min-w-0 max-w-full items-center gap-1">
                                <GlobeIcon className="size-3 shrink-0 text-slate-400" />
                                <span className="truncate">{lead.domain}</span>
                            </span>
                        )
                    )}
                    {lead.phone && (
                        <span className="inline-flex items-center gap-1 tabular-nums">
                            <PhoneIcon className="size-3 shrink-0 text-slate-400" />
                            {lead.phone}
                        </span>
                    )}
                    {lead.rating != null && (
                        <span className="inline-flex items-center gap-1 tabular-nums">
                            <StarIcon className="size-3 shrink-0 fill-amber-400 text-amber-400" />
                            {lead.rating.toFixed(1)}
                        </span>
                    )}
                </div>
            </div>
        </div>
    );
}

function DataCell({ id, lead }: { id: DataColumn; lead: Lead }) {
    switch (id) {
        case "website":
            return lead.domain ? (
                <span className="inline-flex min-w-0 items-center gap-1 text-slate-700">
                    <GlobeIcon className="size-3 shrink-0 text-slate-400" />
                    <span className="truncate">{lead.domain}</span>
                </span>
            ) : (
                <Muted />
            );
        case "phone":
            return lead.phone ? (
                <span className="inline-flex min-w-0 items-center gap-1 tabular-nums text-slate-700">
                    <PhoneIcon className="size-3 shrink-0 text-slate-400" />
                    <span className="truncate">{lead.phone}</span>
                </span>
            ) : (
                <Muted />
            );
        case "location":
            return lead.city || lead.address ? <span className="truncate text-slate-700">{[lead.city, lead.country].filter(Boolean).join(", ") || lead.address}</span> : <Muted />;
        case "rating":
            return lead.rating != null ? (
                <span className="inline-flex items-center gap-1 tabular-nums text-slate-700">
                    <StarIcon className="size-3 fill-amber-400 text-amber-400" />
                    {lead.rating.toFixed(1)}
                    {lead.review_count != null && <span className="text-slate-400">({lead.review_count})</span>}
                </span>
            ) : (
                <Muted />
            );
        case "status":
            return <StatusBadge status={lead.status} />;
    }
}

function Muted({ text }: { text?: string }) {
    return text ? <span className="truncate text-[11.5px] text-slate-400">{text}</span> : <MinusIcon className="size-3 text-slate-300" />;
}

function EnrichmentCell({ id, lead, onRun }: { id: EnrichmentId; lead: Lead; onRun: () => void }) {
    const state: CellState = cellState(id, lead);
    if (state === "running") {
        return (
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-sky-700">
                <Loader2Icon className="size-3 animate-spin" />
                Running
            </span>
        );
    }
    if (state === "empty") {
        return (
            <button
                type="button"
                onClick={(e) => {
                    e.stopPropagation();
                    onRun();
                }}
                className="h-6 px-1.5 rounded text-[11.5px] text-slate-300 inline-flex items-center gap-1 group-hover:text-slate-500 hover:bg-sky-50 hover:!text-sky-700"
            >
                <PlayIcon className="size-3" />
                Run
            </button>
        );
    }
    if (state === "failed") {
        return (
            <button
                type="button"
                onClick={(e) => {
                    e.stopPropagation();
                    onRun();
                }}
                title={lead.site.error || "This row could not be enriched; run it again"}
                className="h-6 px-1.5 rounded text-[11.5px] text-rose-600 inline-flex items-center gap-1 hover:bg-rose-50"
            >
                <AlertCircleIcon className="size-3" />
                Failed, retry
            </button>
        );
    }
    if (state === "blocked") return <Muted text={id === "verify" ? "No email to check" : "No website"} />;
    if (state === "none") return <Muted text={noneText(id, lead)} />;
    return <CellValue id={id} lead={lead} />;
}

function noneText(id: EnrichmentId, lead: Lead): string {
    switch (id) {
        case "site":
            return lead.site.unread === "blocked" ? "Site blocks readers" : lead.site.unread === "robots" ? "robots.txt says no" : "No website found";
        case "signals":
            return "No signals";
        case "tech":
            return "Nothing detected";
        case "fit":
            return "Not scored";
        case "icp":
            return "No company filters";
        case "size":
        case "revenue":
        case "ctype":
        case "founded":
            return "Not found";
        case "phone":
            return "No number";
        case "social":
            return Object.keys(lead.socials ?? {}).some((k) => k === "facebook" || k === "instagram") ? "Not read" : "No profiles";
        case "people":
            return lead.site.firmographics?.icp_match === "outside" ? "Outside your ICP" : "No one named";
        case "email":
            return "Not found";
        default:
            return "No result";
    }
}

function Chips({ items }: { items: string[] }) {
    return (
        <span className="flex min-w-0 items-center gap-1 overflow-hidden">
            {items.slice(0, 3).map((s) => (
                <span key={s} className="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10.5px] text-slate-700">
                    {s}
                </span>
            ))}
            {items.length > 3 && <span className="shrink-0 text-[10.5px] text-slate-400">+{items.length - 3}</span>}
        </span>
    );
}

// A company fact with where it came from.
function Fact({ value, source }: { value: string; source?: string }) {
    return (
        <span className="inline-flex min-w-0 items-center gap-1.5">
            <span className="truncate text-slate-800">{value}</span>
            {source && <span className="shrink-0 rounded bg-slate-100 px-1 text-[10px] text-slate-500">{FIRMO_SOURCE_LABEL[source] ?? source}</span>}
        </span>
    );
}

function CellValue({ id, lead }: { id: EnrichmentId; lead: Lead }) {
    switch (id) {
        case "site": {
            const s = lead.site;
            return (
                <span className="inline-flex min-w-0 items-center gap-1.5 text-slate-700">
                    <CheckIcon className="size-3 shrink-0 text-emerald-600" />
                    <span className="truncate">{s.platform ? s.platform : "Read"}</span>
                    {s.pages ? <span className="shrink-0 text-[10.5px] text-slate-400">{s.pages} pages</span> : null}
                </span>
            );
        }
        case "signals":
            return <Chips items={(lead.site.buying_signals ?? []).map(signalLabel)} />;
        case "tech":
            return <Chips items={lead.site.tech ?? []} />;
        case "fit": {
            const score = lead.site.fit_score ?? 0;
            const tone = score >= 70 ? "bg-emerald-500" : score >= 40 ? "bg-sky-500" : "bg-slate-300";
            return (
                <span className="flex w-full items-center gap-1.5" title={lead.site.fit_disqualifier || `Fit ${score} of 100`}>
                    <span className="h-1.5 flex-1 rounded-full bg-slate-100 overflow-hidden">
                        <span className={cn("block h-full rounded-full", tone)} style={{ width: `${Math.max(4, score)}%` }} />
                    </span>
                    <span className="w-6 text-right text-[10.5px] tabular-nums text-slate-600">{score}</span>
                </span>
            );
        }
        case "icp": {
            const f = lead.site.firmographics!;
            // Found by your ICP search and nothing rules it out: a match. "unknown" is how older reads stored that.
            const outside = f.icp_match === "outside";
            const why = outside ? f.icp_misses?.join(", ") : undefined;
            const unconfirmed = !outside && f.icp_unconfirmed?.length ? `Matches; ${f.icp_unconfirmed.join(", ")}` : undefined;
            return (
                <span className="inline-flex min-w-0 items-center gap-1.5" title={why || unconfirmed}>
                    <span className={cn("inline-flex h-5 shrink-0 items-center rounded px-1.5 text-[10.5px] font-medium", outside ? "bg-rose-50 text-rose-700" : "bg-emerald-50 text-emerald-700")}>
                        {outside ? "Outside" : "Match"}
                    </span>
                    {why && <span className="truncate text-[11px] text-slate-500">{why}</span>}
                </span>
            );
        }
        case "size": {
            const f = lead.site.firmographics!;
            return <Fact value={`${rangeText(f.employees_min, f.employees_max)} people`} source={f.employees_source} />;
        }
        case "revenue": {
            const f = lead.site.firmographics!;
            return <Fact value={rangeText(f.revenue_min, f.revenue_max, "$")} source={f.revenue_source} />;
        }
        case "ctype": {
            const f = lead.site.firmographics!;
            return <Fact value={COMPANY_TYPE_LABEL[f.company_type ?? ""] ?? f.company_type ?? ""} source={f.company_type_source} />;
        }
        case "founded": {
            const f = lead.site.firmographics!;
            return <Fact value={String(f.founded)} source={f.founded_source} />;
        }
        case "phone": {
            const p = lead.site.phone_check!;
            if (!p.valid) return <span className="inline-flex h-5 items-center rounded bg-rose-50 px-1.5 text-[10.5px] font-medium text-rose-700">Not a valid number</span>;
            return <Fact value={`${p.e164 ?? p.number} ${p.country ?? ""}`.trim()} source={LINE_TYPE_LABEL[p.line_type ?? "unknown"]} />;
        }
        case "social": {
            const parts = [
                lead.site.facebook && `Facebook ${compactNumber(lead.site.facebook.followers ?? 0)}`,
                lead.site.instagram && `Instagram ${compactNumber(lead.site.instagram.followers ?? 0)}`,
            ].filter(Boolean) as string[];
            return <Chips items={parts} />;
        }
        case "people":
            return (
                <span className="truncate text-slate-700">
                    {lead.people?.length
                        ? lead.people
                              .slice(0, 2)
                              .map((p) => p.name)
                              .join(", ") + (lead.people_count > 2 ? ` +${lead.people_count - 2}` : "")
                        : `${lead.people_count} ${lead.people_count === 1 ? "person" : "people"}`}
                </span>
            );
        case "email": {
            const e = primaryEmail(lead);
            const VIA: Record<string, string> = { search: "web search", website: "website", facebook: "Facebook", instagram: "Instagram", harvester: "theHarvester", job_post: "job post" };
            const via = e?.source ? (VIA[e.source] ?? "listing") : undefined;
            return (
                <span className="inline-flex min-w-0 items-center gap-1.5">
                    <span className="truncate text-slate-800">{lead.email}</span>
                    {via && <span className="shrink-0 rounded bg-slate-100 px-1 text-[10px] text-slate-500">{via}</span>}
                </span>
            );
        }
        case "verify": {
            const e = checkedEmail(lead);
            const v = emailVerdict(e);
            const likely = likelyValid(e);
            const label = likely ? "Likely valid" : v.label === "Valid" ? "Verified" : e?.status === "unknown" ? "Unknown" : e?.status === "risky" && e.sub_status === "catch_all" ? "Catch-all" : e?.sub_status === "mailbox_full" ? "Mailbox full" : e?.status === "invalid" && e.sub_status === "no_mx" ? "No mail server" : v.label;
            const tone = likely
                ? "bg-sky-50 text-sky-700"
                : v.label === "Valid"
                  ? "bg-emerald-50 text-emerald-700"
                  : v.label === "Risky"
                    ? "bg-amber-50 text-amber-700"
                    : v.label === "Invalid"
                      ? "bg-rose-50 text-rose-700"
                      : "bg-slate-100 text-slate-600";
            const why = e && e.email !== lead.email ? `${e.email}: ${verdictHint(e) ?? v.label}` : verdictHint(e);
            return (
                <span className={cn("inline-flex h-5 items-center gap-1 rounded px-1.5 text-[10.5px] font-medium", tone)} title={why}>
                    {v.icon}
                    {label}
                </span>
            );
        }
    }
}

function AIHeader({
    column,
    leads,
    selectedRows,
    onRun,
    onEdit,
}: {
    column: ICPAIColumn;
    leads: Lead[];
    selectedRows: Lead[];
    onRun: (rows: Lead[]) => void;
    onEdit: () => void;
}) {
    if (column.kind === "formula") {
        return (
            <button
                type="button"
                role="columnheader"
                title={column.formula}
                onClick={onEdit}
                className="h-9 px-2.5 flex items-center gap-1.5 border-r border-slate-200 text-left font-medium text-slate-700 hover:bg-slate-100"
            >
                <FunctionSquareIcon className="size-3.5 shrink-0 text-sky-600" />
                <span className="truncate">{column.name}</span>
            </button>
        );
    }
    const answered = (l: Lead) => !!l.site.ai?.[column.id]?.value;
    const empty = leads.filter((l) => !answered(l));
    const failed = leads.filter((l) => !!l.site.ai?.[column.id]?.error && !answered(l));
    return (
        <PopoverMenu align="start">
            <PopoverMenuTrigger asChild>
                <button
                    type="button"
                    role="columnheader"
                    title={column.prompt}
                    className="h-9 px-2.5 flex items-center gap-1.5 border-r border-slate-200 text-left font-medium text-slate-700 hover:bg-slate-100"
                >
                    <SparklesIcon className="size-3.5 shrink-0 text-violet-600" />
                    <span className="truncate">{column.name}</span>
                    <span className="ml-auto shrink-0 text-[10.5px] font-normal tabular-nums text-slate-400">
                        {leads.length - empty.length}/{leads.length}
                    </span>
                    <ChevronDownIcon className="size-3 shrink-0 text-slate-400" />
                </button>
            </PopoverMenuTrigger>
            <PopoverMenuContent minWidth={240}>
                <PopoverMenuLabel>{column.prompt.length > 60 ? `${column.prompt.slice(0, 60)}…` : column.prompt}</PopoverMenuLabel>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} disabled={!empty.length} onSelect={() => onRun(empty)}>
                    Run on empty rows ({empty.length})
                </PopoverMenuItem>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} onSelect={() => onRun(leads.slice(0, 10))}>
                    Run on the first 10 rows
                </PopoverMenuItem>
                <PopoverMenuItem icon={<PlayIcon className="size-3.5" />} disabled={!selectedRows.length} onSelect={() => onRun(selectedRows)}>
                    Run on selected rows on screen ({selectedRows.length})
                </PopoverMenuItem>
                <PopoverMenuItem icon={<RotateCwIcon className="size-3.5" />} disabled={!failed.length} onSelect={() => onRun(failed)}>
                    Re-run failed rows ({failed.length})
                </PopoverMenuItem>
                <PopoverMenuItem icon={<RotateCwIcon className="size-3.5" />} onSelect={() => onRun(leads)}>
                    Run again on every row on screen
                </PopoverMenuItem>
                <PopoverMenuSeparator />
                <PopoverMenuItem onSelect={onEdit}>Edit or delete column</PopoverMenuItem>
            </PopoverMenuContent>
        </PopoverMenu>
    );
}

// FormulaCell is a formula column's value for one lead, or why it could not be worked out.
function FormulaCell({ formula, ctx }: { formula: string; ctx: Record<string, Value> }) {
    const { value, error } = runFormula(formula, ctx);
    if (error) {
        return (
            <span className="inline-flex items-center gap-1 text-[11.5px] text-rose-600" title={error}>
                <AlertCircleIcon className="size-3" />
                Formula error
            </span>
        );
    }
    const text = display(value);
    if (typeof value === "boolean") {
        return <span className={cn("inline-flex h-5 items-center rounded px-1.5 text-[10.5px] font-medium", value ? "bg-emerald-50 text-emerald-700" : "bg-rose-50 text-rose-700")}>{text}</span>;
    }
    return (
        <span className={cn("truncate tabular-nums", text ? "text-slate-800" : "text-slate-300")} title={text}>
            {text || "Empty"}
        </span>
    );
}

function AICell({ lead, column, running, skipped, onRun }: { lead: Lead; column: ICPAIColumn; running: boolean; skipped: boolean; onRun: () => void }) {
    const a = lead.site.ai?.[column.id];
    if (running) {
        return (
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-violet-700">
                <Loader2Icon className="size-3 animate-spin" />
                Asking
            </span>
        );
    }
    if (skipped && !a?.value) {
        return (
            <span className="text-[11.5px] text-slate-300" title={`Skipped: only runs if ${column.run_if}`}>
                Skipped
            </span>
        );
    }
    if (!a || (!a.value && !a.error)) {
        return (
            <button
                type="button"
                onClick={(e) => {
                    e.stopPropagation();
                    onRun();
                }}
                className="h-6 px-1.5 rounded text-[11.5px] text-slate-300 inline-flex items-center gap-1 group-hover:text-slate-500 hover:bg-violet-50 hover:!text-violet-700"
            >
                <PlayIcon className="size-3" />
                Run
            </button>
        );
    }
    if (!a.value) {
        return (
            <button
                type="button"
                onClick={(e) => {
                    e.stopPropagation();
                    onRun();
                }}
                title={a.error}
                className="h-6 px-1.5 rounded text-[11.5px] text-rose-600 inline-flex items-center gap-1 hover:bg-rose-50"
            >
                <AlertCircleIcon className="size-3" />
                Failed, retry
            </button>
        );
    }
    if (column.format === "yes_no") {
        const tone = a.value === "Yes" ? "bg-emerald-50 text-emerald-700" : a.value === "No" ? "bg-rose-50 text-rose-700" : "bg-slate-100 text-slate-600";
        return <span className={cn("inline-flex h-5 items-center rounded px-1.5 text-[10.5px] font-medium", tone)}>{a.value}</span>;
    }
    return (
        <span className={cn("truncate", a.value === "Unknown" ? "text-slate-400" : "text-slate-800")} title={a.value}>
            {a.value}
        </span>
    );
}
