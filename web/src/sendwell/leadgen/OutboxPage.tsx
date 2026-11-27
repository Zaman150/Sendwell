// Outbox: everything waiting for a person before it is sent. Campaigns in
// approval mode hold each lead's emails until approved; AI reply drafts wait in
// the inbox; one switch pauses all campaign sending for the workspace.
import React from "react";
import toast from "react-hot-toast/headless";
import { Link } from "@tanstack/react-router";
import { AlertTriangleIcon, ArrowRightIcon, MessageSquareTextIcon, PauseCircleIcon, PlayCircleIcon } from "lucide-react";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { NoAccess } from "@/components/layout/NoAccess";
import { usePermission } from "@/hooks/usePermission";
import { useConfirm } from "@/hooks/context/confirm";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { useOutbox, useUpdateOutbox } from "./api";

const CARD = "rounded-xl border border-slate-200 bg-white p-4";

export default function OutboxPage() {
    const canView = usePermission("VIEW_CAMPAIGNS");
    const canSend = usePermission("SEND_CAMPAIGNS");
    const outbox = useOutbox();
    const update = useUpdateOutbox();
    const confirm = useConfirm();
    if (!canView) return <NoAccess feature="Outbox" permissionLabel="View campaigns" />;
    const data = outbox.data;
    const paused = !!data?.controls.paused_at;
    const instancePaused = !!data?.controls.instance_paused_at;
    const waiting = data?.campaigns.reduce((n, c) => n + c.waiting, 0) ?? 0;

    const run = async (body: Parameters<typeof update.mutateAsync>[0], done: string) => {
        try {
            await update.mutateAsync(body);
            toast.success(done);
        } catch (err) {
            toast.error(buildError(err as AppError));
        }
    };

    return (
        <div className="max-w-4xl space-y-5 p-6">
            <header className="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h1 className="text-[22px] font-extrabold text-slate-900">Outbox</h1>
                    <p className="mt-1 text-[13px] text-slate-500">Emails and reply drafts waiting for someone to approve them, and the switch that stops all sending.</p>
                </div>
                {canSend && data && (
                    <button
                        type="button"
                        onClick={() =>
                            paused
                                ? run({ paused: false }, "Sending resumed.")
                                : confirm.show("Pause all campaign sending for this workspace? Nothing is sent until you resume.", async () => {
                                      await run({ paused: true }, "Sending paused.");
                                  })
                        }
                        className={cn(
                            "inline-flex h-8 items-center gap-1.5 rounded-md px-3 text-[12.5px] font-semibold",
                            paused ? "bg-sky-600 text-white" : "border border-rose-200 text-rose-700 hover:bg-rose-50",
                        )}
                    >
                        {paused ? <PlayCircleIcon className="h-4 w-4" aria-hidden /> : <PauseCircleIcon className="h-4 w-4" aria-hidden />}
                        {paused ? "Resume sending" : "Pause all sending"}
                    </button>
                )}
            </header>

            {(paused || instancePaused) && (
                <div className="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 p-3 text-[12.5px] text-amber-900">
                    <AlertTriangleIcon className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" aria-hidden />
                    <p>
                        {instancePaused
                            ? `An administrator paused sending on this whole instance${data?.controls.instance_paused_reason ? `: ${data.controls.instance_paused_reason}` : "."}`
                            : "Campaign sending is paused for this workspace."}{" "}
                        Campaigns stay active and pick up where they left off once sending resumes.
                    </p>
                </div>
            )}

            <section className={cn(CARD, "flex items-center justify-between gap-3")}>
                <div>
                    <div className="text-[13px] font-semibold text-slate-900">New campaigns start in approval mode</div>
                    <p className="text-[12px] text-slate-500">Each lead&apos;s emails wait for approval. Turn Autopilot on per campaign once you trust it.</p>
                </div>
                <Toggle
                    value={data?.controls.approval_default ?? true}
                    disabled={!canSend || !data}
                    onChange={(v) => run({ approval_default: v }, v ? "New campaigns start in approval mode." : "New campaigns start on Autopilot.")}
                    ariaLabel="New campaigns start in approval mode"
                />
            </section>

            <section className="grid gap-3 sm:grid-cols-2">
                <div className={CARD}>
                    <div className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Leads waiting</div>
                    <div className="mt-1 text-[26px] font-extrabold text-slate-900 tabular-nums">{outbox.isLoading ? "…" : waiting}</div>
                </div>
                <Link to="/app/unibox/{-$scope}/{-$threadId}" params={{ scope: undefined, threadId: undefined }} className={cn(CARD, "group flex items-center justify-between hover:border-slate-300")}>
                    <div>
                        <div className="text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">AI reply drafts</div>
                        <div className="mt-1 text-[26px] font-extrabold text-slate-900 tabular-nums">{outbox.isLoading ? "…" : (data?.reply_drafts ?? 0)}</div>
                    </div>
                    <MessageSquareTextIcon className="h-5 w-5 text-slate-300 group-hover:text-slate-500" aria-hidden />
                </Link>
            </section>

            <section className={cn(CARD, "p-0 overflow-hidden")}>
                <div className="border-b border-slate-100 px-4 py-3 text-[13px] font-semibold text-slate-900">Campaigns in approval mode</div>
                {outbox.isLoading ? (
                    <div className="h-24 animate-pulse bg-slate-50" />
                ) : !data || data.campaigns.length === 0 ? (
                    <p className="px-4 py-6 text-[12.5px] text-slate-500">Nothing is waiting. Campaigns on Autopilot send without approval.</p>
                ) : (
                    <ul>
                        {data.campaigns.map((c) => (
                            <li key={c.campaign_id} className="border-b border-slate-100 last:border-0">
                                <Link
                                    to="/app/campaigns/$id/review"
                                    params={{ id: c.campaign_id }}
                                    className="flex items-center gap-3 px-4 py-3 hover:bg-slate-50"
                                >
                                    <div className="min-w-0 flex-1">
                                        <div className="truncate text-[13px] font-medium text-slate-900">{c.campaign_name}</div>
                                        <div className="text-[12px] text-slate-500">
                                            {c.status} · {c.autopilot ? "Autopilot" : "Approval mode"}
                                            {c.flagged > 0 && <span className="text-rose-600"> · {c.flagged} held by the pre-send check</span>}
                                        </div>
                                    </div>
                                    <span className="rounded-full bg-sky-50 px-2 py-0.5 text-[12px] font-semibold text-sky-700 tabular-nums">{c.waiting} waiting</span>
                                    <ArrowRightIcon className="h-4 w-4 text-slate-400" aria-hidden />
                                </Link>
                            </li>
                        ))}
                    </ul>
                )}
            </section>
        </div>
    );
}
