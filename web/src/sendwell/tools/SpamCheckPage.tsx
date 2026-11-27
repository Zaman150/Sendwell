// Public spam score: Rspamd when the operator runs it, built-in content rules always.
import { useState } from "react";
import { Label, TextInput } from "@/components/ui/field";
import { cn } from "@/lib/utils";
import { useToolRun, type SpamReport } from "./api";
import { ErrorNote, SectionLabel, ToolForm, ToolsLayout, VerdictBanner } from "./ToolsLayout";

const MAX_BODY = 100 * 1024;

export default function SpamCheckPage() {
    const [subject, setSubject] = useState("");
    const [body, setBody] = useState("");
    const [from, setFrom] = useState("");
    const { result, error, loading, run } = useToolRun<SpamReport>();

    return (
        <ToolsLayout
            title="Email spam score"
            intro="Paste the subject and body of an email. We run it through a spam filter and explain, in plain words, what it reacted to and how to fix it."
            active="/tools/spam-check"
        >
            {(cfg) => (
                <>
                    <ToolForm onSubmit={() => run("spam-check", { subject, body, from })} loading={loading} accent={cfg?.branding.accent} label="Check spam score">
                        <div className="grid gap-3 sm:grid-cols-2">
                            <div>
                                <Label htmlFor="subject">Subject</Label>
                                <TextInput id="subject" value={subject} onChange={setSubject} placeholder="Quick question about your team" maxLength={998} className="w-full h-9" />
                            </div>
                            <div>
                                <Label htmlFor="from">From address (optional)</Label>
                                <TextInput id="from" value={from} onChange={setFrom} placeholder="you@yourcompany.com" type="email" maxLength={254} className="w-full h-9" />
                            </div>
                        </div>
                        <div>
                            <Label htmlFor="body">Body (text or HTML)</Label>
                            <textarea
                                id="body"
                                value={body}
                                onChange={(e) => setBody(e.target.value.slice(0, MAX_BODY))}
                                rows={10}
                                className="w-full rounded-md border border-slate-200 bg-white px-2.5 py-2 text-[16px] md:text-[12.5px] text-slate-900 placeholder:text-slate-400 outline-none focus:border-sky-400 focus:ring-2 focus:ring-sky-100"
                                placeholder="Hi Sam, ..."
                            />
                        </div>
                        {cfg && !cfg.rspamd_configured && (
                            <p className="text-[12px] text-slate-500">The Rspamd spam filter is not set up here, so you will get our built-in content score.</p>
                        )}
                    </ToolForm>
                    <ErrorNote message={error} />
                    {result && <SpamResult r={result} />}
                </>
            )}
        </ToolsLayout>
    );
}

function SpamResult({ r }: { r: SpamReport }) {
    const rspamd = r.engine === "rspamd";
    const headline = rspamd
        ? `Spam score ${r.score.toFixed(1)} (marked as spam at ${r.spam_threshold.toFixed(1)})`
        : `Content score ${r.content_score} / 100 (higher is safer)`;
    return (
        <div className="mt-6 space-y-3">
            <VerdictBanner
                severity={r.verdict}
                title={headline}
                detail={rspamd ? `${r.action_text ?? ""}${r.content_score < 80 ? " Our content review still found wording problems, listed below." : ""}` : r.notice}
            />
            {rspamd && r.notice && <p className="text-[12px] text-slate-500">{r.notice}</p>}

            {rspamd && (
                <>
                    <SectionLabel>What the filter reacted to</SectionLabel>
                    {r.symbols.length === 0 ? (
                        <p className="text-[12.5px] text-slate-600">No rule added to the score.</p>
                    ) : (
                        <SymbolList items={r.symbols} positive />
                    )}
                    {r.helped.length > 0 && (
                        <>
                            <SectionLabel>What helped</SectionLabel>
                            <SymbolList items={r.helped} />
                        </>
                    )}
                </>
            )}

            <SectionLabel>Content review {rspamd ? `(score ${r.content_score} / 100)` : ""}</SectionLabel>
            {r.content_issues.length === 0 ? (
                <p className="text-[12.5px] text-slate-600">No wording problems found.</p>
            ) : (
                <ul className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
                    {r.content_issues.map((i, n) => (
                        <li key={n} className="px-4 py-3 text-[12.5px]">
                            <p className="font-medium text-slate-900">{i.message}</p>
                            {i.suggestion && <p className="text-slate-700 mt-0.5">{i.suggestion}</p>}
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}

function SymbolList({ items, positive }: { items: SpamReport["symbols"]; positive?: boolean }) {
    return (
        <ul className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
            {items.map((s) => (
                <li key={s.name} className="px-4 py-3 flex gap-3 text-[12.5px]">
                    <span
                        className={cn(
                            "shrink-0 w-12 text-right font-mono font-medium",
                            positive ? "text-red-600" : "text-emerald-600",
                        )}
                    >
                        {s.score > 0 ? "+" : ""}
                        {s.score.toFixed(1)}
                    </span>
                    <div className="min-w-0">
                        <p className="text-slate-900 break-words">{s.explain}</p>
                        {s.fix && <p className="text-slate-700 mt-0.5 break-words"><span className="font-medium">How to fix: </span>{s.fix}</p>}
                        <p className="text-[11px] text-slate-400 mt-0.5 font-mono break-all">{s.name}</p>
                    </div>
                </li>
            ))}
        </ul>
    );
}
