import { GaugeIcon, UsersIcon } from "lucide-react";
import type { ColdRampInfo, WarmupPoolReadiness } from "@/lib/api/models/app/analytics/AccountStatus";

// Sendwell: the new-mailbox schedule and a warmup pool still below its minimum.

export function NewMailboxRampNotice({ ramp }: { ramp: ColdRampInfo }) {
    const days = ramp.days_to_full_cap;
    return (
        <div className="px-5 py-4">
            <div className="rounded-md border border-sky-200 bg-sky-50 px-3 py-2.5 flex items-start gap-2">
                <GaugeIcon className="w-3.5 h-3.5 mt-px shrink-0 text-sky-600" />
                <div className="min-w-0">
                    <p className="text-[12.5px] font-medium text-sky-900">
                        New mailbox: {ramp.ceiling} of {ramp.mailbox_cap} campaign emails a day today
                    </p>
                    <p className="text-[11.5px] text-sky-800/90 leading-relaxed mt-0.5">
                        {ramp.held ? "A recent bounce, complaint or spam placement has paused the climb for 3 days. " : ""}
                        Every new mailbox follows the same starting schedule, in every campaign.
                        {days > 0 ? ` About ${days} clean ${days === 1 ? "day" : "days"} until it reaches ${ramp.mailbox_cap}.` : ""} This
                        paces sending; it does not guarantee inbox placement.
                    </p>
                </div>
            </div>
        </div>
    );
}

const MISSING_TEXT: Record<NonNullable<WarmupPoolReadiness["missing"]>[number], (p: WarmupPoolReadiness) => string> = {
    mailboxes: (p) => `${p.makeup.mailboxes} of ${p.min_mailboxes} mailboxes`,
    workspaces: (p) => `${p.makeup.workspaces} of ${p.min_workspaces} workspaces`,
    domains: (p) => `${p.makeup.domains} of ${p.min_domains} sending domains`,
    google: () => "no Google mailbox yet",
    microsoft: () => "no Microsoft mailbox yet",
};

export function PoolWaitNotice({ pool }: { pool: WarmupPoolReadiness }) {
    const missing = (pool.missing ?? []).map((m) => MISSING_TEXT[m](pool));
    return (
        <div className="px-5 py-4">
            <div className="rounded-md border border-amber-200 bg-amber-50 px-3 py-2.5 flex items-start gap-2">
                <UsersIcon className="w-3.5 h-3.5 mt-px shrink-0 text-amber-600" />
                <div className="min-w-0">
                    <p className="text-[12.5px] font-medium text-amber-900">
                        Waiting for the warmup pool ({pool.makeup.mailboxes} of {pool.min_mailboxes} mailboxes)
                    </p>
                    <p className="text-[11.5px] text-amber-800/90 leading-relaxed mt-0.5">
                        Warmup starts new conversations once the pool is big and varied enough to be worth warming in.
                        {missing.length > 0 ? ` Still needed: ${missing.join(", ")}.` : ""} Until then this mailbox starts no
                        new warmup conversations and its warmup ramp does not advance. Replies to conversations already
                        running still go out.
                    </p>
                </div>
            </div>
        </div>
    );
}
