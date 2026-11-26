// Settings > Supabase leads: the workspace's Supabase tables of enriched leads, synced on a schedule.
import React from "react";
import toast from "react-hot-toast/headless";
import { DatabaseIcon, Loader2Icon, RefreshCwIcon, Trash2Icon } from "lucide-react";
import { Label, NumberInput, TextInput } from "@/components/ui/field";
import { PopoverMenu, PopoverMenuContent, PopoverMenuItem, PopoverMenuTrigger, SelectButton } from "@/components/ui/popover-menu";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { NoAccess } from "@/components/layout/NoAccess";
import { usePermission } from "@/hooks/usePermission";
import { useConfirm } from "@/hooks/context/confirm";
import useCampaigns from "@/lib/api/hooks/app/campaigns/useCampaigns";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { describeResult, useSupabaseSourceMutations, useSupabaseSources, type SupabaseLeadSource } from "./api";

const CARD = "rounded-xl border border-slate-200 bg-white p-4";

export default function SupabaseSyncPage() {
    const canManage = usePermission("MANAGE_CONTACTS");
    const sources = useSupabaseSources();
    if (!canManage) return <NoAccess feature="Supabase lead sync" permissionLabel="Manage contacts" />;

    return (
        <div className="max-w-3xl space-y-6 p-6">
            <header>
                <h1 className="text-[22px] font-extrabold text-slate-900">Supabase leads</h1>
                <p className="mt-1 text-[13px] text-slate-500">
                    Import enriched leads from a Supabase table every few minutes. Only verified addresses are imported unless you allow more. Suppressed
                    addresses and domains, and people already in this workspace, are skipped, and fields someone edited here are never overwritten.
                </p>
            </header>
            {sources.data && !sources.data.configured && (
                <div className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-[13px] text-amber-800">
                    Supabase is not set up on this instance yet. An administrator sets SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY on the backend.
                </div>
            )}
            <NewSource />
            <section aria-label="Sources" className="space-y-3">
                {sources.isLoading && <div className="h-24 rounded-xl bg-slate-100 animate-pulse" />}
                {sources.data?.data.length === 0 && <p className="text-[13px] text-slate-500">No Supabase table is connected yet.</p>}
                {sources.data?.data.map((s) => <SourceCard key={s.id} source={s} />)}
            </section>
        </div>
    );
}

function NewSource() {
    const { create } = useSupabaseSourceMutations();
    const [table, setTable] = React.useState("");
    const [label, setLabel] = React.useState("");
    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        try {
            await create.mutateAsync({ table_name: table.trim(), label: label.trim() });
            setTable("");
            setLabel("");
            toast.success("Supabase table connected. It syncs every 15 minutes.");
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    return (
        <form onSubmit={submit} className={cn(CARD, "grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end")}>
            <div>
                <Label htmlFor="sb-table">Table</Label>
                <TextInput id="sb-table" value={table} onChange={setTable} placeholder="enriched_leads" />
            </div>
            <div>
                <Label htmlFor="sb-label">Name</Label>
                <TextInput id="sb-label" value={label} onChange={setLabel} placeholder="QuotaDoctor leads" />
            </div>
            <button type="submit" disabled={!table.trim() || create.isPending} className="h-8 rounded-md bg-sky-600 px-3 text-[12.5px] font-semibold text-white disabled:opacity-50">
                Connect table
            </button>
        </form>
    );
}

function SourceCard({ source: s }: { source: SupabaseLeadSource }) {
    const { update, remove, sync } = useSupabaseSourceMutations();
    const confirm = useConfirm();
    const campaigns = useCampaigns({ query: "", folder: "" });
    const target = campaigns.campaigns.find((c) => c.id === s.target_campaign_id);
    const [interval, setInterval] = React.useState(s.interval_minutes);
    const save = async (body: Parameters<typeof update.mutateAsync>[0]["body"]) => {
        try {
            await update.mutateAsync({ id: s.id, body });
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    const runNow = async () => {
        try {
            const r = await sync.mutateAsync(s.id);
            toast.success(describeResult(r));
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };
    const running = s.status === "running" || sync.isPending;

    return (
        <article className={CARD}>
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex min-w-0 items-center gap-2.5">
                    <DatabaseIcon className="h-4 w-4 shrink-0 text-slate-400" aria-hidden />
                    <div className="min-w-0">
                        <div className="truncate text-[14px] font-semibold text-slate-900">{s.label || s.table_name}</div>
                        <div className="text-[12px] text-slate-500">
                            Table {s.table_name} · {s.last_synced_at ? `last synced ${new Date(s.last_synced_at).toLocaleString()}` : "never synced"}
                        </div>
                    </div>
                </div>
                <div className="flex items-center gap-2">
                    <label className="flex items-center gap-2 text-[12.5px] text-slate-600">
                        <span>On</span>
                        <Toggle value={s.enabled} onChange={(v) => save({ enabled: v })} ariaLabel="Sync on a schedule" />
                    </label>
                    <button type="button" onClick={runNow} disabled={running} className="inline-flex h-8 items-center gap-1.5 rounded-md border border-slate-300 px-2.5 text-[12.5px] font-medium text-slate-800 hover:bg-slate-50 disabled:opacity-50">
                        {running ? <Loader2Icon className="h-3.5 w-3.5 animate-spin" aria-hidden /> : <RefreshCwIcon className="h-3.5 w-3.5" aria-hidden />}
                        Sync now
                    </button>
                    <button
                        type="button"
                        aria-label="Remove source"
                        onClick={() => confirm.show(`Disconnect ${s.label || s.table_name}? Contacts already imported stay.`, async () => { await remove.mutateAsync(s.id); })}
                        className="inline-flex h-8 w-8 items-center justify-center rounded-md text-rose-600 hover:bg-rose-50"
                    >
                        <Trash2Icon className="h-3.5 w-3.5" aria-hidden />
                    </button>
                </div>
            </div>

            <p className={cn("mt-3 text-[12.5px]", s.status === "error" ? "text-rose-600" : "text-slate-600")}>
                {s.status === "error" ? `Last run failed: ${s.last_error}` : describeResult(s.last_result)}
            </p>

            <div className="mt-4 grid gap-4 border-t border-slate-100 pt-4 sm:grid-cols-2">
                <div className="space-y-2">
                    <div className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Which addresses</div>
                    <ToggleRow label="Verified (always)" value disabled />
                    <ToggleRow label="Catch-all domains" value={s.include_catch_all} onChange={(v) => save({ include_catch_all: v })} />
                    <ToggleRow label="Unknown" value={s.include_unknown} onChange={(v) => save({ include_unknown: v })} />
                </div>
                <div className="space-y-3">
                    <div>
                        <Label>Every (minutes)</Label>
                        <NumberInput value={interval} min={5} max={1440} onChange={setInterval} onCommit={(v) => v !== s.interval_minutes && save({ interval_minutes: v })} />
                    </div>
                    <div>
                        <Label>Add new leads to campaign</Label>
                        <PopoverMenu align="start">
                            <PopoverMenuTrigger asChild>
                                <SelectButton label={target?.name} placeholder="None" className="w-full" />
                            </PopoverMenuTrigger>
                            <PopoverMenuContent minWidth={240}>
                                <PopoverMenuItem selected={!s.target_campaign_id} onSelect={() => save({ clear_campaign: true })}>None</PopoverMenuItem>
                                {campaigns.campaigns.map((c) => (
                                    <PopoverMenuItem key={c.id} selected={c.id === s.target_campaign_id} onSelect={() => save({ target_campaign_id: c.id })}>
                                        {c.name}
                                    </PopoverMenuItem>
                                ))}
                            </PopoverMenuContent>
                        </PopoverMenu>
                    </div>
                </div>
            </div>
        </article>
    );
}

function ToggleRow({ label, value, onChange, disabled }: { label: string; value: boolean; onChange?: (v: boolean) => void; disabled?: boolean }) {
    return (
        <div className="flex items-center justify-between gap-3 text-[12.5px] text-slate-700">
            <span>{label}</span>
            <Toggle value={value} onChange={onChange ?? (() => undefined)} disabled={disabled} ariaLabel={label} />
        </div>
    );
}
