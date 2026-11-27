// Public blocklist check for an IP or a domain.
import { useState } from "react";
import { Label, TextInput } from "@/components/ui/field";
import { useToolRun, type BlocklistReport } from "./api";
import { ErrorNote, FindingList, SectionLabel, SeverityIcon, ToolForm, ToolsLayout, VerdictBanner } from "./ToolsLayout";

export default function BlacklistCheckPage() {
    const [target, setTarget] = useState("");
    const { result, error, loading, run } = useToolRun<BlocklistReport>();

    return (
        <ToolsLayout
            title="Email blacklist check"
            intro="Checks an IP address, or the mail servers behind a domain, against public DNS blocklists that receivers use to reject or junk mail."
            active="/tools/blacklist-check"
        >
            {(cfg) => (
                <>
                    <ToolForm onSubmit={() => run("blacklist-check", { target })} loading={loading} accent={cfg?.branding.accent} label="Check blocklists">
                        <div>
                            <Label htmlFor="target">IP address or domain</Label>
                            <TextInput id="target" value={target} onChange={setTarget} placeholder="203.0.113.10 or example.com" autoComplete="off" maxLength={253} className="w-full h-9" />
                        </div>
                        {cfg && cfg.blocklists.length > 0 && (
                            <p className="text-[12px] text-slate-500">
                                Lists checked: {cfg.blocklists.map((b) => b.name).join(", ")}. We only query lists whose terms allow it.
                            </p>
                        )}
                    </ToolForm>
                    <ErrorNote message={error} />
                    {result && (
                        <div className="mt-6 space-y-3">
                            <VerdictBanner
                                severity={result.verdict}
                                title={
                                    result.listed_count > 0
                                        ? `${result.target} is listed ${result.listed_count === 1 ? "once" : `${result.listed_count} times`}`
                                        : `${result.target} is not listed`
                                }
                            />
                            <FindingList findings={result.findings} />
                            {result.kind === "domain" && result.ips.length > 0 && (
                                <>
                                    <SectionLabel>Addresses checked</SectionLabel>
                                    <ul className="text-[12.5px] text-slate-700 space-y-0.5">
                                        {result.ips.map((i) => (
                                            <li key={i.ip}>
                                                <span className="font-medium">{i.ip}</span> <span className="text-slate-500">({i.source})</span>
                                            </li>
                                        ))}
                                    </ul>
                                </>
                            )}
                            <SectionLabel>Results</SectionLabel>
                            <ul className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
                                {result.results.map((r) => (
                                    <li key={`${r.list_id}-${r.subject}`} className="px-4 py-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
                                        <SeverityIcon severity={r.status === "listed" ? "critical" : r.status === "error" ? "info" : "ok"} />
                                        <span className="font-medium text-slate-800">{r.name}</span>
                                        <span className="text-slate-500">{r.subject}</span>
                                        <span className="ml-auto text-slate-600">
                                            {r.status === "listed" ? "Listed" : r.status === "error" ? "No answer" : "Not listed"}
                                        </span>
                                        {r.status === "listed" && r.delist && (
                                            <a href={r.delist} target="_blank" rel="noopener noreferrer" className="w-full text-sky-700 hover:underline">
                                                Request removal
                                            </a>
                                        )}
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
