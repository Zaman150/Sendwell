// The Sendwell home: this week at a glance, the replies waiting on someone, campaigns and sender health.
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { PlusIcon, SearchIcon } from "lucide-react";
import { useUserProfile } from "@/hooks/context/user";
import { useAppStore } from "@/stores";
import useDashboard from "@/lib/api/hooks/app/analytics/useDashboard";
import useAgentDrafts from "@/lib/api/hooks/app/unibox/useAgentDrafts";
import useUniboxOverview from "@/lib/api/hooks/app/unibox/useUniboxOverview";
import useMeetingsSummary from "@/lib/api/hooks/app/meetings/useMeetingsSummary";
import useEmails from "@/lib/api/hooks/app/emails/useEmails";
import useAccountStatuses from "@/lib/api/hooks/app/analytics/useAccountStatuses";
import { NewCampaignDialog } from "@/components/app/campaigns/NewCampaignDialog";
import type { DashboardDailyStats } from "@/lib/api/models/app/analytics/DashboardOverview";
import { cn } from "@/lib/utils";
import { dailySeries, greeting, smoothPath, sumOver, weekChange } from "./dashboardMath";

const CARD = "rounded-2xl border border-slate-200/80 bg-white shadow-[var(--sw-shadow-card)]";
const BOUNCE_LIMIT = 5; // percent; matches the warmup pool's quarantine band

export default function DashboardPage() {
    const { user } = useUserProfile();
    const openPalette = useAppStore((s) => s.setCommandPaletteOpen);
    const [newOpen, setNewOpen] = useState(false);
    const month = useDashboard("30d");
    const week = useDashboard("7d");
    const drafts = useAgentDrafts();
    const overview = useUniboxOverview();
    const meetings = useMeetingsSummary();

    const days30 = useMemo(() => dailySeries(month.data?.daily_trend ?? [], 30), [month.data]);
    const sent = weekChange(days30, "sent");
    const replies = weekChange(days30, "replies");
    const replyRate = sent.current > 0 ? (replies.current / sent.current) * 100 : null;
    const interested = overview.data ? (overview.data.categories.find((c) => c.title.toLowerCase() === "interested")?.total ?? 0) : null;
    const pending = drafts.data?.data ?? [];
    const sending = month.data?.overall_stats.active_campaigns ?? 0;

    return (
        <div className="min-h-full bg-slate-50 px-4 py-6 md:px-8 md:py-8">
            <div className="mx-auto max-w-[1280px] space-y-5">
                <header className="flex flex-wrap items-start justify-between gap-4">
                    <div>
                        <h1 className="text-[28px] md:text-[32px] font-extrabold text-slate-900 leading-tight">
                            {greeting(new Date())}, {user.first_name || "there"}
                        </h1>
                        <p className="mt-1 text-[14px] text-slate-500">
                            {sending} {sending === 1 ? "campaign" : "campaigns"} sending
                            {pending.length > 0 && ` · ${pending.length} ${pending.length === 1 ? "reply has" : "replies have"} a draft ready`}
                        </p>
                    </div>
                    <div className="flex items-center gap-2">
                        <button
                            type="button"
                            onClick={() => openPalette(true)}
                            className="hidden sm:flex h-10 w-64 items-center gap-2 rounded-xl border border-slate-200 bg-white px-3 text-[13px] text-slate-400 hover:border-slate-300"
                        >
                            <SearchIcon className="w-4 h-4" aria-hidden />
                            Search leads, replies, campaigns
                        </button>
                        <button
                            type="button"
                            onClick={() => setNewOpen(true)}
                            className="flex h-10 items-center gap-1.5 rounded-xl bg-sky-600 px-4 text-[13.5px] font-semibold text-white"
                        >
                            <PlusIcon className="w-4 h-4" aria-hidden />
                            New campaign
                        </button>
                    </div>
                </header>

                <section aria-label="This week" className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
                    <Kpi label="Emails sent · 7 days" value={sent.current.toLocaleString()} spark={days30.slice(-7).map((d) => d.sent)}
                        chip={sent.change === null ? undefined : { text: `${sent.change >= 0 ? "+" : ""}${sent.change}% vs last week`, tone: sent.change >= 0 ? "good" : "warn" }} loading={month.isLoading} />
                    <Kpi label="Replies · 7 days" value={replies.current.toLocaleString()} spark={days30.slice(-7).map((d) => d.replies)}
                        chip={replyRate === null ? undefined : { text: `${replyRate.toFixed(1)}% reply rate`, tone: "brand" }} loading={month.isLoading} />
                    <Kpi label="Interested" value={interested === null ? "–" : interested.toLocaleString()}
                        chip={meetings.data ? { text: `${meetings.data.upcoming} upcoming ${meetings.data.upcoming === 1 ? "meeting" : "meetings"}`, tone: "good" } : undefined} loading={overview.isLoading} />
                    <Kpi label="Bounce rate · 7 days" value={week.data ? `${week.data.overall_stats.bounce_rate.toFixed(1)}%` : "–"}
                        chip={week.data ? (week.data.overall_stats.bounce_rate < BOUNCE_LIMIT ? { text: `Under the ${BOUNCE_LIMIT}% limit`, tone: "good" } : { text: `Over the ${BOUNCE_LIMIT}% limit`, tone: "bad" }) : undefined}
                        loading={week.isLoading} />
                </section>

                <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)] gap-4">
                    <RepliesChart month={month.data?.daily_trend ?? []} />
                    <NeedsYou drafts={pending} loading={drafts.isLoading} />
                </div>

                <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)] gap-4">
                    <CampaignsCard rows={month.data?.top_campaigns ?? []} loading={month.isLoading} />
                    <MailboxHealth />
                </div>
            </div>
            <NewCampaignDialog open={newOpen} draftId={null} onClose={() => setNewOpen(false)} />
        </div>
    );
}

type Tone = "good" | "warn" | "bad" | "brand";
const TONE: Record<Tone, string> = {
    good: "bg-[var(--sw-success-soft)] text-[var(--sw-success)]",
    warn: "bg-[var(--sw-warning-soft)] text-[var(--sw-warning)]",
    bad: "bg-[var(--sw-danger-soft)] text-[var(--sw-danger)]",
    brand: "bg-[var(--sw-brand-soft)] text-[var(--sw-brand-text)]",
};

function Chip({ text, tone }: { text: string; tone: Tone }) {
    return <span className={cn("inline-flex items-center rounded-md px-2 py-0.5 text-[11.5px] font-semibold", TONE[tone])}>{text}</span>;
}

function Kpi({ label, value, spark, chip, loading }: { label: string; value: string; spark?: number[]; chip?: { text: string; tone: Tone }; loading: boolean }) {
    return (
        <div className={cn(CARD, "p-5")}>
            <div className="text-[13px] text-slate-500">{label}</div>
            <div className="mt-2 flex items-end justify-between gap-3">
                <div className={cn("font-display text-[30px] font-extrabold leading-none text-slate-900", loading && "opacity-40")}>{value}</div>
                {spark && spark.some((v) => v > 0) && <Sparkline values={spark} />}
            </div>
            <div className="mt-3 h-6">{chip && <Chip {...chip} />}</div>
        </div>
    );
}

function Sparkline({ values }: { values: number[] }) {
    const max = Math.max(...values, 1);
    const points = values.map((v, i) => `${(i / Math.max(values.length - 1, 1)) * 92 + 2},${28 - (v / max) * 24}`).join(" ");
    return (
        <svg viewBox="0 0 96 30" className="w-24 h-8 shrink-0" aria-hidden>
            <polyline points={points} fill="none" stroke="var(--sw-brand)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
    );
}

const RANGES = [
    { id: "7D", days: 7, period: "30d" },
    { id: "30D", days: 30, period: "90d" },
    { id: "90D", days: 90, period: "90d" },
] as const;

function RepliesChart({ month }: { month: DashboardDailyStats[] }) {
    const [range, setRange] = useState<(typeof RANGES)[number]>(RANGES[0]);
    const quarter = useDashboard("90d");
    const source = range.period === "30d" ? month : (quarter.data?.daily_trend ?? []);
    const span = range.period === "30d" ? 30 : 90;
    const all = dailySeries(source, span);
    const current = all.slice(-range.days);
    const previous = all.length >= range.days * 2 ? all.slice(-range.days * 2, -range.days) : null;
    const total = sumOver(current, "replies");
    const prevTotal = previous ? sumOver(previous, "replies") : null;
    const max = Math.max(...current.map((d) => d.replies), ...(previous ?? []).map((d) => d.replies), 1);
    const x = (i: number) => (i / Math.max(current.length - 1, 1)) * 600;
    const y = (v: number) => 170 - (v / max) * 150;
    const line = smoothPath(current.map((d, i) => [x(i), y(d.replies)]));
    const prevLine = previous ? smoothPath(previous.map((d, i) => [x(i), y(d.replies)])) : undefined;
    const labels = current.length <= 7 ? current : current.filter((_, i) => i % Math.ceil(current.length / 7) === 0);

    return (
        <section className="rounded-2xl bg-[var(--sw-ink)] p-6 text-white dark:bg-slate-100" aria-label="Replies">
            <div className="flex items-start justify-between gap-4">
                <div>
                    <div className="text-[13px] text-white/70">Replies · {range.id === "7D" ? "this week" : `last ${range.days} days`}</div>
                    <div className="mt-1 flex items-baseline gap-3">
                        <span className="font-display text-[40px] font-extrabold leading-none">{total.toLocaleString()}</span>
                        {prevTotal !== null && (
                            <span className="text-[14px] font-semibold text-[var(--sw-brand)]">
                                {total - prevTotal >= 0 ? "+" : ""}{total - prevTotal} vs previous {range.days} days
                            </span>
                        )}
                    </div>
                </div>
                <div role="radiogroup" aria-label="Range" className="flex rounded-xl bg-white/10 p-1">
                    {RANGES.map((r) => (
                        <button
                            key={r.id}
                            type="button"
                            role="radio"
                            aria-checked={r.id === range.id}
                            onClick={() => setRange(r)}
                            className={cn("h-8 px-3 rounded-lg text-[12.5px] font-semibold", r.id === range.id ? "bg-[var(--sw-brand)] text-[var(--sw-on-brand)]" : "text-white/70 hover:text-white")}
                        >
                            {r.id}
                        </button>
                    ))}
                </div>
            </div>
            <svg viewBox="-4 0 608 190" className="mt-6 w-full h-48" role="img" aria-label={`Replies per day, ${total} in total`}>
                {[20, 70, 120, 170].map((g) => <line key={g} x1="0" x2="600" y1={g} y2={g} stroke="rgb(255 255 255 / 0.08)" />)}
                {current.length > 1 && <path d={`${line} L600,170 L0,170 Z`} fill="var(--sw-brand)" opacity="0.18" />}
                {prevLine && <path d={prevLine} fill="none" stroke="rgb(255 255 255 / 0.45)" strokeWidth="2" strokeDasharray="6 6" />}
                {current.length > 1 && <path d={line} fill="none" stroke="var(--sw-brand)" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" />}
            </svg>
            <div className="mt-2 flex justify-between text-[12px] text-white/60">
                {labels.map((d) => (
                    <span key={d.date}>{new Date(`${d.date}T12:00:00`).toLocaleDateString(undefined, range.days === 7 ? { weekday: "short" } : { day: "numeric", month: "short" })}</span>
                ))}
            </div>
            <div className="mt-4 flex items-center gap-5 text-[12.5px] text-white/80">
                <span className="flex items-center gap-2"><span className="h-0.5 w-5 rounded bg-[var(--sw-brand)]" />Replies</span>
                {previous && <span className="flex items-center gap-2"><span className="w-5 border-t-2 border-dashed border-white/50" />Previous {range.days} days</span>}
            </div>
        </section>
    );
}

interface DraftRow {
    id: string;
    thread_id: string;
    to_addr: string;
    subject: string;
    body: string;
    intent_class: string;
}

function NeedsYou({ drafts, loading }: { drafts: DraftRow[]; loading: boolean }) {
    return (
        <section className={cn(CARD, "p-6 flex flex-col")} aria-label="Needs you">
            <div className="flex items-center justify-between">
                <h2 className="text-[19px] font-extrabold text-slate-900">Needs you</h2>
                {drafts.length > 0 && <Chip text={`${drafts.length} waiting`} tone="brand" />}
            </div>
            <div className="mt-4 flex-1 space-y-2">
                {loading && <div className="h-20 rounded-xl bg-slate-100 animate-pulse" />}
                {!loading && drafts.length === 0 && (
                    <p className="text-[13px] text-slate-500">No reply is waiting on you. Drafts the inbox agent writes show up here for approval.</p>
                )}
                {drafts.slice(0, 3).map((d, i) => (
                    <Link
                        key={d.id}
                        to="/app/unibox/{-$scope}/{-$threadId}"
                        params={{ scope: undefined, threadId: d.thread_id }}
                        className={cn("flex gap-3 rounded-xl p-3 transition-colors", i === 0 ? "bg-[var(--sw-brand-soft)]" : "hover:bg-slate-50")}
                    >
                        <span className={cn("flex size-10 shrink-0 items-center justify-center rounded-full text-[13px] font-bold", i === 0 ? "bg-[var(--sw-brand)] text-[var(--sw-on-brand)]" : "bg-slate-100 text-slate-700")}>
                            {d.to_addr.slice(0, 2).toUpperCase()}
                        </span>
                        <span className="min-w-0">
                            <span className="block truncate text-[13.5px] font-semibold text-slate-900">{d.to_addr}</span>
                            <span className="block truncate text-[13px] text-slate-600">{d.subject || "(no subject)"}</span>
                            <span className="text-[12px] font-semibold text-[var(--sw-brand-text)]">{intentLabel(d.intent_class)} · draft ready</span>
                        </span>
                    </Link>
                ))}
            </div>
            <Link to="/app/unibox/{-$scope}/{-$threadId}" params={{ scope: undefined, threadId: undefined }} className="mt-4 text-[13px] font-semibold text-[var(--sw-brand-text)] underline underline-offset-4">
                Open inbox →
            </Link>
        </section>
    );
}

function intentLabel(intent: string): string {
    const known: Record<string, string> = { positive: "Interested", interested: "Interested", neutral: "Question", question: "Question", meeting: "Wants a call" };
    return known[intent] ?? (intent ? intent.replace(/_/g, " ").replace(/^./, (c) => c.toUpperCase()) : "Reply");
}

interface CampaignRow {
    campaign_id: string;
    name: string;
    status: string;
    emails_sent: number;
    reply_rate: number;
}

function CampaignsCard({ rows, loading }: { rows: CampaignRow[]; loading: boolean }) {
    return (
        <section className={cn(CARD, "p-6")} aria-label="Campaigns">
            <div className="flex items-center justify-between">
                <h2 className="text-[19px] font-extrabold text-slate-900">Campaigns</h2>
                <Link to="/app/campaigns" className="text-[13px] font-semibold text-[var(--sw-brand-text)] underline underline-offset-4">See all</Link>
            </div>
            <table className="mt-4 w-full text-left text-[13px]">
                <thead className="text-[12px] text-slate-500">
                    <tr className="border-b border-slate-200">
                        <th className="py-2 font-medium">Campaign</th>
                        <th className="py-2 font-medium">Sent · 30 days</th>
                        <th className="py-2 font-medium">Reply rate</th>
                        <th className="py-2 font-medium">Status</th>
                    </tr>
                </thead>
                <tbody>
                    {loading && <tr><td colSpan={4} className="py-6"><div className="h-6 rounded bg-slate-100 animate-pulse" /></td></tr>}
                    {!loading && rows.length === 0 && (
                        <tr><td colSpan={4} className="py-6 text-slate-500">No campaign has sent in the last 30 days.</td></tr>
                    )}
                    {rows.slice(0, 5).map((c) => (
                        <tr key={c.campaign_id} className="border-b border-slate-100 last:border-0">
                            <td className="py-3 pr-3">
                                <Link to="/app/campaigns/$id" params={{ id: c.campaign_id }} className="font-semibold text-slate-900 hover:underline">{c.name}</Link>
                            </td>
                            <td className="py-3 pr-3 tabular-nums text-slate-700">{c.emails_sent.toLocaleString()}</td>
                            <td className="py-3 pr-3 tabular-nums text-slate-900 font-semibold">{c.reply_rate.toFixed(1)}%</td>
                            <td className="py-3"><StatusChip status={c.status} /></td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </section>
    );
}

function StatusChip({ status }: { status: string }) {
    const map: Record<string, { text: string; tone: Tone }> = {
        active: { text: "Sending", tone: "good" },
        paused: { text: "Paused", tone: "warn" },
        completed: { text: "Done", tone: "brand" },
        draft: { text: "Draft", tone: "brand" },
    };
    const s = map[status] ?? (status.startsWith("paused") ? { text: "Paused", tone: "warn" as Tone } : { text: status.replace(/_/g, " "), tone: "warn" as Tone });
    return <Chip {...s} />;
}

function MailboxHealth() {
    const { emails } = useEmails({ query: "", tag: "" });
    const ids = useMemo(() => emails.map((e) => e.id), [emails]);
    const statuses = useAccountStatuses(ids);
    const byId = useMemo(() => new Map(statuses.data.map((s) => [s.id, s])), [statuses.data]);
    const scored = emails
        .map((e) => ({ email: e.email, score: byId.get(e.id)?.health?.score, inbox: byId.get(e.id)?.warmup_placement?.inbox_rate ?? undefined }))
        .filter((r): r is { email: string; score: number; inbox: number | undefined } => typeof r.score === "number");
    const avg = scored.length ? Math.round(scored.reduce((n, r) => n + r.score, 0) / scored.length) : null;
    const inboxRates = scored.map((r) => r.inbox).filter((v): v is number => typeof v === "number");
    const inbox = inboxRates.length ? Math.round(inboxRates.reduce((n, v) => n + v, 0) / inboxRates.length) : null;
    const weak = scored.filter((r) => r.score < 70).length;

    return (
        <section className={cn(CARD, "p-6 flex flex-col")} aria-label="Mailbox health">
            <div className="flex items-center justify-between">
                <h2 className="text-[19px] font-extrabold text-slate-900">Mailbox health</h2>
                <span className="text-[13px] text-slate-500">{emails.length} connected</span>
            </div>
            <div className="mt-5 flex items-center gap-4">
                <ScoreRing score={avg} />
                <div>
                    <div className="text-[14px] font-semibold text-slate-900">{avg === null ? "Building data" : weak === 0 ? "All senders healthy" : `${weak} ${weak === 1 ? "sender needs" : "senders need"} attention`}</div>
                    <p className="text-[13px] text-slate-500">{inbox === null ? "Inbox rate shows once warmup mail has been measured." : `${inbox}% inbox rate over 7 days.`}</p>
                </div>
            </div>
            <ul className="mt-5 flex-1 space-y-3">
                {scored.sort((a, b) => b.score - a.score).slice(0, 4).map((r) => (
                    <li key={r.email} className="flex items-center gap-3 text-[13px]">
                        <span className="min-w-0 flex-1 truncate text-slate-900">{r.email}</span>
                        <span className="h-1.5 w-24 shrink-0 rounded-full bg-slate-200"><span className="block h-full rounded-full" style={{ width: `${r.score}%`, background: r.score >= 70 ? "var(--sw-brand)" : "var(--sw-danger)" }} /></span>
                        <span className="w-8 shrink-0 text-right font-semibold tabular-nums text-slate-900">{r.score}</span>
                    </li>
                ))}
            </ul>
            <Link to="/app/emails" className="mt-4 text-[13px] font-semibold text-[var(--sw-brand-text)] underline underline-offset-4">Manage mailboxes →</Link>
        </section>
    );
}

function ScoreRing({ score }: { score: number | null }) {
    const r = 22;
    const c = 2 * Math.PI * r;
    const pct = score === null ? 0 : score / 100;
    return (
        <svg viewBox="0 0 56 56" className="size-16 shrink-0" role="img" aria-label={score === null ? "No score yet" : `Average health ${score}`}>
            <circle cx="28" cy="28" r={r} fill="none" stroke="var(--color-slate-200)" strokeWidth="5" />
            <circle cx="28" cy="28" r={r} fill="none" stroke={score !== null && score < 70 ? "var(--sw-danger)" : "var(--sw-brand)"} strokeWidth="5" strokeLinecap="round"
                strokeDasharray={`${c * pct} ${c}`} transform="rotate(-90 28 28)" />
            <text x="28" y="33" textAnchor="middle" className="fill-slate-900 font-display text-[15px] font-extrabold">{score ?? "–"}</text>
        </svg>
    );
}
