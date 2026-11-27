// Turns the static-host build (dist/, with its _headers and _redirects) into a
// Vercel Build Output, so Vercel serves the same headers, CSP and SPA routes.
// Run after `pnpm build:pages`; dist/ stays the single source of both files.
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const dist = path.join(root, "dist");
const out = path.join(root, ".vercel", "output");

const escape = (s) => s.replace(/[.+?^${}()|[\]\\]/g, "\\$&");
// A Pages path pattern ("/*", "/app/*", "/config.js") as an anchored regex.
const pattern = (p) => "^" + escape(p).replace(/\*/g, "(.*)") + "$";

function parseHeaders(text) {
    const rules = [];
    let current = null;
    for (const raw of text.split("\n")) {
        if (!raw.trim() || raw.trim().startsWith("#")) continue;
        if (!/^\s/.test(raw)) {
            current = { src: pattern(raw.trim()), headers: {} };
            rules.push(current);
            continue;
        }
        const line = raw.trim();
        // "! Name" detaches a header Pages adds or an earlier rule set; a later
        // "Name: value" in the same rule replaces it, which a Vercel route does by itself.
        if (!current || line.startsWith("!")) continue;
        const colon = line.indexOf(":");
        if (colon > 0) current.headers[line.slice(0, colon).trim()] = line.slice(colon + 1).trim();
    }
    return rules.filter((r) => Object.keys(r.headers).length > 0);
}

function parseRedirects(text) {
    const routes = [];
    for (const raw of text.split("\n")) {
        const line = raw.trim();
        if (!line || line.startsWith("#")) continue;
        const [from, to, status = "301"] = line.split(/\s+/);
        if (!from || !to) continue;
        if (status === "200") {
            routes.push({ src: pattern(from), dest: to === "/" ? "/index.html" : to });
        } else {
            routes.push({ src: pattern(from), status: Number(status), headers: { Location: to } });
        }
    }
    return routes;
}

if (!existsSync(path.join(dist, "index.html"))) {
    console.error("vercel-output: dist/index.html is missing; run `pnpm build:pages` first");
    process.exit(1);
}

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
cpSync(dist, path.join(out, "static"), {
    recursive: true,
    filter: (src) => !["_headers", "_redirects"].includes(path.basename(src)),
});

const headerRules = parseHeaders(readFileSync(path.join(dist, "_headers"), "utf8"));
const rewrites = parseRedirects(readFileSync(path.join(dist, "_redirects"), "utf8"));
const csp = headerRules.find((r) => r.src === pattern("/*"))?.headers["Content-Security-Policy"] ?? "";
if (!csp || csp.includes("__")) {
    console.error("vercel-output: the dashboard CSP was not rendered into dist/_headers");
    process.exit(1);
}

const config = {
    version: 3,
    routes: [
        ...headerRules.map((r) => ({ src: r.src, headers: r.headers, continue: true })),
        { handle: "filesystem" },
        ...rewrites,
        { handle: "error" },
        { src: "^/(.*)$", dest: "/404.html", status: 404 },
    ],
};
writeFileSync(path.join(out, "config.json"), JSON.stringify(config, null, 2) + "\n");
console.log(`vercel-output: ${headerRules.length} header rules, ${rewrites.length} routes`);
