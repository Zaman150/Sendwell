// Settings > Ideal customer: who the workspace sells to, the buying signals that
// count, and the limits generated copy is checked against before it is sent.
import React from "react";
import toast from "react-hot-toast/headless";
import { Loader2Icon, SparklesIcon } from "lucide-react";
import { Label, NumberInput, TextInput } from "@/components/ui/field";
import { NoAccess } from "@/components/layout/NoAccess";
import { usePermission } from "@/hooks/usePermission";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { applyDraft, splitList, useICP, useICPMutations, type ICPProfile, type SignalDef } from "./api";

const CARD = "rounded-xl border border-slate-200 bg-white p-4";
const SECTION = "text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400";
const AREA = "w-full rounded-md border border-slate-200 bg-white px-2.5 py-2 text-[12.5px] text-slate-900 focus:border-sky-400 focus:outline-none focus:ring-2 focus:ring-sky-100 disabled:bg-slate-50";

export default function ICPPage() {
    const canView = usePermission("VIEW_CAMPAIGNS");
    const canEdit = usePermission("MANAGE_SETTINGS");
    const state = useICP();
    if (!canView) return <NoAccess feature="Ideal customer" permissionLabel="View campaigns" />;
    return (
        <div className="max-w-3xl space-y-6 p-6">
            <header>
                <h1 className="text-[22px] font-extrabold text-slate-900">Ideal customer</h1>
                <p className="mt-1 text-[13px] text-slate-500">
                    Who you sell to. AI writing and research read this, the lead finder scores companies against it, and the pre-send check uses its limits.
                </p>
            </header>
            {state.isLoading || !state.data ? (
                <div className="h-64 rounded-xl bg-slate-100 animate-pulse" />
            ) : (
                <ICPForm key={state.data.profile.updated_at ?? "new"} initial={state.data.profile} catalog={state.data.signals} aiReady={state.data.ai_ready} canEdit={canEdit} />
            )}
        </div>
    );
}

function ListField({ id, label, value, onChange, placeholder, disabled }: { id: string; label: string; value: string[]; onChange: (v: string[]) => void; placeholder: string; disabled: boolean }) {
    const [raw, setRaw] = React.useState(value.join(", "));
    return (
        <div>
            <Label htmlFor={id}>{label}</Label>
            <TextInput id={id} className="w-full" value={raw} disabled={disabled} onChange={setRaw} onBlur={() => onChange(splitList(raw))} placeholder={placeholder} />
        </div>
    );
}

function ICPForm({ initial, catalog, aiReady, canEdit }: { initial: ICPProfile; catalog: SignalDef[]; aiReady: boolean; canEdit: boolean }) {
    const { save, learn } = useICPMutations();
    const [p, setP] = React.useState<ICPProfile>(initial);
    const [listsKey, setListsKey] = React.useState(0);
    const set = <K extends keyof ICPProfile>(k: K) => (v: ICPProfile[K]) => setP((prev) => ({ ...prev, [k]: v }));
    const dirty = JSON.stringify(p) !== JSON.stringify(initial);

    const draft = async () => {
        try {
            const d = await learn.mutateAsync(p.website_url);
            setP((prev) => applyDraft(prev, d));
            setListsKey((k) => k + 1);
            toast.success(`Drafted from ${d.pages.length} page${d.pages.length === 1 ? "" : "s"}. Check it, then save.`);
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        try {
            await save.mutateAsync(p);
            toast.success("Ideal customer saved.");
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    const toggleSignal = (key: string) => set("signals")(p.signals.includes(key) ? p.signals.filter((s) => s !== key) : [...p.signals, key]);

    return (
        <form onSubmit={submit} className="space-y-4">
            <fieldset disabled={!canEdit} className={cn(CARD, "space-y-4")}>
                <div className={SECTION}>Learn from your website</div>
                <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
                    <div className="flex-1">
                        <Label htmlFor="icp-site">Website</Label>
                        <TextInput id="icp-site" className="w-full" value={p.website_url} onChange={set("website_url")} placeholder="kindwell.nl" />
                    </div>
                    <button
                        type="button"
                        onClick={draft}
                        disabled={!aiReady || !p.website_url.trim() || learn.isPending}
                        title={aiReady ? "Read the site and draft the profile" : "No AI provider is set up on this instance"}
                        className="inline-flex h-8 items-center gap-1.5 rounded-md border border-slate-300 px-3 text-[12.5px] font-medium text-slate-800 hover:bg-slate-50 disabled:opacity-50"
                    >
                        {learn.isPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" aria-hidden /> : <SparklesIcon className="h-3.5 w-3.5" aria-hidden />}
                        Draft from site
                    </button>
                </div>
                {!aiReady && <p className="text-[12px] text-slate-500">No AI provider is set up on this instance (AI_PROVIDER), so fill the profile in by hand.</p>}

                <div className="border-t border-slate-100 pt-4 space-y-3">
                    <div className={SECTION}>Profile</div>
                    <div>
                        <Label htmlFor="icp-sell">What you sell</Label>
                        <textarea id="icp-sell" rows={3} className={AREA} value={p.what_we_sell} onChange={(e) => set("what_we_sell")(e.target.value)} />
                    </div>
                    <div>
                        <Label htmlFor="icp-buys">Who buys it, and why</Label>
                        <textarea id="icp-buys" rows={3} className={AREA} value={p.who_buys} onChange={(e) => set("who_buys")(e.target.value)} />
                    </div>
                    <div key={listsKey} className="grid gap-3 sm:grid-cols-2">
                        <ListField id="icp-ind" label="Industries" value={p.industries} onChange={set("industries")} placeholder="bakkerij, webshop" disabled={!canEdit} />
                        <ListField id="icp-reg" label="Regions" value={p.regions} onChange={set("regions")} placeholder="Utrecht, Noord-Holland" disabled={!canEdit} />
                        <div className="sm:col-span-2">
                            <ListField id="icp-dis" label="Not a fit (scores 0)" value={p.disqualifiers} onChange={set("disqualifiers")} placeholder="franchise, groothandel" disabled={!canEdit} />
                        </div>
                    </div>
                </div>

                <div className="border-t border-slate-100 pt-4 space-y-2">
                    <div className={SECTION}>Buying signals that count</div>
                    <p className="text-[12px] text-slate-500">Read from each company&apos;s website, without AI. A company showing more of the ones you pick scores higher.</p>
                    <div className="flex flex-wrap gap-1.5">
                        {catalog.map((d) => {
                            const on = p.signals.includes(d.key);
                            return (
                                <button
                                    key={d.key}
                                    type="button"
                                    title={d.description}
                                    aria-pressed={on}
                                    onClick={() => toggleSignal(d.key)}
                                    className={cn(
                                        "h-7 rounded-full border px-2.5 text-[12px] font-medium transition-colors",
                                        on ? "border-sky-300 bg-sky-50 text-sky-700" : "border-slate-200 text-slate-600 hover:bg-slate-50",
                                    )}
                                >
                                    {d.label}
                                </button>
                            );
                        })}
                    </div>
                </div>

                <div className="border-t border-slate-100 pt-4 grid gap-3 sm:grid-cols-3">
                    <div className="sm:col-span-3">
                        <div className={SECTION}>Decision makers and copy limits</div>
                    </div>
                    <div className="sm:col-span-3">
                        <ListField
                            key={`dm-${listsKey}`}
                            id="icp-decision-makers"
                            label="Decision makers to find first"
                            value={p.decision_makers ?? []}
                            onChange={set("decision_makers")}
                            placeholder="owner, executive, manager, marketing"
                            disabled={!canEdit}
                        />
                    </div>
                    <div>
                        <Label>People per company</Label>
                        <NumberInput value={p.people_per_company} min={1} max={10} onChange={set("people_per_company")} />
                    </div>
                    <div>
                        <Label>Most words per email</Label>
                        <NumberInput value={p.max_words} min={20} max={1000} onChange={set("max_words")} />
                    </div>
                    <div>
                        <Label>Most links per email</Label>
                        <NumberInput value={p.max_links} min={0} max={20} onChange={set("max_links")} />
                    </div>
                    <div className="sm:col-span-3">
                        <ListField
                            id="icp-banned"
                            key={`b${listsKey}`}
                            label="Banned phrases"
                            value={p.banned_phrases}
                            onChange={set("banned_phrases")}
                            placeholder="gratis, 100% garantie"
                            disabled={!canEdit}
                        />
                        <p className="mt-1 text-[11.5px] text-slate-500">
                            An email that breaks a limit, uses a banned phrase, links to a domain you do not own or has a merge tag left unfilled is not sent: the lead goes back to review.
                        </p>
                    </div>
                </div>
            </fieldset>
            {canEdit && (
                <div className="flex justify-end">
                    <button type="submit" disabled={!dirty || save.isPending} className="h-8 rounded-md bg-sky-600 px-3 text-[12.5px] font-semibold text-white disabled:opacity-50">
                        Save
                    </button>
                </div>
            )}
        </form>
    );
}
