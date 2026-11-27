// Sendwell: the warmup pool minimum, each pool's makeup, and the new-mailbox schedule.
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Request } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { parseSteps, whole } from "./poolGateForm";

interface Makeup {
    mailboxes: number;
    workspaces: number;
    domains: number;
    google: number;
    microsoft: number;
}

interface Readiness {
    pool_type: string;
    enabled: boolean;
    ready: boolean;
    makeup: Makeup;
    min_mailboxes: number;
    min_workspaces: number;
    min_domains: number;
    require_google_and_microsoft: boolean;
    missing?: string[];
    opened_at?: string;
}

interface NamedCount {
    name: string;
    count: number;
}

interface PoolRow {
    readiness: Readiness;
    breakdown: { workspaces: NamedCount[]; domains: NamedCount[]; providers: NamedCount[] };
}

interface Sections {
    new_mailbox_ramp: { enabled: boolean; steps: number[]; step_days: number };
    warmup_pool_gate: {
        enabled: boolean;
        min_mailboxes: number;
        min_workspaces: number;
        min_domains: number;
        require_google_and_microsoft: boolean;
    };
}

interface Form {
    rampEnabled: boolean;
    steps: string;
    stepDays: string;
    gateEnabled: boolean;
    minMailboxes: string;
    minWorkspaces: string;
    minDomains: string;
    requireBoth: boolean;
}

const POOLS_KEY = ["admin", "warmup", "pool-gate"] as const;
const SETTINGS_KEY = ["admin", "instance", "settings"] as const;

function toForm(s: Sections): Form {
    return {
        rampEnabled: s.new_mailbox_ramp.enabled,
        steps: s.new_mailbox_ramp.steps.join(", "),
        stepDays: String(s.new_mailbox_ramp.step_days),
        gateEnabled: s.warmup_pool_gate.enabled,
        minMailboxes: String(s.warmup_pool_gate.min_mailboxes),
        minWorkspaces: String(s.warmup_pool_gate.min_workspaces),
        minDomains: String(s.warmup_pool_gate.min_domains),
        requireBoth: s.warmup_pool_gate.require_google_and_microsoft,
    };
}

const MISSING: Record<string, (r: Readiness) => string> = {
    mailboxes: (r) => `${r.makeup.mailboxes} of ${r.min_mailboxes} mailboxes`,
    workspaces: (r) => `${r.makeup.workspaces} of ${r.min_workspaces} workspaces`,
    domains: (r) => `${r.makeup.domains} of ${r.min_domains} domains`,
    google: () => "no Google mailbox",
    microsoft: () => "no Microsoft mailbox",
};

function PoolCard({ row }: { row: PoolRow }) {
    const r = row.readiness;
    const status = !r.enabled ? "Gate off" : r.ready ? "Open" : "Waiting";
    const tone = !r.enabled ? "text-muted-foreground" : r.ready ? "text-emerald-600" : "text-amber-600";
    const top = (list: NamedCount[]) =>
        list.length === 0 ? "none" : list.slice(0, 6).map((n) => `${n.name} (${n.count})`).join(", ") + (list.length > 6 ? `, and ${list.length - 6} more` : "");
    return (
        <div className="rounded-lg border border-border p-3 text-sm">
            <div className="flex items-baseline justify-between gap-2">
                <div className="font-medium capitalize">{r.pool_type} pool</div>
                <div className={`text-xs font-medium ${tone}`}>{status}</div>
            </div>
            <div className="mt-1 text-xs text-muted-foreground">
                {r.makeup.mailboxes} mailboxes, {r.makeup.workspaces} workspaces, {r.makeup.domains} domains, {r.makeup.google} Google,{" "}
                {r.makeup.microsoft} Microsoft
            </div>
            {r.enabled && !r.ready && r.missing && r.missing.length > 0 && (
                <div className="mt-1 text-xs text-amber-700">Still needed: {r.missing.map((m) => MISSING[m]?.(r) ?? m).join(", ")}</div>
            )}
            {r.opened_at && new Date(r.opened_at).getFullYear() > 1970 && (
                <div className="mt-1 text-xs text-muted-foreground">First opened {new Date(r.opened_at).toLocaleString()}</div>
            )}
            <dl className="mt-2 space-y-0.5 text-xs">
                <div>
                    <dt className="inline text-muted-foreground">Workspaces: </dt>
                    <dd className="inline">{top(row.breakdown.workspaces)}</dd>
                </div>
                <div>
                    <dt className="inline text-muted-foreground">Domains: </dt>
                    <dd className="inline">{top(row.breakdown.domains)}</dd>
                </div>
                <div>
                    <dt className="inline text-muted-foreground">Providers: </dt>
                    <dd className="inline">{top(row.breakdown.providers)}</dd>
                </div>
            </dl>
        </div>
    );
}

function Field({ id, label, value, onChange, invalid, hint }: { id: string; label: string; value: string; onChange: (v: string) => void; invalid: boolean; hint: string }) {
    return (
        <label htmlFor={id} className="block text-xs">
            <span className="font-medium">{label}</span>
            <Input id={id} value={value} onChange={(e) => onChange(e.target.value)} aria-invalid={invalid} className="mt-1 h-8" />
            <span className={`mt-0.5 block ${invalid ? "text-destructive" : "text-muted-foreground"}`}>{hint}</span>
        </label>
    );
}

export function PoolGatePanel() {
    const qc = useQueryClient();
    const pools = useQuery({
        queryKey: POOLS_KEY,
        queryFn: () => Request<{ data: PoolRow[] }>({ method: "GET", url: "/admin/warmup/pool-gate", authorization: true }).then((r) => r.data),
    });
    const settings = useQuery({
        queryKey: SETTINGS_KEY,
        queryFn: () => Request<Sections>({ method: "GET", url: "/admin/instance/settings", authorization: true }),
    });
    const [form, setForm] = useState<Form | null>(null);
    useEffect(() => {
        if (settings.data?.new_mailbox_ramp && settings.data.warmup_pool_gate) setForm(toForm(settings.data));
    }, [settings.data]);

    const save = useMutation({
        mutationFn: (body: Sections) => Request<Sections>({ method: "PUT", url: "/admin/instance/settings", data: body, authorization: true }),
        onSuccess: (saved) => {
            qc.setQueryData(SETTINGS_KEY, saved);
            void qc.invalidateQueries({ queryKey: POOLS_KEY });
            toast.success("Warmup pool and new mailbox settings saved");
        },
        onError: (err: Error) => toast.error(err.message || "Could not save the settings"),
    });

    if (!form) return null;
    const steps = parseSteps(form.steps);
    const stepDays = whole(form.stepDays, 1, 30);
    const minMailboxes = whole(form.minMailboxes, 2, 1000);
    const minWorkspaces = whole(form.minWorkspaces, 1, 1000);
    const minDomains = whole(form.minDomains, 1, 1000);
    const valid = steps && stepDays && minMailboxes && minWorkspaces && minDomains;
    const set = (patch: Partial<Form>) => setForm({ ...form, ...patch });

    return (
        <section className="rounded-lg border border-border p-4">
            <div className="text-sm font-semibold">Pool minimum and new mailbox schedule</div>
            <p className="mt-0.5 text-xs text-muted-foreground">
                A small pool mostly measures how your own mailboxes treat each other, so new warmup conversations wait until the pool is
                big and varied enough. Replies to running conversations still go out. Every new mailbox also climbs a fixed campaign
                schedule from the day it is connected, warmed or not. Changes apply within a minute.
            </p>

            {pools.data && (
                <div className="mt-3 grid gap-3 md:grid-cols-2">
                    {pools.data.map((row) => (
                        <PoolCard key={row.readiness.pool_type} row={row} />
                    ))}
                </div>
            )}

            <div className="mt-4 grid gap-4 md:grid-cols-2">
                <div className="space-y-2">
                    <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-medium">Hold warmup until the pool meets the minimum</span>
                        <Switch checked={form.gateEnabled} onCheckedChange={(v) => set({ gateEnabled: v })} aria-label="Hold warmup until the pool meets the minimum" />
                    </div>
                    <Field id="pg-mailboxes" label="Mailboxes" value={form.minMailboxes} onChange={(v) => set({ minMailboxes: v })} invalid={!minMailboxes} hint="2 to 1000" />
                    <Field id="pg-workspaces" label="Workspaces" value={form.minWorkspaces} onChange={(v) => set({ minWorkspaces: v })} invalid={!minWorkspaces} hint="1 to 1000" />
                    <Field id="pg-domains" label="Sending domains" value={form.minDomains} onChange={(v) => set({ minDomains: v })} invalid={!minDomains} hint="1 to 1000" />
                    <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-medium">Require at least one Google and one Microsoft mailbox</span>
                        <Switch checked={form.requireBoth} onCheckedChange={(v) => set({ requireBoth: v })} aria-label="Require Google and Microsoft" />
                    </div>
                </div>
                <div className="space-y-2">
                    <div className="flex items-center justify-between gap-2">
                        <span className="text-xs font-medium">New mailbox schedule</span>
                        <Switch checked={form.rampEnabled} onCheckedChange={(v) => set({ rampEnabled: v })} aria-label="New mailbox schedule" />
                    </div>
                    <Field
                        id="nm-steps"
                        label="Campaign emails a day, per step"
                        value={form.steps}
                        onChange={(v) => set({ steps: v })}
                        invalid={!steps}
                        hint="Up to 12 rising numbers, for example 5, 10, 20, 30. After the last step a mailbox uses its own cap."
                    />
                    <Field id="nm-days" label="Days per step" value={form.stepDays} onChange={(v) => set({ stepDays: v })} invalid={!stepDays} hint="1 to 30. A bounce, complaint or spam placement adds 3 days." />
                </div>
            </div>

            <div className="mt-4 flex justify-end gap-2">
                <Button variant="outline" size="sm" disabled={save.isPending} onClick={() => settings.data && setForm(toForm(settings.data))}>
                    Reset
                </Button>
                <Button
                    size="sm"
                    disabled={!valid || save.isPending}
                    onClick={() =>
                        valid &&
                        save.mutate({
                            new_mailbox_ramp: { enabled: form.rampEnabled, steps, step_days: stepDays },
                            warmup_pool_gate: {
                                enabled: form.gateEnabled,
                                min_mailboxes: minMailboxes,
                                min_workspaces: minWorkspaces,
                                min_domains: minDomains,
                                require_google_and_microsoft: form.requireBoth,
                            },
                        })
                    }
                >
                    Save
                </Button>
            </div>
        </section>
    );
}
