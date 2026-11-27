import { describe, expect, it } from "vitest";
import { DOCS_BASE, UPSTREAM_DOCS_BASE, docsUrl } from "./docs";

describe("docsUrl", () => {
    it("sends Sendwell pages to sendwell-docs and inherited pages to their source", () => {
        expect(docsUrl("/deploy.md#health-checks")).toBe(`${DOCS_BASE}/deploy.md#health-checks`);
        expect(docsUrl("/development/instance-health/#redis")).toBe(`${UPSTREAM_DOCS_BASE}/development/instance-health.mdx#redis`);
        expect(docsUrl("/development/warmblyctl/")).toBe(`${UPSTREAM_DOCS_BASE}/development/warmblyctl.mdx`);
        expect(docsUrl("https://example.com")).toBe("https://example.com");
        expect(docsUrl("")).toBe(DOCS_BASE);
    });
});
