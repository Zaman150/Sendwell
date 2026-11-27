import { describe, expect, it } from "vitest";
import { describePush, missingForSync, parseTags, type GHLPush } from "./api";

describe("parseTags", () => {
    it("trims, lowercases and drops repeats and blanks", () => {
        expect(parseTags(" Sendwell, interested ,,SENDWELL, Hot ")).toEqual(["sendwell", "interested", "hot"]);
    });
});

describe("missingForSync", () => {
    const ready = { location_id: "loc", has_token: true, pipeline_id: "p", pipeline_stage_id: "s", interested_intents: ["agreed"] };

    it("is null when everything is set", () => {
        expect(missingForSync(ready)).toBeNull();
    });

    it("names the first missing piece", () => {
        expect(missingForSync({ ...ready, has_token: false })).toBe("Connect a location first.");
        expect(missingForSync({ ...ready, pipeline_stage_id: "" })).toBe("Choose a pipeline and stage first.");
        expect(missingForSync({ ...ready, interested_intents: [] })).toBe("Choose at least one reply intent first.");
    });
});

describe("describePush", () => {
    const base: GHLPush = {
        id: "1", contact_email: "a@b.nl", intent: "agreed", status: "pushed", attempts: 1,
        ghl_contact_id: "c", ghl_opportunity_id: "o", last_error: "", created_at: "2026-11-27T10:00:00Z",
    };

    it("describes each state", () => {
        expect(describePush(base)).toBe("Sent to HighLevel");
        expect(describePush({ ...base, status: "pending", attempts: 0 })).toBe("Queued");
        expect(describePush({ ...base, status: "pending", attempts: 2, last_error: "busy" })).toBe("Retrying (2 attempts): busy");
        expect(describePush({ ...base, status: "failed", last_error: "bad email" })).toBe("Failed: bad email");
    });
});
