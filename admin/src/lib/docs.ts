// Docs links arrive from the API as site-relative paths with a trailing
// slash ("/development/configuration/#secrets"), never as absolute URLs.

export const DOCS_BASE = "https://github.com/Zaman150/Sendwell/tree/main/sendwell-docs";

// Inherited pages are kept as .mdx source in the repository, not published.
export const UPSTREAM_DOCS_BASE = "https://github.com/Zaman150/Sendwell/blob/main/docs/content/docs";

export function docsUrl(path: string): string {
    if (!path) return DOCS_BASE;
    if (/^https?:\/\//i.test(path)) return path;
    const rel = path.startsWith("/") ? path : `/${path}`;
    const [page, anchor] = rel.split("#", 2);
    if (page.endsWith(".md")) return `${DOCS_BASE}${rel}`;
    return `${UPSTREAM_DOCS_BASE}${page.replace(/\/$/, "")}.mdx${anchor ? `#${anchor}` : ""}`;
}
