// "Describe your leads": a sentence becomes the lead finder's search (type of
// company, places or country, hiring, company filters and decision makers).
// It only fills the form; nothing runs until Find leads is pressed.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { AnimatePresence, motion } from "framer-motion";
import { Loader2Icon, SparklesIcon, XIcon } from "lucide-react";
import Request from "@/lib/api/client/Request";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import type { ICPCompanyFilter } from "../leadgen/api";

export interface LeadSearchPlan {
    query: string;
    category: string;
    // The kind of company when query is a job title (a hiring search).
    company_query?: string;
    locations: string[];
    country: string;
    hiring: boolean;
    companies: ICPCompanyFilter;
    decision_makers: string[];
    exclude_titles: string[];
    summary: string;
}

const EXAMPLES = [
    "Dutch Shopify stores selling skincare, 10 to 50 employees, the owner or marketing manager",
    "Plastic surgeons in Miami and Los Angeles, the lead surgeon or practice manager",
    "Software companies in Tokyo that are hiring sales people",
];

export default function AISearchBox({ onApply, ready = true }: { onApply: (plan: LeadSearchPlan) => Promise<void>; ready?: boolean }) {
    const [prompt, setPrompt] = useState("");
    const [error, setError] = useState<string | null>(null);
    const [summary, setSummary] = useState<string | null>(null);
    const plan = useMutation({
        mutationFn: (text: string) => Request<LeadSearchPlan>({ method: "POST", url: "/leads/plan", data: { prompt: text }, authorization: true }),
    });
    const [applying, setApplying] = useState(false);
    const busy = plan.isPending || applying;

    const run = async (text = prompt) => {
        const t = text.trim();
        if (!t || busy) return;
        setPrompt(t);
        setError(null);
        setSummary(null);
        try {
            const p = await plan.mutateAsync(t);
            setApplying(true);
            await onApply(p);
            setSummary(p.summary || "The search below is filled in. Check it, then press Find leads.");
        } catch (e) {
            setError(buildError(e as AppError));
        } finally {
            setApplying(false);
        }
    };

    if (!ready) {
        return (
            <p className="rounded-lg border border-dashed border-slate-200 px-2.5 py-2 text-[11.5px] text-slate-500">
                Describing your leads in a sentence needs AI, which is not set up here yet. Use the steps below instead.
            </p>
        );
    }
    return (
        <div className="rounded-lg border border-violet-200 bg-violet-50/60 p-2.5">
            <div className="mb-1.5 flex items-center gap-1.5 text-[10px] font-medium uppercase tracking-[0.14em] text-violet-700">
                <SparklesIcon className="size-3" />
                Describe your leads
            </div>
            <textarea
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                        e.preventDefault();
                        void run();
                    }
                }}
                maxLength={1000}
                rows={3}
                disabled={busy}
                placeholder="Who do you want to reach? The kind of company, where, how big, and which people."
                aria-label="Describe the leads you want"
                className="w-full resize-none rounded-md border border-violet-200 bg-white px-2 py-1.5 text-[12.5px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-violet-400 focus:ring-2 focus:ring-violet-100 disabled:opacity-60"
            />
            {!prompt && (
                <div className="mt-1.5 flex flex-wrap gap-1">
                    {EXAMPLES.map((x) => (
                        <button
                            key={x}
                            type="button"
                            onClick={() => void run(x)}
                            className="rounded-full border border-dashed border-violet-200 bg-white px-2 py-0.5 text-left text-[11px] text-slate-500 hover:border-violet-300 hover:text-slate-900"
                        >
                            {x}
                        </button>
                    ))}
                </div>
            )}
            <button
                type="button"
                onClick={() => void run()}
                disabled={!prompt.trim() || busy}
                className="mt-2 h-8 w-full rounded-md bg-violet-600 text-white text-[12.5px] font-semibold inline-flex items-center justify-center gap-1.5 hover:bg-violet-700 disabled:opacity-50"
            >
                {busy ? <Loader2Icon className="size-3.5 animate-spin" /> : <SparklesIcon className="size-3.5" />}
                {plan.isPending ? "Working out the search…" : applying ? "Filling in the search…" : "Fill in the search"}
            </button>
            <AnimatePresence initial={false}>
                {(summary || error) && (
                    <motion.div
                        initial={{ opacity: 0, height: 0 }}
                        animate={{ opacity: 1, height: "auto" }}
                        exit={{ opacity: 0, height: 0 }}
                        transition={{ duration: 0.16 }}
                        className="overflow-hidden"
                    >
                        <div className={error ? "mt-2 flex items-start gap-1.5 text-[11.5px] text-rose-700" : "mt-2 flex items-start gap-1.5 text-[11.5px] text-slate-700"}>
                            <span className="min-w-0 flex-1">{error ?? summary}</span>
                            <button
                                type="button"
                                aria-label="Dismiss"
                                onClick={() => {
                                    setSummary(null);
                                    setError(null);
                                }}
                                className="size-4 shrink-0 rounded hover:bg-violet-100 inline-flex items-center justify-center"
                            >
                                <XIcon className="size-3" />
                            </button>
                        </div>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    );
}
