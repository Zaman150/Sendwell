import { useMemo, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import {
    CheckIcon,
    ChevronDownIcon,
    CircleIcon,
    Loader2Icon,
    PentagonIcon,
    SearchIcon,
    SquareIcon,
    XIcon,
} from "lucide-react";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuLabel, PopoverMenuTrigger } from "@/components/ui/popover-menu";
import type { GeocodeResult, LatLng, LeadArea, LeadCategory, LeadCountry, LeadFinderConfig } from "@/lib/api/models/app/leads/Lead";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { cn } from "@/lib/utils";
import LocationSearch from "./LocationSearch";
import ChannelMark from "@/components/app/social/ChannelMark";
import { describeArea } from "./geo";
import type { MapTool } from "./LeadMap";

// Shown as one-tap chips; the rest live in the full list.
const QUICK = ["restaurant", "dentist", "gym", "hair_salon", "plumber", "real_estate", "lawyer", "cafe", "car_repair", "hotel"];

export default function SearchPanel({
    config,
    query,
    onQuery,
    categories,
    onCategories,
    location,
    onLocation,
    onPlace,
    near,
    onLinkedIn,
    countries = [],
    country = "",
    onCountry,
    hiring = false,
    onHiring,
    area,
    onClearArea,
    onTool,
    searching,
    onSearch,
    blockedReason,
    places = [],
    onRemovePlace,
    mapShown = true,
    targets,
    nudge = null,
    actionPinned = false,
    ai,
}: {
    config: LeadFinderConfig;
    query: string;
    onQuery: (v: string) => void;
    // Several kinds of company are searched one after another into the same list.
    categories: string[];
    onCategories: (ids: string[]) => void;
    location: string;
    onLocation: (v: string) => void;
    onPlace: (r: GeocodeResult) => void;
    near: LatLng | null;
    // A search without a location can be limited to one country.
    countries?: LeadCountry[];
    country?: string;
    onCountry?: (code: string) => void;
    // Companies with open jobs instead of places; unset when the job search is not set up.
    hiring?: boolean;
    onHiring?: (on: boolean) => void;
    // Set when LinkedIn search is on: switches the page to the LinkedIn finder.
    onLinkedIn?: () => void;
    area: LeadArea | null;
    onClearArea: () => void;
    onTool: (t: MapTool) => void;
    searching: boolean;
    onSearch: () => void;
    blockedReason: string | null;
    // Sendwell: the locations to search, each by its own outline; no map needed.
    places?: GeocodeResult[];
    onRemovePlace?: (label: string) => void;
    // Drawing an area is offered only while the map is on screen.
    mapShown?: boolean;
    // Sendwell: who to find at each company, shown before the source.
    targets?: React.ReactNode;
    // The field a search is waiting for, highlighted with blockedReason under it.
    nudge?: SearchField | null;
    // The search button is pinned below the panel (SearchAction) instead of inside it.
    actionPinned?: boolean;
    // Sendwell: the "describe your leads" box, shown first.
    ai?: React.ReactNode;
}) {
    const picked = categories.map((id) => config.categories.find((c) => c.id === id)).filter(Boolean) as LeadCategory[];
    const toggle = (id: string) => onCategories(categories.includes(id) ? categories.filter((c) => c !== id) : [...categories, id]);
    const quick = QUICK.map((id) => config.categories.find((c) => c.id === id)).filter(Boolean) as LeadCategory[];

    return (
        <div className="space-y-3.5">
            {ai}
            {ai && (
                <div className="flex items-center gap-2 text-[10.5px] font-medium uppercase tracking-[0.14em] text-slate-400">
                    <span className="h-px flex-1 bg-slate-200" />
                    or fill it in yourself
                    <span className="h-px flex-1 bg-slate-200" />
                </div>
            )}
            <div>
                <StepHeading n={1} title={hiring ? "What job are they hiring for?" : "What kind of company?"} hint={hiring ? undefined : "Pick one or more, or type it"} />
                <div className="relative">
                    <SearchIcon className="absolute left-2 top-1/2 -translate-y-1/2 size-3.5 text-slate-400" />
                    <input
                        id="lead-search-type"
                        aria-invalid={nudge === "type" || undefined}
                        value={query}
                        onChange={(e) => onQuery(e.target.value)}
                        onKeyDown={(e) => e.key === "Enter" && !searching && onSearch()}
                        maxLength={120}
                        placeholder={
                            hiring
                                ? "Job title or skill they hire for, e.g. marketing manager"
                                : picked.length === 1
                                  ? `${picked[0].label}, optionally named…`
                                  : picked.length
                                    ? "Optionally named…"
                                    : "Business type or name, e.g. vegan bakery"
                        }
                        aria-label="What to look for"
                        className={cn(
                            "h-8 w-full rounded-md border bg-white pl-7 pr-2 text-[12.5px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100",
                            nudge === "type" ? "border-amber-400 ring-2 ring-amber-100" : "border-slate-200",
                        )}
                    />
                </div>
                <Nudge show={nudge === "type"} text={blockedReason} />
                <div className="mt-2 flex flex-wrap gap-1">
                    <AnimatePresence initial={false} mode="popLayout">
                        {picked
                            .filter((c) => !QUICK.includes(c.id))
                            .map((c) => (
                                <Chip key={c.id} on onClick={() => toggle(c.id)}>
                                    {c.label}
                                    <XIcon className="size-3" />
                                </Chip>
                            ))}
                    </AnimatePresence>
                    {quick.map((c) => (
                        <Chip key={c.id} on={categories.includes(c.id)} onClick={() => toggle(c.id)}>
                            {c.label}
                        </Chip>
                    ))}
                    <CategoryMenu categories={config.categories} value={categories} onToggle={toggle} />
                </div>
                {onHiring && (
                    <div className="mt-2 flex items-center justify-between gap-3 rounded-lg bg-slate-50 px-2.5 py-2">
                        <span>
                            <span className="block text-[12px] font-medium text-slate-800">Only companies that are hiring</span>
                            <span className="block text-[11px] leading-snug text-slate-500">Finds companies with open jobs for what you type, from job boards.</span>
                        </span>
                        <Toggle value={hiring} onChange={onHiring} ariaLabel="Only companies that are hiring" />
                    </div>
                )}
            </div>

            <div>
                <StepHeading n={2} title="Where?" hint="Optional" />
                <LocationSearch id="lead-search-location" invalid={nudge === "location"} value={location} onChange={onLocation} near={near} onPick={onPlace} />
                <Nudge show={nudge === "location"} text={blockedReason} />
                {!places.length && !area && countries.length > 0 && onCountry && (
                    <div className="mt-2 flex items-center gap-2">
                        <span className="shrink-0 text-[11.5px] text-slate-500">Or a whole country</span>
                        <CountryMenu countries={countries} value={country} onChange={onCountry} />
                    </div>
                )}
                {places.length > 0 && (
                    <div className="mt-2 flex flex-wrap gap-1">
                        {places.map((p) => (
                            <span key={p.label} className="h-6 max-w-full pl-2 pr-1 rounded-full border border-sky-300 bg-sky-50 text-[11.5px] text-sky-700 inline-flex items-center gap-1">
                                <span className="truncate">{p.label}</span>
                                <button
                                    type="button"
                                    aria-label={`Remove ${p.label}`}
                                    onClick={() => onRemovePlace?.(p.label)}
                                    className="size-4 shrink-0 rounded-full hover:bg-sky-100 inline-flex items-center justify-center"
                                >
                                    <XIcon className="size-3" />
                                </button>
                            </span>
                        ))}
                    </div>
                )}
                {mapShown ? (
                    <div className="mt-2 flex items-center gap-1.5">
                        <span className="relative min-w-0 flex-1 overflow-hidden text-[11.5px]">
                            <span className={cn("block truncate", area ? "font-medium text-sky-700" : "text-slate-500")}>
                                {area ? describeArea(area) : "Or draw the exact area on the map"}
                            </span>
                        </span>
                        <ToolButton label="Draw a rectangle" onClick={() => onTool("rect")}>
                            <SquareIcon className="size-3.5" />
                        </ToolButton>
                        <ToolButton label="Draw a circle" onClick={() => onTool("circle")}>
                            <CircleIcon className="size-3.5" />
                        </ToolButton>
                        <ToolButton label="Draw a shape" onClick={() => onTool("polygon")}>
                            <PentagonIcon className="size-3.5" />
                        </ToolButton>
                        <AnimatePresence initial={false}>
                            {area && (
                                <motion.span key="clear" initial={{ opacity: 0, scale: 0.6 }} animate={{ opacity: 1, scale: 1 }} exit={{ opacity: 0, scale: 0.6 }} transition={{ duration: 0.14 }}>
                                    <ToolButton label="Stop using the drawn area" onClick={onClearArea}>
                                        <XIcon className="size-3.5" />
                                    </ToolButton>
                                </motion.span>
                            )}
                        </AnimatePresence>
                    </div>
                ) : (
                    !places.length &&
                    nudge !== "location" && (
                        <p className="mt-1.5 text-[11px] text-slate-400">Add one or more cities or regions, pick a country, or leave both empty to search everywhere.</p>
                    )
                )}
            </div>

            {targets}

            {onLinkedIn && (
                <button
                    type="button"
                    onClick={onLinkedIn}
                    className="w-full rounded-lg border border-dashed border-slate-200 px-2.5 py-2 text-left inline-flex items-center gap-2 text-[12px] text-slate-600 hover:border-slate-300 hover:text-slate-900"
                >
                    <ChannelMark channel="linkedin" className="size-3.5" />
                    Search people on LinkedIn instead
                </button>
            )}

            {!actionPinned && (
                <SearchAction searching={searching} onSearch={onSearch} blockedReason={blockedReason} area={!!area} places={places.length} mapShown={mapShown} />
            )}
        </div>
    );
}

export type SearchField = "type" | "location" | "source";

// The reason a search cannot run yet, shown under the field it is about.
// A numbered step, so the panel reads top to bottom as what to do next.
export function StepHeading({ n, title, hint }: { n: number; title: string; hint?: string }) {
    return (
        <div className="mb-1.5 flex items-center gap-1.5">
            <span className="size-4 shrink-0 rounded-full bg-slate-900 text-white text-[10px] font-semibold inline-flex items-center justify-center tabular-nums">{n}</span>
            <span className="text-[12.5px] font-medium text-slate-900">{title}</span>
            {hint && <span className="text-[11px] text-slate-400">{hint}</span>}
        </div>
    );
}

function Nudge({ show, text }: { show: boolean; text: string | null }) {
    return (
        <AnimatePresence initial={false}>
            {show && text && (
                <motion.p
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: "auto" }}
                    exit={{ opacity: 0, height: 0 }}
                    transition={{ duration: 0.16 }}
                    className="overflow-hidden pt-1.5 text-[11.5px] text-amber-700"
                >
                    {text}
                </motion.p>
            )}
        </AnimatePresence>
    );
}

// The search button. Always pressable: when something is missing, pressing it
// points at the field instead of doing nothing.
export function SearchAction({
    searching,
    onSearch,
    blockedReason,
    area,
    places,
    mapShown,
    summary,
}: {
    searching: boolean;
    onSearch: () => void;
    blockedReason: string | null;
    area: boolean;
    places: number;
    mapShown: boolean;
    // What the search will look for, shown under the button.
    summary?: string;
}) {
    const label = searching
        ? "Searching…"
        : area
          ? "Find leads in this area"
          : places > 1
            ? `Find leads in ${places} places`
            : places || !mapShown
              ? "Find leads"
              : "Find leads on the map";
    return (
        <div>
            <motion.button
                type="button"
                disabled={searching}
                aria-disabled={!!blockedReason || undefined}
                onClick={onSearch}
                whileTap={searching ? undefined : { scale: 0.98 }}
                className={cn(
                    "relative h-9 w-full overflow-hidden rounded-md text-white text-[13px] font-semibold inline-flex items-center justify-center gap-1.5 transition-colors disabled:opacity-70",
                    blockedReason ? "bg-sky-600/60 hover:bg-sky-600/70" : "bg-sky-600 hover:bg-sky-700",
                )}
            >
                {searching && <span className="absolute inset-y-0 w-1/3 bg-white/20 progress-sweep" aria-hidden />}
                <AnimatePresence mode="wait" initial={false}>
                    <motion.span
                        key={label}
                        initial={{ opacity: 0, y: 5 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={{ opacity: 0, y: -5 }}
                        transition={{ duration: 0.14 }}
                        className="relative inline-flex items-center gap-1.5"
                    >
                        {searching ? <Loader2Icon className="size-3.5 animate-spin" /> : <SearchIcon className="size-3.5" />}
                        {label}
                    </motion.span>
                </AnimatePresence>
            </motion.button>
            <p className={cn("pt-1.5 text-[11px] leading-snug truncate", blockedReason ? "text-amber-700" : "text-slate-400")} title={blockedReason ?? summary}>
                {blockedReason ?? summary ?? "\u00a0"}
            </p>
        </div>
    );
}

function CountryMenu({ countries, value, onChange }: { countries: LeadCountry[]; value: string; onChange: (code: string) => void }) {
    const [q, setQ] = useState("");
    const current = countries.find((c) => c.code === value);
    const list = countries.filter((c) => !q || c.name.toLowerCase().includes(q.trim().toLowerCase()));
    return (
        <PopoverMenu onOpenChange={(o) => !o && setQ("")}>
            <PopoverMenuTrigger asChild>
                <button
                    type="button"
                    className="h-7 min-w-0 flex-1 rounded-md border border-slate-200 bg-white px-2 text-left inline-flex items-center gap-1.5 text-[12px] text-slate-800 hover:border-slate-300"
                >
                    <span className="truncate">{current ? current.name : "Every country"}</span>
                    <ChevronDownIcon className="ml-auto size-3.5 shrink-0 text-slate-400" />
                </button>
            </PopoverMenuTrigger>
            <PopoverMenuContent minWidth={240} role="dialog" aria-label="Country">
                <div className="p-1.5 border-b border-slate-100">
                    <input
                        autoFocus
                        value={q}
                        onChange={(e) => setQ(e.target.value)}
                        placeholder="Search countries…"
                        className="h-7 w-full rounded border border-slate-200 px-2 text-[12px] outline-none focus:border-sky-400"
                    />
                </div>
                <div className="max-h-[280px] overflow-y-auto py-1">
                    {!q && (
                        <PopoverMenuItem onSelect={() => onChange("")} trailing={!value ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}>
                            Every country
                        </PopoverMenuItem>
                    )}
                    {list.map((c) => (
                        <PopoverMenuItem key={c.code} onSelect={() => onChange(c.code)} trailing={c.code === value ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}>
                            {c.name}
                        </PopoverMenuItem>
                    ))}
                    {list.length === 0 && <div className="px-3 py-4 text-center text-[11.5px] text-slate-400">No country matches</div>}
                </div>
            </PopoverMenuContent>
        </PopoverMenu>
    );
}

// Takes a ref so popLayout can pull an exiting chip out of the flow at once.
function Chip({ on, onClick, children, ref }: { on?: boolean; onClick: () => void; children: React.ReactNode; ref?: React.Ref<HTMLButtonElement> }) {
    return (
        <motion.button
            ref={ref}
            layout
            type="button"
            onClick={onClick}
            aria-pressed={!!on}
            initial={{ opacity: 0, scale: 0.85 }}
            animate={{ opacity: 1, scale: 1 }}
            exit={{ opacity: 0, scale: 0.85 }}
            whileTap={{ scale: 0.94 }}
            transition={{ type: "spring", stiffness: 520, damping: 34, mass: 0.6 }}
            className={cn(
                "h-6 px-2 rounded-full border text-[11.5px] inline-flex items-center gap-1 transition-colors",
                on ? "border-sky-300 bg-sky-50 text-sky-700" : "border-slate-200 bg-white text-slate-600 hover:border-slate-300 hover:text-slate-900",
            )}
        >
            {children}
        </motion.button>
    );
}

function ToolButton({ label, onClick, children }: { label: string; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            title={label}
            aria-label={label}
            onClick={onClick}
            className="size-6 rounded-md border border-slate-200 bg-white text-slate-500 hover:text-slate-900 hover:border-slate-300 inline-flex items-center justify-center"
        >
            {children}
        </button>
    );
}

function CategoryMenu({ categories, value, onToggle }: { categories: LeadCategory[]; value: string[]; onToggle: (id: string) => void }) {
    const [q, setQ] = useState("");
    const groups = useMemo(() => {
        const needle = q.trim().toLowerCase();
        const out = new Map<string, LeadCategory[]>();
        for (const c of categories) {
            if (needle && !c.label.toLowerCase().includes(needle) && !c.group.toLowerCase().includes(needle)) continue;
            out.set(c.group, [...(out.get(c.group) ?? []), c]);
        }
        return [...out.entries()];
    }, [categories, q]);
    return (
        <PopoverMenu onOpenChange={(o) => !o && setQ("")}>
            <PopoverMenuTrigger asChild>
                <button
                    type="button"
                    className="h-6 px-2 rounded-full border border-dashed border-slate-300 text-[11.5px] text-slate-500 hover:text-slate-900 hover:border-slate-400 inline-flex items-center gap-1"
                >
                    All {categories.length} categories
                    <ChevronDownIcon className="size-3" />
                </button>
            </PopoverMenuTrigger>
            <PopoverMenuContent minWidth={280} role="dialog" aria-label="Categories">
                <div className="p-1.5 border-b border-slate-100">
                    <input
                        autoFocus
                        value={q}
                        onChange={(e) => setQ(e.target.value)}
                        placeholder="Search categories…"
                        className="h-7 w-full rounded border border-slate-200 px-2 text-[12px] outline-none focus:border-sky-400"
                    />
                </div>
                <div className="max-h-[320px] overflow-y-auto py-1">
                    {groups.length === 0 && <div className="px-3 py-4 text-center text-[11.5px] text-slate-400">No category matches</div>}
                    {groups.map(([group, list]) => (
                        <div key={group}>
                            <PopoverMenuLabel>{group}</PopoverMenuLabel>
                            {list.map((c) => (
                                <PopoverMenuItem
                                    key={c.id}
                                    closeOnSelect={false}
                                    onSelect={() => onToggle(c.id)}
                                    trailing={value.includes(c.id) ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined}
                                >
                                    {c.label}
                                </PopoverMenuItem>
                            ))}
                        </div>
                    ))}
                </div>
            </PopoverMenuContent>
        </PopoverMenu>
    );
}
