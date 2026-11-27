// The Sendwell mailboxes view: a summary of every sender, their domains' DNS, and one card per mailbox.
import { Link } from "@tanstack/react-router";
import type Inbox from "@/lib/api/models/app/emails/Inbox";
import type AccountStatus from "@/lib/api/models/app/analytics/AccountStatus";
import type { MailboxWarmup } from "@/lib/mailboxWarmup";
import { cn } from "@/lib/utils";
import { mailboxState, providerLabel, summarize, domainChecks, healthBand, type MailboxState } from "./mailboxMath";

const CARD = "rounded-2xl border border-slate-200/80 bg-white shadow-[var(--sw-shadow-card)]";

export function Ring({ score, size = 56, stroke = 5, dark = false }: { score: number | null; size?: number; stroke?: number; dark?: boolean }) {
    const r = size / 2 - stroke;
    const c = 2 * Math.PI * r;
    const band = healthBand(score);
    const color = band === "green" ? "var(--color-emerald-500)" : band === "amber" ? "var(--color-amber-500)" : "var(--sw-danger)";
    return (
        <svg viewBox={`0 0 ${size} ${size}`} style={{ width: size, height: size }} className="shrink-0" role="img" aria-label={score === null ? "No score yet" : `Health ${score}`}>
            <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke={dark ? "rgb(255 255 255 / 0.12)" : "var(--color-slate-200)"} strokeWidth={stroke} />
            {score !== null && (
                <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke={color} strokeWidth={stroke} strokeLinecap="round"
                    strokeDasharray={`${(c * score) / 100} ${c}`} transform={`rotate(-90 ${size / 2} ${size / 2})`} />
            )}
            <text x="50%" y="50%" dy="0.35em" textAnchor="middle" className={cn("font-display font-extrabold", dark ? "fill-white" : "fill-slate-900")} style={{ fontSize: size * 0.3 }}>
                {score ?? "–"}
            </text>
        </svg>
    );
}

interface Row {
    mailbox: Inbox;
    status?: AccountStatus;
    warmup: MailboxWarmup;
}

/** The dark summary card and the domains card from the design. */
export function MailboxSummary({ rows }: { rows: Row[] }) {
    const s = summarize(rows);
    const domains = domainChecks(rows.map((r) => r.mailbox));
    return (
        <div className="grid grid-cols-1 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] gap-4 px-5 pt-5">
            <section aria-label="All senders" className="rounded-2xl bg-[var(--sw-ink)] p-6 text-white flex flex-wrap items-center gap-8 dark:bg-slate-100">
                <div className="flex flex-col items-center">
                    <Ring score={s.avgHealth} size={112} stroke={10} dark />
                    <span className="mt-1 text-[12px] text-white/60">avg health</span>
                </div>
                <dl className="grid grid-cols-2 gap-x-10 gap-y-4">
                    <Stat label="Inbox rate · 7d" value={s.inboxRate === null ? "Building data" : `${s.inboxRate}%`} />
                    <Stat label="Sent today" value={`${s.sentToday.toLocaleString()}`} sub={s.capToday > 0 ? `/ ${s.capToday.toLocaleString()}` : undefined} />
                    <Stat label="Warmup today" value={s.warmupToday.toLocaleString()} />
                    <Stat label="Need attention" value={String(s.attention)} accent={s.attention > 0} />
                </dl>
            </section>
            <section aria-label="Domains" className={cn(CARD, "p-6")}>
                <div className="flex items-center justify-between">
                    <h2 className="text-[19px] font-extrabold text-slate-900">Domains</h2>
                    <Link to="/app/emails/domains" className="text-[13px] font-semibold text-[var(--sw-brand-text)] hover:underline">Sending domains</Link>
                </div>
                <ul className="mt-3 divide-y divide-slate-100">
                    {domains.length === 0 && <li className="py-3 text-[13px] text-slate-500">Domains appear once a mailbox is connected.</li>}
                    {domains.map((d) => (
                        <li key={d.domain} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                            <span className="text-[13.5px] font-semibold text-slate-900">{d.domain}</span>
                            <span className="flex flex-wrap gap-1.5">
                                {d.checked ? (
                                    <>
                                        <Check ok={d.spf} label="SPF" />
                                        <Check ok={d.dkim} label="DKIM" />
                                        <Check ok={d.dmarc && d.dmarcPolicy !== "none"} label={d.dmarc && d.dmarcPolicy === "none" ? "DMARC p=none" : "DMARC"} />
                                    </>
                                ) : (
                                    <span className="text-[12px] text-slate-500">Not checked yet</span>
                                )}
                            </span>
                        </li>
                    ))}
                </ul>
            </section>
        </div>
    );
}

function Stat({ label, value, sub, accent = false }: { label: string; value: string; sub?: string; accent?: boolean }) {
    return (
        <div>
            <dt className="text-[12.5px] text-white/60">{label}</dt>
            <dd className={cn("font-display text-[28px] font-extrabold leading-tight", accent && "text-[var(--sw-brand)]")}>
                {value}
                {sub && <span className="ml-1 text-[15px] font-semibold text-white/60">{sub}</span>}
            </dd>
        </div>
    );
}

function Check({ ok, label }: { ok: boolean; label: string }) {
    return (
        <span className={cn("inline-flex items-center rounded-md px-2 py-0.5 text-[11.5px] font-semibold", ok ? "bg-[var(--sw-success-soft)] text-[var(--sw-success)]" : "bg-[var(--sw-warning-soft)] text-[var(--sw-warning)]")}>
            {label}
        </span>
    );
}

const STATE_CHIP: Record<MailboxState, { text: string; cls: string }> = {
    sending: { text: "Sending", cls: "bg-[var(--sw-success-soft)] text-[var(--sw-success)]" },
    warming: { text: "Warming", cls: "bg-[var(--sw-warning-soft)] text-[var(--sw-warning)]" },
    idle: { text: "Idle", cls: "bg-slate-100 text-slate-600" },
    attention: { text: "Needs attention", cls: "bg-[var(--sw-danger-soft)] text-[var(--sw-danger)]" },
    off: { text: "Off", cls: "bg-slate-100 text-slate-600" },
};

/** One card per mailbox; opening a card opens the same detail drawer as the table. */
export function MailboxCards({ rows, onOpen }: { rows: Row[]; onOpen: (id: string) => void }) {
    return (
        <ul className="grid grid-cols-1 md:grid-cols-2 2xl:grid-cols-3 gap-4 p-5">
            {rows.map((r) => {
                const state = mailboxState(r);
                const usage = r.status?.daily_usage;
                const cap = usage?.campaign_limit ?? r.mailbox.campaign_limit;
                const sent = usage?.campaign_sent ?? 0;
                const inbox = r.status?.warmup_placement?.inbox_rate;
                const issue = state === "attention" ? (r.status?.errors?.[0]?.title ?? r.status?.health?.issues?.[0] ?? r.mailbox.auth_reason) : undefined;
                return (
                    <li key={r.mailbox.id}>
                        <button
                            type="button"
                            onClick={() => onOpen(r.mailbox.id)}
                            className={cn(CARD, "w-full h-full p-5 text-left transition-shadow hover:shadow-[var(--sw-shadow-raised)] focus-visible:outline-2 focus-visible:outline-offset-2", state === "attention" && "border-[var(--sw-danger)]/40")}
                        >
                            <div className="flex items-center gap-3">
                                <Ring score={r.status?.health?.score ?? null} />
                                <div className="min-w-0 flex-1">
                                    <div className="truncate text-[14px] font-semibold text-slate-900">{r.mailbox.email}</div>
                                    <div className="text-[12.5px] text-slate-500">{providerLabel(r.mailbox)}</div>
                                </div>
                                <span className={cn("shrink-0 rounded-md px-2 py-0.5 text-[11.5px] font-semibold", STATE_CHIP[state].cls)}>{STATE_CHIP[state].text}</span>
                            </div>
                            {issue ? (
                                <p className="mt-4 text-[13px] leading-relaxed text-slate-700">{issue}</p>
                            ) : (
                                <>
                                    <div className="mt-4 flex items-center justify-between text-[12.5px] text-slate-700">
                                        <span>Sent today</span>
                                        <span className="font-semibold tabular-nums text-slate-900">{sent} / {cap}</span>
                                    </div>
                                    <div className="mt-1.5 h-1.5 rounded-full bg-slate-200">
                                        <div className="h-full rounded-full bg-[var(--sw-brand)]" style={{ width: `${cap > 0 ? Math.min(100, (sent / cap) * 100) : 0}%` }} />
                                    </div>
                                    <div className="mt-3 flex items-center justify-between text-[12.5px] text-slate-600">
                                        <span>{inbox == null ? "Inbox rate building" : `Inbox rate ${Math.round(inbox)}%`}</span>
                                        <span>{r.warmup.activity === "active" ? `Warmup on · ${r.warmup.info?.target_volume ?? r.mailbox.warmup_base}/day` : "Warmup off"}</span>
                                    </div>
                                </>
                            )}
                        </button>
                    </li>
                );
            })}
        </ul>
    );
}
