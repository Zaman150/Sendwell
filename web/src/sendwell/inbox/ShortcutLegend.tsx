// The design's shortcut legend under the inbox rail, listing only keys the inbox really binds.
const KEYS: { keys: string[]; label: string }[] = [
    { keys: ["J", "K"], label: "move" },
    { keys: ["E"], label: "archive" },
    { keys: ["C"], label: "label" },
    { keys: ["S"], label: "star" },
    { keys: ["T"], label: "correct category" },
    { keys: ["1-6"], label: "set category (Board, Triage)" },
    { keys: ["X"], label: "select" },
    { keys: ["/"], label: "search" },
];

export function ShortcutLegend() {
    return (
        <div className="mx-3 mt-4 border-t border-slate-200 pt-4">
            <div className="px-2 text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Shortcuts</div>
            <ul className="mt-2 space-y-1.5 px-2">
                {KEYS.map(({ keys, label }) => (
                    <li key={label} className="flex items-center gap-1.5 text-[12px] text-slate-600">
                        {keys.map((k) => (
                            <kbd key={k} className="inline-flex h-5 min-w-5 items-center justify-center rounded border border-slate-200 bg-slate-50 px-1 font-mono text-[10.5px] text-slate-700">
                                {k}
                            </kbd>
                        ))}
                        <span className="ml-1 truncate">{label}</span>
                    </li>
                ))}
            </ul>
        </div>
    );
}
