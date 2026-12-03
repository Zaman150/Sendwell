// The AI column editor: a question the configured AI answers for every
// company from its website, in plain language (ScrapeGraphAI-style
// extraction without a separate service). Saved to the ideal customer profile.
import { useEffect, useRef, useState } from "react";
import toast from "react-hot-toast/headless";
import { AnimatePresence, motion } from "framer-motion";
import { FunctionSquareIcon, SparklesIcon, XIcon } from "lucide-react";
import useClickOutside from "@/hooks/useClickOutside";
import { useConfirm } from "@/hooks/context/confirm";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { useICP, useICPMutations, type AIColumnFormat, type ICPAIColumn } from "../leadgen/api";
import { FIELDS, compile } from "./formula";

const FORMULA_EXAMPLES = ['if(fit >= 70 and has_email, "Call first", "Later")', 'concat(first(name), " in ", city)', 'contains(tech, "Shopify") and reviews < 20'];

// syntaxError is why an expression cannot be read, or "" when it can.
function syntaxError(src: string): string {
    if (!src.trim()) return "";
    const n = compile(src);
    return n instanceof Error ? n.message : "";
}

const FORMATS: { id: AIColumnFormat; label: string; hint: string }[] = [
    { id: "text", label: "Short text", hint: "Up to 30 words" },
    { id: "yes_no", label: "Yes or no", hint: "Yes, No or Unknown" },
    { id: "number", label: "Number", hint: "One number or Unknown" },
];

const EXAMPLES = ["Do they sell to other businesses?", "Which products or services do they offer most?", "How many locations do they have?", "Do they ship internationally?"];

export default function AIColumnPanel({
    open,
    editing,
    onClose,
    onSaved,
}: {
    open: boolean;
    // The column being edited; null adds a new one.
    editing: ICPAIColumn | null;
    onClose: () => void;
    onSaved: (column: ICPAIColumn, isNew: boolean) => void;
}) {
    const ref = useRef<HTMLDivElement>(null);
    const icp = useICP();
    const { save } = useICPMutations();
    const confirm = useConfirm();
    const [name, setName] = useState("");
    const [prompt, setPrompt] = useState("");
    const [format, setFormat] = useState<AIColumnFormat>("text");
    const [kind, setKind] = useState<"ai" | "formula">("ai");
    const [formula, setFormula] = useState("");
    const [runIf, setRunIf] = useState("");
    useEffect(() => {
        if (!open) return;
        setName(editing?.name ?? "");
        setPrompt(editing?.prompt ?? "");
        setFormat(editing?.format ?? "text");
        setKind(editing?.kind === "formula" ? "formula" : "ai");
        setFormula(editing?.formula ?? "");
        setRunIf(editing?.run_if ?? "");
    }, [open, editing]);
    useClickOutside(open, () => onClose(), ref);

    const profile = icp.data?.profile;
    const columns = profile?.ai_columns ?? [];
    const full = !editing && columns.length >= 10;
    const formulaError = kind === "formula" ? syntaxError(formula) : "";
    const runIfError = kind === "ai" ? syntaxError(runIf) : "";
    const filled = kind === "formula" ? formula.trim() !== "" : prompt.trim() !== "";
    const canSave = !!profile && name.trim() !== "" && filled && !formulaError && !runIfError && !full && !save.isPending;

    const submit = async () => {
        if (!profile || !canSave) return;
        const col: ICPAIColumn =
            kind === "formula"
                ? { id: editing?.id ?? "", name: name.trim(), prompt: "", format: "text", kind: "formula", formula: formula.trim() }
                : { id: editing?.id ?? "", name: name.trim(), prompt: prompt.trim(), format, ...(runIf.trim() ? { run_if: runIf.trim() } : {}) };
        const next = editing ? columns.map((c) => (c.id === editing.id ? col : c)) : [...columns, col];
        try {
            const res = await save.mutateAsync({ ...profile, ai_columns: next });
            const saved = editing ? res.profile.ai_columns?.find((c) => c.id === editing.id) : res.profile.ai_columns?.[res.profile.ai_columns.length - 1];
            if (saved) onSaved(saved, !editing);
            onClose();
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };
    const remove = () => {
        if (!profile || !editing) return;
        confirm.show(`Delete the column "${editing.name}"? Any answers stay on the leads but are no longer shown.`, async () => {
            try {
                await save.mutateAsync({ ...profile, ai_columns: columns.filter((c) => c.id !== editing.id) });
                onClose();
            } catch (e) {
                toast.error(buildError(e as AppError));
            }
        });
    };

    return (
        <AnimatePresence>
            {open && (
                <motion.aside
                    ref={ref}
                    role="dialog"
                    aria-label={editing ? "Edit column" : "Add column"}
                    initial={{ x: 24, opacity: 0 }}
                    animate={{ x: 0, opacity: 1 }}
                    exit={{ x: 24, opacity: 0 }}
                    transition={{ duration: 0.16 }}
                    className="absolute right-0 top-0 z-30 h-full w-full max-w-[380px] border-l border-slate-200 bg-white shadow-[-12px_0_32px_-20px_rgba(15,23,42,0.35)] flex flex-col"
                >
                    <div className="shrink-0 h-11 px-3 flex items-center gap-2 border-b border-slate-200">
                        {kind === "formula" ? <FunctionSquareIcon className="size-4 text-sky-600" /> : <SparklesIcon className="size-4 text-violet-600" />}
                        <h2 className="text-[13.5px] font-semibold text-slate-900">
                            {editing ? "Edit" : "Add"} {kind === "formula" ? "formula column" : "AI column"}
                        </h2>
                        <button type="button" onClick={onClose} className="ml-auto h-7 w-7 rounded-md inline-flex items-center justify-center text-slate-500 hover:bg-slate-100" aria-label="Close">
                            <XIcon className="size-4" />
                        </button>
                    </div>
                    <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-3.5">
                        {!editing && (
                            <div className="grid grid-cols-2 gap-1.5" role="radiogroup" aria-label="Column kind">
                                {(
                                    [
                                        ["ai", "AI question", "Answered from each website"],
                                        ["formula", "Formula", "Computed from the lead's fields"],
                                    ] as const
                                ).map(([id, label, hint]) => (
                                    <button
                                        key={id}
                                        type="button"
                                        role="radio"
                                        aria-checked={kind === id}
                                        onClick={() => setKind(id)}
                                        className={cn("rounded-md border px-2 py-1.5 text-left transition-colors", kind === id ? "border-sky-300 bg-sky-50" : "border-slate-200 hover:border-slate-300")}
                                    >
                                        <span className={cn("block text-[12px] font-medium", kind === id ? "text-sky-700" : "text-slate-800")}>{label}</span>
                                        <span className="block text-[10.5px] text-slate-500">{hint}</span>
                                    </button>
                                ))}
                            </div>
                        )}
                        <p className="text-[12px] leading-relaxed text-slate-600">
                            {kind === "formula"
                                ? "Combine what is known about each lead into one value, like a spreadsheet formula. It is computed in the table, instantly and for free."
                                : "Ask anything about each company. The AI reads its listing and its website and answers in the column. Uses this instance's AI provider; a local Ollama model costs nothing."}
                        </p>
                        <label className="block">
                            <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Column name</span>
                            <input
                                value={name}
                                onChange={(e) => setName(e.target.value)}
                                maxLength={40}
                                placeholder="e.g. Sells B2B"
                                className="h-8 w-full rounded-md border border-slate-200 bg-white px-2 text-[12.5px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                            />
                        </label>
                        {kind === "formula" ? (
                            <div className="space-y-2">
                                <label className="block">
                                    <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Formula</span>
                                    <textarea
                                        value={formula}
                                        onChange={(e) => setFormula(e.target.value)}
                                        maxLength={500}
                                        rows={3}
                                        spellCheck={false}
                                        placeholder='e.g. if(fit >= 70, "Hot", "Cold")'
                                        className={cn(
                                            "w-full resize-none rounded-md border bg-white px-2 py-1.5 font-mono text-[12px] text-slate-900 placeholder:text-slate-400 outline-none focus:ring-2",
                                            formulaError ? "border-rose-300 focus:ring-rose-100" : "border-slate-200 focus:border-sky-400 focus:ring-sky-100",
                                        )}
                                    />
                                </label>
                                {formulaError && <p className="text-[11px] text-rose-600">{formulaError}</p>}
                                {!formula && (
                                    <div className="flex flex-wrap gap-1">
                                        {FORMULA_EXAMPLES.map((x) => (
                                            <button
                                                key={x}
                                                type="button"
                                                onClick={() => setFormula(x)}
                                                className="rounded-full border border-dashed border-slate-300 px-2 py-0.5 font-mono text-[10.5px] text-slate-500 hover:border-slate-400 hover:text-slate-900"
                                            >
                                                {x}
                                            </button>
                                        ))}
                                    </div>
                                )}
                                <FieldHelp />
                            </div>
                        ) : (
                            <>
                        <label className="block">
                            <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Question</span>
                            <textarea
                                value={prompt}
                                onChange={(e) => setPrompt(e.target.value)}
                                maxLength={1000}
                                rows={4}
                                placeholder="What do you want to know about each company?"
                                className="w-full resize-none rounded-md border border-slate-200 bg-white px-2 py-1.5 text-[12.5px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                            />
                        </label>
                        {!prompt && (
                            <div className="flex flex-wrap gap-1">
                                {EXAMPLES.map((x) => (
                                    <button
                                        key={x}
                                        type="button"
                                        onClick={() => setPrompt(x)}
                                        className="rounded-full border border-dashed border-slate-300 px-2 py-0.5 text-[11px] text-slate-500 hover:border-slate-400 hover:text-slate-900"
                                    >
                                        {x}
                                    </button>
                                ))}
                            </div>
                        )}
                        <div>
                            <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Answer</span>
                            <div className="grid grid-cols-3 gap-1.5">
                                {FORMATS.map((f) => (
                                    <button
                                        key={f.id}
                                        type="button"
                                        aria-pressed={format === f.id}
                                        onClick={() => setFormat(f.id)}
                                        className={cn(
                                            "rounded-md border px-2 py-1.5 text-left transition-colors",
                                            format === f.id ? "border-sky-300 bg-sky-50" : "border-slate-200 hover:border-slate-300",
                                        )}
                                    >
                                        <span className={cn("block text-[12px] font-medium", format === f.id ? "text-sky-700" : "text-slate-800")}>{f.label}</span>
                                        <span className="block text-[10.5px] text-slate-500">{f.hint}</span>
                                    </button>
                                ))}
                            </div>
                        </div>
                        <label className="block">
                            <span className="mb-1 block text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Only run if (optional)</span>
                            <input
                                value={runIf}
                                onChange={(e) => setRunIf(e.target.value)}
                                maxLength={500}
                                spellCheck={false}
                                placeholder="e.g. fit >= 60 and has_website"
                                className={cn(
                                    "h-8 w-full rounded-md border bg-white px-2 font-mono text-[12px] text-slate-900 placeholder:text-slate-400 outline-none focus:ring-2",
                                    runIfError ? "border-rose-300 focus:ring-rose-100" : "border-slate-200 focus:border-sky-400 focus:ring-sky-100",
                                )}
                            />
                            <span className={cn("mt-1 block text-[11px]", runIfError ? "text-rose-600" : "text-slate-500")}>
                                {runIfError || "Rows where this is false are skipped, so the AI is only asked about leads worth it."}
                            </span>
                        </label>
                            </>
                        )}
                        {full && <p className="text-[11.5px] text-amber-700">A workspace can have up to 10 AI and formula columns. Delete one to add another.</p>}
                        {kind === "ai" && icp.data && !icp.data.ai_ready && (
                            <p className="text-[11.5px] text-amber-700">No AI provider is set up on this instance (AI_PROVIDER), so this column cannot run yet.</p>
                        )}
                    </div>
                    <div className="shrink-0 p-3 border-t border-slate-200 flex items-center gap-2">
                        {editing && (
                            <button type="button" onClick={remove} className="h-8 px-3 rounded-md text-[12.5px] font-medium text-rose-600 hover:bg-rose-50">
                                Delete
                            </button>
                        )}
                        <button
                            type="button"
                            disabled={!canSave}
                            onClick={submit}
                            className="ml-auto h-8 px-3 rounded-md bg-sky-600 text-white text-[12.5px] font-semibold hover:bg-sky-700 disabled:opacity-50"
                        >
                            {editing ? "Save" : "Add column"}
                        </button>
                    </div>
                </motion.aside>
            )}
        </AnimatePresence>
    );
}

// FieldHelp lists the fields and functions a formula can use.
function FieldHelp() {
    return (
        <details className="rounded-md border border-slate-200 px-2.5 py-1.5 text-[11.5px] text-slate-600">
            <summary className="cursor-pointer select-none text-slate-700">Fields and functions</summary>
            <ul className="mt-1.5 space-y-0.5">
                {FIELDS.map(([name, what]) => (
                    <li key={name}>
                        <code className="text-[11px] text-slate-800">{name}</code>: {what}
                    </li>
                ))}
                <li>
                    <code className="text-[11px] text-slate-800">ai(&quot;Column name&quot;)</code>: an AI column&apos;s answer
                </li>
            </ul>
            <p className="mt-1.5">
                Operators <code className="text-[11px]">+ - * / == != &lt; &gt; and or not</code>; functions{" "}
                <code className="text-[11px]">if lower upper len contains startswith endswith concat coalesce round min max first</code>.
            </p>
        </details>
    );
}
