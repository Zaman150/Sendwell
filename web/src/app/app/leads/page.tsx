import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from "react";
import toast from "react-hot-toast/headless";
import { AnimatePresence, motion } from "framer-motion";
import {
    CheckIcon,
    FocusIcon,
    HandIcon,
    LassoIcon,
    LayersIcon,
    ListIcon,
    Loader2Icon,
    MapIcon,
    MapPinnedIcon,
    MinusIcon,
    SearchIcon,
    PentagonIcon,
    PlusIcon,
    RotateCw,
    SquareIcon,
    CircleIcon,
    XIcon,
    Columns2Icon,
    BoxIcon,
} from "lucide-react";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuLabel, PopoverMenuSeparator, PopoverMenuTrigger } from "@/components/ui/popover-menu";
import AddToContactsDialog from "@/components/app/leads/AddToContactsDialog";
import EnrichmentProgress from "@/components/app/leads/EnrichmentProgress";
import ExportDialog from "@/components/app/leads/ExportDialog";
import LeadFilterBar from "@/components/app/leads/LeadFilterBar";
import { EMPTY_REFINE, refineFilter, type Refine } from "@/components/app/leads/refine";
import { LEGEND } from "@/components/app/leads/legend";
import LeadDrawer from "@/components/app/leads/LeadDrawer";
import type { ColorBy, FlyTarget, MapControls, MapLayerMode, MapTool, MapView } from "@/components/app/leads/LeadMap";
import LeadSelectionBar from "@/components/app/leads/LeadSelectionBar";
import PushSupabaseDialog from "@/sendwell/leadgen/PushSupabaseDialog";
import LeadGrid from "@/sendwell/leads/LeadGrid";
import TargetPanel from "@/sendwell/leads/TargetPanel";
import CompanyFilters from "@/sendwell/leads/CompanyFilters";
import AISearchBox, { type LeadSearchPlan } from "@/sendwell/leads/AISearchBox";
import { useICP, useICPMutations } from "@/sendwell/leadgen/api";
import SavedSearches from "@/components/app/leads/SavedSearches";
import SearchPanel, { SearchAction, StepHeading, type SearchField } from "@/components/app/leads/SearchPanel";
import CompliancePanel from "@/sendwell/leads/CompliancePanel";
import ImportListDialog from "@/sendwell/leads/ImportListDialog";
import { geocodeLocation } from "@/lib/api/client/app/leads/leads";
import { areaKm2, boundsOf, inPolygon } from "@/components/app/leads/geo";
import { createHoverStore } from "@/components/app/leads/hoverStore";
import { useConfirm } from "@/hooks/context/confirm";
import { useMediaQuery } from "@/hooks/useMediaQuery";
import { useSocialStatus } from "@/lib/api/hooks/app/social/useSocial";
import type { AppError } from "@/lib/api/client/normalizeError";
import {
    useDeleteLeads,
    useEnrichLeads,
    useLeadEnrichments,
    runActive,
    useLeadFacets,
    useLeadFinderConfig,
    useLeadPoints,
    useLeadSearches,
    useLeadsList,
    useOutsideICPHidden,
    useSearchLeads,
    useUpdateLeads,
} from "@/lib/api/hooks/app/leads/useLeads";
import type { GeocodeResult, LatLng, LeadArea, LeadBounds, LeadFinderConfig, LeadProvider, LeadSearch, LeadSelection, LeadSort, LeadStatus } from "@/lib/api/models/app/leads/Lead";
import buildError from "@/lib/helper/buildError";
import { cn } from "@/lib/utils";
import { useAppStore } from "@/stores";
import { fmtUsdCost } from "@/lib/money";

type ViewMode = "split" | "map" | "list";
type StyleChoice = "auto" | "light" | "dark" | "streets";

interface Prefs {
    mode: ViewMode;
    colorBy: ColorBy;
    layer: MapLayerMode;
    style: StyleChoice;
    tilt: boolean;
    view: { center: LatLng; zoom: number };
    // The source last picked in the dropdown; a saved search opening its own does not change it.
    provider?: LeadProvider;
    // Find people and emails may search the web; on unless turned off.
    webSearch?: boolean;
    // Sendwell: a search goes on to find and verify decision makers; on unless turned off.
    autoFind?: boolean;
    // Sendwell: set once the map was chosen, so the table stays the default until then.
    mapChosen?: boolean;
}

const PREFS_KEY = "wb.leadFinder.prefs";
// Which finder the page shows: businesses on a map, or LinkedIn. `?source=linkedin` opens LinkedIn.
const SOURCE_KEY = "wb.leadFinder.source";
type FinderSourceKind = "places" | "linkedin";
const LinkedInFinder = lazy(() => import("@/components/app/leads/linkedin/LinkedInFinder"));
// MapLibre loads only once the map is shown; the list is the default view.
const LeadMap = lazy(() => import("@/components/app/leads/LeadMap"));

function readSource(): FinderSourceKind {
    try {
        const q = new URLSearchParams(window.location.search).get("source");
        if (q === "linkedin" || q === "places") return q;
        return localStorage.getItem(SOURCE_KEY) === "linkedin" ? "linkedin" : "places";
    } catch {
        return "places";
    }
}
const DEFAULT_PREFS: Prefs = {
    mode: "list",
    colorBy: "reach",
    layer: "pins",
    style: "auto",
    tilt: false,
    view: { center: { lat: 39.5, lng: -98.35 }, zoom: 3.4 },
};
const OSM_MAX_KM2 = 2500;
// How many leads a search enriches by itself; the rest are run from the table.
const AUTO_ENRICH_ROWS = 10;
// A search without a place goes through every source until this many leads are found.
const WATERFALL_TARGET = 25;
// Pages asked of one source before the waterfall moves on (OpenStreetMap pages by state or region).
const WATERFALL_PAGES = 60;
// Time one source may keep paging, and the whole waterfall may run, before it settles for what it has.
const WATERFALL_SOURCE_MS = 30_000;
const WATERFALL_TOTAL_MS = 90_000;
// Time the web search may keep paging for one place after the map, since the map misses many practices.
const WEB_PASS_MS = 60_000;

// A chosen location as a search area: its outline, or about 9 km around a point.
function placeArea(r: GeocodeResult): LeadArea {
    if (r.bounds) return { kind: "bbox", bounds: r.bounds };
    const d = 0.08;
    return { kind: "bbox", bounds: { south: r.center.lat - d, north: r.center.lat + d, west: r.center.lng - d, east: r.center.lng + d } };
}

// The bounds a map the size of v shows around center at zoom.
function boundsAt(v: MapView, center: LatLng, zoom: number): LeadBounds {
    const k = 2 ** (v.zoom - zoom);
    const cos = (lat: number) => Math.cos((lat * Math.PI) / 180);
    const halfLng = ((v.bounds.east - v.bounds.west) / 2) * k;
    const halfLat = ((v.bounds.north - v.bounds.south) / 2) * k * (cos(center.lat) / cos(v.center.lat));
    return { south: center.lat - halfLat, north: center.lat + halfLat, west: center.lng - halfLng, east: center.lng + halfLng };
}

function loadPrefs(): Prefs {
    try {
        const raw = localStorage.getItem(PREFS_KEY);
        const p = raw ? { ...DEFAULT_PREFS, ...(JSON.parse(raw) as Partial<Prefs>) } : DEFAULT_PREFS;
        // The map is optional: the table shows until someone picks the map themselves.
        return p.mapChosen ? p : { ...p, mode: "list" };
    } catch {
        return DEFAULT_PREFS;
    }
}

export default function LeadFinderPage() {
    const [source, setSourceState] = useState<FinderSourceKind>(readSource);
    // A company to search LinkedIn for, when opened from a lead.
    const [seed, setSeed] = useState<string | undefined>();
    const linkedin = useSocialStatus();
    const setSource = useCallback((s: FinderSourceKind) => {
        setSourceState(s);
        try {
            localStorage.setItem(SOURCE_KEY, s);
        } catch {
            // Remembering the source is a convenience.
        }
    }, []);
    if (source === "linkedin") {
        return (
            <Suspense
                fallback={
                    <div className="flex h-full items-center justify-center bg-white">
                        <Loader2Icon className="size-5 animate-spin text-slate-300" />
                    </div>
                }
            >
                <LinkedInFinder key={seed} seed={seed} onExit={() => setSource("places")} />
            </Suspense>
        );
    }
    return (
        <PlacesFinder
            onLinkedIn={
                linkedin.data?.available
                    ? (company?: string) => {
                          setSeed(company);
                          setSource("linkedin");
                      }
                    : undefined
            }
        />
    );
}

function PlacesFinder({ onLinkedIn }: { onLinkedIn?: (company?: string) => void }) {
    const config = useLeadFinderConfig();
    if (!config.data) {
        return (
            <div className="flex h-full items-center justify-center bg-white">
                {config.isError ? (
                    <p className="text-[12.5px] text-slate-500">{buildError(config.error as unknown as AppError)}</p>
                ) : (
                    <Loader2Icon className="size-5 animate-spin text-slate-300" />
                )}
            </div>
        );
    }
    return <Finder config={config.data} onLinkedIn={onLinkedIn} />;
}

function Finder({ config, onLinkedIn }: { config: LeadFinderConfig; onLinkedIn?: (company?: string) => void }) {
    const resolvedTheme = useAppStore((s) => s.resolvedTheme);
    const confirm = useConfirm();
    const [prefs, setPrefs] = useState<Prefs>(loadPrefs);
    const patchPrefs = useCallback((p: Partial<Prefs>) => setPrefs((cur) => ({ ...cur, ...p })), []);
    useEffect(() => {
        const t = window.setTimeout(() => localStorage.setItem(PREFS_KEY, JSON.stringify(prefs)), 400);
        return () => window.clearTimeout(t);
    }, [prefs]);

    // Search form.
    const [query, setQuery] = useState("");
    const [categories, setCategories] = useState<string[]>([]);
    const [location, setLocation] = useState("");
    // The finder picks its sources: the best map source for places, a company
    // database for a search with no place, job boards for hiring companies.
    const available = (id: LeadProvider) => config.providers.some((p) => p.id === id && p.available);
    const canHire = available("jobs");
    const [hiring, setHiring] = useState(false);
    const [country, setCountry] = useState("");
    const icp = useICP();
    const { save: saveICP } = useICPMutations();
    const [area, setArea] = useState<LeadArea | null>(null);
    // The locations to search, each by its own outline.
    const [places, setPlaces] = useState<GeocodeResult[]>([]);
    // The last search's outline; drawn on the map, never searched again on its own.
    const [searched, setSearched] = useState<LeadArea | null>(null);
    const [tool, setTool] = useState<MapTool>("pan");
    const [view, setView] = useState<MapView | null>(null);
    const [fly, setFly] = useState<FlyTarget | null>(null);
    const flyTo = (t: Omit<FlyTarget, "key">) => setFly({ ...t, key: Date.now() });
    const controls = useRef<MapControls | null>(null);

    // What the list and the map show.
    const [searchId, setSearchId] = useState<string | null>(null);
    const [refine, setRefine] = useState<Refine>(EMPTY_REFINE);
    const [text, setText] = useState("");
    const [sort, setSort] = useState<LeadSort>("score");
    const [sideOpen, setSideOpen] = useState(false);
    // One copy of the search panel at a time, so its field ids stay unique.
    const docked = useMediaQuery("(min-width: 80rem)");
    useEffect(() => {
        if (!sideOpen) return;
        const onKey = (e: KeyboardEvent) => {
            // A popover inside the panel takes Escape first.
            if (e.key === "Escape" && !e.defaultPrevented && !document.querySelector("[data-floating]")) setSideOpen(false);
        };
        window.addEventListener("keydown", onKey);
        return () => window.removeEventListener("keydown", onKey);
    }, [sideOpen]);

    // Selection and detail.
    const [selected, setSelected] = useState<Set<string>>(new Set());
    const [allMatching, setAllMatching] = useState(false);
    const [activeId, setActiveId] = useState<string | null>(null);
    const hover = useMemo(() => createHoverStore(), []);
    const [dialog, setDialog] = useState<{ kind: "contacts" | "export" | "supabase"; selection: LeadSelection; count: number } | null>(null);
    const lastClicked = useRef<string | null>(null);

    const searches = useLeadSearches();
    const currentSearch = searches.data?.find((s) => s.id === searchId) ?? null;

    // Typing filters once it pauses, not on every key.
    const [filterText, setFilterText] = useState(text);
    useEffect(() => {
        const t = window.setTimeout(() => setFilterText(text), 250);
        return () => window.clearTimeout(t);
    }, [text]);
    const viewBounds = view?.bounds;
    const roundedBounds = useMemo(() => {
        if (!refine.inView || !viewBounds) return undefined;
        // Rounded outward, so a deep zoom never collapses the box to zero width.
        const down = (n: number) => Math.floor(n * 1000) / 1000;
        const up = (n: number) => Math.ceil(n * 1000) / 1000;
        return { south: down(viewBounds.south), west: down(viewBounds.west), north: up(viewBounds.north), east: up(viewBounds.east) };
    }, [refine.inView, viewBounds]);

    const filter = useMemo(() => {
        const f = refineFilter(refine);
        if (searchId) f.search_id = searchId;
        if (filterText.trim()) f.q = filterText.trim();
        if (roundedBounds) f.bounds = roundedBounds;
        return f;
    }, [refine, searchId, filterText, roundedBounds]);

    const runs = useLeadEnrichments();
    const runList = useMemo(() => runs.data ?? [], [runs.data]);
    const list = useLeadsList(filter, sort, runList.some(runActive));
    // Leads a search just found, waiting for the table so its top rows are the ones enriched.
    const [autoSample, setAutoSample] = useState<Set<string> | null>(null);
    const points = useLeadPoints(filter, prefs.mode !== "list");
    const facets = useLeadFacets(searchId ? { search_id: searchId } : {});
    const leads = useMemo(() => list.data?.pages.flatMap((p) => p.data) ?? [], [list.data]);
    const total = list.data?.pages[0]?.pagination.total ?? 0;
    const hiddenOutsideICP = useOutsideICPHidden(filter, sort, total, runList.some(runActive));

    // A new filter starts a new selection.
    useEffect(() => {
        setSelected(new Set());
        setAllMatching(false);
    }, [filter]);

    const search = useSearchLeads();
    const enrich = useEnrichLeads();
    const updateMany = useUpdateLeads();
    const remove = useDeleteLeads();

    const categoryLabels = categories.map((id) => config.categories.find((c) => c.id === id)?.label).filter(Boolean) as string[];
    const lookingFor = query.trim() || categoryLabels.join(", ") || "businesses";
    // The source the waterfall is on, shown while it runs.
    const [step, setStep] = useState<string | null>(null);
    const searchingLabel = search.isPending || step ? (step ?? `Searching for ${lookingFor.toLowerCase()}…`) : null;
    const mapProvider: LeadProvider = config.default_provider;
    // Without a place, a waterfall: the company database, the map country by country, Wikidata, the registers, then the web.
    const placelessProviders: LeadProvider[] = (["directory", "osm", "wikidata", "gleif", "searxng"] as LeadProvider[]).filter(
        (p) => available(p) && (p !== "osm" || !!country),
    );
    const shownArea = area ?? searched;
    const mapOn = prefs.mode !== "list";
    // A drawn area wins; then the chosen locations; then, with the map open, what it shows.
    const searchAreas: { label: string; area: LeadArea }[] = area
        ? [{ label: location.trim(), area }]
        : places.length
          ? places.map((p) => ({ label: p.label, area: placeArea(p) }))
          : mapOn && view
            ? [{ label: location.trim(), area: { kind: "bbox", bounds: view.bounds } }]
            : [];
    const usesJobs = hiring && canHire;
    // A named place (a state or province) is searched by its boundary; only a drawn area or the map view can be too large.
    const oversized =
        !usesJobs && mapProvider === "osm" && !places.length ? searchAreas.find((a) => areaKm2(a.area.bounds) > OSM_MAX_KM2) : undefined;
    // A typed place nobody picked from the list is looked up when the search runs.
    const typedPlace = !searchAreas.length && location.trim().length >= 2;
    const placeless = !searchAreas.length && !typedPlace;
    const blocked: { field: SearchField; reason: string } | null = !query.trim() && !categories.length
        ? { field: "type", reason: usesJobs ? "Type a job title they hire for." : "Pick a type of company or type what to look for." }
        : oversized
          ? { field: "location", reason: `${oversized.label || "This area"} is too large to search at once (2,500 km²). Add its cities or towns instead.` }
          : placeless && !usesJobs && !placelessProviders.length
            ? { field: "location", reason: "Add a city, town or region to search." }
            : null;
    const blockedReason = blocked?.reason ?? null;
    // What pressing search will do, in one line under the button.
    const countryName = config.countries?.find((c) => c.code === country)?.name;
    const where = area
        ? "the drawn area"
        : places.length
          ? places.map((p) => p.label.split(",")[0]).join(", ")
          : typedPlace
            ? location.trim()
            : mapOn && view && !placelessProviders.length
              ? "the map view"
              : (countryName ?? "every country");
    const searchSummary = [
        usesJobs ? `hiring ${query.trim() || "anyone"}` : query.trim() || categoryLabels.join(", "),
        where && `in ${where}`,
        prefs.autoFind !== false && "then enrich the first 10",
    ]
        .filter(Boolean)
        .join(" · ");
    // The field a pressed search pointed at; cleared once it is filled in.
    const [nudge, setNudge] = useState<SearchField | null>(null);
    useEffect(() => {
        if (nudge && blocked?.field !== nudge) setNudge(null);
    }, [nudge, blocked?.field]);

    const runSearch = async () => {
        if (search.isPending || step) return;
        if (blocked) {
            setNudge(blocked.field);
            setSideOpen(true);
            // The slide-over mounts on the next frame; reach for the field after it.
            window.setTimeout(() => {
                const el = document.getElementById(blocked.field === "type" ? "lead-search-type" : blocked.field === "location" ? "lead-search-location" : "");
                el?.scrollIntoView({ block: "center", behavior: "smooth" });
                el?.focus({ preventScroll: true });
            }, 60);
            return;
        }
        setSideOpen(false);
        let targets: { label: string; area?: LeadArea }[] = placeless && placelessProviders.length ? [] : searchAreas;
        if (!targets.length && typedPlace) {
            try {
                const [hit] = await geocodeLocation(location.trim(), view?.center);
                if (!hit) {
                    toast.error(`No place called "${location.trim()}" was found. Pick one from the list.`);
                    setNudge("location");
                    return;
                }
                onPlace(hit);
                targets = [{ label: hit.label, area: placeArea(hit) }];
            } catch (e) {
                toast.error(buildError(e as AppError));
                return;
            }
        }
        // Each place with its source; no place searches companies anywhere, or in one country.
        const placeRuns: { provider: LeadProvider; label: string; area?: LeadArea; country?: string }[] = usesJobs
            ? targets.length
                ? targets.map((t) => ({ provider: "jobs" as LeadProvider, label: t.label, area: t.area }))
                : [{ provider: "jobs", label: "", country }]
            : targets.length
              ? targets.map((t) => ({ provider: mapProvider, label: t.label, area: t.area }))
              : placelessProviders.map((p) => ({ provider: p, label: "", country }));
        // Each kind of company is its own search of every place; the job board takes no category.
        const kinds = usesJobs || !categories.length ? [""] : categories;
        const runs = kinds.flatMap((category) => placeRuns.map((r) => ({ ...r, category })));
        const found: string[] = [];
        let charged = 0;
        let lastId: string | null = null;
        let firstError = "";
        const friendly: Partial<Record<LeadProvider, string>> = {
            directory: "the company database",
            osm: "OpenStreetMap",
            wikidata: "Wikidata",
            gleif: "the company registers",
            npi: "the NPI registry",
            searxng: "the web",
            jobs: "job boards",
        };
        const sourceName = (p: LeadProvider) => friendly[p] ?? config.providers.find((x) => x.id === p)?.name ?? "the next source";
        const unreachable: string[] = [];
        const waterfallStart = Date.now();
        const failedPlaces: (typeof runs)[number][] = [];
        // One source, paged until it finds something or has nothing left; a failure moves on to the next.
        // Found per kind, so the first kind filling the waterfall does not end the next one's.
        const foundFor = new Map<string, number>();
        const searchIds = new Set<string>();
        // "all" pages one source to its end (or WEB_PASS_MS), whatever the others found.
        const runSource = async (target: (typeof runs)[number], untilFound: boolean | "all"): Promise<number> => {
            let searchId: string | null = null;
            let fromHere = 0;
            const startedAt = Date.now();
            for (let page = 0; page < WATERFALL_PAGES; page++) {
                if (untilFound === "all" && page > 0 && Date.now() - startedAt > WEB_PASS_MS) return fromHere;
                if (untilFound === true && page > 0 && (Date.now() - startedAt > WATERFALL_SOURCE_MS || Date.now() - waterfallStart > WATERFALL_TOTAL_MS * kinds.length)) return fromHere;
                try {
                    const res = await search.mutateAsync(
                        searchId
                            ? { search_id: searchId, language: navigator.language.slice(0, 2) }
                            : {
                                  provider: target.provider,
                                  query: query.trim(),
                                  category: target.category,
                                  location_label: target.label,
                                  area: target.area,
                                  country: target.country || undefined,
                                  language: navigator.language.slice(0, 2),
                              },
                    );
                    searchId = lastId = res.search.id;
                    searchIds.add(res.search.id);
                    charged += res.charged_usd;
                    found.push(...res.leads.map((l) => l.id));
                    fromHere += res.leads.length;
                    foundFor.set(target.category, (foundFor.get(target.category) ?? 0) + res.leads.length);
                    if (runs.length === 1 && target.area) setSearched(res.search.area);
                    if (!untilFound || !res.search.has_more) return fromHere;
                    if (untilFound === true && (foundFor.get(target.category) ?? 0) >= WATERFALL_TARGET) return fromHere;
                } catch (e) {
                    // A registry that does not cover this place or kind has nothing to add.
                    if ((e as AppError).code === "lead_search_outside_source") return fromHere;
                    // A place the map source could not search is retried on the web below.
                    if (!untilFound && target.label && target.provider !== "searxng" && available("searxng")) failedPlaces.push(target);
                    // One source of several failing is not worth a toast when another answers.
                    else if (!untilFound && (runs.length === 1 || target.label)) toast.error(`${target.label || "Search"}: ${buildError(e as AppError)}`);
                    else firstError ||= buildError(e as AppError);
                    if (untilFound) unreachable.push(sourceName(target.provider));
                    return fromHere;
                }
                if (fromHere === 0 && untilFound === true) setStep(`Nothing yet in ${sourceName(target.provider)}; looking further…`);
            }
            return fromHere;
        };
        const waterfall = !targets.length && !usesJobs;
        try {
            if (waterfall || usesJobs) {
                for (const target of runs) {
                    if (waterfall) {
                        const got = foundFor.get(target.category) ?? 0;
                        if (got >= WATERFALL_TARGET || (got > 0 && Date.now() - waterfallStart > WATERFALL_TOTAL_MS * kinds.length)) continue;
                        setStep(`Searching ${sourceName(target.provider)}…`);
                    }
                    await runSource(target, waterfall);
                }
            } else {
                // Each place reads the map, the NPI registry (US health practices) and the web side by side;
                // a web result joins the map or registry lead for the same business whichever lands first.
                // Every place is searched at once, so two cities take as long as the slower one.
                const web = mapProvider !== "searxng" && available("searxng");
                const hasRegistry = (t: (typeof runs)[number]) => available("npi") && !!config.categories.find((c) => c.id === t.category)?.registry;
                const placeNames = [...new Set(runs.map((t) => t.label.split(",")[0] || "this area"))];
                const placeList = placeNames.length > 1 ? `${placeNames.slice(0, -1).join(", ")} and ${placeNames[placeNames.length - 1]}` : placeNames[0];
                setStep(
                    `Searching ${[sourceName(mapProvider), runs.some(hasRegistry) && "the NPI registry", web && "the web"].filter(Boolean).join(", ").replace(/, ([^,]*)$/, " and $1")} for ${lookingFor.toLowerCase()} in ${placeList}…`,
                );
                await Promise.all(
                    runs.map(async (target) => {
                        const [, , fromWeb] = await Promise.all([
                            runSource(target, false),
                            hasRegistry(target) ? runSource({ ...target, provider: "npi" }, "all") : Promise.resolve(0),
                            web ? runSource({ ...target, provider: "searxng" }, "all") : Promise.resolve(0),
                        ]);
                        // The map could not search this place and the web found nothing either.
                        if (failedPlaces.includes(target) && fromWeb === 0) toast.error(`${target.label}: nothing could be searched there right now. Try again in a minute.`);
                    }),
                );
            }
        } finally {
            setStep(null);
        }
        if (!lastId) {
            if (firstError) toast.error(firstError);
            return;
        }
        // One place opens that search; several show every lead, newest first.
        if (searchIds.size === 1) setSearchId(lastId);
        else {
            setSearchId(null);
            setSort("recent");
        }
        setSideOpen(false);
        const cost = charged > 0 ? ` · ${fmtUsdCost(charged)}` : "";
        const where = targets.length > 1 ? ` in ${targets.length} places` : "";
        if (!found.length) {
            toast(unreachable.length ? `Nothing found${where}. Could not reach ${unreachable.join(", ")}; try again in a minute.` : `Nothing found${where}. Try a broader type of company or another place.`);
            return;
        }
        // Like Clay: the first rows are enriched as a sample; the rest wait for a Run.
        const sample = [...new Set(found)].slice(0, AUTO_ENRICH_ROWS);
        const auto = prefs.autoFind !== false;
        toast.success(
            `Found ${found.length.toLocaleString()} business${found.length === 1 ? "" : "es"}${where}${cost}` +
                (auto && found.length > sample.length ? ". Enriching the first ones not yet enriched; run the columns for the rest." : ""),
        );
        // Enriched once the table shows the results, so the sample is the rows on top.
        if (auto) setAutoSample(new Set(found));
    };

    useEffect(() => {
        if (!autoSample || list.isFetching || !list.data) return;
        const rows = list.data.pages.flatMap((p) => p.data).filter((l) => autoSample.has(l.id));
        // The table has not caught up with the search yet; its refetch brings the rows.
        if (!rows.length) return;
        const ids = rows
            .filter((l) => l.enrichment_status === "none")
            .slice(0, AUTO_ENRICH_ROWS)
            .map((l) => l.id);
        setAutoSample(null);
        if (!ids.length) return;
        enrich.mutateAsync({ lead_ids: ids, people: true, verify: true, web_search: prefs.webSearch !== false }).catch((e) => toast.error(buildError(e as AppError)));
    }, [autoSample, list.isFetching, list.data, enrich, prefs.webSearch]);

    const loadMore = async () => {
        if (!currentSearch) return;
        try {
            const res = await search.mutateAsync({ search_id: currentSearch.id, language: navigator.language.slice(0, 2) });
            toast.success(res.found ? `${res.found.toLocaleString()} more found` : "No more results in this area");
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };

    const openSearch = (s: LeadSearch) => {
        setSearchId(s.id);
        setArea(s.area);
        setSearched(null);
        setQuery(s.query);
        setCategories(s.category ? [s.category] : []);
        setLocation(s.location_label);
        setHiring(s.provider === "jobs");
        setCountry(s.country ?? "");
        flyTo({ bounds: s.area.bounds });
        setSideOpen(false);
    };

    // A described list fills the form: type, places or country, hiring, and the
    // profile's company filters and decision makers. Nothing is searched yet.
    const applyPlan = async (plan: LeadSearchPlan) => {
        // Without a job-board source, a hiring plan searches for the kind of company instead.
        setQuery((plan.hiring && !canHire ? plan.company_query || plan.query : plan.query) ?? "");
        setCategories(plan.category ? [plan.category] : []);
        setHiring(!!plan.hiring && canHire);
        setArea(null);
        setSearched(null);
        setLocation("");
        setPlaces([]);
        setCountry(plan.country ?? "");
        for (const name of plan.locations ?? []) {
            try {
                const [hit] = await geocodeLocation(name, view?.center);
                if (hit) onPlace(hit);
            } catch {
                // A place the geocoder cannot find is left for the member to add.
            }
        }
        const profile = icp.data?.profile;
        if (profile) {
            await saveICP.mutateAsync({
                ...profile,
                companies: { ...(plan.companies ?? {}), exclude_unknown: profile.companies?.exclude_unknown },
                decision_makers: plan.decision_makers?.length ? plan.decision_makers : (profile.decision_makers ?? []),
                exclude_titles: plan.exclude_titles?.length ? plan.exclude_titles : (profile.exclude_titles ?? []),
            });
        }
    };

    const clearSearch = () => {
        setSearchId(null);
        setArea(null);
        setSearched(null);
    };

    // Until the flight lands, a search covers where the map is going, not where it was.
    const onPlace = (r: GeocodeResult) => {
        setArea(null);
        setPlaces((cur) => (cur.some((p) => p.label === r.label) ? cur : [...cur, r]));
        setLocation("");
        const bounds = r.bounds;
        if (bounds) {
            setView((v) => ({ center: r.center, zoom: v?.zoom ?? 14, bounds }));
            flyTo({ bounds });
        } else {
            setView((v) => v && { center: r.center, zoom: 14, bounds: boundsAt(v, r.center, 14) });
            flyTo({ center: r.center, zoom: 14 });
        }
    };

    // Selection.
    const selection: LeadSelection = allMatching ? { all: true, filter } : { lead_ids: [...selected] };
    const selectedCount = allMatching ? Math.min(total, 5000) : selected.size;
    const toggle = (id: string, range: boolean) => {
        setAllMatching(false);
        setSelected((cur) => {
            const next = new Set(cur);
            if (range && lastClicked.current) {
                const a = leads.findIndex((l) => l.id === lastClicked.current);
                const b = leads.findIndex((l) => l.id === id);
                if (a >= 0 && b >= 0) {
                    for (const l of leads.slice(Math.min(a, b), Math.max(a, b) + 1)) next.add(l.id);
                    return next;
                }
            }
            if (next.has(id)) next.delete(id);
            else next.add(id);
            return next;
        });
        lastClicked.current = id;
    };
    const clearSelection = () => {
        setSelected(new Set());
        setAllMatching(false);
    };
    const onLasso = (poly: LatLng[]) => {
        const inside = (points.data?.data ?? []).filter((p) => inPolygon(poly, { lat: p.latitude, lng: p.longitude })).map((p) => p.id);
        setAllMatching(false);
        setSelected((cur) => new Set([...cur, ...inside]));
        toast(inside.length ? `Selected ${inside.length} lead${inside.length === 1 ? "" : "s"} in the shape` : "No leads inside that shape");
    };

    const webSearch = prefs.webSearch !== false;
    const webSearchChoice = config.web_search.available
        ? { on: webSearch, costUsd: config.web_search.cost_usd, onChange: (on: boolean) => patchPrefs({ webSearch: on }) }
        : undefined;
    const startEnrich = async (sel: LeadSelection) => {
        try {
            const run = await enrich.mutateAsync({ ...sel, verify: true, people: true, web_search: webSearch });
            toast.success(`Reading ${run.total.toLocaleString()} website${run.total === 1 ? "" : "s"} for people and contact details`);
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };
    const setStatus = async (status: LeadStatus) => {
        try {
            const res = await updateMany.mutateAsync({ ...selection, status });
            toast.success(`${res.updated.toLocaleString()} updated`);
            clearSelection();
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };
    const addTag = async (tag: string) => {
        try {
            await updateMany.mutateAsync({ ...selection, add_tags: [tag] });
            toast.success(`Tagged ${selectedCount.toLocaleString()} with ${tag}`);
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };
    const deleteSelected = () =>
        confirm?.show(
            `Delete ${selectedCount.toLocaleString()} lead${selectedCount === 1 ? "" : "s"}? Contacts already made from them stay.`,
            async () => {
                try {
                    await remove.mutateAsync(selection);
                    clearSelection();
                    setActiveId(null);
                } catch (e) {
                    toast.error(buildError(e as AppError));
                }
            },
        );

    const pickPoint = (id: string, additive: boolean) => {
        if (additive) return toggle(id, false);
        setActiveId(id);
    };

    const styleUrl = useMemo(() => {
        const dark = prefs.style === "dark" || (prefs.style === "auto" && resolvedTheme === "dark");
        if (prefs.style === "streets" && config.map.style_light.includes("tiles.openfreemap.org/styles/positron")) {
            return config.map.style_light.replace("/positron", "/liberty");
        }
        return dark ? config.map.style_dark : config.map.style_light;
    }, [prefs.style, resolvedTheme, config.map]);
    const darkMap = prefs.style === "dark" || (prefs.style === "auto" && resolvedTheme === "dark");
    const highlight = selected;

    const showMap = prefs.mode !== "list";
    const showList = prefs.mode !== "map";

    // One column, no switching: the search form, then every past search under it.
    const sidebar = (
        <div className="flex h-full flex-col">
            <div className="xl:hidden shrink-0 h-11 px-3 flex items-center border-b border-slate-200">
                <span className="text-[13px] font-semibold text-slate-900">Find businesses</span>
                <button
                    type="button"
                    aria-label="Close panel"
                    onClick={() => setSideOpen(false)}
                    className="ml-auto size-7 rounded-md text-slate-500 hover:bg-slate-100 inline-flex items-center justify-center"
                >
                    <XIcon className="size-3.5" />
                </button>
            </div>
            <div className="flex-1 min-h-0 overflow-y-auto">
                <motion.section
                    initial={{ opacity: 0, y: 6 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
                    className="px-3 pt-3 pb-4"
                >
                        <SearchPanel
                            config={config}
                            query={query}
                            onQuery={setQuery}
                            categories={categories}
                            onCategories={setCategories}
                            location={location}
                            onLocation={setLocation}
                            onPlace={onPlace}
                            near={view && view.zoom >= 9 ? view.center : null}
                            countries={config.countries}
                            country={country}
                            onCountry={setCountry}
                            hiring={usesJobs}
                            onHiring={canHire ? setHiring : undefined}
                            onLinkedIn={onLinkedIn ? () => onLinkedIn() : undefined}
                            area={area}
                            onClearArea={() => {
                                setArea(null);
                                setSearched(null);
                            }}
                            onTool={(t) => {
                                setTool(t);
                                setSideOpen(false);
                            }}
                            searching={search.isPending || !!step}
                            onSearch={runSearch}
                            blockedReason={blockedReason}
                            places={places}
                            onRemovePlace={(label) => setPlaces((cur) => cur.filter((p) => p.label !== label))}
                            mapShown={mapOn}
                            nudge={nudge}
                            actionPinned
                            ai={<AISearchBox onApply={applyPlan} ready={icp.data?.ai_ready !== false} />}
                            targets={
                                <>
                                    <StepHeading n={3} title="Narrow it down" hint="Optional" />
                                    <CompanyFilters />
                                    <TargetPanel autoFind={prefs.autoFind !== false} onAutoFind={(on) => patchPrefs({ autoFind: on })} />
                                </>
                            }
                        />
                </motion.section>
                <motion.section
                    initial={{ opacity: 0, y: 6 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ duration: 0.24, delay: 0.06, ease: [0.22, 1, 0.36, 1] }}
                    className="border-t border-slate-100 px-3 pt-3 pb-4"
                >
                    <SavedSearches
                        config={config}
                        activeId={searchId}
                        onOpen={(s) => {
                            openSearch(s);
                            setSideOpen(false);
                        }}
                        onDelete={(id) => id === searchId && clearSearch()}
                    />
                </motion.section>
            </div>
            <div className="shrink-0 border-t border-slate-200 bg-white px-3 pt-2.5 pb-2">
                <SearchAction
                    searching={search.isPending || !!step}
                    onSearch={runSearch}
                    blockedReason={nudge ? null : blockedReason}
                    area={!!area}
                    places={places.length || (typedPlace ? 1 : 0)}
                    mapShown={mapOn && !(placeless && (placelessProviders.length > 0 || usesJobs))}
                    summary={searchSummary}
                />
            </div>
        </div>
    );

    return (
        <div className="relative flex h-full flex-col bg-white">
            <header className="shrink-0 h-12 px-3 md:px-4 flex items-center gap-2 border-b border-slate-200">
                <button
                    type="button"
                    aria-label="Find businesses"
                    aria-expanded={sideOpen}
                    onClick={() => setSideOpen((o) => !o)}
                    className={cn(
                        "xl:hidden h-7 px-2 rounded-md border inline-flex items-center gap-1.5 text-[12px] font-medium",
                        sideOpen ? "border-sky-300 bg-sky-50 text-sky-700" : "border-slate-200 text-slate-700 hover:bg-slate-50",
                    )}
                >
                    <SearchIcon className="size-3.5" />
                    <span className="sm:hidden">Find</span>
                    <span className="hidden sm:inline">Find businesses</span>
                </button>
                <MapPinnedIcon className="hidden xl:block size-4 text-sky-600" />
                <h1 className="hidden sm:block whitespace-nowrap text-[13.5px] font-semibold text-slate-900">Lead finder</h1>
                <div className="hidden sm:block h-4 w-px bg-slate-200" />
                {currentSearch ? (
                    <span className="min-w-0 inline-flex h-6 items-center gap-1 rounded-md bg-sky-50 pl-2 pr-1 text-[12px] text-sky-800">
                        <span className="truncate max-w-[110px] sm:max-w-[220px]">{currentSearch.name}</span>
                        <button
                            type="button"
                            aria-label="Show every lead"
                            title="Show every lead"
                            onClick={clearSearch}
                            className="size-4 rounded hover:bg-sky-100 inline-flex items-center justify-center"
                        >
                            <XIcon className="size-3" />
                        </button>
                    </span>
                ) : (
                    <span className="whitespace-nowrap text-[12px] text-slate-500">All leads</span>
                )}
                {currentSearch?.has_more && (
                    <button
                        type="button"
                        onClick={loadMore}
                        disabled={search.isPending}
                        className="hidden sm:inline-flex h-6 items-center gap-1 rounded-md border border-slate-200 px-2 text-[11.5px] text-slate-600 hover:text-slate-900 disabled:opacity-50"
                    >
                        {search.isPending ? <Loader2Icon className="size-3 animate-spin" /> : <PlusIcon className="size-3" />}
                        Load more
                    </button>
                )}
                <div className="ml-auto flex items-center gap-1.5">
                    <ImportListDialog onImported={openSearch} />
                    <CompliancePanel />
                </div>
                <div className="inline-flex rounded-md border border-slate-200 p-0.5">
                    {(
                        [
                            ["map", "Map", MapIcon],
                            ["split", "Split", Columns2Icon],
                            ["list", "List", ListIcon],
                        ] as const
                    ).map(([key, label, Icon]) => (
                        <button
                            key={key}
                            type="button"
                            aria-label={label}
                            aria-pressed={prefs.mode === key}
                            onClick={() => patchPrefs({ mode: key, mapChosen: key !== "list" })}
                            className={cn(
                                "relative h-6 px-2 rounded inline-flex items-center gap-1 text-[11.5px] transition-colors duration-150",
                                prefs.mode === key ? "text-slate-900 font-medium" : "text-slate-500 hover:text-slate-900",
                            )}
                        >
                            {prefs.mode === key && (
                                <motion.span
                                    layoutId="lead-view-pill"
                                    transition={{ type: "spring", stiffness: 600, damping: 40 }}
                                    className="absolute inset-0 rounded bg-slate-100"
                                />
                            )}
                            <Icon className="relative size-3.5" />
                            <span className="relative hidden lg:inline">{label}</span>
                        </button>
                    ))}
                </div>
            </header>

            <div className="relative flex flex-1 min-h-0">
                {docked && <aside className="flex w-[316px] shrink-0 flex-col border-r border-slate-200 bg-white">{sidebar}</aside>}
                {/* Narrower screens slide the search over the results instead of squeezing them. */}
                <AnimatePresence>
                    {sideOpen && !docked && (
                        <motion.div
                            key="scrim"
                            initial={{ opacity: 0 }}
                            animate={{ opacity: 1 }}
                            exit={{ opacity: 0 }}
                            transition={{ duration: 0.18 }}
                            onMouseDown={() => setSideOpen(false)}
                            className="xl:hidden absolute inset-0 z-30 bg-slate-900/25"
                        />
                    )}
                    {sideOpen && !docked && (
                        <motion.div
                            key="panel"
                            initial={{ x: -24, opacity: 0 }}
                            animate={{ x: 0, opacity: 1 }}
                            exit={{ x: -24, opacity: 0 }}
                            transition={{ duration: 0.2, ease: [0.22, 1, 0.36, 1] }}
                            className="xl:hidden absolute inset-y-0 left-0 z-30 w-full sm:w-[380px] bg-white shadow-[12px_0_32px_-16px_rgba(15,23,42,0.35)] sm:border-r sm:border-slate-200"
                        >
                            {sidebar}
                        </motion.div>
                    )}
                </AnimatePresence>

                <div className="relative flex min-w-0 flex-1 flex-col">
                    <LeadFilterBar text={text} onText={setText} value={refine} onChange={setRefine} facets={facets.data} />
                    {!showList && <EnrichmentProgress runs={runList} searching={searchingLabel} />}
                    {showMap && (
                        <motion.div
                            initial={{ opacity: 0 }}
                            animate={{ opacity: 1 }}
                            transition={{ duration: 0.22, ease: "easeOut" }}
                            className={cn("relative min-h-0", showList ? "h-[48%] lg:h-[56%] border-b border-slate-200" : "flex-1")}
                        >
                            <Suspense fallback={null}>
                                <LeadMap
                                    styleUrl={styleUrl}
                                    dark={darkMap}
                                    themed={prefs.style !== "streets"}
                                    controls={controls}
                                    points={points.data?.data ?? []}
                                    selected={highlight}
                                    hover={hover}
                                    activeId={activeId}
                                    colorBy={prefs.colorBy}
                                    layer={prefs.layer}
                                    area={shownArea}
                                    tool={tool}
                                    tilt={prefs.tilt}
                                    initialView={prefs.view}
                                    fly={fly}
                                    onToolDone={() => setTool("pan")}
                                    onArea={setArea}
                                    onLasso={onLasso}
                                    onPick={pickPoint}
                                    onView={(v) => {
                                        setView(v);
                                        patchPrefs({ view: { center: v.center, zoom: v.zoom } });
                                    }}
                                />
                            </Suspense>
                            <MapToolbar tool={tool} onTool={setTool} />
                            <MapControlsBar
                                prefs={prefs}
                                onPrefs={patchPrefs}
                                onZoom={(d) => controls.current?.zoomBy(d)}
                                onFit={() => {
                                    const pts = points.data?.data ?? [];
                                    if (pts.length) flyTo({ bounds: boundsOf(pts.map((p) => ({ lat: p.latitude, lng: p.longitude }))) });
                                    else if (shownArea) flyTo({ bounds: shownArea.bounds });
                                }}
                            />
                            {tool !== "pan" && <ToolHint tool={tool} onCancel={() => setTool("pan")} />}
                            {tool === "pan" && !blockedReason && (
                                <div className="absolute left-1/2 top-3 z-10 -translate-x-1/2">
                                    <button
                                        type="button"
                                        onClick={runSearch}
                                        disabled={search.isPending}
                                        className="h-8 px-3.5 rounded-full bg-white/95 border border-slate-200 text-[12px] font-medium text-slate-800 shadow-[0_6px_18px_-8px_rgba(15,23,42,0.35)] backdrop-blur inline-flex items-center gap-1.5 hover:text-sky-700 disabled:opacity-60"
                                    >
                                        {search.isPending ? <Loader2Icon className="size-3.5 animate-spin text-sky-600" /> : <RotateCw className="size-3.5 text-sky-600" />}
                                        {area ? "Search this area" : "Search this view"}
                                    </button>
                                </div>
                            )}
                            <Legend colorBy={prefs.colorBy} layer={prefs.layer} count={points.data?.data.length ?? 0} truncated={!!points.data?.truncated} />
                            <AnimatePresence>
                                {points.isFetching && (
                                    <motion.div
                                        key="updating"
                                        initial={{ opacity: 0, y: 4 }}
                                        animate={{ opacity: 1, y: 0 }}
                                        exit={{ opacity: 0, y: 4 }}
                                        transition={{ duration: 0.16 }}
                                        className="absolute left-3 bottom-12 z-10 inline-flex items-center gap-1.5 rounded-full bg-white/90 px-2 py-1 text-[11px] text-slate-500 shadow-sm backdrop-blur"
                                    >
                                        <Loader2Icon className="size-3 animate-spin" />
                                        Updating pins
                                    </motion.div>
                                )}
                            </AnimatePresence>
                            {!searchId && (points.data?.data.length ?? 0) === 0 && !points.isPending && <EmptyHint />}
                        </motion.div>
                    )}
                    {showList && (
                        <motion.div
                            initial={{ opacity: 0, y: 6 }}
                            animate={{ opacity: 1, y: 0 }}
                            transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
                            className="relative min-h-0 flex-1"
                        >
                            <LeadGrid
                                config={config}
                                webSearch={webSearch}
                                onWebSearchChange={config.web_search.available ? (on) => patchPrefs({ webSearch: on }) : undefined}
                                selection={selection}
                                selectedCount={selectedCount}
                                leads={leads}
                                total={total}
                                hiddenOutsideICP={hiddenOutsideICP ?? 0}
                                onShowOutsideICP={() => setRefine((r) => ({ ...r, hideOutsideICP: false }))}
                                loading={list.isPending || (list.isError && list.isFetching && !leads.length)}
                                error={list.isError && !leads.length ? buildError(list.error as unknown as AppError) : null}
                                onRetry={() => list.refetch()}
                                hasMore={!!list.hasNextPage}
                                loadingMore={list.isFetchingNextPage}
                                onMore={() => list.fetchNextPage()}
                                sort={sort}
                                onSort={setSort}
                                selected={selected}
                                allMatching={allMatching}
                                onToggle={toggle}
                                onTogglePage={(on) => {
                                    setAllMatching(false);
                                    setSelected(on ? new Set(leads.map((l) => l.id)) : new Set());
                                }}
                                onSelectAllMatching={() => setAllMatching(true)}
                                activeId={activeId}
                                onOpen={(id) => {
                                    setActiveId(id);
                                    const l = leads.find((x) => x.id === id);
                                    if (l && showMap) flyTo({ center: { lat: l.latitude, lng: l.longitude }, zoom: 15 });
                                }}
                                onHover={hover.set}
                                banner={<EnrichmentProgress runs={runList} searching={searchingLabel} />}
                            />
                        </motion.div>
                    )}
                    <LeadDrawer
                        id={activeId}
                        config={config}
                        webSearch={webSearchChoice}
                        onClose={() => setActiveId(null)}
                        onAddToContacts={(id) => setDialog({ kind: "contacts", selection: { lead_ids: [id] }, count: 1 })}
                        onFindOnLinkedIn={onLinkedIn ? (company) => onLinkedIn(company) : undefined}
                    />
                </div>
            </div>

            <LeadSelectionBar
                count={selectedCount}
                enrichCost={config.enrich_cost_usd}
                enriching={enrich.isPending}
                webSearch={webSearchChoice}
                onEnrich={() => startEnrich(selection)}
                onAddToContacts={() => setDialog({ kind: "contacts", selection, count: selectedCount })}
                onExport={() => setDialog({ kind: "export", selection, count: selectedCount })}
                onPushSupabase={() => setDialog({ kind: "supabase", selection, count: selectedCount })}
                onStatus={setStatus}
                onTag={addTag}
                onDelete={deleteSelected}
                onClear={clearSelection}
            />
            <AddToContactsDialog
                open={dialog?.kind === "contacts"}
                onClose={() => setDialog(null)}
                selection={dialog?.selection ?? {}}
                count={dialog?.count ?? 0}
                suggestedSegment={currentSearch?.name}
            />
            <ExportDialog open={dialog?.kind === "export"} onClose={() => setDialog(null)} selection={dialog?.selection ?? {}} count={dialog?.count ?? 0} config={config} />
            <PushSupabaseDialog open={dialog?.kind === "supabase"} onClose={() => setDialog(null)} selection={dialog?.selection ?? {}} count={dialog?.count ?? 0} />
        </div>
    );
}

const TOOLS: { id: MapTool; label: string; icon: React.ReactNode }[] = [
    { id: "pan", label: "Move the map", icon: <HandIcon className="size-3.5" /> },
    { id: "rect", label: "Draw a rectangle to search", icon: <SquareIcon className="size-3.5" /> },
    { id: "circle", label: "Draw a circle to search", icon: <CircleIcon className="size-3.5" /> },
    { id: "polygon", label: "Draw a shape to search", icon: <PentagonIcon className="size-3.5" /> },
    { id: "lasso", label: "Lasso leads to select them", icon: <LassoIcon className="size-3.5" /> },
];

function MapToolbar({ tool, onTool }: { tool: MapTool; onTool: (t: MapTool) => void }) {
    return (
        <div className="absolute left-3 top-3 z-10 flex flex-col gap-0.5 rounded-lg border border-slate-200 bg-white/95 p-0.5 shadow-[0_6px_18px_-8px_rgba(15,23,42,0.3)] backdrop-blur">
            {TOOLS.map((t) => (
                <button
                    key={t.id}
                    type="button"
                    title={t.label}
                    aria-label={t.label}
                    aria-pressed={tool === t.id}
                    onClick={() => onTool(t.id)}
                    className={cn("size-7 rounded-md inline-flex items-center justify-center transition-colors", tool === t.id ? "bg-sky-600 text-white" : "text-slate-600 hover:bg-slate-100 hover:text-slate-900")}
                >
                    {t.icon}
                </button>
            ))}
        </div>
    );
}

const HINTS: Record<Exclude<MapTool, "pan">, string> = {
    rect: "Drag to draw a rectangle",
    circle: "Drag from the center outwards",
    polygon: "Click to add corners; double-click or Enter to finish",
    lasso: "Drag around the leads you want to select",
};

function ToolHint({ tool, onCancel }: { tool: Exclude<MapTool, "pan">; onCancel: () => void }) {
    return (
        <div className="absolute left-1/2 top-3 z-10 -translate-x-1/2 inline-flex items-center gap-2 rounded-full bg-slate-900/90 py-1 pl-3 pr-1 text-[12px] text-white shadow-lg">
            {HINTS[tool]}
            <button type="button" onClick={onCancel} className="h-6 rounded-full bg-white/15 px-2 text-[11.5px] hover:bg-white/25">
                Esc
            </button>
        </div>
    );
}

function MapControlsBar({ prefs, onPrefs, onZoom, onFit }: { prefs: Prefs; onPrefs: (p: Partial<Prefs>) => void; onZoom: (d: number) => void; onFit: () => void }) {
    const btn = "size-7 rounded-md inline-flex items-center justify-center text-slate-600 hover:bg-slate-100 hover:text-slate-900";
    const check = (on: boolean) => (on ? <CheckIcon className="size-3.5 text-sky-600" /> : undefined);
    return (
        <div className="absolute right-3 top-3 z-10 flex flex-col gap-1.5">
            <div className="flex flex-col gap-0.5 rounded-lg border border-slate-200 bg-white/95 p-0.5 shadow-[0_6px_18px_-8px_rgba(15,23,42,0.3)] backdrop-blur">
                <PopoverMenu align="end">
                    <PopoverMenuTrigger asChild>
                        <button type="button" title="Map layers" aria-label="Map layers" className={btn}>
                            <LayersIcon className="size-3.5" />
                        </button>
                    </PopoverMenuTrigger>
                    <PopoverMenuContent minWidth={220}>
                        <PopoverMenuLabel>Show leads as</PopoverMenuLabel>
                        <PopoverMenuItem onSelect={() => onPrefs({ layer: "pins" })} trailing={check(prefs.layer === "pins")}>
                            Pins
                        </PopoverMenuItem>
                        <PopoverMenuItem onSelect={() => onPrefs({ layer: "heat" })} trailing={check(prefs.layer === "heat")}>
                            Heatmap
                        </PopoverMenuItem>
                        <PopoverMenuSeparator />
                        <PopoverMenuLabel>Color pins by</PopoverMenuLabel>
                        {(
                            [
                                ["reach", "Reachability"],
                                ["status", "Status"],
                                ["score", "Score"],
                                ["rating", "Rating"],
                            ] as const
                        ).map(([id, label]) => (
                            <PopoverMenuItem key={id} onSelect={() => onPrefs({ colorBy: id })} trailing={check(prefs.colorBy === id)}>
                                {label}
                            </PopoverMenuItem>
                        ))}
                        <PopoverMenuSeparator />
                        <PopoverMenuLabel>Map style</PopoverMenuLabel>
                        {(
                            [
                                ["auto", "Match the dashboard"],
                                ["light", "Light"],
                                ["dark", "Dark"],
                                ["streets", "Streets"],
                            ] as const
                        ).map(([id, label]) => (
                            <PopoverMenuItem key={id} onSelect={() => onPrefs({ style: id })} trailing={check(prefs.style === id)}>
                                {label}
                            </PopoverMenuItem>
                        ))}
                    </PopoverMenuContent>
                </PopoverMenu>
                <button type="button" title={prefs.tilt ? "Flat view" : "Tilted 3D view"} aria-label="Toggle tilted view" aria-pressed={prefs.tilt} onClick={() => onPrefs({ tilt: !prefs.tilt })} className={cn(btn, prefs.tilt && "text-sky-700 bg-sky-50")}>
                    <BoxIcon className="size-3.5" />
                </button>
                <button type="button" title="Fit to the leads" aria-label="Fit to the leads" onClick={onFit} className={btn}>
                    <FocusIcon className="size-3.5" />
                </button>
            </div>
            <div className="flex flex-col gap-0.5 rounded-lg border border-slate-200 bg-white/95 p-0.5 shadow-[0_6px_18px_-8px_rgba(15,23,42,0.3)] backdrop-blur">
                <button type="button" aria-label="Zoom in" onClick={() => onZoom(1)} className={btn}>
                    <PlusIcon className="size-3.5" />
                </button>
                <button type="button" aria-label="Zoom out" onClick={() => onZoom(-1)} className={btn}>
                    <MinusIcon className="size-3.5" />
                </button>
            </div>
        </div>
    );
}

function Legend({ colorBy, layer, count, truncated }: { colorBy: ColorBy; layer: MapLayerMode; count: number; truncated: boolean }) {
    return (
        <div className="absolute left-3 bottom-3 z-10 flex flex-wrap items-center gap-x-2.5 gap-y-1 rounded-lg border border-slate-200 bg-white/95 px-2.5 py-1.5 text-[11px] text-slate-600 shadow-sm backdrop-blur max-w-[calc(100%-300px)] min-w-[180px]">
            <span className="font-medium tabular-nums text-slate-900">
                {count.toLocaleString()}
                {truncated ? "+" : ""} on map
            </span>
            {layer === "pins" &&
                LEGEND[colorBy].map((l) => (
                    <span key={l.label} className="inline-flex items-center gap-1">
                        <span className="size-2 rounded-full" style={{ background: l.color }} />
                        {l.label}
                    </span>
                ))}
            {layer === "heat" && <span>Brighter where leads are denser and better</span>}
        </div>
    );
}

function EmptyHint() {
    const steps = [
        ["Say what you want", "Describe your leads in a sentence, or pick a kind of company in Find businesses."],
        ["Say where", "A city, a whole country, an area you draw, or nowhere to search everywhere. Then press Find leads."],
        ["Get the details", "The first 10 are enriched for you: website, phone, people and checked emails. Press Run on a column for the rest."],
        ["Use them", "Select rows to add them to contacts or a campaign, or export them."],
    ];
    return (
        <div className="pointer-events-none absolute inset-0 z-[5] flex items-center justify-center p-6">
            <div className="max-w-[380px] rounded-xl border border-slate-200 bg-white/95 px-5 py-4 shadow-[0_16px_40px_-20px_rgba(15,23,42,0.4)] backdrop-blur">
                <div className="flex items-center gap-2">
                    <MapPinnedIcon className="size-5 text-sky-600" />
                    <p className="text-[13px] font-semibold text-slate-900">How the lead finder works</p>
                </div>
                <ol className="mt-3 space-y-2.5">
                    {steps.map(([title, detail], i) => (
                        <li key={title} className="flex gap-2.5">
                            <span className="mt-px size-5 shrink-0 rounded-full bg-sky-50 text-sky-700 text-[11px] font-semibold inline-flex items-center justify-center tabular-nums">{i + 1}</span>
                            <span>
                                <span className="block text-[12.5px] font-medium text-slate-900">{title}</span>
                                <span className="block text-[12px] leading-snug text-slate-500">{detail}</span>
                            </span>
                        </li>
                    ))}
                </ol>
            </div>
        </div>
    );
}
