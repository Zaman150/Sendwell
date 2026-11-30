// The lead finder's "who to find" section: the decision makers to look for,
// titles to leave out, people per company, and whether a search goes on to find and verify them.
// Roles and people per company live in the ideal customer profile.
import { useEffect, useState } from "react";
import toast from "react-hot-toast/headless";
import { PlusIcon, XIcon } from "lucide-react";
import { NumberInput } from "@/components/ui/field";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { useICP, useICPMutations } from "../leadgen/api";

const ROLES: { key: string; label: string; hint: string }[] = [
    { key: "owner", label: "Owners and founders", hint: "Owner, founder, managing partner" },
    { key: "executive", label: "Executives", hint: "CEO, director, managing director" },
    { key: "manager", label: "Managers", hint: "Manager, head of, team lead" },
];
const ROLE_KEYS = new Set(ROLES.map((r) => r.key));
const LABEL = "mb-1.5 text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400";

export default function TargetPanel({ autoFind, onAutoFind }: { autoFind: boolean; onAutoFind: (on: boolean) => void }) {
    const icp = useICP();
    const { save } = useICPMutations();
    const profile = icp.data?.profile;
    const [targets, setTargets] = useState<string[]>([]);
    const [perCompany, setPerCompany] = useState(2);
    const [word, setWord] = useState("");
    const [excluded, setExcluded] = useState<string[]>([]);
    const [exWord, setExWord] = useState("");
    useEffect(() => {
        if (!profile) return;
        setTargets(profile.decision_makers ?? []);
        setPerCompany(profile.people_per_company || 2);
        setExcluded(profile.exclude_titles ?? []);
    }, [profile]);

    const persist = async (next: { decision_makers?: string[]; people_per_company?: number; exclude_titles?: string[] }) => {
        if (!profile) return;
        try {
            await save.mutateAsync({ ...profile, decision_makers: targets, people_per_company: perCompany, exclude_titles: excluded, ...next });
        } catch (e) {
            if (profile) {
                setTargets(profile.decision_makers ?? []);
                setPerCompany(profile.people_per_company || 2);
                setExcluded(profile.exclude_titles ?? []);
            }
            toast.error(buildError(e as AppError));
        }
    };
    const setRoles = (next: string[]) => {
        setTargets(next);
        void persist({ decision_makers: next });
    };
    const toggleRole = (key: string) => setRoles(targets.includes(key) ? targets.filter((t) => t !== key) : [...targets, key]);
    const addWord = () => {
        const w = word.trim().toLowerCase();
        setWord("");
        if (!w || targets.some((t) => t.toLowerCase() === w) || targets.length >= 12) return;
        setRoles([...targets, w]);
    };
    const words = targets.filter((t) => !ROLE_KEYS.has(t));
    const setExcludedWords = (next: string[]) => {
        setExcluded(next);
        void persist({ exclude_titles: next });
    };
    const addExcluded = () => {
        const w = exWord.trim().toLowerCase();
        setExWord("");
        if (!w || excluded.some((t) => t.toLowerCase() === w) || excluded.length >= 12) return;
        setExcludedWords([...excluded, w]);
    };

    return (
        <div className="space-y-3">
            <div>
                <div className={LABEL}>Decision makers</div>
                <div className="flex flex-wrap gap-1">
                    {ROLES.map((r) => {
                        const on = targets.includes(r.key);
                        return (
                            <button
                                key={r.key}
                                type="button"
                                title={r.hint}
                                aria-pressed={on}
                                disabled={!profile}
                                onClick={() => toggleRole(r.key)}
                                className={cn(
                                    "h-6 px-2 rounded-full border text-[11.5px] transition-colors disabled:opacity-50",
                                    on ? "border-sky-300 bg-sky-50 text-sky-700" : "border-slate-200 bg-white text-slate-600 hover:border-slate-300 hover:text-slate-900",
                                )}
                            >
                                {r.label}
                            </button>
                        );
                    })}
                    {words.map((w) => (
                        <span key={w} className="h-6 pl-2 pr-1 rounded-full border border-sky-300 bg-sky-50 text-[11.5px] text-sky-700 inline-flex items-center gap-1">
                            {w}
                            <button type="button" aria-label={`Remove ${w}`} onClick={() => setRoles(targets.filter((t) => t !== w))} className="size-4 rounded-full hover:bg-sky-100 inline-flex items-center justify-center">
                                <XIcon className="size-3" />
                            </button>
                        </span>
                    ))}
                </div>
                <div className="mt-2 flex items-center gap-1.5">
                    <input
                        value={word}
                        onChange={(e) => setWord(e.target.value)}
                        onKeyDown={(e) => {
                            if (e.key === "Enter") {
                                e.preventDefault();
                                addWord();
                            }
                        }}
                        onBlur={addWord}
                        maxLength={40}
                        disabled={!profile}
                        placeholder="Title word, e.g. marketing or inkoop"
                        aria-label="Add a title word"
                        className="h-7 min-w-0 flex-1 rounded-md border border-slate-200 bg-white px-2 text-[12px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                    />
                    <button
                        type="button"
                        onClick={addWord}
                        disabled={!word.trim()}
                        aria-label="Add title word"
                        className="size-7 rounded-md border border-slate-200 text-slate-500 hover:text-slate-900 hover:border-slate-300 inline-flex items-center justify-center disabled:opacity-50"
                    >
                        <PlusIcon className="size-3.5" />
                    </button>
                </div>
                <p className="mt-1.5 text-[11px] leading-relaxed text-slate-400">
                    {targets.length ? "People matching these are found first; others fill any places left." : "With none picked, the most senior people named on each site are found."}
                </p>
            </div>
            <div>
                <div className="mb-1 text-[11.5px] text-slate-600">Never these titles</div>
                {excluded.length > 0 && (
                    <div className="mb-1.5 flex flex-wrap gap-1">
                        {excluded.map((w) => (
                            <span key={w} className="h-6 pl-2 pr-1 rounded-full border border-rose-200 bg-rose-50 text-[11.5px] text-rose-700 inline-flex items-center gap-1">
                                {w}
                                <button type="button" aria-label={`Remove ${w}`} onClick={() => setExcludedWords(excluded.filter((t) => t !== w))} className="size-4 rounded-full hover:bg-rose-100 inline-flex items-center justify-center">
                                    <XIcon className="size-3" />
                                </button>
                            </span>
                        ))}
                    </div>
                )}
                <div className="flex items-center gap-1.5">
                    <input
                        value={exWord}
                        onChange={(e) => setExWord(e.target.value)}
                        onKeyDown={(e) => {
                            if (e.key === "Enter") {
                                e.preventDefault();
                                addExcluded();
                            }
                        }}
                        onBlur={addExcluded}
                        maxLength={40}
                        disabled={!profile}
                        placeholder="e.g. intern, assistant, stagiair"
                        aria-label="Add a title word to leave out"
                        className="h-7 min-w-0 flex-1 rounded-md border border-slate-200 bg-white px-2 text-[12px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                    />
                    <button
                        type="button"
                        onClick={addExcluded}
                        disabled={!exWord.trim()}
                        aria-label="Add title word to leave out"
                        className="size-7 rounded-md border border-slate-200 text-slate-500 hover:text-slate-900 hover:border-slate-300 inline-flex items-center justify-center disabled:opacity-50"
                    >
                        <PlusIcon className="size-3.5" />
                    </button>
                </div>
            </div>
            <div className="flex items-center justify-between gap-3">
                <span className="text-[12px] text-slate-700">People per company</span>
                <div className="w-[92px]">
                    <NumberInput
                        value={perCompany}
                        min={1}
                        max={10}
                        onChange={(n) => {
                            setPerCompany(n);
                            if (n >= 1 && n <= 10) void persist({ people_per_company: n });
                        }}
                    />
                </div>
            </div>
            <div className="flex items-start justify-between gap-3 rounded-lg bg-slate-50 px-2.5 py-2">
                <span>
                    <span className="block text-[12px] font-medium text-slate-800">Enrich the first 10 after the search</span>
                    <span className="block text-[11px] leading-snug text-slate-500">
                        Reads their websites, finds these people and checks their addresses. Run the rest from the table, a column or a selection at a time.
                    </span>
                </span>
                <Toggle value={autoFind} onChange={onAutoFind} ariaLabel="Enrich the first 10 leads after the search" />
            </div>
        </div>
    );
}
