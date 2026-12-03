// The Sendwell sidebar: the design's items on top and API keys under "More"; every other page stays routed but unlisted.

interface Item {
  title: string;
  url: string;
}

interface Section<I> {
  id: string;
  label: string;
  items: I[];
}

/** The design's order, by route; each keeps the upstream row's gates, counts and badges. */
const PRIMARY: { url: string; title: string }[] = [
  { url: "/app/unibox", title: "Inbox" },
  { url: "/app/campaigns", title: "Campaigns" },
  { url: "/app/contacts", title: "Leads" },
  { url: "/app/emails", title: "Mailboxes" },
  { url: "/app/leads", title: "Lead finder" },
  { url: "/app/templates", title: "Templates" },
];

/** The only rows kept under More, by route. */
const MORE: string[] = ["/app/api-keys"];

export const MORE_SECTION_ID = "more";

/** Reorders the upstream navigation into the Sendwell sidebar, keeping each row's gates. */
export function sendwellNav<I extends Item, S extends Section<I>>(
  top: I[],
  sections: S[],
  dashboard: I,
): { top: I[]; sections: S[] } {
  const all = [...top, ...sections.flatMap((s) => s.items)];
  const primary: I[] = [dashboard];
  for (const want of PRIMARY) {
    const row = all.find((r) => r.url === want.url);
    if (row) primary.push({ ...row, title: want.title });
  }
  const more = MORE.map((url) => all.find((r) => r.url === url)).filter(
    (r): r is I => !!r,
  );
  if (more.length === 0 || sections.length === 0)
    return { top: primary, sections: [] };
  return {
    top: primary,
    sections: [
      { ...sections[0], id: MORE_SECTION_ID, label: "More", items: more },
    ],
  };
}
