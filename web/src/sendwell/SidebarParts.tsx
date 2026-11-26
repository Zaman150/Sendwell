import { Link } from "@tanstack/react-router";
import { SparklesIcon } from "lucide-react";
import { OrgSwitcher } from "@/components/layout/OrgSwitcher";
import { useAppStore } from "@/stores";
import { SendwellLogo } from "./SendwellLogo";
import { SENDWELL_NAME } from "./brand";

/** The sidebar's top on desktop: the mark and wordmark, then the workspace card. */
export function SidebarHeader({ collapsed }: { collapsed: boolean }) {
    return (
        <div className="hidden md:flex flex-col gap-3 px-3 pt-4 pb-3 shrink-0">
            <Link to="/app/dashboard" className="flex items-center gap-2.5 px-1 rounded-md focus-visible:outline-2 focus-visible:outline-offset-2" aria-label={`${SENDWELL_NAME} dashboard`}>
                <SendwellLogo className="w-8 h-8 shrink-0" />
                {!collapsed && (
                    <span className="font-display text-[19px] font-extrabold tracking-tight text-slate-900">
                        Send<span className="text-[var(--sw-brand)]">well</span>
                    </span>
                )}
            </Link>
            {!collapsed && <OrgSwitcher card />}
        </div>
    );
}

/** The design's prompt to the assistant, above the member's own row. */
export function AskAiCard({ collapsed }: { collapsed: boolean }) {
    const setOpen = useAppStore((s) => s.setAIAssistantOpen);
    if (collapsed) {
        return (
            <button
                type="button"
                onClick={() => setOpen(true)}
                aria-label={`Ask ${SENDWELL_NAME} AI`}
                className="hidden md:flex mx-3 my-2 w-8 h-8 items-center justify-center rounded-md text-[var(--sw-brand)] hover:bg-slate-100"
            >
                <SparklesIcon className="w-4 h-4" />
            </button>
        );
    }
    return (
        <div className="mx-3 my-3 rounded-xl border border-slate-200 bg-slate-100/60 p-3.5">
            <div className="flex items-center gap-2 text-[13px] font-semibold text-slate-900">
                <SparklesIcon className="w-3.5 h-3.5 text-[var(--sw-brand)]" aria-hidden />
                Ask {SENDWELL_NAME} AI
            </div>
            <p className="mt-1.5 text-[12px] leading-relaxed text-slate-500">Plan a campaign, triage replies or check a sender in plain words.</p>
            <button
                type="button"
                onClick={() => setOpen(true)}
                className="mt-3 w-full h-8 rounded-lg border border-slate-300 text-[12.5px] font-semibold text-slate-900 hover:bg-slate-200/60 transition-colors"
            >
                Open copilot
            </button>
        </div>
    );
}
