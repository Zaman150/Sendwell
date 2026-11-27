// Sendwell: parsing for the pool minimum and new mailbox schedule form.

// parseSteps reads "5, 10, 20" as up to 12 rising whole numbers from 1 to 5000, or null.
export function parseSteps(raw: string): number[] | null {
    const parts = raw.split(/[\s,]+/).filter(Boolean);
    if (parts.length === 0 || parts.length > 12) return null;
    const out: number[] = [];
    for (const p of parts) {
        if (!/^\d+$/.test(p)) return null;
        const n = Number(p);
        if (n < 1 || n > 5000 || (out.length > 0 && n < out[out.length - 1])) return null;
        out.push(n);
    }
    return out;
}

// whole reads a whole number inside [min, max], or null.
export function whole(raw: string, min: number, max: number): number | null {
    if (!/^\d+$/.test(raw.trim())) return null;
    const n = Number(raw);
    return n >= min && n <= max ? n : null;
}
