import { describe, expect, it } from "vitest";
import { dailySeries, greeting, sumOver, weekChange } from "./dashboardMath";

const today = new Date(2026, 10, 27, 10, 0, 0);
const row = (date: string, sent: number, replies = 0) => ({ date, sent, opens: 0, clicks: 0, replies });

describe("dashboardMath", () => {
    it("fills days the trend left out with zeros, oldest first", () => {
        const s = dailySeries([row("2026-11-27", 5), row("2026-11-25", 3)], 3, today);
        expect(s.map((d) => [d.date, d.sent])).toEqual([["2026-11-25", 3], ["2026-11-26", 0], ["2026-11-27", 5]]);
    });

    it("compares this week with the seven days before", () => {
        const trend = Array.from({ length: 14 }, (_, i) => row(`2026-11-${String(14 + i).padStart(2, "0")}`, i < 7 ? 10 : 12, 1));
        const s = dailySeries(trend, 14, today);
        expect(weekChange(s, "sent")).toEqual({ current: 84, previous: 70, change: 20 });
        expect(sumOver(s, "replies")).toBe(14);
    });

    it("gives no change when last week sent nothing", () => {
        expect(weekChange(dailySeries([row("2026-11-27", 4)], 14, today), "sent").change).toBeNull();
    });

    it("greets by time of day", () => {
        expect(greeting(new Date(2026, 0, 1, 9))).toBe("Good morning");
        expect(greeting(new Date(2026, 0, 1, 14))).toBe("Good afternoon");
        expect(greeting(new Date(2026, 0, 1, 20))).toBe("Good evening");
    });
});

describe("smoothPath", () => {
    it("starts at the first point and ends at the last", async () => {
        const { smoothPath } = await import("./dashboardMath");
        const d = smoothPath([[0, 10], [50, 0], [100, 20]]);
        expect(d.startsWith("M0,10")).toBe(true);
        expect(d.endsWith(" 100,20")).toBe(true);
    });
});
