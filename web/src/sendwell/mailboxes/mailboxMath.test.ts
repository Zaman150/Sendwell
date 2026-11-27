import { describe, expect, it } from "vitest";
import { domainChecks, healthBand, mailboxState, providerLabel, summarize } from "./mailboxMath";

const box = (over: object = {}) => ({ status: "active", auth_state: "passing", campaign_limit: 50, warmup_base: 10, ...over }) as never;

describe("mailboxMath", () => {
    it("puts problems before activity", () => {
        expect(mailboxState({ mailbox: box(), status: { errors: [{}], in_campaign: true } as never, warmup: { activity: "active" } as never })).toBe("attention");
        expect(mailboxState({ mailbox: box({ status: "inactive" }), warmup: { activity: "active" } as never })).toBe("off");
        expect(mailboxState({ mailbox: box(), status: { in_campaign: true } as never, warmup: { activity: "active" } as never })).toBe("sending");
        expect(mailboxState({ mailbox: box(), warmup: { activity: "active" } as never })).toBe("warming");
        expect(mailboxState({ mailbox: box(), warmup: { activity: "off" } as never })).toBe("idle");
    });

    it("averages only what was measured", () => {
        const s = summarize([
            { mailbox: box(), status: { health: { score: 90 }, warmup_placement: { inbox_rate: 96 }, daily_usage: { campaign_sent: 10, campaign_limit: 50 } } as never, warmup: { activity: "active", sentToday: 4 } as never },
            { mailbox: box(), status: { health: { score: 70 } } as never, warmup: { activity: "off" } as never },
        ]);
        expect(s).toMatchObject({ avgHealth: 80, inboxRate: 96, sentToday: 10, capToday: 50, warmupToday: 4, attention: 0 });
    });

    it("fails a domain check when any mailbox on it fails", () => {
        const d = domainChecks([
            { email: "a@acme.nl", auth_state: "passing", auth_spf: true, auth_dkim: true, auth_dmarc: true, auth_dmarc_policy: "reject" },
            { email: "b@acme.nl", auth_state: "passing", auth_spf: true, auth_dkim: false, auth_dmarc: true },
            { email: "c@other.nl", auth_state: "unknown", auth_spf: false, auth_dkim: false, auth_dmarc: false },
        ]);
        expect(d).toEqual([
            { domain: "acme.nl", checked: true, spf: true, dkim: false, dmarc: true, dmarcPolicy: "reject" },
            { domain: "other.nl", checked: false, spf: false, dkim: false, dmarc: false, dmarcPolicy: undefined },
        ]);
    });

    it("names providers the way the design does", () => {
        expect(providerLabel({ provider: "gmail" })).toBe("Google Workspace");
        expect(providerLabel({ provider: "outlook" })).toBe("Microsoft 365");
        expect(providerLabel({ provider: "smtp_imap", mail_host: "other" })).toBe("SMTP / IMAP");
    });
});

describe("healthBand", () => {
    it("uses the sender health bands", () => {
        expect([null, 95, 90, 89, 70, 69].map(healthBand)).toEqual(["building", "green", "green", "amber", "amber", "red"]);
    });
});
