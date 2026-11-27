// Pure logic behind the inbox Board and Triage views: which column a reply
// sits in, which replies still need a decision and in what order, how a
// decision rewrites a thread's labels, and how the keyboard moves through it.

export interface TriageCategory {
    key: string;
    title: string;
    intent?: string;
    shortcut: string;
}

export interface IntentChip {
    key: string;
    label: string;
}

export interface ThreadLabel {
    id: string;
    title: string;
    color: string;
}

/** What GET /unibox/triage/categories answers; shown before it lands. */
export const DEFAULT_TRIAGE_CATEGORIES: TriageCategory[] = [
    { key: "interested", title: "Interested", shortcut: "1" },
    { key: "meeting", title: "Meeting", shortcut: "2" },
    { key: "not_now", title: "Not now", shortcut: "3" },
    { key: "not_interested", title: "Not interested", shortcut: "4" },
    { key: "wrong_person", title: "Wrong person", shortcut: "5" },
    { key: "unsubscribe", title: "Unsubscribe", shortcut: "6" },
];

export const UNCATEGORIZED = "uncategorized";
export const STARRED_TITLE = "Starred";
export const NEEDS_REVIEW_TITLE = "Needs review";

// Colours for a category label the workspace has not created yet.
export const CATEGORY_COLORS: Record<string, string> = {
    interested: "#059669",
    meeting: "#0284c7",
    not_now: "#d97706",
    not_interested: "#64748b",
    wrong_person: "#7c3aed",
    unsubscribe: "#e11d48",
};
export const STARRED_COLOR = "#f59e0b";

// Labels the tagger puts on mail no person wrote; nothing to decide there.
const AUTOMATED_TITLES = new Set(["bounced", "out of office", "auto-reply", "notification"]);

const norm = (s: string) => s.trim().toLowerCase();

/** The category key a thread's labels file it under, or UNCATEGORIZED. */
export function categoryOf(labels: readonly ThreadLabel[] | undefined, categories: readonly TriageCategory[]): string {
    const byTitle = new Map(categories.map((c) => [norm(c.title), c.key]));
    for (const l of labels ?? []) {
        const key = byTitle.get(norm(l.title));
        if (key) return key;
    }
    return UNCATEGORIZED;
}

export function isStarred(labels: readonly ThreadLabel[] | undefined): boolean {
    return (labels ?? []).some((l) => norm(l.title) === norm(STARRED_TITLE));
}

export function isAutomated(labels: readonly ThreadLabel[] | undefined): boolean {
    return (labels ?? []).some((l) => AUTOMATED_TITLES.has(norm(l.title)));
}

// Untagged mail can still be machine-sent; the sender and subject give it away in English and Dutch.
const AUTOMATED_SENDER = /(^|[<\s])(mailer-daemon|postmaster|no-?reply|do-?not-?reply|bounces?)@/i;
const AUTOMATED_SUBJECT =
    /^(delivery status notification|undeliverable|undelivered mail|mail delivery (failed|failure|subsystem)|returned mail|failure notice|automatic reply|auto-?reply|out of (the )?office|automatisch antwoord|afwezig|niet aanwezig)/i;

export function looksAutomated(from: readonly string[] | undefined, subject: string | undefined): boolean {
    return (from ?? []).some((a) => AUTOMATED_SENDER.test(a.trim())) || AUTOMATED_SUBJECT.test((subject ?? "").trim());
}

/** A reply waits for a decision until it carries one of the category labels. */
export function needsDecision(labels: readonly ThreadLabel[] | undefined, categories: readonly TriageCategory[]): boolean {
    return categoryOf(labels, categories) === UNCATEGORIZED && !isAutomated(labels);
}

export interface QueueRow {
    id: string;
    date: number;
    labels?: ThreadLabel[];
    from?: readonly string[];
    subject?: string;
}

/** Thread ids that need a decision, oldest first. */
export function buildTriageQueue(rows: readonly QueueRow[], categories: readonly TriageCategory[]): string[] {
    return rows
        .filter((r) => needsDecision(r.labels, categories) && !looksAutomated(r.from, r.subject))
        .map((r, i) => ({ r, i }))
        .sort((a, b) => a.r.date - b.r.date || a.i - b.i)
        .map(({ r }) => r.id);
}

/** Board columns: Uncategorized first, where new replies land, then the categories in order; each keeps the rows' order. */
export function boardColumns<T extends { id: string; labels?: ThreadLabel[] }>(
    rows: readonly T[],
    categories: readonly TriageCategory[],
): { key: string; rows: T[] }[] {
    const cols = new Map<string, T[]>([[UNCATEGORIZED, []], ...categories.map((c): [string, T[]] => [c.key, []])]);
    for (const r of rows) cols.get(categoryOf(r.labels, categories))!.push(r);
    return [...cols.entries()].map(([key, list]) => ({ key, rows: list }));
}

/** The label the server will apply for a category: the workspace's own when it exists. */
export function labelForTitle(
    title: string,
    known: readonly ThreadLabel[] | undefined,
    fallbackColor: string,
): ThreadLabel {
    const hit = (known ?? []).find((c) => norm(c.title) === norm(title));
    return hit ? { id: hit.id, title: hit.title, color: hit.color } : { id: `pending:${norm(title)}`, title, color: fallbackColor };
}

/** Replaces any category label with the chosen one, keeping every other label. */
export function applyCategory(
    labels: readonly ThreadLabel[] | undefined,
    chosen: ThreadLabel,
    categories: readonly TriageCategory[],
): ThreadLabel[] {
    const titles = new Set(categories.map((c) => norm(c.title)));
    return [...(labels ?? []).filter((l) => !titles.has(norm(l.title))), chosen];
}

/** Adds the star label, or takes it off when it is there. */
export function toggleStarLabel(labels: readonly ThreadLabel[] | undefined, star: ThreadLabel): ThreadLabel[] {
    const list = labels ?? [];
    if (isStarred(list)) return list.filter((l) => norm(l.title) !== norm(STARRED_TITLE));
    return [...list, star];
}

// Which category an intent chip points at, when one does.
const CHIP_SUGGESTS: Record<string, string> = {
    wrong_person: "wrong_person",
    asks_for_call: "meeting",
    mentions_pricing: "interested",
};

/** The decision a reply most likely gets: its current category, else what its chips say. */
export function suggestCategory(
    labels: readonly ThreadLabel[] | undefined,
    chips: readonly IntentChip[] | undefined,
    categories: readonly TriageCategory[],
): string | null {
    const current = categoryOf(labels, categories);
    if (current !== UNCATEGORIZED) return current;
    const keys = new Set(categories.map((c) => c.key));
    for (const chip of chips ?? []) {
        const key = CHIP_SUGGESTS[chip.key];
        if (key && keys.has(key)) return key;
    }
    return null;
}

/** The category a digit key sets, by the categories' own shortcuts. */
export function categoryForDigit(digit: string, categories: readonly TriageCategory[]): TriageCategory | null {
    return categories.find((c) => c.shortcut === digit) ?? null;
}

// ── Triage session ──────────────────────────────────────────────────────────
// Decided replies stay in the session in the order they were decided, so K can
// walk back to one; the rest follow oldest first, skipped ones at the end.

export interface TriageState {
    decided: string[];
    skipped: string[];
    currentId: string | null;
    /** Which way the last move went, for the slide. */
    direction: 1 | -1;
}

export function initialTriageState(currentId: string | null = null): TriageState {
    return { decided: [], skipped: [], currentId, direction: 1 };
}

/** Every reply in the session, in the order J walks them. */
export function triageList(queue: readonly string[], s: TriageState): string[] {
    const decided = new Set(s.decided);
    const pending = queue.filter((id) => !decided.has(id));
    const skipped = new Set(s.skipped);
    const fresh = pending.filter((id) => !skipped.has(id));
    const later = s.skipped.filter((id) => pending.includes(id));
    return [...s.decided, ...fresh, ...later];
}

/** The reply on screen: the chosen one while it is still in the session, else the next undecided. */
export function currentTriageId(queue: readonly string[], s: TriageState): string | null {
    const list = triageList(queue, s);
    if (s.currentId && list.includes(s.currentId)) return s.currentId;
    return list[s.decided.length] ?? null;
}

export function triageProgress(queue: readonly string[], s: TriageState): { position: number; total: number; remaining: number } {
    const list = triageList(queue, s);
    const current = currentTriageId(queue, s);
    const at = current ? list.indexOf(current) : list.length;
    return { position: at + 1, total: list.length, remaining: list.length - s.decided.length };
}

export type TriageAction =
    | { type: "decide"; id: string; queue: readonly string[] }
    | { type: "skip"; id: string; queue: readonly string[] }
    | { type: "move"; delta: number; queue: readonly string[] }
    | { type: "focus"; id: string | null }
    | { type: "reset" };

export function triageReducer(s: TriageState, a: TriageAction): TriageState {
    switch (a.type) {
        case "decide": {
            const decided = s.decided.includes(a.id) ? s.decided : [...s.decided, a.id];
            const next: TriageState = { ...s, decided, skipped: s.skipped.filter((id) => id !== a.id), direction: 1 };
            const list = triageList(a.queue, next);
            const at = list.indexOf(a.id);
            return { ...next, currentId: list[at + 1] ?? null };
        }
        case "skip": {
            if (s.decided.includes(a.id)) {
                const list = triageList(a.queue, s);
                const at = list.indexOf(a.id);
                return { ...s, direction: 1, currentId: list[at + 1] ?? a.id };
            }
            const before = triageList(a.queue, s);
            const at = before.indexOf(a.id);
            const next: TriageState = { ...s, skipped: [...s.skipped.filter((id) => id !== a.id), a.id], direction: 1 };
            const list = triageList(a.queue, next);
            // The reply that followed it, or the first undecided once it was last.
            const following = at >= 0 ? list[at] : undefined;
            return { ...next, currentId: following && following !== a.id ? following : list[next.decided.length] ?? a.id };
        }
        case "move": {
            const list = triageList(a.queue, s);
            if (list.length === 0) return s;
            const current = currentTriageId(a.queue, s);
            const at = current ? list.indexOf(current) : list.length;
            const to = Math.max(0, Math.min(list.length - 1, at + a.delta));
            return { ...s, currentId: list[to], direction: a.delta < 0 ? -1 : 1 };
        }
        case "focus":
            return { ...s, currentId: a.id };
        case "reset":
            return initialTriageState();
    }
}

// ── Board keyboard ──────────────────────────────────────────────────────────

/** Where J/K (up/down, within a column) and H/L (across columns) take the focus. */
export function boardMove(
    columns: readonly (readonly string[])[],
    focus: string | null,
    dir: "up" | "down" | "left" | "right",
): string | null {
    let col = -1;
    let row = -1;
    columns.forEach((c, i) => {
        const at = focus ? c.indexOf(focus) : -1;
        if (at >= 0) {
            col = i;
            row = at;
        }
    });
    if (col < 0) {
        // Nothing focused: down/right take the first card, up/left the last.
        const filled = columns.filter((c) => c.length > 0);
        if (filled.length === 0) return null;
        if (dir === "down" || dir === "right") return filled[0][0];
        const last = filled[filled.length - 1];
        return last[last.length - 1];
    }
    if (dir === "down" || dir === "up") {
        const c = columns[col];
        const to = Math.max(0, Math.min(c.length - 1, row + (dir === "down" ? 1 : -1)));
        return c[to];
    }
    const step = dir === "right" ? 1 : -1;
    for (let i = col + step; i >= 0 && i < columns.length; i += step) {
        const c = columns[i];
        if (c.length > 0) return c[Math.min(row, c.length - 1)];
    }
    return focus;
}

// ── Remembered view ─────────────────────────────────────────────────────────

export type InboxView = "list" | "board" | "triage";

export const INBOX_VIEWS: InboxView[] = ["list", "board", "triage"];

export function inboxViewKey(userId: string | null | undefined): string {
    return `sendwell:inbox-view:${userId || "anon"}`;
}

export function parseInboxView(raw: unknown): InboxView {
    return INBOX_VIEWS.includes(raw as InboxView) ? (raw as InboxView) : "list";
}
