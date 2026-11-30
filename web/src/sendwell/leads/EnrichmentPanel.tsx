// The Add enrichment panel: every enrichment column, its inputs and its
// waterfall of sources, added to the table and optionally run on a sample.
import { useEffect, useRef, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import { ArrowLeftIcon, CheckIcon, SearchIcon, XIcon, ZapIcon } from "lucide-react";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import useClickOutside from "@/hooks/useClickOutside";
import type { LeadFinderConfig } from "@/lib/api/models/app/leads/Lead";
import { cn } from "@/lib/utils";
import { ENRICHMENTS, ENRICHMENT_BY_ID, type EnrichmentId } from "./enrichments";

export default function EnrichmentPanel({
    open,
    focus,
    onClose,
    visible,
    config,
    webSearch,
    onWebSearchChange,
    emptyCount,
    onAdd,
}: {
    open: boolean;
    focus: EnrichmentId | null;
    onClose: () => void;
    visible: EnrichmentId[];
    config: LeadFinderConfig;
    webSearch: boolean;
    onWebSearchChange?: (on: boolean) => void;
    emptyCount: (id: EnrichmentId) => number;
    onAdd: (id: EnrichmentId, run: "none" | "first10" | "empty") => void;
}) {
    const ref = useRef<HTMLDivElement>(null);
    const [picked, setPicked] = useState<EnrichmentId | null>(focus);
    const [q, setQ] = useState("");
    useEffect(() => {
        if (open) {
            setPicked(focus);
            setQ("");
        }
    }, [open, focus]);
    useClickOutside(open, () => onClose(), ref);

    const list = ENRICHMENTS.filter((e) => !q || `${e.label} ${e.summary}`.toLowerCase().includes(q.toLowerCase()));
    const e = picked ? ENRICHMENT_BY_ID[picked] : null;
    const usesWebSearch = picked === "site" || picked === "email";
    const cost = config.enrich_cost_usd;

    return (
        <AnimatePresence>
            {open && (
                <motion.aside
                    ref={ref}
                    role="dialog"
                    aria-label="Add enrichment"
                    initial={{ x: 24, opacity: 0 }}
                    animate={{ x: 0, opacity: 1 }}
                    exit={{ x: 24, opacity: 0 }}
                    transition={{ duration: 0.16 }}
                    className="absolute right-0 top-0 z-30 h-full w-full max-w-[380px] border-l border-slate-200 bg-white shadow-[-12px_0_32px_-20px_rgba(15,23,42,0.35)] flex flex-col"
                >
                    <div className="shrink-0 h-11 px-3 flex items-center gap-2 border-b border-slate-200">
                        {e ? (
                            <button type="button" onClick={() => setPicked(null)} className="h-7 w-7 rounded-md inline-flex items-center justify-center text-slate-500 hover:bg-slate-100" aria-label="All enrichments">
                                <ArrowLeftIcon className="size-4" />
                            </button>
                        ) : (
                            <ZapIcon className="size-4 text-sky-600" />
                        )}
                        <h2 className="text-[13.5px] font-semibold text-slate-900">{e ? e.label : "Add enrichment"}</h2>
                        <button type="button" onClick={onClose} className="ml-auto h-7 w-7 rounded-md inline-flex items-center justify-center text-slate-500 hover:bg-slate-100" aria-label="Close">
                            <XIcon className="size-4" />
                        </button>
                    </div>
                    {!e ? (
                        <div className="flex-1 min-h-0 overflow-y-auto">
                            <div className="p-3 border-b border-slate-100">
                                <label className="h-8 px-2 rounded-md border border-slate-200 flex items-center gap-1.5 focus-within:border-sky-400">
                                    <SearchIcon className="size-3.5 text-slate-400" />
                                    <input
                                        value={q}
                                        onChange={(ev) => setQ(ev.target.value)}
                                        placeholder="Search enrichments"
                                        className="flex-1 bg-transparent text-[12.5px] outline-none placeholder:text-slate-400"
                                    />
                                </label>
                            </div>
                            <ul className="p-2">
                                {list.map((x) => (
                                    <li key={x.id}>
                                        <button type="button" onClick={() => setPicked(x.id)} className="w-full rounded-md px-2.5 py-2 text-left hover:bg-slate-50">
                                            <span className="flex items-center gap-2">
                                                <span className="text-[12.5px] font-medium text-slate-900">{x.label}</span>
                                                {visible.includes(x.id) && (
                                                    <span className="inline-flex items-center gap-0.5 rounded bg-emerald-50 px-1 text-[10px] font-medium text-emerald-700">
                                                        <CheckIcon className="size-2.5" />
                                                        In table
                                                    </span>
                                                )}
                                                {x.steps.length > 1 && <span className="rounded bg-sky-50 px-1 text-[10px] font-medium text-sky-700">Waterfall</span>}
                                            </span>
                                            <span className="mt-0.5 block text-[11.5px] leading-snug text-slate-500">{x.summary}</span>
                                        </button>
                                    </li>
                                ))}
                                {!list.length && <li className="px-2.5 py-6 text-center text-[12px] text-slate-400">No enrichment matches</li>}
                            </ul>
                        </div>
                    ) : (
                        <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">
                            <p className="text-[12.5px] leading-relaxed text-slate-600">{e.summary}</p>
                            <section>
                                <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Input</p>
                                <p className="mt-1 text-[12.5px] text-slate-800">{e.needs}</p>
                            </section>
                            <section>
                                <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">{e.steps.length > 1 ? "Waterfall, tried in order" : "Source"}</p>
                                <ol className="mt-1.5 space-y-1.5">
                                    {e.steps.map((s, i) => (
                                        <li key={s} className="flex items-start gap-2 text-[12.5px] text-slate-700">
                                            <span className="mt-px size-4 shrink-0 rounded-full bg-slate-100 text-[10px] font-semibold text-slate-500 flex items-center justify-center">{i + 1}</span>
                                            {s}
                                        </li>
                                    ))}
                                </ol>
                                {e.steps.length > 1 && <p className="mt-2 text-[11.5px] text-slate-400">The first source that answers fills the cell; the rest are skipped.</p>}
                            </section>
                            {usesWebSearch && config.web_search.available && onWebSearchChange && (
                                <section className="flex items-center justify-between gap-3 rounded-lg bg-slate-50 px-3 py-2.5">
                                    <span>
                                        <span className="block text-[12.5px] font-medium text-slate-800">Use web search</span>
                                        <span className="block text-[11.5px] text-slate-500">
                                            {config.web_search.cost_usd > 0 ? `$${config.web_search.cost_usd.toFixed(3)} per search` : "Free on this instance"}
                                        </span>
                                    </span>
                                    <Toggle value={webSearch} onChange={onWebSearchChange} ariaLabel="Use web search" />
                                </section>
                            )}
                            <section>
                                <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Cost</p>
                                <p className="mt-1 text-[12.5px] text-slate-800">{cost > 0 ? `$${cost.toFixed(3)} per row` : "Free: runs on this instance"}</p>
                            </section>
                        </div>
                    )}
                    {e && (
                        <div className="shrink-0 border-t border-slate-200 p-3 flex flex-col gap-2">
                            <button
                                type="button"
                                onClick={() => onAdd(e.id, "first10")}
                                className="h-8 rounded-md bg-sky-600 text-white text-[12.5px] font-semibold hover:bg-sky-700"
                            >
                                {visible.includes(e.id) ? "Run on the first 10 rows" : "Add and run on 10 rows"}
                            </button>
                            <div className="flex gap-2">
                                <button
                                    type="button"
                                    disabled={!emptyCount(e.id)}
                                    onClick={() => onAdd(e.id, "empty")}
                                    className={cn("flex-1 h-8 rounded-md border border-slate-200 text-[12.5px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50")}
                                >
                                    Run on empty rows ({emptyCount(e.id)})
                                </button>
                                {!visible.includes(e.id) && (
                                    <button type="button" onClick={() => onAdd(e.id, "none")} className="flex-1 h-8 rounded-md border border-slate-200 text-[12.5px] font-medium text-slate-700 hover:bg-slate-50">
                                        Add column only
                                    </button>
                                )}
                            </div>
                        </div>
                    )}
                </motion.aside>
            )}
        </AnimatePresence>
    );
}
