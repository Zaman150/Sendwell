// "From lead finder": brings businesses found in the lead finder into contacts
// (and a campaign, when opened from one). Picks which leads, then hands the
// selection to the lead finder's own Add to contacts dialog.
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowRightIcon, MapPinnedIcon } from "lucide-react";
import { Toggle } from "@/components/app/campaigns/preferences/components/CampaignPreferenceBoolBox";
import { queryLeads } from "@/lib/api/client/app/leads/leads";
import { LEADS_KEY, useLeadSearches } from "@/lib/api/hooks/app/leads/useLeads";
import type { LeadFilter, LeadSelection } from "@/lib/api/models/app/leads/Lead";
import { cn } from "@/lib/utils";
import AddToContactsDialog from "./AddToContactsDialog";
import LeadDialog from "./LeadDialog";

export default function ImportFromLeadFinder({ open, onClose, campaignId }: { open: boolean; onClose: () => void; campaignId?: string }) {
    const searches = useLeadSearches();
    const [searchId, setSearchId] = useState<string>("");
    const [withEmail, setWithEmail] = useState(true);
    const [newOnly, setNewOnly] = useState(true);
    const [next, setNext] = useState(false);

    const filter = useMemo<LeadFilter>(() => {
        const f: LeadFilter = {};
        if (searchId) f.search_id = searchId;
        if (withEmail) f.has_email = true;
        if (newOnly) f.in_contacts = false;
        return f;
    }, [searchId, withEmail, newOnly]);
    const count = useQuery({
        queryKey: [...LEADS_KEY, "import-count", filter],
        queryFn: () => queryLeads({ filter, sort: "recent", limit: 1 }),
        enabled: open,
        staleTime: 10_000,
    });
    const total = count.data?.pagination.total ?? 0;
    const selection: LeadSelection = { all: true, filter };
    const picked = searches.data?.find((s) => s.id === searchId);

    const close = () => {
        setNext(false);
        onClose();
    };

    if (next) {
        return (
            <AddToContactsDialog
                open={open}
                onClose={close}
                selection={selection}
                count={total}
                suggestedSegment={picked?.name}
                initialCampaignIds={campaignId ? [campaignId] : undefined}
            />
        );
    }
    const list = (searches.data ?? []).filter((s) => s.result_count > 0);
    return (
        <LeadDialog
            open={open}
            onClose={close}
            width={520}
            icon={<MapPinnedIcon className="size-3" />}
            eyebrow="From lead finder"
            title="Import leads you found"
            footer={
                <>
                    <button type="button" onClick={close} className="h-7 px-3 rounded-md text-[12px] text-slate-600 hover:text-slate-900">
                        Cancel
                    </button>
                    <button
                        type="button"
                        onClick={() => setNext(true)}
                        disabled={!total}
                        className="h-7 px-3 rounded-md bg-sky-600 text-white text-[12px] font-medium inline-flex items-center gap-1.5 hover:bg-sky-700 disabled:opacity-50"
                    >
                        Next: {total.toLocaleString()} lead{total === 1 ? "" : "s"}
                        <ArrowRightIcon className="size-3.5" />
                    </button>
                </>
            }
        >
            <div className="px-4 py-4 space-y-4">
                <section>
                    <div className="mb-1.5 text-[10px] font-medium uppercase tracking-[0.14em] text-slate-400">Which leads</div>
                    <div className="max-h-[240px] overflow-y-auto rounded-md border border-slate-200 divide-y divide-slate-100">
                        <Row on={!searchId} onClick={() => setSearchId("")} title="Every lead in the lead finder" detail="From all your searches" />
                        {list.map((s) => (
                            <Row
                                key={s.id}
                                on={searchId === s.id}
                                onClick={() => setSearchId(s.id)}
                                title={s.name || "Search"}
                                detail={`${s.result_count.toLocaleString()} found · ${new Date(s.last_run_at).toLocaleDateString()}`}
                            />
                        ))}
                    </div>
                    {!searches.isPending && list.length === 0 && (
                        <p className="mt-2 text-[12px] text-slate-500">
                            No searches yet.{" "}
                            <Link to="/app/leads" onClick={close} className="text-sky-700 hover:underline">
                                Open the lead finder
                            </Link>{" "}
                            to find businesses first.
                        </p>
                    )}
                </section>
                <section className="space-y-2">
                    <Switch label="Only leads with an email" hint="Leads without an address cannot be emailed by a campaign" value={withEmail} onChange={setWithEmail} />
                    <Switch label="Skip leads already in contacts" hint="Bring in only the ones you have not added yet" value={newOnly} onChange={setNewOnly} />
                </section>
                <p className="text-[12px] text-slate-500">
                    {count.isPending ? "Counting…" : `${total.toLocaleString()} lead${total === 1 ? "" : "s"} match.`} Next you choose who to add (the business, its people or both)
                    {campaignId ? " and this campaign is already picked." : " and where they go."}
                </p>
            </div>
        </LeadDialog>
    );
}

function Row({ on, onClick, title, detail }: { on: boolean; onClick: () => void; title: string; detail: string }) {
    return (
        <button
            type="button"
            onClick={onClick}
            aria-pressed={on}
            className={cn("w-full px-2.5 py-2 text-left flex items-center gap-2", on ? "bg-sky-50" : "hover:bg-slate-50")}
        >
            <span className={cn("size-3.5 shrink-0 rounded-full border", on ? "border-sky-600 border-[4px]" : "border-slate-300")} />
            <span className="min-w-0">
                <span className={cn("block truncate text-[12.5px]", on ? "font-medium text-sky-900" : "text-slate-900")}>{title}</span>
                <span className="block text-[11px] text-slate-500">{detail}</span>
            </span>
        </button>
    );
}

function Switch({ label, hint, value, onChange }: { label: string; hint: string; value: boolean; onChange: (v: boolean) => void }) {
    return (
        <div className="flex items-center justify-between gap-3 rounded-lg bg-slate-50 px-2.5 py-2">
            <span>
                <span className="block text-[12px] font-medium text-slate-800">{label}</span>
                <span className="block text-[11px] text-slate-500">{hint}</span>
            </span>
            <Toggle value={value} onChange={onChange} ariaLabel={label} />
        </div>
    );
}
