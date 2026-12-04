import { CircleCheckIcon, CircleHelpIcon, CircleXIcon, ShieldAlertIcon, SparklesIcon, TriangleAlertIcon } from "lucide-react";
import type { LeadEmail, LeadPerson, LeadStatus } from "@/lib/api/models/app/leads/Lead";

export const STATUS_LABEL: Record<LeadStatus, string> = {
    new: "New",
    saved: "Saved",
    contacted: "Contacted",
    dismissed: "Dismissed",
};

// An address the mailbox check could not settle (its domain does take mail), that the
// business publishes on its own site under its own domain.
const WEBMAIL = /@(gmail|googlemail|yahoo|ymail|hotmail|outlook|live|msn|icloud|me|aol|protonmail|proton|gmx)\.[a-z.]+$/i;

export function likelyValid(e?: LeadEmail): boolean {
    if (!e || e.status !== "unknown") return false;
    // The business names it itself: on its site or map listing, or a page about it.
    if (e.domain_match) return e.source === "website" || e.source === "search" || e.source === "osm";
    // A small business often runs on webmail; its own site or listing naming one is the evidence.
    return (e.source === "website" || e.source === "osm") && WEBMAIL.test(e.email);
}

// Why an address reads as likely valid, for a tooltip.
export function likelyHint(e?: LeadEmail): string {
    const where =
        e?.source === "search" ? "Shown on a page about the company" : e?.source === "osm" ? "Listed in the company's own map listing" : "Published on the company's own website";
    const domain = e?.domain_match ? "on its own domain, and the domain takes mail" : "at a webmail provider that takes mail";
    return `${where}, ${domain}. The mailbox itself was not checked.`;
}

// Why an address reads the way it does, for a tooltip; empty when the label says it all.
export function verdictHint(e?: LeadEmail): string | undefined {
    if (likelyValid(e)) return likelyHint(e);
    if (e?.status === "unknown") return "The mail server could not be asked about this mailbox, and nothing else confirms it.";
    if (e?.sub_status === "mailbox_full") return "The mailbox exists but is full, so mail to it bounces until its owner makes room.";
    if (e?.sub_status === "no_mx") return "The domain has no mail server, so this address cannot receive mail.";
    return e?.sub_status || undefined;
}

export function emailVerdict(e?: LeadEmail): { label: string; tone: string; icon: React.ReactNode } {
    if (likelyValid(e)) return { label: "Likely valid", tone: "text-sky-700", icon: <CircleCheckIcon className="size-3" /> };
    switch (e?.status) {
        case "valid":
            return { label: "Valid", tone: "text-emerald-700", icon: <CircleCheckIcon className="size-3" /> };
        case "risky":
            return { label: "Risky", tone: "text-amber-700", icon: <TriangleAlertIcon className="size-3" /> };
        case "invalid":
            return { label: "Invalid", tone: "text-rose-700", icon: <CircleXIcon className="size-3" /> };
        case "suppressed":
            return { label: "Suppressed", tone: "text-slate-500", icon: <ShieldAlertIcon className="size-3" /> };
        case "unknown":
            return { label: "Unknown", tone: "text-slate-500", icon: <CircleHelpIcon className="size-3" /> };
        default:
            return { label: "Unchecked", tone: "text-slate-500", icon: <CircleHelpIcon className="size-3" /> };
    }
}

// What we know about a person's address, in words a prospector acts on.
export function personVerdict(p: LeadPerson): { label: string; tone: string; icon: React.ReactNode; hint: string } {
    switch (p.email_status) {
        case "valid":
            return {
                label: "Confirmed",
                tone: "text-emerald-700",
                icon: <CircleCheckIcon className="size-3" />,
                hint: p.email_source === "pattern" ? "Worked out from the name and confirmed by their mail server" : "Their mail server confirmed this address",
            };
        case "risky":
            return { label: "Risky", tone: "text-amber-700", icon: <TriangleAlertIcon className="size-3" />, hint: "The server accepts it but may not deliver" };
        case "invalid":
            return { label: "Not deliverable", tone: "text-rose-700", icon: <CircleXIcon className="size-3" />, hint: "Their mail server refused this address" };
        case "suppressed":
            return { label: "Suppressed", tone: "text-slate-500", icon: <ShieldAlertIcon className="size-3" />, hint: "On your suppression list, so it is never mailed" };
        case "guessed":
            return {
                label: p.email_confidence >= 50 ? "Likely" : "Best guess",
                tone: p.email_confidence >= 50 ? "text-sky-700" : "text-amber-700",
                icon: <SparklesIcon className="size-3" />,
                hint:
                    p.email_confidence >= 50
                        ? "Follows the address shape this business uses; their server could not confirm it"
                        : "The most common address shape; nothing could confirm it",
            };
        case "unknown":
            return { label: "Unconfirmed", tone: "text-slate-500", icon: <CircleHelpIcon className="size-3" />, hint: "Their mail server would not say" };
    }
    return {
        label: p.email_source === "manual" ? "Typed in" : "Unchecked",
        tone: "text-slate-500",
        icon: <CircleHelpIcon className="size-3" />,
        hint: "Not checked yet",
    };
}
