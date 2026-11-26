import { LayoutGridIcon, ListIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import type { MailboxLayout } from "./useMailboxLayout";

const OPTIONS: { id: MailboxLayout; label: string; icon: typeof ListIcon }[] = [
    { id: "cards", label: "Cards", icon: LayoutGridIcon },
    { id: "table", label: "Table", icon: ListIcon },
];

/** Cards for the overview, the table for selecting and changing many mailboxes at once. */
export function MailboxLayoutToggle({ value, onChange }: { value: MailboxLayout; onChange: (next: MailboxLayout) => void }) {
    return (
        <div role="radiogroup" aria-label="Layout" className="flex h-7 shrink-0 items-center rounded-md border border-slate-200 bg-white p-0.5">
            {OPTIONS.map(({ id, label, icon: Icon }) => (
                <button
                    key={id}
                    type="button"
                    role="radio"
                    aria-checked={value === id}
                    onClick={() => onChange(id)}
                    title={label}
                    className={cn("flex h-full items-center gap-1 rounded px-2 text-[12px] font-medium", value === id ? "bg-slate-900 text-white" : "text-slate-500 hover:text-slate-900")}
                >
                    <Icon className="w-3.5 h-3.5" aria-hidden />
                    <span className="hidden sm:inline">{label}</span>
                </button>
            ))}
        </div>
    );
}
