import { describe, expect, it } from "vitest";
import { MORE_SECTION_ID, sendwellNav } from "./nav";

const row = (url: string, title = url) => ({ title, url, gate: `gate:${url}` });

describe("sendwellNav", () => {
  const top = [row("/app/unibox", "Inbox")];
  const sections = [
    {
      id: "email",
      label: "Email",
      items: [
        row("/app/emails", "Accounts"),
        row("/app/campaigns"),
        row("/app/outbox"),
        row("/app/contacts", "Contacts"),
        row("/app/leads"),
        row("/app/forms"),
        row("/app/analytics"),
      ],
    },
    {
      id: "resources",
      label: "Resources",
      items: [
        row("/app/templates"),
        row("/app/api-keys", "API Keys"),
        row("/app/audit"),
      ],
    },
  ];
  const dashboard = row("/app/dashboard", "Dashboard");
  const nav = sendwellNav(top, sections, dashboard);

  it("puts the design's items first, in its order and wording", () => {
    expect(nav.top.map((r) => r.title)).toEqual([
      "Dashboard",
      "Inbox",
      "Campaigns",
      "Leads",
      "Mailboxes",
      "Lead finder",
      "Templates",
    ]);
  });

  it("keeps each row's own gates", () => {
    expect(nav.top.find((r) => r.url === "/app/contacts")?.gate).toBe(
      "gate:/app/contacts",
    );
  });

  it("keeps only API keys under More", () => {
    expect(nav.sections).toHaveLength(1);
    expect(nav.sections[0].id).toBe(MORE_SECTION_ID);
    expect(nav.sections[0].items.map((r) => r.url)).toEqual(["/app/api-keys"]);
  });
});
