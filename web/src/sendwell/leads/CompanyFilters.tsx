// The lead finder's company filters, in the shape of Clay's Find Companies:
// company size, annual revenue, company type, founded and technologies. Saved
// to the ideal customer profile; companies outside them get no people search.
import { useEffect, useState } from "react";
import toast from "react-hot-toast/headless";
import { AnimatePresence, motion } from "framer-motion";
import { ChevronDownIcon, PlusIcon, XIcon } from "lucide-react";
import { NumberInput } from "@/components/ui/field";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { useICP, useICPMutations, type CompanyType, type ICPCompanyFilter } from "../leadgen/api";
import { COMPANY_TYPE_LABEL } from "./enrichments";

const LABEL = "mb-1.5 text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400";

interface Band {
    label: string;
    min: number;
    // 0 is open-ended.
    max: number;
}

const EMPLOYEE_BANDS: Band[] = [
    { label: "1-10", min: 1, max: 10 },
    { label: "11-50", min: 11, max: 50 },
    { label: "51-200", min: 51, max: 200 },
    { label: "201-500", min: 201, max: 500 },
    { label: "501-1K", min: 501, max: 1000 },
    { label: "1K-5K", min: 1001, max: 5000 },
    { label: "5K-10K", min: 5001, max: 10000 },
    { label: "10K+", min: 10001, max: 0 },
];

const REVENUE_BANDS: Band[] = [
    { label: "<$500K", min: 0, max: 500_000 },
    { label: "$500K-1M", min: 500_000, max: 1_000_000 },
    { label: "$1-5M", min: 1_000_000, max: 5_000_000 },
    { label: "$5-10M", min: 5_000_000, max: 10_000_000 },
    { label: "$10-25M", min: 10_000_000, max: 25_000_000 },
    { label: "$25-75M", min: 25_000_000, max: 75_000_000 },
    { label: "$75-200M", min: 75_000_000, max: 200_000_000 },
    { label: "$200-500M", min: 200_000_000, max: 500_000_000 },
    { label: "$500M-1B", min: 500_000_000, max: 1_000_000_000 },
    { label: "$1B+", min: 1_000_000_000, max: 0 },
];

const TYPES = Object.keys(COMPANY_TYPE_LABEL) as CompanyType[];

// Bands a saved range covers.
function bandsIn(bands: Band[], min = 0, max = 0): Set<number> {
    const on = new Set<number>();
    if (!min && !max) return on;
    bands.forEach((b, i) => {
        const lowOK = b.min >= min || (i === 0 && min <= b.min);
        const highOK = max === 0 ? true : b.max !== 0 && b.max <= max;
        if (lowOK && highOK) on.add(i);
    });
    return on;
}

// Toggling a band keeps the selection one continuous range, as a min and max.
function toggleBand(bands: Band[], min = 0, max = 0, i: number): { min: number; max: number } {
    const on = bandsIn(bands, min, max);
    if (on.has(i)) on.delete(i);
    else on.add(i);
    if (!on.size) return { min: 0, max: 0 };
    const lo = Math.min(...on);
    const hi = Math.max(...on);
    return { min: bands[lo].min, max: bands[hi].max };
}

function companyFilterCount(c?: ICPCompanyFilter): number {
    if (!c) return 0;
    return (
        Number(!!(c.employees_min || c.employees_max)) +
        Number(!!(c.revenue_min || c.revenue_max)) +
        Number(!!c.company_types?.length) +
        Number(!!(c.founded_min || c.founded_max)) +
        Number(!!c.technologies?.length)
    );
}

export default function CompanyFilters() {
    const icp = useICP();
    const { save } = useICPMutations();
    const profile = icp.data?.profile;
    const [c, setC] = useState<ICPCompanyFilter>({});
    // Closed until a filter is set, so the search form stays short.
    const [open, setOpen] = useState(false);
    const [tech, setTech] = useState("");
    useEffect(() => {
        if (profile) setC(profile.companies ?? {});
    }, [profile]);
    const hasFilters = companyFilterCount(profile?.companies ?? {}) > 0;
    useEffect(() => {
        if (hasFilters) setOpen(true);
    }, [hasFilters]);

    const persist = async (next: ICPCompanyFilter) => {
        setC(next);
        if (!profile) return;
        try {
            await save.mutateAsync({ ...profile, companies: next });
        } catch (e) {
            setC(profile.companies ?? {});
            toast.error(buildError(e as AppError));
        }
    };
    const patch = (p: Partial<ICPCompanyFilter>) => void persist({ ...c, ...p });

    const employees = bandsIn(EMPLOYEE_BANDS, c.employees_min, c.employees_max);
    const revenue = bandsIn(REVENUE_BANDS, c.revenue_min, c.revenue_max);
    const count = companyFilterCount(c);
    const addTech = () => {
        const t = tech.trim();
        setTech("");
        const list = c.technologies ?? [];
        if (!t || list.some((x) => x.toLowerCase() === t.toLowerCase()) || list.length >= 20) return;
        patch({ technologies: [...list, t] });
    };

    return (
        <div>
            <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open} className={cn(LABEL, "mb-0 flex w-full items-center gap-1.5 hover:text-slate-600")}>
                Company filters
                {count > 0 && <span className="rounded-full bg-sky-100 px-1.5 text-[10px] tracking-normal text-sky-700">{count}</span>}
                <ChevronDownIcon className={cn("ml-auto size-3 transition-transform", !open && "-rotate-90")} />
            </button>
            <AnimatePresence initial={false}>
                {open && (
                    <motion.div
                        initial={{ height: 0, opacity: 0 }}
                        animate={{ height: "auto", opacity: 1 }}
                        exit={{ height: 0, opacity: 0 }}
                        transition={{ duration: 0.18 }}
                        className="overflow-hidden"
                    >
                        <div className="space-y-3 pt-2">
                            <Bands
                                title="Employees"
                                bands={EMPLOYEE_BANDS}
                                on={employees}
                                disabled={!profile}
                                onToggle={(i) => {
                                    const r = toggleBand(EMPLOYEE_BANDS, c.employees_min, c.employees_max, i);
                                    patch({ employees_min: r.min, employees_max: r.max });
                                }}
                            />
                            <Bands
                                title="Annual revenue"
                                bands={REVENUE_BANDS}
                                on={revenue}
                                disabled={!profile}
                                onToggle={(i) => {
                                    const r = toggleBand(REVENUE_BANDS, c.revenue_min, c.revenue_max, i);
                                    patch({ revenue_min: r.min, revenue_max: r.max });
                                }}
                            />
                            <div>
                                <div className="mb-1 text-[11.5px] text-slate-600">Company type</div>
                                <div className="flex flex-wrap gap-1">
                                    {TYPES.map((t) => {
                                        const on = c.company_types?.includes(t) ?? false;
                                        return (
                                            <Pill
                                                key={t}
                                                on={on}
                                                disabled={!profile}
                                                onClick={() => patch({ company_types: on ? (c.company_types ?? []).filter((x) => x !== t) : [...(c.company_types ?? []), t] })}
                                            >
                                                {COMPANY_TYPE_LABEL[t]}
                                            </Pill>
                                        );
                                    })}
                                </div>
                            </div>
                            <div>
                                <div className="mb-1 text-[11.5px] text-slate-600">Founded</div>
                                <div className="flex items-center gap-1.5">
                                    <div className="w-[96px]">
                                        <NumberInput
                                            value={c.founded_min ?? 0}
                                            min={0}
                                            max={2100}
                                            placeholder="Any year"
                                            blankZero
                                            disabled={!profile}
                                            onChange={(n) => setC((x) => ({ ...x, founded_min: n }))}
                                            onCommit={(n) => (n === 0 || (n >= 1600 && n <= 2100)) && patch({ founded_min: n })}
                                        />
                                    </div>
                                    <span className="text-[11px] text-slate-400">to</span>
                                    <div className="w-[96px]">
                                        <NumberInput
                                            value={c.founded_max ?? 0}
                                            min={0}
                                            max={2100}
                                            placeholder="Any year"
                                            blankZero
                                            disabled={!profile}
                                            onChange={(n) => setC((x) => ({ ...x, founded_max: n }))}
                                            onCommit={(n) => (n === 0 || (n >= 1600 && n <= 2100)) && patch({ founded_max: n })}
                                        />
                                    </div>
                                </div>
                            </div>
                            <div>
                                <div className="mb-1 text-[11.5px] text-slate-600">Uses technology</div>
                                {!!c.technologies?.length && (
                                    <div className="mb-1.5 flex flex-wrap gap-1">
                                        {c.technologies.map((t) => (
                                            <span key={t} className="h-6 pl-2 pr-1 rounded-full border border-sky-300 bg-sky-50 text-[11.5px] text-sky-700 inline-flex items-center gap-1">
                                                {t}
                                                <button
                                                    type="button"
                                                    aria-label={`Remove ${t}`}
                                                    onClick={() => patch({ technologies: (c.technologies ?? []).filter((x) => x !== t) })}
                                                    className="size-4 rounded-full hover:bg-sky-100 inline-flex items-center justify-center"
                                                >
                                                    <XIcon className="size-3" />
                                                </button>
                                            </span>
                                        ))}
                                    </div>
                                )}
                                <div className="flex items-center gap-1.5">
                                    <input
                                        value={tech}
                                        onChange={(e) => setTech(e.target.value)}
                                        onKeyDown={(e) => {
                                            if (e.key === "Enter") {
                                                e.preventDefault();
                                                addTech();
                                            }
                                        }}
                                        onBlur={addTech}
                                        maxLength={40}
                                        disabled={!profile}
                                        placeholder="e.g. Shopify, Klaviyo, WooCommerce"
                                        aria-label="Add a technology"
                                        className="h-7 min-w-0 flex-1 rounded-md border border-slate-200 bg-white px-2 text-[12px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                                    />
                                    <button
                                        type="button"
                                        onClick={addTech}
                                        disabled={!tech.trim()}
                                        aria-label="Add technology"
                                        className="size-7 rounded-md border border-slate-200 text-slate-500 hover:text-slate-900 hover:border-slate-300 inline-flex items-center justify-center disabled:opacity-50"
                                    >
                                        <PlusIcon className="size-3.5" />
                                    </button>
                                </div>
                            </div>
                            <div className="flex items-start justify-between gap-3 rounded-lg bg-slate-50 px-2.5 py-2">
                                <span>
                                    <span className="block text-[12px] font-medium text-slate-800">Only companies proven to match</span>
                                    <span className="block text-[11px] leading-snug text-slate-500">
                                        Off: a company is kept when a fact could not be found. Most small businesses publish no size or revenue.
                                    </span>
                                </span>
                                <Toggle value={!!c.exclude_unknown} onChange={(v) => patch({ exclude_unknown: v })} ariaLabel="Only companies proven to match" />
                            </div>
                            <p className="text-[11px] leading-relaxed text-slate-400">
                                Checked when a website is read, from the KvK, Wikidata and the site itself. Companies outside get no people search.
                            </p>
                        </div>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    );
}

function Bands({ title, bands, on, disabled, onToggle }: { title: string; bands: Band[]; on: Set<number>; disabled: boolean; onToggle: (i: number) => void }) {
    return (
        <div>
            <div className="mb-1 text-[11.5px] text-slate-600">{title}</div>
            <div className="flex flex-wrap gap-1">
                {bands.map((b, i) => (
                    <Pill key={b.label} on={on.has(i)} disabled={disabled} onClick={() => onToggle(i)}>
                        {b.label}
                    </Pill>
                ))}
            </div>
        </div>
    );
}

function Pill({ on, disabled, onClick, children }: { on: boolean; disabled?: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            aria-pressed={on}
            disabled={disabled}
            onClick={onClick}
            className={cn(
                "h-6 px-2 rounded-full border text-[11.5px] transition-colors disabled:opacity-50",
                on ? "border-sky-300 bg-sky-50 text-sky-700" : "border-slate-200 bg-white text-slate-600 hover:border-slate-300 hover:text-slate-900",
            )}
        >
            {children}
        </button>
    );
}
