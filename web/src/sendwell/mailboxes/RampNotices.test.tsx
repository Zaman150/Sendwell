import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { NewMailboxRampNotice, PoolWaitNotice } from "./RampNotices";
import type { WarmupPoolReadiness } from "@/lib/api/models/app/analytics/AccountStatus";

afterEach(cleanup);

const pool: WarmupPoolReadiness = {
    pool_type: "premium",
    enabled: true,
    ready: false,
    makeup: { mailboxes: 12, workspaces: 2, domains: 6, google: 12, microsoft: 0 },
    min_mailboxes: 30,
    min_workspaces: 3,
    min_domains: 5,
    require_google_and_microsoft: true,
    missing: ["mailboxes", "workspaces", "microsoft"],
};

describe("Sendwell ramp notices", () => {
    it("says how far the pool is from its minimum and what is missing", () => {
        const { container } = render(<PoolWaitNotice pool={pool} />);
        const text = container.textContent ?? "";
        expect(text).toContain("Waiting for the warmup pool (12 of 30 mailboxes)");
        expect(text).toContain("Still needed: 12 of 30 mailboxes, 2 of 3 workspaces, no Microsoft mailbox yet.");
        expect(text).toContain("starts no new warmup conversations");
        expect(text).not.toContain("—");
    });

    it("shows today's cap and the clean days left", () => {
        const { container } = render(<NewMailboxRampNotice ramp={{ ceiling: 10, mailbox_cap: 50, days_to_full_cap: 18, held: false, source: "new_mailbox" }} />);
        const text = container.textContent ?? "";
        expect(text).toContain("New mailbox: 10 of 50 campaign emails a day today");
        expect(text).toContain("About 18 clean days until it reaches 50.");
        expect(text).not.toContain("paused");
    });

    it("says when a bounce or complaint has paused the climb", () => {
        const { container } = render(<NewMailboxRampNotice ramp={{ ceiling: 5, mailbox_cap: 50, days_to_full_cap: 25, held: true, source: "new_mailbox" }} />);
        expect(container.textContent).toContain("paused the climb for 3 days");
    });
});
