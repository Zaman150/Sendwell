// Public DKIM check across the common selectors plus one the visitor enters.
import { useState } from "react";
import { Label, TextInput } from "@/components/ui/field";
import { useToolRun, verdictTitle, type DKIMReport } from "./api";
import { ErrorNote, FindingList, SectionLabel, SeverityIcon, ToolForm, ToolsLayout, VerdictBanner } from "./ToolsLayout";

const SELECTOR_RE = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/i;

export default function DkimCheckPage() {
    const [domain, setDomain] = useState("");
    const [selector, setSelector] = useState("");
    const [localError, setLocalError] = useState<string | null>(null);
    const { result, error, loading, run } = useToolRun<DKIMReport>();

    const submit = () => {
        const s = selector.trim();
        if (s && !SELECTOR_RE.test(s)) {
            setLocalError("A selector is one DNS label: letters, digits and hyphens, up to 63 characters.");
            return;
        }
        setLocalError(null);
        run("dkim-check", { domain, selector: s });
    };

    return (
        <ToolsLayout
            title="DKIM checker"
            intro="DKIM signs your mail so receivers can tell it really came from you. We look for keys at the selectors most providers use, plus any selector you enter."
            active="/tools/dkim-check"
        >
            {(cfg) => (
                <>
                    <ToolForm onSubmit={submit} loading={loading} accent={cfg?.branding.accent} label="Check DKIM">
                        <div className="grid gap-3 sm:grid-cols-2">
                            <div>
                                <Label htmlFor="domain">Domain</Label>
                                <TextInput id="domain" value={domain} onChange={setDomain} placeholder="example.com" autoComplete="off" maxLength={253} className="w-full h-9" />
                            </div>
                            <div>
                                <Label htmlFor="selector">Selector (optional)</Label>
                                <TextInput id="selector" value={selector} onChange={setSelector} placeholder="s1" autoComplete="off" maxLength={63} className="w-full h-9" />
                            </div>
                        </div>
                        <p className="text-[12px] text-slate-500">
                            Always checked: {(cfg?.dkim_selectors ?? ["google", "selector1", "selector2", "default", "k1"]).join(", ")}. Your selector is the s= value in the
                            DKIM-Signature header of a message you sent.
                        </p>
                    </ToolForm>
                    <ErrorNote message={localError ?? error} />
                    {result && (
                        <div className="mt-6 space-y-3">
                            <VerdictBanner severity={result.verdict} title={`${result.domain}: ${verdictTitle(result.verdict)}`} />
                            <FindingList findings={result.findings} />
                            <SectionLabel>Selectors checked</SectionLabel>
                            <ul className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
                                {result.selectors.map((s) => (
                                    <li key={s.selector} className="px-4 py-2.5 flex items-center gap-3 text-[12.5px]">
                                        <SeverityIcon severity={s.found && !s.revoked ? "ok" : s.lookup_failed ? "info" : "warning"} />
                                        <span className="font-medium text-slate-800">{s.selector}</span>
                                        <span className="text-slate-500">
                                            {s.lookup_failed
                                                ? "lookup failed"
                                                : !s.found
                                                  ? "no key"
                                                  : s.revoked
                                                    ? "revoked"
                                                    : `${s.key_type?.toUpperCase()}${s.key_bits ? ` ${s.key_bits}-bit` : ""}${s.testing ? ", test mode" : ""}${s.discovered ? ", found from your provider" : ""}`}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}
                </>
            )}
        </ToolsLayout>
    );
}
