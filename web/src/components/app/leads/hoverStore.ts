// The row under the pointer, shared without React state so hovering redraws nothing but the map's hover ring.
export interface HoverStore {
    get: () => string | null;
    set: (id: string | null) => void;
    subscribe: (fn: (id: string | null) => void) => () => void;
}

export function createHoverStore(): HoverStore {
    let current: string | null = null;
    const listeners = new Set<(id: string | null) => void>();
    return {
        get: () => current,
        set: (id) => {
            if (id === current) return;
            current = id;
            listeners.forEach((fn) => fn(id));
        },
        subscribe: (fn) => {
            listeners.add(fn);
            return () => listeners.delete(fn);
        },
    };
}
