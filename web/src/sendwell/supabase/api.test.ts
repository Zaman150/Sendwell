import { describe, expect, it } from "vitest";
import { describeResult } from "./api";

describe("describeResult", () => {
    it("says a source has not run yet", () => {
        expect(describeResult(null)).toBe("Not run yet");
    });

    it("counts what was imported, read and skipped", () => {
        expect(
            describeResult({ read: 6, skipped_status: 0, skipped_invalid: 0, skipped_suppressed: 1, skipped_duplicate: 2, imported: { imported: 3, updated: 0, skipped: 0, failed: 0 } }),
        ).toBe("3 imported · 6 read · 3 skipped (2 already known, 1 suppressed)");
    });

    it("leaves out the skipped part when nothing was skipped", () => {
        expect(describeResult({ read: 1, skipped_status: 0, skipped_invalid: 0, skipped_suppressed: 0, skipped_duplicate: 0 })).toBe("0 imported · 1 read");
    });
});
