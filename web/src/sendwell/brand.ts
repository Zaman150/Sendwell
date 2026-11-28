// Sendwell's identity and the switches that keep upstream Warmbly surfaces out of this build.

export const SENDWELL_NAME = "Sendwell";

/** Kindwell accent, sampled from the Sendwell UI design until the brand hex codes are confirmed. */
export const SENDWELL_ACCENT = "#F26A1B";

/**
 * Warmbly Cloud (the upstream vendor's hosted warmup pool, store and OAuth relay) is a third-party
 * service this instance never links to, so every surface that offers it stays hidden.
 */
export const UPSTREAM_CLOUD_ENABLED = false;

/** Removes the hosted-plan chapter from the product tour: its plans are the upstream vendor's. */
export function withoutUpstreamPlans<T extends { chapter: { id: string } }>(slides: readonly T[]): T[] {
    return UPSTREAM_CLOUD_ENABLED ? [...slides] : slides.filter((s) => s.chapter.id !== "plans");
}

/** Where the dashboard's help links lead: the Sendwell docs. */
export const SENDWELL_DOCS_URL = "https://github.com/Zaman150/Sendwell/tree/main/sendwell-docs";

/** The product tour plays upstream screenshots; it stays off until it is re-shot on the Sendwell design. */
export const PRODUCT_TOUR_ENABLED = false;
