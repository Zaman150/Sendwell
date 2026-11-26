// node --test sendwell-integrations/supabase/functions/sendwell-events/handler.test.ts (Node 22.18+)
import { test } from "node:test";
import assert from "node:assert/strict";
import { createHmac } from "node:crypto";
import { handle, verifySignature } from "./handler.ts";

const secret = "whsec_test";
const sign = (t: number, body: string) => `t=${t},v1=${createHmac("sha256", secret).update(`${t}.${body}`).digest("hex")}`;

test("accepts a fresh signature and refuses a wrong, old or missing one", async () => {
    const body = '{"id":"x"}';
    assert.equal(await verifySignature(sign(1000, body), body, secret, 1010), true);
    assert.equal(await verifySignature(sign(1000, body), body + " ", secret, 1010), false);
    assert.equal(await verifySignature(sign(1000, body), body, secret, 2000), false);
    assert.equal(await verifySignature(null, body, secret, 1010), false);
    assert.equal(await verifySignature(sign(1000, body), body, "", 1010), false);
});

test("records an event once and applies it to the lead by email", async () => {
    const calls: { url: string; body?: string; method?: string }[] = [];
    let recorded = false;
    globalThis.fetch = (async (url: string, init?: RequestInit) => {
        calls.push({ url, body: init?.body as string, method: init?.method });
        if (url.endsWith("/sendwell_events")) {
            if (recorded) return new Response("", { status: 409 });
            recorded = true;
            return new Response("", { status: 201 });
        }
        return new Response("1", { status: 200 });
    }) as typeof fetch;
    const env = { supabaseUrl: "https://p.supabase.co", serviceKey: "k", webhookSecret: secret, now: () => 1_000_000 };
    const body = JSON.stringify({ id: "11111111-1111-1111-1111-111111111111", event_type: "campaign.reply_received", created_at: "2026-11-27T10:00:00Z", data: { contact_email: "Sanne@StudioNoord.nl", campaign_id: "c1" } });
    const req = () => new Request("https://f", { method: "POST", body, headers: { "x-warmbly-signature": sign(1000, body) } });

    const first = await handle(req(), env);
    assert.equal(first.status, 200);
    const rpc = calls.find((c) => c.url.endsWith("/rpc/sendwell_apply_event"));
    assert.deepEqual(JSON.parse(rpc!.body!), { p_email: "sanne@studionoord.nl", p_event: "campaign.reply_received", p_campaign: "c1", p_at: "2026-11-27T10:00:00Z" });

    const again = await handle(req(), env);
    assert.deepEqual(await again.json(), { duplicate: "11111111-1111-1111-1111-111111111111" });
});

test("acknowledges events it does not track and refuses an unsigned request", async () => {
    const env = { supabaseUrl: "https://p.supabase.co", serviceKey: "k", webhookSecret: secret, now: () => 1_000_000 };
    const body = JSON.stringify({ id: "a", event_type: "contact.created", data: {} });
    const ok = await handle(new Request("https://f", { method: "POST", body, headers: { "x-warmbly-signature": sign(1000, body) } }), env);
    assert.equal(ok.status, 200);
    const unsigned = await handle(new Request("https://f", { method: "POST", body }), env);
    assert.equal(unsigned.status, 401);
});

test("echoes Sendwell's verification challenge so the endpoint activates", async () => {
    const env = { supabaseUrl: "https://p.supabase.co", serviceKey: "k", webhookSecret: secret, now: () => 1_000_000 };
    const body = JSON.stringify({ id: "v", event_type: "webhook.verification", data: { challenge: "abc123" } });
    const res = await handle(new Request("https://f", { method: "POST", body, headers: { "x-warmbly-signature": sign(1000, body) } }), env);
    assert.equal(res.headers.get("x-warmbly-webhook-challenge"), "abc123");
    assert.deepEqual(await res.json(), { challenge: "abc123" });
});
