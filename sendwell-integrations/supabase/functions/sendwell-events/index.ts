// Supabase Edge Function entry point. Deploy with:
//   supabase functions deploy sendwell-events --no-verify-jwt
//   supabase secrets set SENDWELL_WEBHOOK_SECRET=<the webhook's signing secret from Sendwell>
// SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY are provided by Supabase.
import { handle } from "./handler.ts";

Deno.serve((req) =>
    handle(req, {
        supabaseUrl: Deno.env.get("SUPABASE_URL") ?? "",
        serviceKey: Deno.env.get("SUPABASE_SERVICE_ROLE_KEY") ?? "",
        webhookSecret: Deno.env.get("SENDWELL_WEBHOOK_SECRET") ?? "",
    })
);
