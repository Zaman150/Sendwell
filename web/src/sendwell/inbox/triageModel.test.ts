import { describe, it, expect } from "vitest";
import {
    applyCategory,
    boardColumns,
    boardMove,
    buildTriageQueue,
    categoryForDigit,
    categoryOf,
    currentTriageId,
    DEFAULT_TRIAGE_CATEGORIES as CATS,
    initialTriageState,
    inboxViewKey,
    labelForTitle,
    needsDecision,
    parseInboxView,
    suggestCategory,
    toggleStarLabel,
    triageList,
    triageProgress,
    triageReducer,
    UNCATEGORIZED,
    type TriageState,
} from "./triageModel";

const label = (title: string, id = title.toLowerCase()) => ({ id, title, color: "#000000" });

describe("categories on a thread", () => {
    it("files a thread by its category label, case-insensitively", () => {
        expect(categoryOf([label("Starred"), label("meeting")], CATS)).toBe("meeting");
        expect(categoryOf([label("Needs review")], CATS)).toBe(UNCATEGORIZED);
        expect(categoryOf(undefined, CATS)).toBe(UNCATEGORIZED);
    });

    it("needs a decision until categorized, and never for automated mail", () => {
        expect(needsDecision([label("Needs review")], CATS)).toBe(true);
        expect(needsDecision([label("Interested")], CATS)).toBe(false);
        expect(needsDecision([label("Bounced")], CATS)).toBe(false);
        expect(needsDecision([label("Out of office")], CATS)).toBe(false);
    });

    it("replaces the category label and keeps the others", () => {
        const next = applyCategory([label("Starred"), label("Not now"), label("VIP")], label("Meeting"), CATS);
        expect(next.map((l) => l.title)).toEqual(["Starred", "VIP", "Meeting"]);
    });

    it("toggles the star label", () => {
        const star = label("Starred", "s1");
        const on = toggleStarLabel([label("VIP")], star);
        expect(on.map((l) => l.title)).toEqual(["VIP", "Starred"]);
        expect(toggleStarLabel(on, star).map((l) => l.title)).toEqual(["VIP"]);
    });

    it("uses the workspace's own label row when it has one", () => {
        expect(labelForTitle("Meeting", [{ id: "c9", title: "meeting", color: "#111111" }], "#fff").id).toBe("c9");
        expect(labelForTitle("Meeting", [], "#fff").id).toBe("pending:meeting");
    });

    it("maps a digit to its category", () => {
        expect(categoryForDigit("2", CATS)?.key).toBe("meeting");
        expect(categoryForDigit("7", CATS)).toBeNull();
    });
});

describe("suggestions", () => {
    it("keeps the current category, else reads the chips", () => {
        expect(suggestCategory([label("Not now")], [{ key: "asks_for_call", label: "Wants a call" }], CATS)).toBe("not_now");
        expect(suggestCategory([], [{ key: "asks_for_call", label: "Wants a call" }], CATS)).toBe("meeting");
        expect(suggestCategory([], [{ key: "wrong_person", label: "Wrong person" }], CATS)).toBe("wrong_person");
        expect(suggestCategory([], [{ key: "mentions_competitor", label: "Uses a competitor" }], CATS)).toBeNull();
    });
});

describe("board", () => {
    it("puts each row in its category column, Uncategorized first, in row order", () => {
        const rows = [
            { id: "a", labels: [label("Meeting")] },
            { id: "b", labels: [] },
            { id: "c", labels: [label("Meeting")] },
        ];
        const cols = boardColumns(rows, CATS);
        expect(cols.map((c) => c.key)).toEqual([UNCATEGORIZED, ...CATS.map((c) => c.key)]);
        expect(cols.find((c) => c.key === "meeting")!.rows.map((r) => r.id)).toEqual(["a", "c"]);
        expect(cols[0].rows.map((r) => r.id)).toEqual(["b"]);
    });

    it("moves within a column and across non-empty columns", () => {
        const cols = [["a", "b", "c"], [], ["d"], ["e", "f"]];
        expect(boardMove(cols, null, "down")).toBe("a");
        expect(boardMove(cols, null, "up")).toBe("f");
        expect(boardMove(cols, "a", "down")).toBe("b");
        expect(boardMove(cols, "c", "down")).toBe("c");
        expect(boardMove(cols, "a", "up")).toBe("a");
        expect(boardMove(cols, "c", "right")).toBe("d");
        expect(boardMove(cols, "d", "right")).toBe("e");
        expect(boardMove(cols, "f", "left")).toBe("d");
        expect(boardMove(cols, "a", "left")).toBe("a");
        expect(boardMove([[], []], null, "down")).toBeNull();
    });
});

describe("triage queue", () => {
    it("lists undecided replies oldest first", () => {
        const q = buildTriageQueue(
            [
                { id: "new", date: 3, labels: [] },
                { id: "done", date: 1, labels: [label("Interested")] },
                { id: "old", date: 2, labels: [label("Needs review")] },
                { id: "ooo", date: 0, labels: [label("Out of office")] },
                { id: "dsn", date: 0, labels: [], from: ["Mail Delivery Subsystem <mailer-daemon@example.nl>"], subject: "Delivery Status Notification (Failure)" },
                { id: "afw", date: 0, labels: [], from: ["jan@studio.nl"], subject: "Automatisch antwoord: Re: Idee" },
            ],
            CATS,
        );
        expect(q).toEqual(["old", "new"]);
    });

    const run = (s: TriageState, ...actions: Parameters<typeof triageReducer>[1][]) =>
        actions.reduce(triageReducer, s);

    it("decides, advances, and counts progress", () => {
        let queue = ["a", "b", "c"];
        let s = initialTriageState();
        expect(currentTriageId(queue, s)).toBe("a");
        expect(triageProgress(queue, s)).toEqual({ position: 1, total: 3, remaining: 3 });
        s = triageReducer(s, { type: "decide", id: "a", queue });
        // The decided reply leaves the server's queue; the session keeps it.
        queue = ["b", "c"];
        expect(currentTriageId(queue, s)).toBe("b");
        expect(triageList(queue, s)).toEqual(["a", "b", "c"]);
        expect(triageProgress(queue, s)).toEqual({ position: 2, total: 3, remaining: 2 });
        s = triageReducer(s, { type: "decide", id: "b", queue });
        queue = ["c"];
        s = triageReducer(s, { type: "decide", id: "c", queue });
        queue = [];
        expect(currentTriageId(queue, s)).toBeNull();
        expect(triageProgress(queue, s).remaining).toBe(0);
    });

    it("walks back to a decided reply and re-decides it in place", () => {
        const queue = ["b", "c"];
        let s = run(initialTriageState(), { type: "decide", id: "a", queue: ["a", "b", "c"] });
        s = triageReducer(s, { type: "move", delta: -1, queue });
        expect(currentTriageId(queue, s)).toBe("a");
        expect(s.direction).toBe(-1);
        s = triageReducer(s, { type: "decide", id: "a", queue });
        expect(s.decided).toEqual(["a"]);
        expect(currentTriageId(queue, s)).toBe("b");
        expect(s.direction).toBe(1);
    });

    it("sends a skipped reply to the end", () => {
        const queue = ["a", "b", "c"];
        let s = triageReducer(initialTriageState(), { type: "skip", id: "a", queue });
        expect(triageList(queue, s)).toEqual(["b", "c", "a"]);
        expect(currentTriageId(queue, s)).toBe("b");
        s = run(s, { type: "skip", id: "b", queue }, { type: "skip", id: "c", queue });
        expect(currentTriageId(queue, s)).toBe("a");
        // The only one left stays on screen when skipped.
        const one = triageReducer(initialTriageState(), { type: "skip", id: "x", queue: ["x"] });
        expect(currentTriageId(["x"], one)).toBe("x");
    });

    it("moves on to the next undecided when the shown reply is decided elsewhere", () => {
        const s = triageReducer(initialTriageState(), { type: "focus", id: "b" });
        expect(currentTriageId(["a", "b", "c"], s)).toBe("b");
        expect(currentTriageId(["a", "c"], s)).toBe("a");
    });

    it("clamps J/K at the ends", () => {
        const queue = ["a", "b"];
        let s = triageReducer(initialTriageState(), { type: "move", delta: -1, queue });
        expect(currentTriageId(queue, s)).toBe("a");
        s = run(s, { type: "move", delta: 1, queue }, { type: "move", delta: 1, queue });
        expect(currentTriageId(queue, s)).toBe("b");
    });
});

describe("remembered view", () => {
    it("keys by user and falls back to the list", () => {
        expect(inboxViewKey("u1")).not.toBe(inboxViewKey("u2"));
        expect(parseInboxView("board")).toBe("board");
        expect(parseInboxView("triage")).toBe("triage");
        expect(parseInboxView("kanban")).toBe("list");
        expect(parseInboxView(null)).toBe("list");
    });
});
