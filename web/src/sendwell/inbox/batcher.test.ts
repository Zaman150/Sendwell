import { describe, it, expect, vi } from "vitest";
import { createBatcher } from "./batcher";

const tick = () => new Promise((r) => setTimeout(r, 5));

describe("createBatcher", () => {
    it("sends the keys asked for in one window as one request, deduplicated", async () => {
        const send = vi.fn(async (keys: string[]) => Object.fromEntries(keys.map((k) => [k, [k.toUpperCase()]])));
        const get = createBatcher<string[]>(send, { max: 200, wait: 1, fallback: [] });
        const results = await Promise.all([get("a"), get("b"), get("a")]);
        expect(send).toHaveBeenCalledTimes(1);
        expect(send).toHaveBeenCalledWith(["a", "b"]);
        expect(results).toEqual([["A"], ["B"], ["A"]]);
    });

    it("splits a large batch at the cap and fills keys the server left out", async () => {
        const send = vi.fn(async (keys: string[]): Promise<Record<string, string[]>> =>
            keys.includes("k0") ? { k0: ["x"] } : {},
        );
        const get = createBatcher<string[]>(send, { max: 2, wait: 1, fallback: [] });
        const results = await Promise.all(["k0", "k1", "k2", "k3", "k4"].map(get));
        expect(send.mock.calls.map((c) => c[0])).toEqual([["k0", "k1"], ["k2", "k3"], ["k4"]]);
        expect(results).toEqual([["x"], [], [], [], []]);
    });

    it("rejects only the chunk that failed, and starts a fresh window after", async () => {
        const send = vi.fn(async (keys: string[]) => {
            if (keys.includes("bad")) throw new Error("boom");
            return { [keys[0]]: 1 };
        });
        const get = createBatcher<number>(send, { max: 1, wait: 1, fallback: 0 });
        const [ok, bad] = await Promise.allSettled([get("good"), get("bad")]);
        expect(ok).toEqual({ status: "fulfilled", value: 1 });
        expect(bad.status).toBe("rejected");
        await tick();
        expect(await get("later")).toBe(1);
        expect(send).toHaveBeenCalledTimes(3);
    });
});
