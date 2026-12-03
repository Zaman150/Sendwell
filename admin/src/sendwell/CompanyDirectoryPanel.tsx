// Sendwell: the company directory lead searches without a location read. An
// operator loads an open dataset (People Data Labs' free company dataset by
// default) from a download link or a file, and sees what is loaded.
import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Request } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

interface SourceCount {
    source: string;
    companies: number;
    imported_at: string;
}

interface Job {
    state: "running" | "done" | "failed";
    from: string;
    source: string;
    country?: string;
    imported: number;
    skipped: number;
    error?: string;
    started_at: string;
    finished_at?: string;
}

interface DirectoryState {
    sources: SourceCount[];
    job: Job | null;
}

const KEY = ["admin", "company-directory"] as const;

export function CompanyDirectoryPanel() {
    const qc = useQueryClient();
    const state = useQuery({
        queryKey: KEY,
        queryFn: () => Request<DirectoryState>({ method: "GET", url: "/admin/company-directory", authorization: true }),
        // Follows a running import; idle otherwise.
        refetchInterval: (q) => (q.state.data?.job?.state === "running" ? 3000 : false),
    });
    const [url, setUrl] = useState("");
    const [source, setSource] = useState("pdl");
    const [country, setCountry] = useState("");
    const fileRef = useRef<HTMLInputElement>(null);
    const [file, setFile] = useState<File | null>(null);

    const fromLink = useMutation({
        mutationFn: () =>
            Request<{ job: Job }>({
                method: "POST",
                url: "/admin/company-directory/import",
                data: { url: url.trim(), source: source.trim(), country: country.trim() },
                authorization: true,
            }),
        onSuccess: () => {
            toast.success("Import started. It runs in the background; this page follows it.");
            void qc.invalidateQueries({ queryKey: KEY });
        },
        onError: (err: Error) => toast.error(err.message || "The import could not start"),
    });

    const fromFile = useMutation({
        mutationFn: () => {
            const body = new FormData();
            body.append("file", file as File);
            body.append("source", source.trim());
            body.append("country", country.trim());
            return Request<{ result: { imported: number; skipped: number } }>({
                method: "POST",
                url: "/admin/company-directory/upload",
                data: body,
                authorization: true,
                timeout: 0,
            });
        },
        onSuccess: (r) => {
            toast.success(`Imported ${r.result.imported.toLocaleString()} companies`);
            setFile(null);
            if (fileRef.current) fileRef.current.value = "";
            void qc.invalidateQueries({ queryKey: KEY });
        },
        onError: (err: Error) => {
            toast.error(err.message || "The upload could not be imported");
            void qc.invalidateQueries({ queryKey: KEY });
        },
    });

    const job = state.data?.job;
    const running = job?.state === "running" || fromFile.isPending;
    const total = (state.data?.sources ?? []).reduce((n, s) => n + s.companies, 0);

    return (
        <section className="rounded-lg border border-border p-4">
            <div className="text-sm font-semibold">Company database</div>
            <p className="mt-0.5 text-xs text-muted-foreground">
                What the lead finder searches when a search has no location: companies by industry, country, size and founding year.
                Load People Data Labs&apos; free company dataset (download it from peopledatalabs.com; they email a link), an official
                register (Norway&apos;s Enhetsregisteret CSV, the UK&apos;s Companies House BasicCompanyData zip, France&apos;s SIRENE
                StockUniteLegale zip; closed companies are left out), or any CSV or JSON lines file with a name column. Importing the
                same dataset again updates it in place.
            </p>

            <div className="mt-3 rounded-md bg-muted/50 p-3 text-xs">
                {state.isLoading ? (
                    <span className="text-muted-foreground">Loading…</span>
                ) : total === 0 ? (
                    <span className="text-muted-foreground">Nothing is loaded yet, so searches without a location use Wikidata and the company registers only.</span>
                ) : (
                    <ul className="space-y-0.5">
                        {state.data?.sources.map((s) => (
                            <li key={s.source}>
                                <span className="font-medium">{s.source}</span>: {s.companies.toLocaleString()} companies, last imported{" "}
                                {new Date(s.imported_at).toLocaleString()}
                            </li>
                        ))}
                    </ul>
                )}
            </div>

            {job && (
                <div className="mt-3 text-xs">
                    <span className="font-medium">
                        {job.state === "running" ? "Importing" : job.state === "failed" ? "Import failed" : "Last import finished"}
                    </span>{" "}
                    from {job.from} as {job.source}
                    {job.country ? ` (${job.country} only)` : ""}: {job.imported.toLocaleString()} imported, {job.skipped.toLocaleString()} skipped
                    {job.error && <div className="mt-1 text-destructive">{job.error}</div>}
                </div>
            )}

            <div className="mt-4 grid gap-3 md:grid-cols-2">
                <label className="space-y-1">
                    <span className="text-xs font-medium">Dataset name</span>
                    <Input value={source} onChange={(e) => setSource(e.target.value)} maxLength={40} placeholder="pdl" />
                </label>
                <label className="space-y-1">
                    <span className="text-xs font-medium">Only this country (optional)</span>
                    <Input value={country} onChange={(e) => setCountry(e.target.value)} maxLength={60} placeholder="NL, or Netherlands; empty loads every country" />
                </label>
            </div>

            <div className="mt-3 space-y-1">
                <span className="text-xs font-medium">Download link</span>
                <div className="flex gap-2">
                    <Input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://…/free_company_dataset.csv.gz" />
                    <Button size="sm" disabled={!url.trim() || running || fromLink.isPending} onClick={() => fromLink.mutate()}>
                        Import from link
                    </Button>
                </div>
                <p className="text-[11px] text-muted-foreground">The backend downloads and imports it in the background. Best for the full dataset (several GB).</p>
            </div>

            <div className="mt-3 space-y-1">
                <span className="text-xs font-medium">Or upload a file</span>
                <div className="flex items-center gap-2">
                    <input
                        ref={fileRef}
                        type="file"
                        accept=".csv,.gz,.json,.jsonl,.ndjson,.txt"
                        onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                        className="min-w-0 flex-1 text-xs file:mr-2 file:rounded-md file:border file:border-border file:bg-background file:px-2 file:py-1 file:text-xs"
                    />
                    <Button size="sm" variant="outline" disabled={!file || running} onClick={() => fromFile.mutate()}>
                        {fromFile.isPending ? "Importing…" : "Upload and import"}
                    </Button>
                </div>
                <p className="text-[11px] text-muted-foreground">Keeps the page busy until it finishes; use a link for large files.</p>
            </div>
        </section>
    );
}
