import { describe, expect, it } from "vitest";
import { isLinear, waitLabel } from "./linear";

const email = (branches: { conditions?: unknown[] }[] = []) => ({ kind: "email", conditions: { branches } }) as never;

describe("isLinear", () => {
    it("accepts email steps joined by plain ways on", () => {
        expect(isLinear([email([{ conditions: [] }]), email()])).toBe(true);
    });
    it("refuses a conditional path", () => {
        expect(isLinear([email([{ conditions: [{ type: "replied" }] }]), email()])).toBe(false);
    });
    it("refuses an action or condition step", () => {
        expect(isLinear([email(), { kind: "action", conditions: null } as never])).toBe(false);
        expect(isLinear([{ kind: "wait", conditions: null } as never])).toBe(false);
    });
});

describe("waitLabel", () => {
    it("says how long and in which thread", () => {
        expect(waitLabel({ wait_after: 2, thread_reply: true })).toBe("Wait 2 days · same thread");
        expect(waitLabel({ wait_after: 1, thread_reply: false })).toBe("Wait 1 day · new thread");
        expect(waitLabel({ wait_after: 0, thread_reply: true })).toBe("No wait · same thread");
    });
});

describe("friendlyTokens", () => {
    it("writes merge fields the way the design does", async () => {
        const { friendlyTokens } = await import("./linear");
        expect(friendlyTokens("Quick question for {{.Company}}")).toBe("Quick question for {{company}}");
        expect(friendlyTokens('Hi {{.FirstName | default "there"}}')).toBe("Hi {{firstName|there}}");
        expect(friendlyTokens("{{first_name}} at {{if .Company}}x{{end}}")).toBe("{{firstName}} at {{if .Company}}x{{end}}");
    });
});
