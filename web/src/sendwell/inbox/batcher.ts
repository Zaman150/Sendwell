// Collects per-key lookups made within one short window into one request per
// `max` keys, so every visible row can ask for its own data and still cost a
// single round trip.

export function createBatcher<V>(
    send: (keys: string[]) => Promise<Record<string, V>>,
    options: { max: number; wait?: number; fallback: V },
): (key: string) => Promise<V> {
    let pending = new Map<string, { resolve: (v: V) => void; reject: (e: unknown) => void }[]>();
    let timer: ReturnType<typeof setTimeout> | null = null;

    const flush = () => {
        timer = null;
        const batch = pending;
        pending = new Map();
        const keys = [...batch.keys()];
        for (let i = 0; i < keys.length; i += options.max) {
            const chunk = keys.slice(i, i + options.max);
            send(chunk).then(
                (result) => {
                    for (const k of chunk) {
                        const value = result?.[k] ?? options.fallback;
                        for (const w of batch.get(k) ?? []) w.resolve(value);
                    }
                },
                (err) => {
                    for (const k of chunk) for (const w of batch.get(k) ?? []) w.reject(err);
                },
            );
        }
    };

    return (key: string) =>
        new Promise<V>((resolve, reject) => {
            const waiting = pending.get(key) ?? [];
            waiting.push({ resolve, reject });
            pending.set(key, waiting);
            if (timer === null) timer = setTimeout(flush, options.wait ?? 10);
        });
}
