// Receives Sendwell campaign webhooks and records them on the lead row. Runs on Deno (Supabase Edge
// Functions) and on Node 22+; it only uses fetch and Web Crypto.

export const EVENTS = [
    "campaign.email_sent",
    "campaign.email_opened",
    "campaign.email_clicked",
    "campaign.reply_received",
    "campaign.email_bounced",
    "campaign.unsubscribed",
] as const;

export interface Env {
    supabaseUrl: string;
    serviceKey: string;
    webhookSecret: string;
    /** How old a signed request may be; older ones are refused as replays. */
    toleranceSeconds?: number;
    now?: () => number;
}

interface Payload {
    id: string;
    event_type: string;
    created_at?: string;
    data?: Record<string, unknown>;
}

const enc = new TextEncoder();

function toHex(buf: ArrayBuffer): string {
    return [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function timingSafeEqual(a: string, b: string): boolean {
    if (a.length !== b.length) return false;
    let diff = 0;
    for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
    return diff === 0;
}

/** Checks `t=<unix>,v1=<hex>`: an HMAC-SHA256 of "<t>.<body>" with the webhook's secret, made within the tolerance. */
export async function verifySignature(header: string | null, body: string, secret: string, nowSeconds: number, toleranceSeconds = 300): Promise<boolean> {
    if (!header || !secret) return false;
    const parts = Object.fromEntries(header.split(",").map((p) => p.trim().split("=", 2) as [string, string]));
    const t = Number(parts.t);
    if (!Number.isFinite(t) || !parts.v1 || Math.abs(nowSeconds - t) > toleranceSeconds) return false;
    const key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
    const mac = await crypto.subtle.sign("HMAC", key, enc.encode(`${t}.${body}`));
    return timingSafeEqual(toHex(mac), parts.v1.toLowerCase());
}

function emailOf(data: Record<string, unknown> | undefined): string | null {
    for (const k of ["contact_email", "recipient_email", "email", "to"]) {
        const v = data?.[k];
        if (typeof v === "string" && v.includes("@")) return v.trim().toLowerCase();
    }
    return null;
}

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

export async function handle(req: Request, env: Env): Promise<Response> {
    if (req.method !== "POST") return json(405, { error: "POST only" });
    const body = await req.text();
    const now = Math.floor((env.now?.() ?? Date.now()) / 1000);
    const signature = req.headers.get("x-warmbly-signature");
    if (!(await verifySignature(signature, body, env.webhookSecret, now, env.toleranceSeconds))) return json(401, { error: "bad signature" });

    let payload: Payload;
    try {
        payload = JSON.parse(body);
    } catch {
        return json(400, { error: "body is not JSON" });
    }
    // Sendwell activates an endpoint only once it echoes the verification challenge.
    const challenge = payload.data?.challenge;
    if (typeof challenge === "string" && challenge) {
        return new Response(JSON.stringify({ challenge }), { status: 200, headers: { "content-type": "application/json", "x-warmbly-webhook-challenge": challenge } });
    }
    // Other event types are acknowledged and left alone.
    if (!(EVENTS as readonly string[]).includes(payload.event_type)) return json(200, { ignored: payload.event_type });
    const email = emailOf(payload.data);
    if (!email || !payload.id) return json(200, { ignored: "no contact email" });

    const rest = `${env.supabaseUrl.replace(/\/$/, "")}/rest/v1`;
    const headers = { apikey: env.serviceKey, authorization: `Bearer ${env.serviceKey}`, "content-type": "application/json" };

    // Each event once: a retried delivery finds its id already recorded.
    const seen = await fetch(`${rest}/sendwell_events`, {
        method: "POST",
        headers: { ...headers, prefer: "return=minimal" },
        body: JSON.stringify({ id: payload.id, event_type: payload.event_type, email }),
    });
    if (seen.status === 409) return json(200, { duplicate: payload.id });
    if (!seen.ok) return json(502, { error: `recording the event failed: ${seen.status}` });

    const campaign = typeof payload.data?.campaign_id === "string" ? payload.data.campaign_id : null;
    const applied = await fetch(`${rest}/rpc/sendwell_apply_event`, {
        method: "POST",
        headers,
        body: JSON.stringify({ p_email: email, p_event: payload.event_type, p_campaign: campaign, p_at: payload.created_at ?? new Date(now * 1000).toISOString() }),
    });
    if (!applied.ok) {
        // Forget the event so Sendwell's retry can apply it.
        await fetch(`${rest}/sendwell_events?id=eq.${encodeURIComponent(payload.id)}`, { method: "DELETE", headers });
        return json(502, { error: `updating the lead failed: ${applied.status}` });
    }
    return json(200, { applied: payload.event_type, email, rows: await applied.json() });
}
