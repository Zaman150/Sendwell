// Bring your own list: pasted rows or a CSV become leads, and every
// enrichment then runs on them like on a search.
import { useMemo, useRef, useState } from "react";
import { FileUpIcon, Loader2Icon, UploadIcon } from "lucide-react";
import toast from "react-hot-toast/headless";
import LeadDialog from "@/components/app/leads/LeadDialog";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { Label, TextInput } from "@/components/ui/field";
import { useImportLeads } from "@/lib/api/hooks/app/leads/useLeads";
import type { LeadImportRow, LeadSearch } from "@/lib/api/models/app/leads/Lead";
import type { AppError } from "@/lib/api/client/normalizeError";
import buildError from "@/lib/helper/buildError";

const MAX_ROWS = 2000;

type Field = keyof LeadImportRow;

// Header words that name each field, in the languages lists usually come in.
const HEADERS: Record<Field, RegExp> = {
    name: /^(name|company|company name|business|business name|organi[sz]ation|account|bedrijf|bedrijfsnaam|firma|unternehmen|empresa|entreprise)$/,
    website: /^(website|web site|url|domain|site|homepage|web|domein|webseite|sitio web|site web)$/,
    city: /^(city|town|locality|plaats|stad|woonplaats|ort|stadt|ciudad|ville)$/,
    country: /^(country|country code|land|pays|país|pais)$/,
    phone: /^(phone|phone number|telephone|tel|telefoon|telefoonnummer|telefon|teléfono|téléphone)$/,
    email: /^(email|e-mail|email address|mail|e-mailadres)$/,
};

// splitLine reads one CSV line with quoted cells.
function splitLine(line: string, sep: string): string[] {
    const out: string[] = [];
    let cur = "";
    let quoted = false;
    for (let i = 0; i < line.length; i++) {
        const ch = line[i];
        if (quoted) {
            if (ch === '"' && line[i + 1] === '"') {
                cur += '"';
                i++;
            } else if (ch === '"') quoted = false;
            else cur += ch;
        } else if (ch === '"') quoted = true;
        else if (ch === sep) {
            out.push(cur.trim());
            cur = "";
        } else cur += ch;
    }
    out.push(cur.trim());
    return out;
}

const looksLikeSite = (v: string) => /^(https?:\/\/)?(www\.)?[a-z0-9-]+(\.[a-z0-9-]+)+(\/.*)?$/i.test(v);

// parseList turns pasted text or a CSV into rows: with a header row each column
// is matched to a field; without one, a website, an email or a company name per line.
function parseList(text: string): LeadImportRow[] {
    const lines = text.split(/\r?\n/).filter((l) => l.trim() !== "");
    if (lines.length === 0) return [];
    const first = lines[0];
    const sep = ["\t", ";", ","].sort((a, b) => first.split(b).length - first.split(a).length)[0];
    const head = splitLine(first, sep).map((h) => h.toLowerCase().replace(/[_*]/g, " ").trim());
    const cols: Partial<Record<Field, number>> = {};
    head.forEach((h, i) => {
        for (const f of Object.keys(HEADERS) as Field[]) if (cols[f] === undefined && HEADERS[f].test(h)) cols[f] = i;
    });
    if (cols.name !== undefined || cols.website !== undefined || cols.email !== undefined) {
        return lines.slice(1).map((line) => {
            const cells = splitLine(line, sep);
            const row: LeadImportRow = {};
            for (const f of Object.keys(cols) as Field[]) {
                const v = cells[cols[f]!];
                if (v) row[f] = v;
            }
            return row;
        });
    }
    return lines.map((line) => {
        const v = splitLine(line, sep)[0];
        if (v.includes("@")) return { email: v };
        return looksLikeSite(v) ? { website: v } : { name: v };
    });
}

export default function ImportListDialog({ onImported }: { onImported: (search: LeadSearch) => void }) {
    const [open, setOpen] = useState(false);
    const [text, setText] = useState("");
    const [name, setName] = useState("");
    const [enrich, setEnrich] = useState(true);
    const fileRef = useRef<HTMLInputElement>(null);
    const imp = useImportLeads();
    const rows = useMemo(() => parseList(text).filter((r) => r.name || r.website || r.email), [text]);

    const close = () => {
        if (imp.isPending) return;
        setOpen(false);
    };

    const readFile = async (f: File | undefined) => {
        if (!f) return;
        setText(await f.text());
        if (!name) setName(f.name.replace(/\.(csv|tsv|txt)$/i, ""));
    };

    const submit = async () => {
        try {
            const res = await imp.mutateAsync({ name: name.trim() || undefined, rows: rows.slice(0, MAX_ROWS), enrich });
            const skipped = res.skipped ? `, ${res.skipped.toLocaleString()} skipped` : "";
            toast.success(`${res.imported.toLocaleString()} companies imported${skipped}${res.run ? "; enrichment started" : ""}`);
            onImported(res.search);
            setText("");
            setName("");
            setOpen(false);
        } catch (e) {
            toast.error(buildError(e as AppError));
        }
    };

    const tooMany = rows.length > MAX_ROWS;
    const why = rows.length === 0 ? "Paste rows or pick a file first" : tooMany ? `Import at most ${MAX_ROWS.toLocaleString()} rows at a time` : "";

    return (
        <>
            <button
                type="button"
                onClick={() => setOpen(true)}
                title="Import a list"
                aria-label="Import a list of companies"
                className="h-7 px-2 rounded-md border border-slate-200 text-[11.5px] text-slate-600 hover:text-slate-900 hover:bg-slate-50 inline-flex items-center gap-1"
            >
                <UploadIcon className="size-3.5" />
                <span className="hidden lg:inline">Import list</span>
            </button>
            <LeadDialog
                open={open}
                onClose={close}
                width={560}
                icon={<UploadIcon className="size-3" />}
                eyebrow="Import"
                title="Enrich a list you already have"
                footer={
                    <>
                        <p className="mr-auto text-[11px] leading-snug text-slate-500">
                            {why || `${rows.length.toLocaleString()} ${rows.length === 1 ? "company" : "companies"} ready`}
                        </p>
                        <button
                            type="button"
                            onClick={close}
                            className="h-7 px-3 rounded-md border border-slate-200 text-[12px] text-slate-700 hover:bg-slate-50"
                        >
                            Cancel
                        </button>
                        <button
                            type="button"
                            onClick={submit}
                            disabled={!!why || imp.isPending}
                            title={why || undefined}
                            className="h-7 px-3 rounded-md bg-slate-900 text-white text-[12px] font-medium inline-flex items-center gap-1.5 disabled:opacity-50"
                        >
                            {imp.isPending && <Loader2Icon className="size-3 animate-spin" />}
                            Import
                        </button>
                    </>
                }
            >
                <div className="px-4 py-4 space-y-3 overflow-y-auto">
                    <p className="text-[12px] leading-snug text-slate-600">
                        Paste a CSV with a header row (company, website, city, country, phone, email), or one website, email or company
                        name per line. The list becomes a search you can enrich, filter and export like any other.
                    </p>
                    <textarea
                        value={text}
                        onChange={(e) => setText(e.target.value)}
                        rows={8}
                        spellCheck={false}
                        aria-label="Rows to import"
                        placeholder={"company,website,city\nAcme Dental,acmedental.com,Austin\nbakkerij-jansen.nl"}
                        className="w-full rounded-md border border-slate-200 px-2.5 py-2 font-mono text-[11.5px] text-slate-800 focus:border-sky-400 focus:ring-2 focus:ring-sky-100 outline-none resize-y"
                    />
                    <div className="flex items-center gap-2">
                        <button
                            type="button"
                            onClick={() => fileRef.current?.click()}
                            className="h-7 px-2.5 rounded-md border border-slate-200 text-[12px] text-slate-700 hover:bg-slate-50 inline-flex items-center gap-1.5"
                        >
                            <FileUpIcon className="size-3.5" />
                            Choose a CSV file
                        </button>
                        <input
                            ref={fileRef}
                            type="file"
                            accept=".csv,.tsv,.txt,text/csv,text/plain"
                            className="sr-only"
                            onChange={(e) => {
                                void readFile(e.target.files?.[0]);
                                e.target.value = "";
                            }}
                        />
                        <span className="text-[11px] text-slate-500">Up to {MAX_ROWS.toLocaleString()} rows</span>
                    </div>
                    <div>
                        <Label htmlFor="import-name">List name</Label>
                        <TextInput id="import-name" value={name} onChange={setName} placeholder="Imported list" maxLength={120} />
                    </div>
                    <div className="flex items-center justify-between gap-3 rounded-md border border-slate-200 px-3 py-2">
                        <div className="min-w-0">
                            <p className="text-[12.5px] text-slate-900">Find people and emails right away</p>
                            <p className="text-[11px] text-slate-500 leading-snug">
                                Reads each company&apos;s website, finds a missing one, and checks the addresses.
                            </p>
                        </div>
                        <Toggle value={enrich} onChange={setEnrich} ariaLabel="Enrich the list after importing" />
                    </div>
                </div>
            </LeadDialog>
        </>
    );
}
