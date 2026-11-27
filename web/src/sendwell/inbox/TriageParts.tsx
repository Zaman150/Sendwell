// Small pieces the List, Board and Triage views share: intent chips, the star
// toggle and the "Correct category" menu (the `t` key).

import React from "react";
import { CheckIcon, LayersIcon, StarIcon } from "lucide-react";

import {
    PopoverMenu,
    PopoverMenuContent,
    PopoverMenuItem,
    PopoverMenuKbd,
    PopoverMenuLabel,
    PopoverMenuTrigger,
} from "@/components/ui/popover-menu";
import { cn } from "@/lib/utils";
import { useSetThreadCategory, useToggleStar, useTriageCategories } from "./useTriage";
import {
    CATEGORY_COLORS,
    categoryForDigit,
    categoryOf,
    isStarred,
    UNCATEGORIZED,
    type IntentChip,
    type ThreadLabel,
} from "./triageModel";

export function IntentChips({
    chips,
    max = 3,
    className,
}: {
    chips: readonly IntentChip[] | undefined;
    max?: number;
    className?: string;
}) {
    const list = chips ?? [];
    if (list.length === 0) return null;
    const shown = list.slice(0, max);
    return (
        <span className={cn("inline-flex flex-wrap items-center gap-1 min-w-0", className)}>
            {shown.map((c) => (
                <span
                    key={c.key}
                    className="inline-flex items-center h-4 px-1.5 rounded-sm border border-sky-100 bg-sky-50 text-[10px] font-medium text-sky-700 whitespace-nowrap"
                >
                    {c.label}
                </span>
            ))}
            {list.length > max && (
                <span
                    className="text-[10px] text-slate-400 tabular-nums"
                    title={list.slice(max).map((c) => c.label).join(", ")}
                >
                    +{list.length - max}
                </span>
            )}
        </span>
    );
}

export function StarButton({
    threadId,
    labels,
    className,
    size = "md",
}: {
    threadId: string;
    labels: readonly ThreadLabel[] | undefined;
    className?: string;
    size?: "sm" | "md";
}) {
    const star = useToggleStar();
    const starred = isStarred(labels);
    return (
        <button
            type="button"
            aria-pressed={starred}
            aria-label={starred ? "Unstar (s)" : "Star (s)"}
            title={starred ? "Unstar (s)" : "Star (s)"}
            onClick={(e) => {
                e.stopPropagation();
                star.mutate({ threadId });
            }}
            className={cn(
                "rounded-md inline-flex items-center justify-center transition-colors",
                size === "sm" ? "size-6" : "size-7",
                starred ? "text-amber-500 hover:bg-amber-50" : "text-slate-400 hover:text-slate-900 hover:bg-slate-100",
                className,
            )}
        >
            <StarIcon className={size === "sm" ? "w-3.5 h-3.5" : "w-[15px] h-[15px]"} fill={starred ? "currentColor" : "none"} />
        </button>
    );
}

/** A dot in the category's colour; Uncategorized is hollow. */
export function CategoryDot({ categoryKey, className }: { categoryKey: string; className?: string }) {
    if (categoryKey === UNCATEGORIZED) {
        return <span aria-hidden className={cn("size-2 rounded-full border border-slate-300 shrink-0", className)} />;
    }
    return (
        <span
            aria-hidden
            className={cn("size-2 rounded-full shrink-0", className)}
            style={{ backgroundColor: CATEGORY_COLORS[categoryKey] ?? "#94a3b8" }}
        />
    );
}

/**
 * "Correct category": files the thread under one of the categories, replacing
 * the one it had. Opens from its trigger or the `t` key; digits pick while open.
 */
export function CategoryMenu({
    threadId,
    labels,
    open,
    onOpenChange,
    variant = "icon",
    align = "end",
    triggerClassName,
    onPicked,
}: {
    threadId: string;
    labels: readonly ThreadLabel[] | undefined;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    variant?: "icon" | "small";
    align?: "start" | "end";
    triggerClassName?: string;
    onPicked?: (key: string) => void;
}) {
    const categories = useTriageCategories();
    const setCategory = useSetThreadCategory();
    const current = categoryOf(labels, categories);
    const currentTitle = categories.find((c) => c.key === current)?.title;

    const pick = React.useCallback(
        (key: string) => {
            onOpenChange(false);
            if (key !== current) setCategory.mutate({ threadId, key });
            onPicked?.(key);
        },
        [current, onOpenChange, onPicked, setCategory, threadId],
    );

    // The menu takes focus, and its typeahead would swallow a digit, so digits are read first here.
    React.useEffect(() => {
        if (!open) return;
        const onKey = (e: KeyboardEvent) => {
            if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
            const cat = categoryForDigit(e.key, categories);
            if (!cat) return;
            e.preventDefault();
            e.stopPropagation();
            pick(cat.key);
        };
        window.addEventListener("keydown", onKey, true);
        return () => window.removeEventListener("keydown", onKey, true);
    }, [open, categories, pick]);

    const label = currentTitle ? `Category: ${currentTitle}. Correct category (t)` : "Set category (t)";
    return (
        <PopoverMenu align={align} side="bottom" open={open} onOpenChange={onOpenChange}>
            <PopoverMenuTrigger asChild>
                <button
                    type="button"
                    aria-label={label}
                    title={label}
                    className={cn(
                        "rounded-md inline-flex items-center justify-center transition-colors",
                        variant === "small" ? "size-6" : "size-7",
                        open ? "bg-slate-100 text-slate-900" : "text-slate-500 hover:text-slate-900 hover:bg-slate-100",
                        triggerClassName,
                    )}
                >
                    <LayersIcon className={variant === "small" ? "w-3.5 h-3.5" : "w-[15px] h-[15px]"} />
                </button>
            </PopoverMenuTrigger>
            <PopoverMenuContent minWidth={220} aria-label="Correct category">
                <PopoverMenuLabel>Correct category</PopoverMenuLabel>
                {categories.map((c) => (
                    <PopoverMenuItem
                        key={c.key}
                        onSelect={() => pick(c.key)}
                        selected={c.key === current}
                        icon={<CategoryDot categoryKey={c.key} />}
                        trailing={
                            <span className="inline-flex items-center gap-2">
                                {c.key === current && <CheckIcon className="w-3 h-3 text-sky-600" />}
                                <PopoverMenuKbd>{c.shortcut}</PopoverMenuKbd>
                            </span>
                        }
                    >
                        {c.title}
                    </PopoverMenuItem>
                ))}
            </PopoverMenuContent>
        </PopoverMenu>
    );
}
