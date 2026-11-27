import { describe, expect, it } from "vitest";
import { parseSteps, whole } from "./poolGateForm";

describe("pool gate form parsing", () => {
    it("reads a rising schedule written with commas or spaces", () => {
        expect(parseSteps("5, 10, 20, 30")).toEqual([5, 10, 20, 30]);
        expect(parseSteps("5 5 8")).toEqual([5, 5, 8]);
    });

    it("refuses a schedule that falls, is empty, too long or not whole", () => {
        expect(parseSteps("10, 5")).toBeNull();
        expect(parseSteps("")).toBeNull();
        expect(parseSteps("1,2,3,4,5,6,7,8,9,10,11,12,13")).toBeNull();
        expect(parseSteps("5, 7.5")).toBeNull();
        expect(parseSteps("0, 5")).toBeNull();
        expect(parseSteps("5, 6000")).toBeNull();
    });

    it("bounds whole numbers", () => {
        expect(whole("30", 2, 1000)).toBe(30);
        expect(whole(" 7 ", 1, 30)).toBe(7);
        expect(whole("1", 2, 1000)).toBeNull();
        expect(whole("-3", 1, 30)).toBeNull();
        expect(whole("abc", 1, 30)).toBeNull();
    });
});
