// The AI column editor: a question the configured AI answers for every
// company from its website, in plain language (ScrapeGraphAI-style
// extraction without a separate service). Saved to the ideal customer profile.
import { useEffect, useRef, useState } from "react";
import toast from "react-hot-toast/headless";
import { AnimatePresence, motion } from "framer-motion";
import { SparklesIcon, XIcon } from "lucide-react";
import useClickOutside from "@/hooks/useClickOutside";
import { useConfirm } from "@/hooks/context/confirm";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { cn } from "@/lib/utils";
import { useICP, useICPMutations, type AIColumnFormat, type ICPAIColumn } from "../leadgen/api";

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
    useEffect(() => {
        if (!open) return;
        setName(editing?.name ?? "");
        setPrompt(editing?.prompt ?? "");
        setFormat(editing?.format ?? "text");
    }, [open, editing]);
    useClickOutside(open, () => onClose(), ref);

    const profile = icp.data?.profile;
    const columns = profile?.ai_columns ?? [];
    const full = !editing && columns.length >= 10;
    const canSave = !!profile && name.trim() !== "" && prompt.trim() !== "" && !full && !save.isPending;

    const submit = async () => {
        if (!profile || !canSave) return;
        const col: ICPAIColumn = { id: editing?.id ?? "", name: name.trim(), prompt: prompt.trim(), format };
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
        confirm.show(`Delete the AI column "${editing.name}"? Its answers stay on the leads but are no longer shown.`, async () => {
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
                    aria-label={editing ? "Edit AI column" : "Add AI column"}
                    initial={{ x: 24, opacity: 0 }}
                    animate={{ x: 0, opacity: 1 }}
                    exit={{ x: 24, opacity: 0 }}
                    transition={{ duration: 0.16 }}
                    className="absolute right-0 top-0 z-30 h-full w-full max-w-[380px] border-l border-slate-200 bg-white shadow-[-12px_0_32px_-20px_rgba(15,23,42,0.35)] flex flex-col"
                >
                    <div className="shrink-0 h-11 px-3 flex items-center gap-2 border-b border-slate-200">
                        <SparklesIcon className="size-4 text-violet-600" />
                        <h2 className="text-[13.5px] font-semibold text-slate-900">{editing ? "Edit AI column" : "Add AI column"}</h2>
                        <button type="button" onClick={onClose} className="ml-auto h-7 w-7 rounded-md inline-flex items-center justify-center text-slate-500 hover:bg-slate-100" aria-label="Close">
                            <XIcon className="size-4" />
                        </button>
                    </div>
                    <div className="flex-1 min-h-0 overflow-y-auto p-3 space-y-3.5">
                        <p className="text-[12px] leading-relaxed text-slate-600">
                            Ask anything about each company. The AI reads its listing and its website and answers in the column. Uses this instance&apos;s AI provider; a local
                            Ollama model costs nothing.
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
                        {full && <p className="text-[11.5px] text-amber-700">A workspace can have up to 10 AI columns. Delete one to add another.</p>}
                        {icp.data && !icp.data.ai_ready && (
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
