// Standalone shell for the public tools pages: brand header, tool nav, CTA. No app shell, no login.
import React, { useEffect } from "react";
import { AlertTriangleIcon, CheckCircle2Icon, InfoIcon, Loader2Icon, XCircleIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import { safeAccent, safeCTA, useToolsConfig, type Finding, type Severity, type ToolsConfig } from "./api";

export const TOOLS = [
    { path: "/tools/domain-check", label: "Domain check", blurb: "SPF, DMARC, MX and STARTTLS in one pass." },
    { path: "/tools/dkim-check", label: "DKIM check", blurb: "Find your DKIM keys and check their strength." },
    { path: "/tools/blacklist-check", label: "Blacklist check", blurb: "See if an IP or domain is on a public blocklist." },
    { path: "/tools/spam-check", label: "Spam score", blurb: "Paste an email and see how spam filters read it." },
] as const;

export function ToolsLayout({
    title,
    intro,
    active,
    children,
}: {
    title: string;
    intro: string;
    active?: string;
    children: (cfg: ToolsConfig | null) => React.ReactNode;
}) {
    const cfg = useToolsConfig();
    const brand = cfg?.branding.brand ?? "";
    const accent = safeAccent(cfg?.branding.accent);
    const cta = safeCTA(cfg?.branding.cta_url);

    useEffect(() => {
        document.title = brand ? `${title} | ${brand}` : title;
    }, [title, brand]);

    return (
        <div className="min-h-dvh bg-slate-50 text-slate-900">
            <header className="border-b border-slate-200 bg-white">
                <div className="mx-auto max-w-4xl px-4 h-14 flex items-center justify-between gap-3">
                    <a href="/tools" className="flex items-center gap-2 font-semibold text-[15px] text-slate-900">
                        <span className="inline-block size-2.5 rounded-full" style={{ backgroundColor: accent }} aria-hidden />
                        {brand || " "}
                        <span className="text-slate-400 font-normal">tools</span>
                    </a>
                    {cta && (
                        <a
                            href={cta}
                            className="hidden sm:inline-flex h-8 items-center rounded-md px-3 text-[12.5px] font-medium text-white"
                            style={{ backgroundColor: accent }}
                        >
                            Get started
                        </a>
                    )}
                </div>
                <nav className="mx-auto max-w-4xl px-4 flex gap-1 overflow-x-auto" aria-label="Tools">
                    {TOOLS.map((t) => (
                        <a
                            key={t.path}
                            href={t.path}
                            className={cn(
                                "relative h-10 px-2.5 inline-flex items-center whitespace-nowrap text-[12.5px]",
                                active === t.path ? "text-slate-900 font-medium" : "text-slate-500 hover:text-slate-800",
                            )}
                            aria-current={active === t.path ? "page" : undefined}
                        >
                            {t.label}
                            {active === t.path && <span className="absolute inset-x-2 bottom-0 h-0.5 rounded" style={{ backgroundColor: accent }} />}
                        </a>
                    ))}
                </nav>
            </header>

            <main className="mx-auto max-w-4xl px-4 py-8">
                <h1 className="text-[22px] sm:text-[26px] font-semibold tracking-tight">{title}</h1>
                <p className="mt-1.5 text-[14px] text-slate-600 max-w-2xl">{intro}</p>
                <div className="mt-6">{children(cfg)}</div>

                {cta && (
                    <section className="mt-10 rounded-lg border border-slate-200 bg-white p-5 flex flex-col sm:flex-row sm:items-center gap-3 justify-between">
                        <div>
                            <p className="text-[14px] font-medium">Want this checked for you every day?</p>
                            <p className="text-[12.5px] text-slate-600">{brand} monitors your domains and mailboxes and warns you before deliverability slips.</p>
                        </div>
                        <a
                            href={cta}
                            className="inline-flex h-9 shrink-0 items-center justify-center rounded-md px-4 text-[13px] font-medium text-white"
                            style={{ backgroundColor: accent }}
                        >
                            Try {brand}
                        </a>
                    </section>
                )}
            </main>
            <footer className="mx-auto max-w-4xl px-4 pb-8 text-[11.5px] text-slate-400">
                Results are a snapshot of public DNS and server responses. They cannot guarantee inbox placement.
            </footer>
        </div>
    );
}

/** A form row with one primary action, styled with the brand accent. */
export function ToolForm({
    onSubmit,
    loading,
    accent,
    label,
    children,
}: {
    onSubmit: () => void;
    loading: boolean;
    accent?: string;
    label: string;
    children: React.ReactNode;
}) {
    return (
        <form
            className="rounded-lg border border-slate-200 bg-white p-4 space-y-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!loading) onSubmit();
            }}
        >
            {children}
            <button
                type="submit"
                disabled={loading}
                className="inline-flex h-9 items-center gap-2 rounded-md px-4 text-[13px] font-medium text-white disabled:opacity-60"
                style={{ backgroundColor: safeAccent(accent) }}
            >
                {loading && <Loader2Icon className="size-4 animate-spin" aria-hidden />}
                {loading ? "Checking..." : label}
            </button>
        </form>
    );
}

const tone: Record<Severity, { box: string; icon: React.ReactNode; label: string }> = {
    ok: { box: "border-emerald-200 bg-emerald-50 text-emerald-800", icon: <CheckCircle2Icon className="size-4 text-emerald-600" />, label: "Good" },
    info: { box: "border-sky-200 bg-sky-50 text-sky-800", icon: <InfoIcon className="size-4 text-sky-600" />, label: "Note" },
    warning: { box: "border-amber-200 bg-amber-50 text-amber-800", icon: <AlertTriangleIcon className="size-4 text-amber-600" />, label: "Improve" },
    critical: { box: "border-red-200 bg-red-50 text-red-800", icon: <XCircleIcon className="size-4 text-red-600" />, label: "Fix" },
};

export function SeverityIcon({ severity }: { severity: Severity }) {
    return <span aria-label={tone[severity].label}>{tone[severity].icon}</span>;
}

export function VerdictBanner({ severity, title, detail }: { severity: Severity; title: string; detail?: string }) {
    return (
        <div className={cn("rounded-lg border px-4 py-3 flex gap-3 items-start", tone[severity].box)} role="status">
            <span className="mt-0.5">{tone[severity].icon}</span>
            <div>
                <p className="text-[14px] font-medium">{title}</p>
                {detail && <p className="text-[12.5px] opacity-90 mt-0.5">{detail}</p>}
            </div>
        </div>
    );
}

const order: Record<Severity, number> = { critical: 0, warning: 1, info: 2, ok: 3 };

export function FindingList({ findings }: { findings: Finding[] }) {
    const sorted = [...findings].sort((a, b) => order[a.severity] - order[b.severity]);
    if (sorted.length === 0) return null;
    return (
        <ul className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
            {sorted.map((f, i) => (
                <li key={i} className="px-4 py-3 flex gap-3">
                    <span className="mt-0.5 shrink-0">
                        <SeverityIcon severity={f.severity} />
                    </span>
                    <div className="min-w-0">
                        <p className="text-[13px] font-medium text-slate-900 break-words">{f.title}</p>
                        {f.detail && <p className="text-[12.5px] text-slate-600 mt-0.5 break-words">{f.detail}</p>}
                        {f.fix && (
                            <p className="text-[12.5px] text-slate-800 mt-1 break-words">
                                <span className="font-medium">How to fix: </span>
                                {f.fix}
                            </p>
                        )}
                    </div>
                </li>
            ))}
        </ul>
    );
}

export function SectionLabel({ children }: { children: React.ReactNode }) {
    return <h2 className="text-[10px] uppercase tracking-[0.14em] text-slate-400 font-medium mb-2 mt-6">{children}</h2>;
}

export function Mono({ children }: { children: React.ReactNode }) {
    return <code className="block rounded-md border border-slate-200 bg-slate-50 px-3 py-2 text-[12px] text-slate-800 break-all whitespace-pre-wrap">{children}</code>;
}

export function ErrorNote({ message }: { message: string | null }) {
    if (!message) return null;
    return (
        <p role="alert" className="mt-3 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-[12.5px] text-red-700">
            {message}
        </p>
    );
}
