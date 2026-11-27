// Generates the Slack and HighLevel n8n flows from one verified-webhook front.
// Run from the repository root: node sendwell-integrations/n8n/generate.mjs sendwell-integrations/n8n
import { writeFileSync } from "node:fs";
const out = process.argv[2];
let n = 0;
const id = (p) => `${p}-${String(++n).padStart(4, "0")}-4000-8000-${String(n).padStart(12, "0")}`;

const verifyCode = (secretVar) => `// Needs NODE_FUNCTION_ALLOW_BUILTIN=crypto and ${secretVar} (or SENDWELL_WEBHOOK_SECRET) on the n8n instance.
const crypto = require('crypto');
const item = $input.first();
const raw = Buffer.from(item.binary.data.data, 'base64').toString('utf8');
const header = item.json.headers['x-warmbly-signature'] || '';
const parts = Object.fromEntries(header.split(',').map((p) => p.trim().split('=')));
const t = Number(parts.t);
const fresh = Math.abs(Date.now() / 1000 - t) <= 300;
const secret = $env.${secretVar} || $env.SENDWELL_WEBHOOK_SECRET || '';
const expected = crypto.createHmac('sha256', secret).update(\`\${t}.\${raw}\`).digest('hex');
const valid = !!secret && fresh && parts.v1 && parts.v1.length === expected.length && crypto.timingSafeEqual(Buffer.from(parts.v1), Buffer.from(expected));
const payload = valid ? JSON.parse(raw) : {};
const d = payload.data || {};
const s = (v) => (typeof v === 'string' ? v : '');
return [{ json: {
  valid: !!valid,
  challenge: typeof d.challenge === 'string' ? d.challenge : null,
  event_id: payload.id || null,
  event_type: payload.event_type || null,
  email: s(d.contact_email).trim().toLowerCase(),
  intent: s(d.intent),
  ai_intent: s(d.ai_intent),
  subject: s(d.subject),
  snippet: s(d.snippet).slice(0, 500),
  campaign_id: s(d.campaign_id),
  thread_id: s(d.thread_id)
} }];`;

function front(prefix, path, secretVar) {
  const nodes = [
    { parameters: { httpMethod: "POST", path, responseMode: "responseNode", options: { rawBody: true } }, id: id(prefix), name: "Sendwell webhook", type: "n8n-nodes-base.webhook", typeVersion: 2, position: [0, 0], webhookId: id(prefix) },
    { parameters: { jsCode: verifyCode(secretVar) }, id: id(prefix), name: "Verify and read", type: "n8n-nodes-base.code", typeVersion: 2, position: [220, 0] },
    { parameters: { respondWith: "json", responseBody: "={{ { error: 'bad signature' } }}", options: { responseCode: 401 } }, id: id(prefix), name: "Refuse", type: "n8n-nodes-base.respondToWebhook", typeVersion: 1.1, position: [680, -200] },
    { parameters: { respondWith: "json", responseBody: "={{ { challenge: $json.challenge } }}", options: { responseHeaders: { entries: [{ name: "X-Warmbly-Webhook-Challenge", value: "={{ $json.challenge }}" }] } } }, id: id(prefix), name: "Echo challenge", type: "n8n-nodes-base.respondToWebhook", typeVersion: 1.1, position: [680, -60] },
    { parameters: { respondWith: "json", responseBody: "={{ { ok: true } }}", options: {} }, id: id(prefix), name: "Acknowledge", type: "n8n-nodes-base.respondToWebhook", typeVersion: 1.1, position: [1140, 80] },
  ];
  return nodes;
}

function route(prefix, condition) {
  const rule = (key, left, op) => ({ conditions: { options: { caseSensitive: true, typeValidation: "loose" }, conditions: [{ leftValue: left, rightValue: "", operator: op }], combinator: "and" }, renameOutput: true, outputKey: key });
  return {
    parameters: {
      rules: { values: [
        rule("refuse", "={{ $json.valid }}", { type: "boolean", operation: "false", singleValue: true }),
        rule("challenge", "={{ $json.challenge }}", { type: "string", operation: "notEmpty", singleValue: true }),
        rule("act", condition, { type: "boolean", operation: "true", singleValue: true }),
      ] },
      options: { fallbackOutput: "extra" },
    },
    id: id(prefix), name: "Route", type: "n8n-nodes-base.switch", typeVersion: 3, position: [440, 0],
  };
}

function connections(actNodes) {
  const c = {
    "Sendwell webhook": { main: [[{ node: "Verify and read", type: "main", index: 0 }]] },
    "Verify and read": { main: [[{ node: "Route", type: "main", index: 0 }]] },
    Route: { main: [
      [{ node: "Refuse", type: "main", index: 0 }],
      [{ node: "Echo challenge", type: "main", index: 0 }],
      [{ node: actNodes[0], type: "main", index: 0 }],
      [{ node: "Acknowledge", type: "main", index: 0 }],
    ] },
  };
  for (let i = 0; i < actNodes.length; i++) {
    const next = actNodes[i + 1] ?? "Acknowledge";
    c[actNodes[i]] = { main: [[{ node: next, type: "main", index: 0 }]] };
  }
  return c;
}

// Slack: every human reply to a campaign, posted to an incoming webhook.
{
  n = 0;
  const p = "c3a1d0e0";
  const human = "={{ $json.event_type === 'campaign.reply_received' && !!$json.email && !['out_of_office', 'automated'].includes($json.intent) }}";
  const slack = {
    parameters: {
      method: "POST", url: "={{ $env.SLACK_WEBHOOK_URL }}", sendBody: true, specifyBody: "json",
      jsonBody: "={{ { text: `*Reply from ${$json.email}*` + ($json.ai_intent ? `  (${$json.ai_intent.replace('_', ' ')})` : '') + `\\n*${$json.subject || '(no subject)'}*\\n>${$json.snippet.replace(/\\n+/g, ' ')}\\n<${$env.SENDWELL_APP_URL}/app/unibox|Open the inbox>` } }}",
      options: { timeout: 10000, response: { response: { responseFormat: "text" } } },
    },
    id: id(p), name: "Post to Slack", type: "n8n-nodes-base.httpRequest", typeVersion: 4.2, position: [900, 80],
  };
  const flow = {
    name: "Sendwell replies to Slack",
    nodes: [...front(p, "sendwell-replies", "SENDWELL_SLACK_WEBHOOK_SECRET"), route(p, human), slack],
    connections: connections(["Post to Slack"]),
    settings: { executionOrder: "v1" },
  };
  writeFileSync(`${out}/slack-replies.json`, JSON.stringify(flow, null, 2) + "\n");
}

// HighLevel: interested replies become a tagged contact and, with a pipeline set, an open opportunity.
{
  n = 0;
  const p = "d4b2e1f0";
  const interested = "={{ $json.event_type === 'campaign.reply_received' && !!$json.email && (['agreed', 'scheduling'].includes($json.ai_intent) || (!$json.ai_intent && $json.intent === 'positive')) }}";
  const headers = { parameters: [
    { name: "Authorization", value: "=Bearer {{ $env.GHL_TOKEN }}" },
    { name: "Version", value: "2021-07-28" },
  ] };
  const upsert = {
    parameters: {
      method: "POST", url: "={{ ($env.GHL_API_URL || 'https://services.leadconnectorhq.com') + '/contacts/upsert' }}", sendHeaders: true, headerParameters: headers,
      sendBody: true, specifyBody: "json",
      jsonBody: "={{ { locationId: $env.GHL_LOCATION_ID, email: $json.email, source: 'Sendwell', tags: ['sendwell-interested', 'sendwell-' + ($json.ai_intent || 'positive')] } }}",
      options: { timeout: 15000 },
    },
    id: id(p), name: "Upsert HighLevel contact", type: "n8n-nodes-base.httpRequest", typeVersion: 4.2, position: [680, 80],
  };
  const opp = {
    parameters: {
      method: "POST", url: "={{ ($env.GHL_API_URL || 'https://services.leadconnectorhq.com') + '/opportunities/' }}", sendHeaders: true, headerParameters: headers,
      sendBody: true, specifyBody: "json",
      jsonBody: "={{ { locationId: $env.GHL_LOCATION_ID, pipelineId: $env.GHL_PIPELINE_ID, pipelineStageId: $env.GHL_STAGE_ID || undefined, contactId: $json.contact.id, name: 'Sendwell: ' + $('Verify and read').first().json.email, status: 'open' } }}",
      options: { timeout: 15000 },
    },
    id: id(p), name: "Open opportunity", type: "n8n-nodes-base.httpRequest", typeVersion: 4.2, position: [900, 80],
    onError: "continueRegularOutput",
    notes: "Needs GHL_PIPELINE_ID (and optionally GHL_STAGE_ID). Without them this step fails and the flow carries on.",
  };
  const flow = {
    name: "Sendwell interested replies to HighLevel",
    nodes: [...front(p, "sendwell-ghl", "SENDWELL_GHL_WEBHOOK_SECRET"), route(p, interested), upsert, opp],
    connections: connections(["Upsert HighLevel contact", "Open opportunity"]),
    settings: { executionOrder: "v1" },
  };
  writeFileSync(`${out}/ghl-interested-replies.json`, JSON.stringify(flow, null, 2) + "\n");
}
