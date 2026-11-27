// The Board and Triage keys go through the one registry the `?` modal renders.

import React from "react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, cleanup, fireEvent } from "@testing-library/react";
import { createPassthroughRouter, renderRouter } from "@/test/routerHarness";
import { useKeyboardShortcuts, visibleShortcuts } from "@/hooks/useKeyboardShortcuts";
import { useShortcutActions, type ShortcutActions } from "@/hooks/useShortcutActions";
import { useAppStore } from "@/stores";

function Shortcuts() {
    useKeyboardShortcuts();
    return null;
}

function Provider({ actions }: { actions: ShortcutActions }) {
    useShortcutActions(actions);
    return null;
}

function mount(actions: ShortcutActions) {
    return renderRouter(
        createPassthroughRouter(
            <>
                <Shortcuts />
                <Provider actions={actions} />
            </>,
            "/app/start",
        ),
    );
}

function press(key: string, init: Partial<KeyboardEventInit> = {}) {
    act(() => {
        fireEvent.keyDown(document.body, { key, ...init });
    });
}

beforeEach(() => useAppStore.getState().clearSequence());
afterEach(cleanup);

describe("inbox triage shortcuts", () => {
    it("passes the digit to setCategory, and only 1-6", async () => {
        const setCategory = vi.fn();
        await mount({ setCategory });
        press("3");
        press("7");
        press("2", { shiftKey: true });
        expect(setCategory.mock.calls).toEqual([["3"]]);
    });

    it("lets a digit through after a pending g", async () => {
        const setCategory = vi.fn();
        await mount({ setCategory });
        press("g");
        press("5");
        expect(setCategory).toHaveBeenCalledWith("5");
        expect(useAppStore.getState().keySequence).toEqual([]);
    });

    it("stars on s, corrects on t, and moves columns on h/l", async () => {
        const toggleStar = vi.fn();
        const correctCategory = vi.fn();
        const boardColumn = vi.fn();
        await mount({ toggleStar, correctCategory, boardColumn });
        press("s");
        press("t");
        press("h");
        press("l");
        expect(toggleStar).toHaveBeenCalledTimes(1);
        expect(correctCategory).toHaveBeenCalledTimes(1);
        expect(boardColumn.mock.calls).toEqual([[-1], [1]]);
    });

    it("gives Enter to Triage over opening a list row", async () => {
        const triageAccept = vi.fn();
        const listOpen = vi.fn();
        await mount({ triageAccept, listOpen });
        press("Enter");
        expect(triageAccept).toHaveBeenCalledTimes(1);
        expect(listOpen).not.toHaveBeenCalled();
    });

    it("lists the inbox keys only while a view provides them", async () => {
        expect(visibleShortcuts("inbox")).toEqual([]);
        await mount({ toggleStar: vi.fn(), setCategory: vi.fn() });
        expect(visibleShortcuts("inbox").map((s) => s.keys.join("+"))).toEqual(["s", "1-6"]);
    });

    it("leaves the existing list keys alone", async () => {
        const listArchive = vi.fn();
        const listToggleSelect = vi.fn();
        const labelThread = vi.fn();
        await mount({ listArchive, listToggleSelect, labelThread, toggleStar: vi.fn() });
        press("e");
        press("x");
        press("c");
        expect(listArchive).toHaveBeenCalledTimes(1);
        expect(listToggleSelect).toHaveBeenCalledTimes(1);
        expect(labelThread).toHaveBeenCalledTimes(1);
    });
});
