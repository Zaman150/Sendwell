import { useState } from "react";

export type MailboxLayout = "cards" | "table";

const KEY = "sendwell.mailboxes.layout";

function read(): MailboxLayout {
    try {
        return localStorage.getItem(KEY) === "table" ? "table" : "cards";
    } catch {
        return "cards";
    }
}

/** Cards by default; the viewer's own choice is remembered in this browser. */
export function useMailboxLayout(): [MailboxLayout, (next: MailboxLayout) => void] {
    const [layout, setLayout] = useState<MailboxLayout>(read);
    const set = (next: MailboxLayout) => {
        setLayout(next);
        try {
            localStorage.setItem(KEY, next);
        } catch {
            // Storage blocked: the choice lasts for this visit only.
        }
    };
    return [layout, set];
}
