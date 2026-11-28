// Settings > Compliance: the sender identity every campaign email carries, the data-source line and EU opt-out rules.
import React from "react";
import toast from "react-hot-toast/headless";
import { AlertTriangleIcon, Building2Icon, CheckCircle2Icon, GlobeIcon, Loader2Icon, ScaleIcon } from "lucide-react";
import { Label, TextInput } from "@/components/ui/field";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuTrigger, SelectButton } from "@/components/ui/popover-menu";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { NoAccess } from "@/components/layout/NoAccess";
import { usePermission } from "@/hooks/usePermission";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { DEFAULT_SOURCE_TEXT, identityProblems, useCompliance, useSaveCompliance, type ComplianceSettings } from "./api";

const CARD = "rounded-xl border border-slate-200 bg-white p-4";
const PRIMARY = "inline-flex h-8 items-center gap-1.5 rounded-md bg-orange-600 px-3 text-[12.5px] font-semibold text-white hover:bg-orange-700 disabled:opacity-50";

export default function CompliancePage() {
    const canView = usePermission("VIEW_CAMPAIGNS");
    const q = useCompliance();
    if (!canView) return <NoAccess feature="Compliance" permissionLabel="View campaigns" />;
    return (
        <div className="max-w-3xl space-y-6 p-6">
            <header>
                <h1 className="text-[22px] font-extrabold text-slate-900">Compliance</h1>
                <p className="mt-1 text-[13px] text-slate-500">
                    Who the emails are sent for, where each recipient's details came from, and how they can opt out. Every campaign email carries this
                    above its opt-out line, and a campaign cannot launch until the sender identity is complete.
                </p>
            </header>
            {q.isLoading && <div className="h-64 rounded-xl bg-slate-100 animate-pulse" />}
            {q.isError && <p className="text-[13px] text-rose-600">{buildError(q.error as unknown as AppError)}</p>}
            {q.data && <Form initial={q.data.settings} complete={q.data.complete} />}
            <p className="flex items-start gap-2 rounded-lg bg-slate-50 px-3 py-2.5 text-[12px] text-slate-500">
                <ScaleIcon className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden />
                These checks are a starting point, not legal advice. Have a Dutch lawyer review how you collect leads and what you send.
            </p>
        </div>
    );
}

function Form({ initial, complete }: { initial: ComplianceSettings; complete: boolean }) {
    const canManage = usePermission("MANAGE_SETTINGS");
    const save = useSaveCompliance();
    const [s, setS] = React.useState<ComplianceSettings>(initial);
    React.useEffect(() => setS(initial), [initial]);
    const set = <K extends keyof ComplianceSettings>(k: K) => (v: ComplianceSettings[K]) => setS((prev) => ({ ...prev, [k]: v }));
    const dirty = JSON.stringify(s) !== JSON.stringify(initial);
    const problems = identityProblems(s);
    const readOnly = !canManage;

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        if (problems.length) {
            toast.error(`Fill in: ${problems.join(", ")}.`);
            return;
        }
        try {
            await save.mutateAsync({ ...s, country: s.country.trim().toUpperCase() || "NL" });
            toast.success("Compliance settings saved.");
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };

    return (
        <form onSubmit={submit} className="space-y-4">
            <Status complete={complete && !dirty} dirty={dirty} />

            <section className={cn(CARD, "space-y-3")}>
                <div className="flex items-center gap-2">
                    <Building2Icon className="h-4 w-4 text-slate-400" aria-hidden />
                    <h2 className="text-[14px] font-semibold text-slate-900">Sender identity</h2>
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                    <Field id="c-name" label="Company name" value={s.company_name} onChange={set("company_name")} placeholder="Kindwell Solutions" disabled={readOnly} max={64} />
                    <Field id="c-form" label="Legal form (optional)" value={s.legal_form} onChange={set("legal_form")} placeholder="B.V." disabled={readOnly} max={40} />
                    <Field id="c-address" label="Street address" value={s.address_line} onChange={set("address_line")} placeholder="Herengracht 1" disabled={readOnly} max={120} />
                    <Field id="c-postcode" label="Postcode" value={s.postcode} onChange={set("postcode")} placeholder="1015 BA" disabled={readOnly} max={12} />
                    <Field id="c-city" label="City" value={s.city} onChange={set("city")} placeholder="Amsterdam" disabled={readOnly} max={120} />
                    <Field id="c-country" label="Country code" value={s.country} onChange={set("country")} placeholder="NL" disabled={readOnly} max={2} />
                    <Field
                        id="c-kvk"
                        label={!s.country || s.country.toUpperCase() === "NL" ? "KvK number" : "Registration number"}
                        value={s.kvk_number}
                        onChange={set("kvk_number")}
                        placeholder="12345678"
                        disabled={readOnly}
                        max={32}
                    />
                    <Field id="c-vat" label="VAT number (optional)" value={s.vat_number} onChange={set("vat_number")} placeholder="NL123456789B01" disabled={readOnly} max={20} />
                </div>
            </section>

            <section className={cn(CARD, "space-y-3")}>
                <div className="flex items-center gap-2">
                    <GlobeIcon className="h-4 w-4 text-slate-400" aria-hidden />
                    <h2 className="text-[14px] font-semibold text-slate-900">Data source and language</h2>
                </div>
                <div className="flex items-center justify-between gap-3">
                    <div>
                        <p className="text-[12.5px] font-medium text-slate-800">Say where the recipient's details were found</p>
                        <p className="text-[12px] text-slate-500">Adds one line under the identity, followed by a link to your privacy policy.</p>
                    </div>
                    <Toggle value={s.data_source_enabled} onChange={set("data_source_enabled")} disabled={readOnly} ariaLabel="Data-source line" />
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                    <div>
                        <Label>Default footer language</Label>
                        <PopoverMenu align="start">
                            <PopoverMenuTrigger asChild>
                                <SelectButton label={s.language === "en" ? "English" : "Dutch"} disabled={readOnly} className="w-full disabled:opacity-60" />
                            </PopoverMenuTrigger>
                            <PopoverMenuContent minWidth={200}>
                                <PopoverMenuItem selected={s.language === "nl"} onSelect={() => set("language")("nl")}>Dutch</PopoverMenuItem>
                                <PopoverMenuItem selected={s.language === "en"} onSelect={() => set("language")("en")}>English</PopoverMenuItem>
                            </PopoverMenuContent>
                        </PopoverMenu>
                    </div>
                    <Field
                        id="c-privacy"
                        label="Privacy policy address"
                        value={s.privacy_policy_url}
                        onChange={set("privacy_policy_url")}
                        placeholder="https://www.example.nl/privacy"
                        disabled={readOnly || !s.data_source_enabled}
                        max={500}
                    />
                </div>
                <Field
                    id="c-source"
                    label="Data-source wording (optional)"
                    value={s.data_source_text}
                    onChange={set("data_source_text")}
                    placeholder={DEFAULT_SOURCE_TEXT[s.language]}
                    disabled={readOnly || !s.data_source_enabled}
                    max={300}
                />
                <p className="text-[12px] text-slate-500">
                    {"{source}"} becomes the website the contact was found on. Readers get the footer in their own language: the contact's language field, else
                    Dutch for .nl and .be addresses and English for other country domains. Your own wording is used for readers of the default language.
                </p>
            </section>

            <section className={cn(CARD, "flex items-center justify-between gap-3")}>
                <div>
                    <p className="text-[13px] font-semibold text-slate-900">This workspace emails people in the EU</p>
                    <p className="text-[12px] text-slate-500">
                        Campaigns that follow the workspace setting carry an unsubscribe link, and cannot launch with the List-Unsubscribe header off.
                    </p>
                </div>
                <Toggle value={s.eu_targeting} onChange={set("eu_targeting")} disabled={readOnly} ariaLabel="EU recipients" />
            </section>

            <Preview s={s} />

            {canManage && (
                <div className="flex items-center justify-end gap-2">
                    {dirty && (
                        <button type="button" onClick={() => setS(initial)} className="h-8 rounded-md px-2.5 text-[12.5px] font-medium text-slate-600 hover:bg-slate-100">
                            Discard changes
                        </button>
                    )}
                    <button type="submit" disabled={!dirty || save.isPending} className={PRIMARY}>
                        {save.isPending && <Loader2Icon className="h-3.5 w-3.5 animate-spin" aria-hidden />}
                        Save
                    </button>
                </div>
            )}
        </form>
    );
}

function Status({ complete, dirty }: { complete: boolean; dirty: boolean }) {
    if (complete)
        return (
            <p className="flex items-center gap-2 rounded-lg bg-emerald-50 px-3 py-2.5 text-[12.5px] font-medium text-emerald-800">
                <CheckCircle2Icon className="h-4 w-4" aria-hidden />
                Sender identity complete. Campaigns can launch.
            </p>
        );
    return (
        <p className="flex items-center gap-2 rounded-lg bg-amber-50 px-3 py-2.5 text-[12.5px] font-medium text-amber-800">
            <AlertTriangleIcon className="h-4 w-4" aria-hidden />
            {dirty ? "Unsaved changes. Save to apply them to every campaign email." : "Complete the sender identity before launching a campaign."}
        </p>
    );
}

function Field(props: { id: string; label: string; value: string; onChange: (v: string) => void; placeholder?: string; disabled?: boolean; max?: number }) {
    return (
        <div>
            <Label htmlFor={props.id}>{props.label}</Label>
            <TextInput id={props.id} className="w-full" value={props.value} onChange={props.onChange} placeholder={props.placeholder} disabled={props.disabled} maxLength={props.max} />
        </div>
    );
}

// Mirrors the server's footer so a change shows before it is saved.
function identityLine(s: ComplianceSettings) {
    let name = s.company_name.trim();
    if (!name) return "";
    const form = s.legal_form.trim();
    if (form && !name.toLowerCase().endsWith(form.toLowerCase())) name += ` ${form}`;
    const parts = [name];
    const place = `${s.postcode.trim()} ${s.city.trim()}`.trim();
    let addr = s.address_line.trim();
    if (addr && place) addr += `, ${place}`;
    else if (place) addr = place;
    const country = s.country.trim().toUpperCase();
    const nl = !country || country === "NL";
    if (addr && !nl) addr += `, ${country}`;
    if (addr) parts.push(addr);
    if (s.kvk_number.trim()) parts.push(`${nl ? "KvK" : s.language === "nl" ? "Reg.nr." : "Reg."} ${s.kvk_number.trim()}`);
    if (s.vat_number.trim()) parts.push(`${s.language === "nl" ? "btw" : "VAT"} ${s.vat_number.trim().toUpperCase()}`);
    return parts.join(" · ");
}

function Preview({ s }: { s: ComplianceSettings }) {
    const identity = identityLine(s);
    const source = (s.data_source_text.trim() || DEFAULT_SOURCE_TEXT[s.language]).split("{source}").join("bakkerij.nl");
    return (
        <section className={cn(CARD, "space-y-2")}>
            <p className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Footer preview</p>
            <div className="rounded-lg bg-slate-50 px-3 py-3 text-[12px] leading-relaxed text-slate-500">
                <p className="text-[12.5px] text-slate-700">…your email and signature</p>
                {identity ? (
                    <p className="mt-3">
                        {identity}
                        {s.data_source_enabled && (
                            <>
                                <br />
                                {source}
                                {s.privacy_policy_url.trim() && <span className="ml-1 underline">{s.language === "en" ? "Privacy policy" : "Privacyverklaring"}</span>}
                            </>
                        )}
                    </p>
                ) : (
                    <p className="mt-3 italic">Fill in the company name to see the footer.</p>
                )}
                <p className="mt-3">
                    {s.language === "en" ? "Not relevant? Reply and I won't email you again." : "Niet relevant? Laat het me weten, dan mail ik u niet meer."}
                </p>
            </div>
        </section>
    );
}
