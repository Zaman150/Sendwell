// A small, safe expression language for formula columns and "only run if"
// conditions (Clay-style). Parsed into a tree and evaluated over a lead's
// fields; nothing is ever passed to eval or Function.
import type { Lead } from "@/lib/api/models/app/leads/Lead";
import type { ICPAIColumn } from "../leadgen/api";

export type Value = string | number | boolean | null | Value[];

type Node =
    | { k: "lit"; v: Value }
    | { k: "field"; name: string }
    | { k: "un"; op: string; a: Node }
    | { k: "bin"; op: string; a: Node; b: Node }
    | { k: "call"; fn: string; args: Node[] };

type Tok = { t: "num" | "str" | "id" | "op" | "end"; v: string; at: number };

const OPS = ["==", "!=", "<=", ">=", "&&", "||", "<", ">", "+", "-", "*", "/", "%", "(", ")", ",", "!"];

function tokenize(src: string): Tok[] {
    const out: Tok[] = [];
    let i = 0;
    while (i < src.length) {
        const c = src[i];
        if (/\s/.test(c)) {
            i++;
            continue;
        }
        if (/[0-9]/.test(c) || (c === "." && /[0-9]/.test(src[i + 1] ?? ""))) {
            let j = i;
            while (j < src.length && /[0-9.]/.test(src[j])) j++;
            out.push({ t: "num", v: src.slice(i, j), at: i });
            i = j;
            continue;
        }
        if (c === '"' || c === "'") {
            let j = i + 1;
            let s = "";
            while (j < src.length && src[j] !== c) {
                if (src[j] === "\\" && j + 1 < src.length) j++;
                s += src[j++];
            }
            if (j >= src.length) throw new Error(`a text value opened at ${i + 1} is never closed`);
            out.push({ t: "str", v: s, at: i });
            i = j + 1;
            continue;
        }
        if (/[A-Za-z_]/.test(c)) {
            let j = i;
            while (j < src.length && /[A-Za-z0-9_]/.test(src[j])) j++;
            out.push({ t: "id", v: src.slice(i, j), at: i });
            i = j;
            continue;
        }
        const op = OPS.find((o) => src.startsWith(o, i));
        if (!op) throw new Error(`"${c}" at ${i + 1} is not something a formula can use`);
        out.push({ t: "op", v: op, at: i });
        i += op.length;
    }
    out.push({ t: "end", v: "", at: src.length });
    return out;
}

const WORD_OPS: Record<string, string> = { and: "&&", or: "||", not: "!" };
const PREC: Record<string, number> = { "||": 1, "&&": 2, "==": 3, "!=": 3, "<": 4, "<=": 4, ">": 4, ">=": 4, "+": 5, "-": 5, "*": 6, "/": 6, "%": 6 };

function parse(src: string): Node {
    const toks = tokenize(src).map((t) => (t.t === "id" && WORD_OPS[t.v.toLowerCase()] ? { ...t, t: "op" as const, v: WORD_OPS[t.v.toLowerCase()] } : t));
    let p = 0;
    const peek = () => toks[p];
    const expect = (v: string) => {
        if (peek().v !== v) throw new Error(`expected "${v}" at ${peek().at + 1}`);
        p++;
    };
    const primary = (): Node => {
        const t = toks[p++];
        if (t.t === "num") return { k: "lit", v: Number(t.v) };
        if (t.t === "str") return { k: "lit", v: t.v };
        if (t.t === "op" && t.v === "(") {
            const e = expr(0);
            expect(")");
            return e;
        }
        if (t.t === "op" && (t.v === "!" || t.v === "-")) return { k: "un", op: t.v, a: unary() };
        if (t.t === "id") {
            const low = t.v.toLowerCase();
            if (low === "true" || low === "false") return { k: "lit", v: low === "true" };
            if (low === "null") return { k: "lit", v: null };
            if (peek().v === "(") {
                p++;
                const args: Node[] = [];
                if (peek().v !== ")") {
                    args.push(expr(0));
                    while (peek().v === ",") {
                        p++;
                        args.push(expr(0));
                    }
                }
                expect(")");
                return { k: "call", fn: low, args };
            }
            return { k: "field", name: low };
        }
        throw new Error(t.t === "end" ? "the formula ends too early" : `unexpected "${t.v}" at ${t.at + 1}`);
    };
    const unary = (): Node => primary();
    const expr = (min: number): Node => {
        let left = unary();
        for (;;) {
            const t = peek();
            const prec = t.t === "op" ? PREC[t.v] : undefined;
            if (prec === undefined || prec < min) return left;
            p++;
            left = { k: "bin", op: t.v, a: left, b: expr(prec + 1) };
        }
    };
    const root = expr(0);
    if (peek().t !== "end") throw new Error(`unexpected "${peek().v}" at ${peek().at + 1}`);
    return root;
}

const num = (v: Value): number => (typeof v === "number" ? v : typeof v === "boolean" ? (v ? 1 : 0) : v == null || v === "" ? 0 : Number(v));
const str = (v: Value): string => (v == null ? "" : Array.isArray(v) ? v.map(str).join(", ") : typeof v === "number" ? String(Math.round(v * 100) / 100) : String(v));
export const truthy = (v: Value): boolean => (Array.isArray(v) ? v.length > 0 : typeof v === "string" ? v !== "" && v.toLowerCase() !== "no" : !!v);

function compare(a: Value, b: Value): number {
    if (typeof a === "number" || typeof b === "number") return num(a) - num(b);
    return str(a).toLowerCase().localeCompare(str(b).toLowerCase());
}

const FUNCS: Record<string, (args: Value[]) => Value> = {
    if: ([c, a, b]) => (truthy(c) ? (a ?? null) : (b ?? null)),
    lower: ([a]) => str(a).toLowerCase(),
    upper: ([a]) => str(a).toUpperCase(),
    len: ([a]) => (Array.isArray(a) ? a.length : str(a).length),
    contains: ([a, b]) => (Array.isArray(a) ? a.some((x) => str(x).toLowerCase() === str(b).toLowerCase()) : str(a).toLowerCase().includes(str(b).toLowerCase())),
    startswith: ([a, b]) => str(a).toLowerCase().startsWith(str(b).toLowerCase()),
    endswith: ([a, b]) => str(a).toLowerCase().endsWith(str(b).toLowerCase()),
    concat: (args) => args.map(str).join(""),
    coalesce: (args) => args.find((a) => truthy(a)) ?? null,
    round: ([a, d]) => {
        const f = 10 ** num(d ?? 0);
        return Math.round(num(a) * f) / f;
    },
    min: (args) => Math.min(...args.map(num)),
    max: (args) => Math.max(...args.map(num)),
    first: ([a]) => (Array.isArray(a) ? (a[0] ?? null) : str(a).split(/\s+/)[0] ?? ""),
};

function evaluate(n: Node, ctx: Record<string, Value>): Value {
    switch (n.k) {
        case "lit":
            return n.v;
        case "field":
            if (!(n.name in ctx)) throw new Error(`there is no field called "${n.name}"`);
            return ctx[n.name];
        case "un": {
            const a = evaluate(n.a, ctx);
            return n.op === "!" ? !truthy(a) : -num(a);
        }
        case "call": {
            if (n.fn === "ai") {
                const key = str(evaluate(n.args[0] ?? { k: "lit", v: "" }, ctx)).toLowerCase();
                return ctx[`ai:${key}`] ?? null;
            }
            const f = FUNCS[n.fn];
            if (!f) throw new Error(`there is no function called "${n.fn}"`);
            // if() only evaluates the branch it returns.
            if (n.fn === "if") return truthy(evaluate(n.args[0], ctx)) ? evaluate(n.args[1] ?? { k: "lit", v: null }, ctx) : evaluate(n.args[2] ?? { k: "lit", v: null }, ctx);
            return f(n.args.map((a) => evaluate(a, ctx)));
        }
        case "bin": {
            if (n.op === "&&") return truthy(evaluate(n.a, ctx)) && truthy(evaluate(n.b, ctx));
            if (n.op === "||") return truthy(evaluate(n.a, ctx)) || truthy(evaluate(n.b, ctx));
            const a = evaluate(n.a, ctx);
            const b = evaluate(n.b, ctx);
            switch (n.op) {
                case "+":
                    return typeof a === "number" && typeof b === "number" ? a + b : str(a) + str(b);
                case "-":
                    return num(a) - num(b);
                case "*":
                    return num(a) * num(b);
                case "/":
                    return num(b) === 0 ? null : num(a) / num(b);
                case "%":
                    return num(b) === 0 ? null : num(a) % num(b);
                case "==":
                    return a == null || b == null ? a == b : compare(a, b) === 0;
                case "!=":
                    return a == null || b == null ? a != b : compare(a, b) !== 0;
                case "<":
                    return compare(a, b) < 0;
                case "<=":
                    return compare(a, b) <= 0;
                case ">":
                    return compare(a, b) > 0;
                case ">=":
                    return compare(a, b) >= 0;
            }
        }
    }
    return null;
}

// FIELDS are the names a formula can read, with what each holds, for the help text.
export const FIELDS: [string, string][] = [
    ["name", "company name"],
    ["website, domain, email, phone", "contact details"],
    ["city, region, country, category", "where and what it is"],
    ["rating, reviews, score, fit", "rating, review count, reach score, ICP fit (0 to 100)"],
    ["employees, revenue, founded, company_type", "company facts (employees is the range's lower end)"],
    ["tech, signals, tags", "lists: use contains(tech, \"Shopify\")"],
    ["people, open_roles, news", "how many people, open roles and recent posts"],
    ["has_email, has_website, has_phone, hiring", "yes or no"],
    ["status, enrichment", "lead status and how far its website read got"],
];

// leadContext is the lead's fields as a formula reads them.
export function leadContext(l: Lead, columns: ICPAIColumn[]): Record<string, Value> {
    const s = l.site ?? ({} as Lead["site"]);
    const f = s.firmographics ?? {};
    const ctx: Record<string, Value> = {
        name: l.name ?? "",
        website: l.website ?? "",
        domain: l.domain ?? "",
        email: l.email ?? "",
        phone: l.phone ?? "",
        city: l.city ?? "",
        region: l.region ?? "",
        country: l.country ?? "",
        category: l.category ?? "",
        rating: l.rating ?? null,
        reviews: l.review_count ?? null,
        score: l.score ?? 0,
        fit: s.fit_score ?? null,
        employees: f.employees_min ?? null,
        revenue: f.revenue_min ?? null,
        founded: f.founded ?? null,
        company_type: f.company_type ?? "",
        tech: s.tech ?? [],
        signals: s.buying_signals ?? [],
        tags: l.tags ?? [],
        people: l.people_count ?? 0,
        open_roles: s.open_roles?.length ?? 0,
        news: s.news?.length ?? 0,
        has_email: !!l.email,
        has_website: !!l.website,
        has_phone: !!l.phone,
        hiring: !!s.hiring,
        status: l.status ?? "",
        enrichment: l.enrichment_status ?? "",
    };
    for (const c of columns) {
        const a = s.ai?.[c.id];
        if (a && !a.error) ctx[`ai:${c.name.toLowerCase()}`] = a.value;
    }
    return ctx;
}

const cache = new Map<string, Node | Error>();

// compile parses an expression once; a parse error comes back as an Error.
export function compile(src: string): Node | Error {
    const hit = cache.get(src);
    if (hit) return hit;
    let out: Node | Error;
    try {
        out = parse(src);
    } catch (e) {
        out = e instanceof Error ? e : new Error(String(e));
    }
    if (cache.size > 200) cache.clear();
    cache.set(src, out);
    return out;
}

// run evaluates an expression for one lead; errors are returned, not thrown.
export function run(src: string, ctx: Record<string, Value>): { value: Value; error?: string } {
    const n = compile(src);
    if (n instanceof Error) return { value: null, error: n.message };
    try {
        return { value: evaluate(n, ctx) };
    } catch (e) {
        return { value: null, error: e instanceof Error ? e.message : String(e) };
    }
}

// display is a formula result as a cell shows it.
export function display(v: Value): string {
    if (typeof v === "boolean") return v ? "Yes" : "No";
    return str(v);
}
