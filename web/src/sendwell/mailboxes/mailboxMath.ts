import type Inbox from "@/lib/api/models/app/emails/Inbox";
import type AccountStatus from "@/lib/api/models/app/analytics/AccountStatus";
import type { MailboxWarmup } from "@/lib/mailboxWarmup";

export type MailboxState = "sending" | "warming" | "idle" | "attention" | "off";

interface Row {
    mailbox: Pick<Inbox, "status" | "auth_state" | "campaign_limit" | "warmup_base">;
    status?: Pick<AccountStatus, "health" | "errors" | "in_campaign" | "daily_usage" | "warmup_placement">;
    warmup: Pick<MailboxWarmup, "activity" | "sentToday">;
}

/** The card's one-word state: problems first, then whether it sends campaigns or only warms. */
export function mailboxState(r: Row): MailboxState {
    if (r.mailbox.status !== "active") return "off";
    if (r.mailbox.auth_state === "failing" || (r.status?.errors?.length ?? 0) > 0 || r.status?.health?.status === "error") return "attention";
    if (r.status?.in_campaign) return "sending";
    if (r.warmup.activity === "active") return "warming";
    return "idle";
}

export function summarize(rows: Row[]) {
    const scores = rows.map((r) => r.status?.health?.score).filter((v): v is number => typeof v === "number");
    const rates = rows.map((r) => r.status?.warmup_placement?.inbox_rate).filter((v): v is number => typeof v === "number");
    const avg = (xs: number[]) => (xs.length ? Math.round(xs.reduce((n, v) => n + v, 0) / xs.length) : null);
    return {
        avgHealth: avg(scores),
        inboxRate: avg(rates),
        sentToday: rows.reduce((n, r) => n + (r.status?.daily_usage?.campaign_sent ?? 0), 0),
        capToday: rows.reduce((n, r) => n + (r.status?.daily_usage?.campaign_limit ?? 0), 0),
        warmupToday: rows.reduce((n, r) => n + (r.warmup.activity === "active" ? (r.warmup.sentToday ?? 0) : 0), 0),
        attention: rows.filter((r) => mailboxState(r) === "attention").length,
    };
}

export interface DomainCheck {
    domain: string;
    checked: boolean;
    spf: boolean;
    dkim: boolean;
    dmarc: boolean;
    dmarcPolicy?: string;
}

/** One row per sending domain; a domain passes a check only when every mailbox on it does. */
export function domainChecks(mailboxes: Pick<Inbox, "email" | "auth_state" | "auth_spf" | "auth_dkim" | "auth_dmarc" | "auth_dmarc_policy">[]): DomainCheck[] {
    const byDomain = new Map<string, DomainCheck>();
    for (const m of mailboxes) {
        const domain = m.email.split("@")[1]?.toLowerCase();
        if (!domain) continue;
        const checked = m.auth_state !== "unknown";
        const prev = byDomain.get(domain);
        if (!prev) {
            byDomain.set(domain, { domain, checked, spf: m.auth_spf, dkim: m.auth_dkim, dmarc: m.auth_dmarc, dmarcPolicy: m.auth_dmarc_policy });
            continue;
        }
        prev.checked = prev.checked || checked;
        prev.spf &&= m.auth_spf;
        prev.dkim &&= m.auth_dkim;
        prev.dmarc &&= m.auth_dmarc;
        prev.dmarcPolicy = prev.dmarcPolicy ?? m.auth_dmarc_policy;
    }
    return [...byDomain.values()].sort((a, b) => a.domain.localeCompare(b.domain));
}

export function providerLabel(m: Pick<Inbox, "provider" | "mail_host">): string {
    switch (m.provider) {
        case "gmail":
            return "Google Workspace";
        case "outlook":
            return "Microsoft 365";
        default:
            return "SMTP / IMAP";
    }
}

/** Sender health band: green 90+, amber 70 to 89, red below 70, building without a score. */
export function healthBand(score: number | null): "building" | "green" | "amber" | "red" {
    if (score === null) return "building";
    if (score >= 90) return "green";
    if (score >= 70) return "amber";
    return "red";
}
