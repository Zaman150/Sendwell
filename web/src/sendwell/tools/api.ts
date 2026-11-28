// Client for the public deliverability tools (/v1/public/tools). No auth header, ever.
import { useEffect, useState } from "react";
import { API_BASE_URL } from "@/lib/information";

export type Severity = "ok" | "info" | "warning" | "critical";

export interface Finding {
    severity: Severity;
    area: string;
    title: string;
    detail?: string;
    fix?: string;
}

export interface Branding {
    brand: string;
    accent: string;
    cta_url?: string;
}

export interface ToolsConfig {
    branding: Branding;
    rspamd_configured: boolean;
    blocklists: { id: string; name: string; reason: string; source: string }[];
    dkim_selectors: string[];
}

export interface TLSReport {
    tested: boolean;
    connected: boolean;
    starttls: boolean;
    handshake: boolean;
    tls_version?: string;
    cert_subject?: string;
    cert_issuer?: string;
    cert_not_after?: string;
    cert_valid: boolean;
    hostname_match: boolean;
    error?: string;
}

export interface DomainReport {
    domain: string;
    verdict: Severity;
    summary: string;
    incomplete: boolean;
    spf: { found: boolean; record?: string; lookups: number; lookup_limit: number; all?: string };
    dmarc: { found: boolean; record?: string; policy?: string; record_domain?: string; inherited: boolean; pct: number; rua?: string[] };
    mx: { hosts: { host: string; preference: number; ips?: string[]; private: boolean; resolves: boolean; tls?: TLSReport }[]; null_mx: boolean };
    findings: Finding[];
}

export interface DKIMReport {
    domain: string;
    verdict: Severity;
    selectors: {
        selector: string;
        found: boolean;
        key_type?: string;
        key_bits?: number;
        revoked: boolean;
        testing: boolean;
        discovered: boolean;
        lookup_failed: boolean;
    }[];
    findings: Finding[];
}

export interface BlocklistReport {
    target: string;
    kind: "ip" | "domain";
    verdict: Severity;
    ips: { ip: string; source: string }[];
    results: { list_id: string; name: string; zone: string; subject: string; status: "listed" | "clear" | "error"; codes?: string[]; delist?: string }[];
    listed_count: number;
    error_count: number;
    findings: Finding[];
}

export interface SymbolExplanation {
    name: string;
    score: number;
    explain: string;
    fix?: string;
    options?: string[];
}

export interface SpamReport {
    engine: "rspamd" | "content_rules";
    rspamd_configured: boolean;
    rspamd_failed: boolean;
    notice?: string;
    score: number;
    required_score: number;
    spam_threshold: number;
    action?: string;
    action_text?: string;
    verdict: Severity;
    symbols: SymbolExplanation[];
    helped: SymbolExplanation[];
    content_score: number;
    content_issues: { severity: string; code: string; message: string; suggestion?: string }[];
}

export class ToolError extends Error {
    constructor(message: string, readonly status: number) {
        super(message);
    }
}

const TOOLS_URL = `${API_BASE_URL}/public/tools`;

/** Calls a public tool endpoint. Credentials are never sent. */
export async function toolsFetch<T>(path: string, body?: unknown): Promise<T> {
    let resp: Response;
    try {
        resp = await fetch(`${TOOLS_URL}/${path}`, {
            method: body === undefined ? "GET" : "POST",
            credentials: "omit",
            headers: body === undefined ? undefined : { "Content-Type": "application/json" },
            body: body === undefined ? undefined : JSON.stringify(body),
        });
    } catch {
        throw new ToolError("We could not reach the server. Check your connection and try again.", 0);
    }
    const data = await resp.json().catch(() => null);
    if (!resp.ok) {
        const message = typeof data?.message === "string" ? data.message : "Something went wrong. Try again in a moment.";
        throw new ToolError(message, resp.status);
    }
    return data as T;
}

const FALLBACK: Branding = { brand: "Sendwell", accent: "#F26A1B" };

/** The brand, accent and CTA the operator configured. */
export function useToolsConfig(): ToolsConfig | null {
    const [cfg, setCfg] = useState<ToolsConfig | null>(null);
    useEffect(() => {
        let live = true;
        toolsFetch<ToolsConfig>("config")
            .then((c) => live && setCfg(c))
            .catch(() => live && setCfg({ branding: FALLBACK, rspamd_configured: false, blocklists: [], dkim_selectors: [] }));
        return () => {
            live = false;
        };
    }, []);
    return cfg;
}

/** Accepts only a #rrggbb accent, so config cannot inject CSS. */
export function safeAccent(v?: string): string {
    return v && /^#[0-9a-fA-F]{6}$/.test(v) ? v : FALLBACK.accent;
}

/** Accepts only an https CTA link (http for localhost). */
export function safeCTA(v?: string): string | null {
    if (!v) return null;
    try {
        const u = new URL(v);
        if (u.protocol === "https:") return u.toString();
        if (u.protocol === "http:" && (u.hostname === "localhost" || u.hostname === "127.0.0.1")) return u.toString();
    } catch {
        return null;
    }
    return null;
}

/** Runs one tool call with loading and error state. */
export function useToolRun<T>() {
    const [result, setResult] = useState<T | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [loading, setLoading] = useState(false);
    const run = async (path: string, body: unknown) => {
        setLoading(true);
        setError(null);
        try {
            setResult(await toolsFetch<T>(path, body));
        } catch (e) {
            setResult(null);
            setError(e instanceof Error ? e.message : "Something went wrong.");
        } finally {
            setLoading(false);
        }
    };
    return { result, error, loading, run };
}

/** Headline for a verdict. */
export function verdictTitle(severity: Severity): string {
    switch (severity) {
        case "critical":
            return "Problems found";
        case "warning":
            return "Mostly fine, with things to improve";
        case "info":
            return "Nothing wrong found, see the notes";
        default:
            return "All good";
    }
}
