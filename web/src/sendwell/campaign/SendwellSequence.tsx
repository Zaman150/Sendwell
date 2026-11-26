// The Sendwell campaign editor: a linear list of steps with the step's composer beside it, and the
// branching flow builder one switch away. Campaigns with branches open in the flow builder.
import React from "react";
import { useQueryClient } from "@tanstack/react-query";
import toast from "react-hot-toast/headless";
import { AlertTriangleIcon, CheckIcon, Loader2Icon, PlusIcon, XIcon } from "lucide-react";
import CampaignFlow from "@/components/app/campaigns/sequences/CampaignFlow";
import StepEmailArms from "@/components/app/campaigns/sequences/StepEmailArms";
import { WaitRow } from "@/components/app/campaigns/sequences/CampaignEditors";
import { conversationOpenerFor, conversationSubjectFor, earlierEmailsFor } from "@/components/app/campaigns/sequences/threading";
import { newBranchId } from "@/components/app/campaigns/sequences/campaignGraph";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import useSequences from "@/lib/api/hooks/app/campaigns/sequences/useSequences";
import useCreateSequence from "@/lib/api/hooks/app/campaigns/sequences/useCreateSequence";
import updateSequence from "@/lib/api/client/app/campaigns/sequences/updateSequence";
import useCampaignAnalytics from "@/lib/api/hooks/app/analytics/useCampaignAnalytics";
import runPreflight from "@/lib/api/client/app/campaigns/runPreflight";
import type { PreflightReport } from "@/lib/api/models/app/campaigns/Preflight";
import type Sequence from "@/lib/api/models/app/campaigns/sequences/Sequence";
import type { AppError } from "@/lib/api/client/normalizeError";
import buildError from "@/lib/helper/buildError";
import { usePermission } from "@/hooks/usePermission";
import { cn } from "@/lib/utils";
import { friendlyTokens, isLinear, waitLabel } from "./linear";

const CARD = "rounded-2xl border border-slate-200/80 bg-white shadow-[var(--sw-shadow-card)]";
const flowKey = (id: string) => `sendwell.campaign.${id}.flow`;

function readFlow(id: string): boolean {
    try {
        return localStorage.getItem(flowKey(id)) === "1";
    } catch {
        return false;
    }
}

export default function SendwellSequence({ campaignId }: { campaignId: string }) {
    const { data: steps } = useSequences(campaignId);
    const linear = isLinear(steps);
    const [flowChosen, setFlowChosen] = React.useState(() => readFlow(campaignId));
    const advanced = !linear || flowChosen;
    const chooseFlow = (on: boolean) => {
        setFlowChosen(on);
        try {
            localStorage.setItem(flowKey(campaignId), on ? "1" : "0");
        } catch {
            // Storage blocked: the choice lasts for this visit only.
        }
    };

    return (
        <div className="space-y-4">
            <CampaignStats campaignId={campaignId} />
            <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="text-[12.5px] text-slate-500">
                    {linear ? "Each step sends after the wait above it, in the same conversation unless it has its own subject." : "This campaign has branches, so it opens in the flow builder."}
                </p>
                <label className="flex items-center gap-2 text-[12.5px] font-medium text-slate-700">
                    <span>Advanced flow</span>
                    <Toggle value={advanced} onChange={chooseFlow} disabled={!linear} ariaLabel="Advanced flow" />
                </label>
            </div>
            {advanced ? <CampaignFlow key={campaignId} campaignId={campaignId} /> : <LinearEditor campaignId={campaignId} steps={steps} />}
        </div>
    );
}

function LinearEditor({ campaignId, steps }: { campaignId: string; steps: Sequence[] }) {
    const canEdit = usePermission("MANAGE_CAMPAIGNS");
    const qc = useQueryClient();
    const create = useCreateSequence(campaignId);
    const [selectedId, setSelectedId] = React.useState<string | null>(steps[0]?.id ?? null);
    const [adding, setAdding] = React.useState(false);
    const index = Math.max(0, steps.findIndex((s) => s.id === selectedId));
    const step = steps[index];
    const earlierEmails = React.useMemo(() => earlierEmailsFor(steps, index), [steps, index]);

    // A new step is wired after the current last one before anything shows it, as the flow builder does.
    const addStep = async () => {
        if (adding) return;
        setAdding(true);
        try {
            const last = steps[steps.length - 1];
            const created = (await create.mutateAsync()) as Sequence;
            if (last) await updateSequence(campaignId, last.id, { conditions: { branches: [{ branch_id: newBranchId(), target_step_id: created.id, conditions: [] }] } });
            await qc.invalidateQueries({ queryKey: ["campaigns", campaignId, "sequences"] });
            setSelectedId(created.id);
        } catch (err) {
            toast.error(buildError(err as AppError));
        } finally {
            setAdding(false);
        }
    };

    const saveWait = async (days: number) => {
        if (!step) return;
        try {
            await updateSequence(campaignId, step.id, { wait_after: days });
            await qc.invalidateQueries({ queryKey: ["campaigns", campaignId, "sequences"] });
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };

    return (
        <div className="grid grid-cols-1 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.6fr)] gap-4 items-start">
            <ol className="space-y-0" aria-label="Steps">
                {steps.map((s, i) => (
                    <li key={s.id}>
                        {i > 0 && <div className="ml-5 border-l-2 border-slate-200 py-2 pl-4 text-[12px] text-slate-500">{waitLabel(s)}</div>}
                        <button
                            type="button"
                            onClick={() => setSelectedId(s.id)}
                            aria-current={s.id === step?.id ? "step" : undefined}
                            className={cn(CARD, "w-full p-4 text-left transition-colors", s.id === step?.id ? "border-2 border-[var(--sw-brand)]" : "hover:border-slate-300")}
                        >
                            <span className="flex items-center gap-2.5">
                                <span className={cn("flex size-7 shrink-0 items-center justify-center rounded-lg text-[13px] font-bold", s.id === step?.id ? "bg-[var(--sw-brand)] text-[var(--sw-on-brand)]" : "bg-slate-100 text-slate-700")}>{i + 1}</span>
                                <span className="truncate text-[14px] font-semibold text-slate-900">{s.name || `Step ${i + 1}`}</span>
                            </span>
                            <span className="mt-2 block truncate text-[13px] text-slate-600">
                                {friendlyTokens(s.subject || (i > 0 ? `Re: ${conversationSubjectFor(steps, i) ?? "earlier email"}` : "No subject yet"))}
                            </span>
                        </button>
                    </li>
                ))}
                {canEdit && (
                    <li className="pt-3">
                        <button
                            type="button"
                            onClick={addStep}
                            disabled={adding}
                            className="flex h-11 w-full items-center justify-center gap-1.5 rounded-2xl border border-dashed border-slate-300 text-[13px] font-semibold text-slate-700 hover:bg-white disabled:opacity-60"
                        >
                            {adding ? <Loader2Icon className="w-4 h-4 animate-spin" aria-hidden /> : <PlusIcon className="w-4 h-4" aria-hidden />}
                            Add step
                        </button>
                    </li>
                )}
            </ol>
            <div className={cn(CARD, "p-4 min-w-0")}>
                {!step ? (
                    <p className="p-6 text-center text-[13px] text-slate-500">Add the first step to start writing.</p>
                ) : (
                    <fieldset disabled={!canEdit} className="contents">
                        {index > 0 && (
                            <div className="mb-3 flex items-center gap-3 rounded-xl bg-slate-50 px-3 py-2 text-[12.5px] text-slate-600">
                                <span className="shrink-0">Wait before this step</span>
                                <WaitRow value={step.wait_after} onCommit={saveWait} />
                            </div>
                        )}
                        <StepEmailArms
                            key={step.id}
                            campaignId={campaignId}
                            sequence={step}
                            index={index}
                            conversationSubject={conversationSubjectFor(steps, index)}
                            conversationOpener={conversationOpenerFor(steps, index)}
                            earlierEmails={earlierEmails}
                        />
                    </fieldset>
                )}
                <BeforeItSends campaignId={campaignId} />
            </div>
        </div>
    );
}

function CampaignStats({ campaignId }: { campaignId: string }) {
    const { data } = useCampaignAnalytics(campaignId);
    const s = data?.summary;
    const cells: { label: string; value: string; sub?: string }[] = [
        { label: "Sent", value: s ? s.emails_sent.toLocaleString() : "–" },
        { label: "Replies", value: s ? s.replies.toLocaleString() : "–", sub: s && s.emails_sent > 0 ? `${s.reply_rate.toFixed(1)}%` : undefined },
        { label: "Interested", value: s ? s.interested_leads.toLocaleString() : "–" },
        { label: "Bounced", value: s ? `${s.bounce_rate.toFixed(1)}%` : "–" },
        { label: "Unsubscribed", value: s ? s.unsubscribes.toLocaleString() : "–" },
    ];
    return (
        <dl className="grid grid-cols-2 sm:grid-cols-3 xl:grid-cols-5 gap-3">
            {cells.map((c) => (
                <div key={c.label} className={cn(CARD, "px-4 py-3")}>
                    <dt className="text-[12.5px] text-slate-500">{c.label}</dt>
                    <dd className="mt-1 font-display text-[24px] font-extrabold text-slate-900">
                        {c.value}
                        {c.sub && <span className="ml-1.5 text-[13px] font-semibold text-[var(--sw-brand-text)]">{c.sub}</span>}
                    </dd>
                </div>
            ))}
        </dl>
    );
}

/** The design's pre-send checklist, from the same checks the launch dialog runs. */
function BeforeItSends({ campaignId }: { campaignId: string }) {
    const [report, setReport] = React.useState<PreflightReport | null>(null);
    const [running, setRunning] = React.useState(false);
    const run = async () => {
        setRunning(true);
        try {
            setReport(await runPreflight(campaignId));
        } catch (err) {
            toast.error(buildError(err as AppError));
        } finally {
            setRunning(false);
        }
    };
    return (
        <section className="mt-4 rounded-2xl border border-slate-200 bg-slate-50 p-4" aria-label="Before it sends">
            <div className="flex items-center justify-between gap-3">
                <h3 className="text-[15px] font-extrabold text-slate-900">Before it sends</h3>
                <button type="button" onClick={run} disabled={running} className="h-8 rounded-lg border border-slate-300 bg-white px-3 text-[12.5px] font-semibold text-slate-900 hover:bg-slate-100 disabled:opacity-60">
                    {running ? "Checking…" : report ? "Check again" : "Run checks"}
                </button>
            </div>
            {!report && !running && <p className="mt-2 text-[12.5px] text-slate-500">Checks the schedule, limits, opt-out, tracking domain, copy and list before you launch.</p>}
            {report && (
                <ul className="mt-3 space-y-2">
                    {report.checks.map((c) => (
                        <li key={c.key} className="flex items-start gap-2.5 text-[13px]">
                            <span className={cn("mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full", c.passed ? "bg-[var(--sw-success-soft)] text-[var(--sw-success)]" : c.severity === "error" ? "bg-[var(--sw-danger-soft)] text-[var(--sw-danger)]" : "bg-[var(--sw-warning-soft)] text-[var(--sw-warning)]")}>
                                {c.passed ? <CheckIcon className="w-3 h-3" aria-hidden /> : c.severity === "error" ? <XIcon className="w-3 h-3" aria-hidden /> : <AlertTriangleIcon className="w-3 h-3" aria-hidden />}
                            </span>
                            <span className="text-slate-700">
                                {c.message}
                                {!c.passed && c.remediation && <span className="block text-[12px] text-slate-500">{c.remediation}</span>}
                            </span>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
