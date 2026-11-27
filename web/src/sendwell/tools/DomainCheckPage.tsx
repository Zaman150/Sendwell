// Public domain check: SPF, DMARC, MX and STARTTLS.
import { useState } from "react";
import { Label, TextInput } from "@/components/ui/field";
import { useToolRun, verdictTitle, type DomainReport } from "./api";
import { ErrorNote, FindingList, Mono, SectionLabel, ToolForm, ToolsLayout, VerdictBanner } from "./ToolsLayout";

export default function DomainCheckPage() {
    const [domain, setDomain] = useState("");
    const { result, error, loading, run } = useToolRun<DomainReport>();

    return (
        <ToolsLayout
            title="Email domain check"
            intro="Checks the DNS records receivers use to decide whether to trust your mail: SPF, DMARC and MX, plus whether your mail servers accept encrypted connections."
            active="/tools/domain-check"
        >
            {(cfg) => (
                <>
                    <ToolForm onSubmit={() => run("domain-check", { domain })} loading={loading} accent={cfg?.branding.accent} label="Check domain">
                        <div>
                            <Label htmlFor="domain">Domain</Label>
                            <TextInput id="domain" value={domain} onChange={setDomain} placeholder="example.com" autoComplete="off" maxLength={253} className="w-full h-9" />
                        </div>
                    </ToolForm>
                    <ErrorNote message={error} />
                    {result && <DomainResult r={result} />}
                </>
            )}
        </ToolsLayout>
    );
}

function DomainResult({ r }: { r: DomainReport }) {
    return (
        <div className="mt-6 space-y-3">
            <VerdictBanner severity={r.verdict} title={`${r.domain}: ${verdictTitle(r.verdict)}`} detail={r.summary} />
            <FindingList findings={r.findings} />

            <SectionLabel>SPF</SectionLabel>
            {r.spf.record ? <Mono>{r.spf.record}</Mono> : <p className="text-[12.5px] text-slate-500">No record.</p>}
            {r.spf.found && (
                <p className="text-[12.5px] text-slate-600">
                    {r.spf.lookups} of {r.spf.lookup_limit} DNS lookups used{r.spf.all ? `, ends in ${r.spf.all}` : ""}.
                </p>
            )}

            <SectionLabel>DMARC</SectionLabel>
            {r.dmarc.record ? <Mono>{r.dmarc.record}</Mono> : <p className="text-[12.5px] text-slate-500">No record.</p>}
            {r.dmarc.inherited && <p className="text-[12.5px] text-slate-600">Inherited from {r.dmarc.record_domain}.</p>}

            <SectionLabel>Mail servers (MX)</SectionLabel>
            {r.mx.hosts.length === 0 ? (
                <p className="text-[12.5px] text-slate-500">{r.mx.null_mx ? "The domain accepts no mail." : "No MX records."}</p>
            ) : (
                <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white">
                    <table className="w-full text-[12.5px]">
                        <thead className="text-left text-slate-500">
                            <tr className="border-b border-slate-100">
                                <th className="px-3 py-2 font-medium">Host</th>
                                <th className="px-3 py-2 font-medium">STARTTLS</th>
                                <th className="px-3 py-2 font-medium">Certificate</th>
                            </tr>
                        </thead>
                        <tbody>
                            {r.mx.hosts.map((h) => (
                                <tr key={h.host} className="border-b border-slate-100 last:border-0 align-top">
                                    <td className="px-3 py-2">
                                        <div className="font-medium text-slate-800 break-all">{h.host}</div>
                                        <div className="text-slate-500">priority {h.preference}</div>
                                    </td>
                                    <td className="px-3 py-2 text-slate-700">{tlsLabel(h)}</td>
                                    <td className="px-3 py-2 text-slate-700">{certLabel(h.tls)}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            )}
        </div>
    );
}

function tlsLabel(h: DomainReport["mx"]["hosts"][number]): string {
    if (!h.resolves) return "Does not resolve";
    if (h.private) return "Private address, not tested";
    const t = h.tls;
    if (!t) return "Not tested";
    if (!t.connected) return "Could not connect";
    if (!t.starttls) return "Not offered";
    if (!t.handshake) return "Offered, handshake failed";
    return `Yes (${t.tls_version})`;
}

function certLabel(t?: DomainReport["mx"]["hosts"][number]["tls"]): string {
    if (!t || !t.handshake) return "-";
    const parts = [t.cert_valid ? "Trusted" : "Not trusted", t.hostname_match ? "name matches" : "name mismatch"];
    if (t.cert_not_after) parts.push(`expires ${new Date(t.cert_not_after).toLocaleDateString()}`);
    return parts.join(", ");
}
