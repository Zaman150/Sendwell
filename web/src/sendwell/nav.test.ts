import { describe, expect, it } from "vitest";
import { MORE_SECTION_ID, sendwellNav } from "./nav";

const row = (url: string, title = url) => ({ title, url, gate: `gate:${url}` });

describe("sendwellNav", () => {
    const top = [row("/app/unibox", "Inbox")];
    const sections = [
        { id: "email", label: "Email", items: [row("/app/emails", "Accounts"), row("/app/campaigns"), row("/app/contacts", "Contacts"), row("/app/leads"), row("/app/forms"), row("/app/analytics")] },
        { id: "crm", label: "CRM", items: [row("/app/crm/deals")] },
    ];
    const dashboard = row("/app/dashboard", "Dashboard");
    const nav = sendwellNav(top, sections, dashboard);

    it("puts the design's items first, in its order and wording", () => {
        expect(nav.top.map((r) => r.title)).toEqual(["Dashboard", "Inbox", "Campaigns", "Leads", "Mailboxes", "Lead finder", "Analytics"]);
    });

    it("keeps each row's own gates", () => {
        expect(nav.top.find((r) => r.url === "/app/contacts")?.gate).toBe("gate:/app/contacts");
    });

    it("moves every other row under More and drops none", () => {
        expect(nav.sections).toHaveLength(1);
        expect(nav.sections[0].id).toBe(MORE_SECTION_ID);
        expect(nav.sections[0].items.map((r) => r.url)).toEqual(["/app/forms", "/app/crm/deals"]);
        const before = new Set([...top, ...sections.flatMap((s) => s.items)].map((r) => r.url));
        const after = new Set([...nav.top, ...nav.sections.flatMap((s) => s.items)].map((r) => r.url));
        for (const url of before) expect(after.has(url)).toBe(true);
    });
});
