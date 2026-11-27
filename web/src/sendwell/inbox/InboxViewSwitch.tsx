// List | Board | Triage, as a compact segmented control in each view's header.

import { ListChecksIcon, RowsIcon, SquareKanbanIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import type { InboxView } from "./triageModel";

const VIEWS: { id: InboxView; label: string; icon: typeof RowsIcon }[] = [
    { id: "list", label: "List", icon: RowsIcon },
    { id: "board", label: "Board", icon: SquareKanbanIcon },
    { id: "triage", label: "Triage", icon: ListChecksIcon },
];

export function InboxViewSwitch({
    view,
    onChange,
    showLabels = false,
    className,
}: {
    view: InboxView;
    onChange: (view: InboxView) => void;
    showLabels?: boolean;
    className?: string;
}) {
    return (
        <div
            role="radiogroup"
            aria-label="Inbox view"
            className={cn("inline-flex items-center h-7 p-0.5 rounded-md border border-slate-200 bg-white shrink-0", className)}
        >
            {VIEWS.map(({ id, label, icon: Icon }) => {
                const active = id === view;
                return (
                    <button
                        key={id}
                        type="button"
                        role="radio"
                        aria-checked={active}
                        aria-label={label}
                        title={label}
                        onClick={() => onChange(id)}
                        className={cn(
                            "h-full rounded-[5px] inline-flex items-center justify-center gap-1 text-[11.5px] transition-colors",
                            showLabels ? "px-2" : "w-6",
                            active ? "bg-sky-50 text-sky-700 font-medium" : "text-slate-500 hover:text-slate-900 hover:bg-slate-100",
                        )}
                    >
                        <Icon className="w-3.5 h-3.5 shrink-0" />
                        {showLabels && <span className="hidden sm:inline">{label}</span>}
                    </button>
                );
            })}
        </div>
    );
}
