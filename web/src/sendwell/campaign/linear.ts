import type Sequence from "@/lib/api/models/app/campaigns/sequences/Sequence";

/** A campaign the linear editor can show faithfully: only email steps, and no conditional path anywhere. */
export function isLinear(steps: Pick<Sequence, "kind" | "conditions">[]): boolean {
    return steps.every((s) => s.kind === "email" && !(s.conditions?.branches ?? []).some((b) => (b.conditions?.length ?? 0) > 0));
}

/** The wait line between two steps, in the design's words. */
export function waitLabel(step: Pick<Sequence, "wait_after" | "thread_reply">): string {
    const days = step.wait_after;
    const wait = days === 0 ? "No wait" : `Wait ${days} ${days === 1 ? "day" : "days"}`;
    return step.thread_reply ? `${wait} · same thread` : `${wait} · new thread`;
}

/** Merge fields as the design writes them: {{.FirstName | default "there"}} reads {{firstName|there}}. */
export function friendlyTokens(text: string): string {
    return text.replace(/\{\{\s*\.?([A-Za-z][A-Za-z0-9_]*)\s*(?:\|\s*default\s+"([^"]*)"\s*)?\}\}/g, (_, name: string, fallback?: string) => {
        const camel = name.includes("_") ? name.replace(/_([a-z])/g, (_m, c: string) => c.toUpperCase()) : name.charAt(0).toLowerCase() + name.slice(1);
        return fallback === undefined ? `{{${camel}}}` : `{{${camel}|${fallback}}}`;
    });
}
