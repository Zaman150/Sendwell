// The open conversation over the Board: a right-hand drawer that closes on the
// backdrop, its close button and Escape (once no popover or confirm is open).

import React from "react";
import { createPortal } from "react-dom";
import { AnimatePresence, motion } from "framer-motion";

export function ThreadDrawer({
    open,
    onClose,
    children,
}: {
    open: boolean;
    onClose: () => void;
    children: React.ReactNode;
}) {
    const panelRef = React.useRef<HTMLDivElement>(null);
    const closeRef = React.useRef(onClose);
    closeRef.current = onClose;

    React.useEffect(() => {
        if (!open) return;
        const onKey = (e: KeyboardEvent) => {
            if (e.key !== "Escape" || e.defaultPrevented) return;
            // The innermost layer owns Escape: a popover or the confirm closes first.
            if (document.querySelector('[data-floating], [role="alertdialog"]')) return;
            const t = e.target as HTMLElement | null;
            if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)) {
                t.blur();
                return;
            }
            closeRef.current();
        };
        window.addEventListener("keydown", onKey);
        return () => window.removeEventListener("keydown", onKey);
    }, [open]);

    if (typeof document === "undefined") return null;
    return createPortal(
        <AnimatePresence>
            {open && (
                <motion.div
                    key="thread-drawer"
                    initial={{ opacity: 0 }}
                    animate={{ opacity: 1 }}
                    exit={{ opacity: 0 }}
                    transition={{ duration: 0.16 }}
                    className="fixed inset-0 z-[100] flex justify-end bg-slate-900/20 backdrop-blur-[1px]"
                    onMouseDown={(e) => {
                        if (e.target === e.currentTarget) closeRef.current();
                    }}
                >
                    <motion.div
                        ref={panelRef}
                        role="dialog"
                        aria-modal="true"
                        aria-label="Conversation"
                        tabIndex={-1}
                        initial={{ x: "100%" }}
                        animate={{ x: 0 }}
                        exit={{ x: "100%" }}
                        transition={{ type: "spring", stiffness: 340, damping: 34 }}
                        onAnimationComplete={() => {
                            const panel = panelRef.current;
                            if (panel && !panel.contains(document.activeElement)) panel.focus({ preventScroll: true });
                        }}
                        onMouseDown={(e) => e.stopPropagation()}
                        className="h-full w-full md:w-[min(760px,calc(100%-3rem))] bg-white border-l border-slate-200 shadow-[-8px_0_24px_-12px_rgba(15,23,42,0.18)] flex flex-col outline-none"
                    >
                        {children}
                    </motion.div>
                </motion.div>
            )}
        </AnimatePresence>,
        document.body,
    );
}
