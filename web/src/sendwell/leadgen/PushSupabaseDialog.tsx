// Pushes selected leads and their people to a Supabase table, in the shape the
// Supabase lead sync reads. Guessed and invalid addresses are left out.
import { useEffect, useState } from "react";
import toast from "react-hot-toast/headless";
import { DatabaseIcon, Loader2Icon } from "lucide-react";
import LeadDialog from "@/components/app/leads/LeadDialog";
import { Label, TextInput } from "@/components/ui/field";
import type { LeadSelection } from "@/lib/api/models/app/leads/Lead";
import buildError from "@/lib/helper/buildError";
import type { AppError } from "@/lib/api/client/normalizeError";
import { useSupabaseSources } from "@/sendwell/supabase/api";
import { pushLeadsToSupabase } from "./api";

export default function PushSupabaseDialog({ open, onClose, selection, count }: { open: boolean; onClose: () => void; selection: LeadSelection; count: number }) {
    const sources = useSupabaseSources();
    const [table, setTable] = useState("");
    const [busy, setBusy] = useState(false);
    useEffect(() => {
        if (open) setTable(sources.data?.data[0]?.table_name ?? "");
    }, [open, sources.data]);
    const configured = sources.data?.configured ?? false;
    const push = async () => {
        setBusy(true);
        try {
            const r = await pushLeadsToSupabase({ ...selection, table_name: table.trim() });
            toast.success(`${r.pushed} row${r.pushed === 1 ? "" : "s"} written to ${table.trim()}${r.skipped ? `, ${r.skipped} guessed or invalid left out` : ""}.`);
            onClose();
        } catch (err) {
            toast.error(buildError(err as AppError));
        } finally {
            setBusy(false);
        }
    };
    return (
        <LeadDialog
            open={open}
            onClose={onClose}
            icon={<DatabaseIcon className="size-3" />}
            eyebrow="Push to Supabase"
            title={`${count.toLocaleString()} lead${count === 1 ? "" : "s"}`}
            footer={
                <button
                    type="button"
                    onClick={push}
                    disabled={!configured || !table.trim() || busy}
                    className="inline-flex h-8 items-center gap-1.5 rounded-md bg-sky-600 px-3 text-[12.5px] font-semibold text-white disabled:opacity-50"
                >
                    {busy && <Loader2Icon className="size-3.5 animate-spin" aria-hidden />}
                    Push
                </button>
            }
        >
            <div className="space-y-3 text-[12.5px] text-slate-600">
                {!configured && <p className="text-amber-700">Supabase is not set up on this instance (SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY).</p>}
                <div>
                    <Label htmlFor="sb-push-table">Table</Label>
                    <TextInput id="sb-push-table" className="w-full" value={table} onChange={setTable} placeholder="enriched_leads" />
                </div>
                <p>
                    One row per person with an address, plus the business address, upserted on email. Verified and risky addresses only: guesses and invalid
                    addresses stay here. The table needs a unique constraint on its email column.
                </p>
            </div>
        </LeadDialog>
    );
}
