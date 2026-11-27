// Settings > HighLevel: push interested replies to HighLevel and enrol contacts from HighLevel workflows.
import React from "react";
import toast from "react-hot-toast/headless";
import { CheckIcon, CopyIcon, Loader2Icon, PlugZapIcon, RefreshCwIcon } from "lucide-react";
import { Label, TextInput } from "@/components/ui/field";
import { Checkbox } from "@/components/ui/checkbox";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuTrigger, SelectButton } from "@/components/ui/popover-menu";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { NoAccess } from "@/components/layout/NoAccess";
import { usePermission } from "@/hooks/usePermission";
import { useConfirm } from "@/hooks/context/confirm";
import useCampaigns from "@/lib/api/hooks/app/campaigns/useCampaigns";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import {
    GHL_INTENTS,
    describePush,
    missingForSync,
    parseTags,
    useGHLMutations,
    useGHLPipelines,
    useGHLPushes,
    useGHLSettings,
    type GHLPipeline,
    type GHLSettings,
    type GHLSettingsInput,
} from "./api";

const CARD = "rounded-xl border border-slate-200 bg-white p-4";
const SECTION = "text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400";
const BUTTON = "inline-flex h-8 items-center gap-1.5 rounded-md border border-slate-300 px-2.5 text-[12.5px] font-medium text-slate-800 hover:bg-slate-50 disabled:opacity-50";

export default function GHLPage() {
    const canManage = usePermission("MANAGE_SETTINGS");
    const settings = useGHLSettings();
    if (!canManage) return <NoAccess feature="HighLevel sync" permissionLabel="Manage settings" />;

    return (
        <div className="max-w-3xl space-y-6 p-6">
            <header>
                <h1 className="text-[22px] font-extrabold text-slate-900">HighLevel</h1>
                <p className="mt-1 text-[13px] text-slate-500">
                    When a prospect replies with interest, Sendwell adds them to your HighLevel location with your tags and opens an opportunity in the
                    pipeline you choose, once per contact and campaign. A HighLevel workflow can also send contacts here to start a campaign.
                </p>
            </header>
            {settings.isLoading && <div className="h-40 rounded-xl bg-slate-100 animate-pulse" />}
            {settings.isError && <p className="text-[13px] text-rose-600">{buildError(settings.error as unknown as AppError)}</p>}
            {settings.data && <Configured s={settings.data} />}
        </div>
    );
}

function useSave() {
    const { save } = useGHLMutations();
    return {
        pending: save.isPending,
        run: async (body: GHLSettingsInput, success?: string) => {
            try {
                await save.mutateAsync(body);
                if (success) toast.success(success);
                return true;
            } catch (err) {
                toast.error(buildError(err as AppError));
                return false;
            }
        },
    };
}

function Configured({ s }: { s: GHLSettings }) {
    const connected = !!s.location_id && s.has_token;
    const pipelinesQuery = useGHLPipelines(connected);
    const [tested, setTested] = React.useState<GHLPipeline[] | null>(null);
    const pipelines = tested ?? pipelinesQuery.data?.data ?? [];
    return (
        <>
            <Connection s={s} onTested={setTested} />
            <PushSettings s={s} pipelines={pipelines} loadingPipelines={pipelinesQuery.isFetching} pipelineError={pipelinesQuery.error as unknown as AppError | null} />
            <Inbound s={s} />
            {s.updated_at && <RecentPushes />}
        </>
    );
}

function Connection({ s, onTested }: { s: GHLSettings; onTested: (p: GHLPipeline[]) => void }) {
    const { test } = useGHLMutations();
    const save = useSave();
    const [location, setLocation] = React.useState(s.location_id);
    const [token, setToken] = React.useState("");
    React.useEffect(() => setLocation(s.location_id), [s.location_id]);

    const runTest = async () => {
        try {
            const r = await test.mutateAsync({ location_id: location.trim(), token: token.trim() || undefined });
            onTested(r.pipelines);
            toast.success(`Connected. ${r.pipelines.length} pipeline${r.pipelines.length === 1 ? "" : "s"} found.`);
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        const body: GHLSettingsInput = { location_id: location.trim() };
        if (token.trim()) body.token = token.trim();
        if (await save.run(body, "HighLevel connection saved.")) setToken("");
    };
    const canTest = !!location.trim() && (!!token.trim() || s.has_token);

    return (
        <form onSubmit={submit} className={cn(CARD, "space-y-3")}>
            <div className="flex items-center gap-2">
                <PlugZapIcon className="h-4 w-4 text-slate-400" aria-hidden />
                <h2 className="text-[14px] font-semibold text-slate-900">Connection</h2>
                <span className={cn("ml-auto rounded-full px-2 py-0.5 text-[11px] font-medium", s.has_token ? "bg-emerald-50 text-emerald-700" : "bg-slate-100 text-slate-500")}>
                    {s.has_token ? `Token saved ${s.token_hint}` : "Not connected"}
                </span>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
                <div>
                    <Label htmlFor="ghl-location">Location id</Label>
                    <TextInput id="ghl-location" value={location} onChange={setLocation} placeholder="ve9EPM428h8vShlRW1KT" maxLength={64} />
                </div>
                <div>
                    <Label htmlFor="ghl-token">Private Integration token</Label>
                    <TextInput
                        id="ghl-token"
                        type="password"
                        autoComplete="off"
                        value={token}
                        onChange={setToken}
                        placeholder={s.has_token ? "Leave empty to keep the saved token" : "pit-..."}
                    />
                </div>
            </div>
            <p className="text-[12px] text-slate-500">
                In HighLevel, open Settings, then Private Integrations, and create a token for this location with the contacts and opportunities read
                and write scopes.
            </p>
            <div className="flex flex-wrap gap-2">
                <button type="button" onClick={runTest} disabled={!canTest || test.isPending} className={BUTTON}>
                    {test.isPending ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" aria-hidden /> : <RefreshCwIcon className="h-3.5 w-3.5" aria-hidden />}
                    Test connection
                </button>
                <button type="submit" disabled={!location.trim() || save.pending} className="h-8 rounded-md bg-sky-600 px-3 text-[12.5px] font-semibold text-white disabled:opacity-50">
                    Save connection
                </button>
            </div>
        </form>
    );
}

function PushSettings({ s, pipelines, loadingPipelines, pipelineError }: { s: GHLSettings; pipelines: GHLPipeline[]; loadingPipelines: boolean; pipelineError: AppError | null }) {
    const save = useSave();
    const [tags, setTags] = React.useState(s.tags.join(", "));
    React.useEffect(() => setTags(s.tags.join(", ")), [s.tags]);
    const pipeline = pipelines.find((p) => p.id === s.pipeline_id);
    const stage = pipeline?.stages.find((st) => st.id === s.pipeline_stage_id);
    const missing = missingForSync(s);

    const toggleIntent = (value: string, on: boolean) => {
        const next = on ? [...s.interested_intents, value] : s.interested_intents.filter((i) => i !== value);
        void save.run({ interested_intents: next });
    };
    const commitTags = () => {
        const next = parseTags(tags);
        if (next.join(",") !== s.tags.join(",")) void save.run({ tags: next });
    };

    return (
        <section className={cn(CARD, "space-y-4")} aria-label="Interested replies">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h2 className="text-[14px] font-semibold text-slate-900">Send interested replies to HighLevel</h2>
                    <p className="text-[12px] text-slate-500">
                        {s.last_pushed_at ? `Last sent ${new Date(s.last_pushed_at).toLocaleString()}` : "Nothing sent yet"}
                        {s.last_error && <span className="text-rose-600"> · Last error: {s.last_error}</span>}
                    </p>
                </div>
                <div className="flex items-center gap-2 text-[12.5px] text-slate-600" title={missing ?? undefined}>
                    <span>On</span>
                    <Toggle
                        value={s.enabled}
                        disabled={!s.enabled && !!missing}
                        onChange={(v) => void save.run({ enabled: v }, v ? "HighLevel sync is on." : "HighLevel sync is off.")}
                        ariaLabel="Send interested replies to HighLevel"
                    />
                </div>
            </div>
            {!s.enabled && missing && <p className="text-[12px] text-amber-700">{missing}</p>}

            <div className="grid gap-3 sm:grid-cols-2">
                <div>
                    <Label>Pipeline</Label>
                    <PopoverMenu align="start">
                        <PopoverMenuTrigger asChild>
                            <SelectButton label={pipeline?.name ?? (s.pipeline_id || undefined)} placeholder={loadingPipelines ? "Loading pipelines" : "Choose a pipeline"} className="w-full" />
                        </PopoverMenuTrigger>
                        <PopoverMenuContent minWidth={240}>
                            {pipelines.length === 0 && <PopoverMenuItem disabled>Test the connection to load pipelines</PopoverMenuItem>}
                            {pipelines.map((p) => (
                                <PopoverMenuItem
                                    key={p.id}
                                    selected={p.id === s.pipeline_id}
                                    onSelect={() => void save.run({ pipeline_id: p.id, pipeline_stage_id: p.stages[0]?.id ?? "" })}
                                >
                                    {p.name}
                                </PopoverMenuItem>
                            ))}
                        </PopoverMenuContent>
                    </PopoverMenu>
                    {pipelineError && <p className="mt-1 text-[12px] text-rose-600">{buildError(pipelineError)}</p>}
                </div>
                <div>
                    <Label>Stage</Label>
                    <PopoverMenu align="start">
                        <PopoverMenuTrigger asChild>
                            <SelectButton label={stage?.name ?? (s.pipeline_stage_id || undefined)} placeholder="Choose a stage" className="w-full" />
                        </PopoverMenuTrigger>
                        <PopoverMenuContent minWidth={240}>
                            {!pipeline && <PopoverMenuItem disabled>Choose a pipeline first</PopoverMenuItem>}
                            {pipeline?.stages.map((st) => (
                                <PopoverMenuItem key={st.id} selected={st.id === s.pipeline_stage_id} onSelect={() => void save.run({ pipeline_stage_id: st.id })}>
                                    {st.name}
                                </PopoverMenuItem>
                            ))}
                        </PopoverMenuContent>
                    </PopoverMenu>
                </div>
            </div>

            <div>
                <Label htmlFor="ghl-tags">Tags to add</Label>
                <TextInput id="ghl-tags" value={tags} onChange={setTags} onBlur={commitTags} placeholder="sendwell, interested" />
                <p className="mt-1 text-[12px] text-slate-500">Comma separated. Tags the contact already has in HighLevel are kept.</p>
            </div>

            <div className="space-y-2">
                <div className={SECTION}>Replies that count as interested</div>
                <div className="grid gap-1.5 sm:grid-cols-2">
                    {GHL_INTENTS.map((i) => (
                        <label key={i.value} className="flex items-center gap-2 text-[12.5px] text-slate-700">
                            <Checkbox tone="slate" checked={s.interested_intents.includes(i.value)} onChange={(e) => toggleIntent(i.value, e.target.checked)} />
                            {i.label}
                        </label>
                    ))}
                </div>
            </div>
        </section>
    );
}

function Inbound({ s }: { s: GHLSettings }) {
    const save = useSave();
    const confirm = useConfirm();
    const campaigns = useCampaigns({ query: "", folder: "" });
    const target = campaigns.campaigns.find((c) => c.id === s.default_campaign_id);

    return (
        <section className={cn(CARD, "space-y-4")} aria-label="Enrol from HighLevel">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h2 className="text-[14px] font-semibold text-slate-900">Enrol contacts from HighLevel</h2>
                    <p className="text-[12px] text-slate-500">
                        Add a Custom Webhook action to a HighLevel workflow. Suppressed addresses are never enrolled.
                    </p>
                </div>
                <div className="flex items-center gap-2 text-[12.5px] text-slate-600">
                    <span>On</span>
                    <Toggle
                        value={s.inbound_enabled}
                        disabled={!s.inbound_url}
                        onChange={(v) => void save.run({ inbound_enabled: v })}
                        ariaLabel="Accept contacts from HighLevel workflows"
                    />
                </div>
            </div>
            {!s.inbound_url ? (
                <p className="text-[12.5px] text-slate-500">Save the connection to get a webhook URL.</p>
            ) : (
                <div className="space-y-3">
                    <CopyField label="Webhook URL (POST)" value={s.inbound_url} />
                    <CopyField label="Header X-Sendwell-Secret" value={s.inbound_secret} secret />
                    <p className="text-[12px] text-slate-500">
                        Send a JSON body with email, first_name, last_name and company, and optionally campaign_id. When the workflow cannot set
                        headers, put the secret in the body as secret.
                    </p>
                    <button
                        type="button"
                        className={BUTTON}
                        onClick={() =>
                            confirm.show("Create a new secret? HighLevel workflows using the current one stop working until you update them.", async () => {
                                await save.run({ rotate_inbound_secret: true }, "New secret created.");
                            })
                        }
                    >
                        <RefreshCwIcon className="h-3.5 w-3.5" aria-hidden />
                        New secret
                    </button>
                </div>
            )}
            <div>
                <Label>Default campaign</Label>
                <PopoverMenu align="start">
                    <PopoverMenuTrigger asChild>
                        <SelectButton label={target?.name} placeholder="None (the webhook must name one)" className="w-full" />
                    </PopoverMenuTrigger>
                    <PopoverMenuContent minWidth={240}>
                        <PopoverMenuItem selected={!s.default_campaign_id} onSelect={() => void save.run({ clear_campaign: true })}>
                            None
                        </PopoverMenuItem>
                        {campaigns.campaigns.map((c) => (
                            <PopoverMenuItem key={c.id} selected={c.id === s.default_campaign_id} onSelect={() => void save.run({ default_campaign_id: c.id })}>
                                {c.name}
                            </PopoverMenuItem>
                        ))}
                    </PopoverMenuContent>
                </PopoverMenu>
            </div>
        </section>
    );
}

function CopyField({ label, value, secret }: { label: string; value: string; secret?: boolean }) {
    const [copied, setCopied] = React.useState(false);
    const [shown, setShown] = React.useState(!secret);
    const copy = async () => {
        try {
            await navigator.clipboard.writeText(value);
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
        } catch {
            toast.error("Copy failed. Select the text and copy it yourself.");
        }
    };
    return (
        <div>
            <div className={SECTION}>{label}</div>
            <div className="mt-1 flex items-center gap-2">
                <code className="min-w-0 flex-1 truncate rounded-md border border-slate-200 bg-slate-50 px-2 py-1.5 text-[12px] text-slate-800">
                    {shown ? value : "•".repeat(24)}
                </code>
                {secret && (
                    <button type="button" className={BUTTON} onClick={() => setShown((v) => !v)}>
                        {shown ? "Hide" : "Show"}
                    </button>
                )}
                <button type="button" className={BUTTON} onClick={copy} aria-label={`Copy ${label}`}>
                    {copied ? <CheckIcon className="h-3.5 w-3.5" aria-hidden /> : <CopyIcon className="h-3.5 w-3.5" aria-hidden />}
                </button>
            </div>
        </div>
    );
}

function RecentPushes() {
    const pushes = useGHLPushes(true);
    const rows = pushes.data?.data ?? [];
    return (
        <section className={CARD} aria-label="Recent pushes">
            <div className={SECTION}>Recently sent to HighLevel</div>
            {rows.length === 0 ? (
                <p className="mt-2 text-[12.5px] text-slate-500">No interested replies sent yet.</p>
            ) : (
                <ul className="mt-2 divide-y divide-slate-100">
                    {rows.map((p) => (
                        <li key={p.id} className="flex flex-wrap items-baseline justify-between gap-2 py-2 text-[12.5px]">
                            <span className="min-w-0 truncate font-medium text-slate-800">{p.contact_email}</span>
                            <span className={cn("text-slate-500", p.status === "failed" && "text-rose-600")}>
                                {describePush(p)} · {new Date(p.created_at).toLocaleDateString()}
                            </span>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
