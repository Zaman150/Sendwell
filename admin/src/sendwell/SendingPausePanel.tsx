// Sendwell: the instance-wide switch that pauses all campaign sending in every workspace.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { Request } from "@/lib/api/client";
import { Button } from "@/components/ui/button";

interface SendingPause {
    paused: boolean;
    paused_at?: string | null;
    paused_reason: string;
}

const KEY = ["sendwell", "sending-pause"] as const;

export function SendingPausePanel() {
    const qc = useQueryClient();
    const [reason, setReason] = useState("");
    const q = useQuery({ queryKey: KEY, queryFn: () => Request<SendingPause>({ method: "GET", url: "/admin/sendwell/sending-pause", authorization: true }) });
    const set = useMutation({
        mutationFn: (body: { paused: boolean; reason: string }) => Request<SendingPause>({ method: "PUT", url: "/admin/sendwell/sending-pause", data: body, authorization: true }),
        onSuccess: (data) => {
            qc.setQueryData(KEY, data);
            toast.success(data.paused ? "Campaign sending paused on this instance" : "Campaign sending resumed");
        },
        onError: () => toast.error("Could not change the sending pause"),
    });
    if (!q.data) return null;
    const paused = q.data.paused;
    return (
        <section className={`rounded-lg border p-4 ${paused ? "border-amber-300 bg-amber-50" : "border-border"}`}>
            <div className="flex flex-wrap items-center gap-3">
                <div className="min-w-0 flex-1">
                    <div className="text-sm font-semibold">{paused ? "Campaign sending is paused on this instance" : "Campaign sending"}</div>
                    <p className="text-xs text-muted-foreground">
                        {paused
                            ? `No workspace sends campaign mail until you resume${q.data.paused_reason ? `: ${q.data.paused_reason}` : "."} Warmup and replies are not affected.`
                            : "Pause every workspace's campaigns at once, for an incident or a deliverability problem. Campaigns stay active and resume where they left off."}
                    </p>
                </div>
                {!paused && (
                    <input
                        value={reason}
                        maxLength={200}
                        onChange={(e) => setReason(e.target.value)}
                        placeholder="Reason (shown to workspaces)"
                        className="h-8 w-64 rounded-md border border-border bg-background px-2 text-sm"
                    />
                )}
                <Button
                    variant={paused ? "default" : "destructive"}
                    size="sm"
                    disabled={set.isPending}
                    onClick={() => set.mutate({ paused: !paused, reason: paused ? "" : reason.trim() })}
                >
                    {paused ? "Resume sending" : "Pause all sending"}
                </Button>
            </div>
        </section>
    );
}
