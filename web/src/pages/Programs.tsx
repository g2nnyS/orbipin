import { useMemo } from "react";
import { useNavigate } from "react-router-dom";
import { RefreshCw } from "lucide-react";
import { api, triggerSummary, type OrbEvent, type ProgramSummary } from "@/lib/api";
import { errorMessage, useAsync } from "@/lib/hooks";
import { useRealtime } from "@/lib/realtime";
import { formatRelativeTime, cn } from "@/lib/utils";
import { PageHeader } from "@/components/layout/AppShell";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";

interface RunInfo {
  level: string;
  at: string;
  type: string;
}

export function ProgramsPage() {
  const navigate = useNavigate();
  const programsQ = useAsync(
    (signal) => api<{ programs: ProgramSummary[] }>("/api/v1/programs", { signal }),
    [],
  );
  const eventsQ = useAsync(
    (signal) => api<{ events: OrbEvent[] }>("/api/v1/events?limit=200", { signal }),
    [],
  );

  const reload = () => {
    programsQ.reload();
    eventsQ.reload();
  };

  useRealtime((msg) => {
    if (
      msg.type === "program.updated" ||
      msg.type === "program.deleted" ||
      (msg.type === "event" && (msg.event.type === "program.run" || msg.event.type === "program.failed"))
    ) {
      reload();
    }
  });

  const lastRuns = useMemo(() => {
    const map = new Map<string, RunInfo>();
    for (const ev of eventsQ.data?.events ?? []) {
      if (!ev.programId) continue;
      if (ev.type !== "program.run" && ev.type !== "program.failed") continue;
      if (map.has(ev.programId)) continue;
      map.set(ev.programId, { level: ev.level, at: ev.createdAt, type: ev.type });
    }
    return map;
  }, [eventsQ.data]);

  const programs = programsQ.data?.programs ?? [];

  return (
    <div>
      <PageHeader title="Programs">
        <Button variant="outline" size="icon" onClick={reload} aria-label="Refresh" title="Refresh">
          <RefreshCw />
        </Button>
      </PageHeader>

      {programsQ.error ? (
        <div className="flex items-center gap-3 py-6 text-sm text-destructive">
          {errorMessage(programsQ.error)}
          <Button variant="outline" size="sm" onClick={programsQ.reload}>
            Retry
          </Button>
        </div>
      ) : programsQ.loading && !programsQ.data ? (
        <div className="py-10 text-xs text-muted-foreground">Loading…</div>
      ) : programs.length === 0 ? (
        <div className="rounded-md border border-dashed border-border py-12 text-center text-xs text-muted-foreground">
          No programs
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[720px] border-collapse text-sm">
            <thead>
              <tr className="border-b border-border text-left text-xs text-muted-foreground">
                <th className="py-2 pr-4 font-normal">Name</th>
                <th className="py-2 pr-4 font-normal">Status</th>
                <th className="py-2 pr-4 font-normal">Triggers</th>
                <th className="py-2 pr-4 font-normal">Version</th>
                <th className="py-2 pr-4 font-normal">Last run</th>
                <th className="py-2 pr-0 font-normal text-right">Updated</th>
              </tr>
            </thead>
            <tbody>
              {programs.map((p) => {
                const run = lastRuns.get(p.id);
                const triggers = p.triggers.map(triggerSummary).join(" · ") || "manual";
                return (
                  <tr
                    key={p.id}
                    onClick={() => navigate(`/programs/${p.id}`)}
                    className="cursor-pointer border-b border-border/60 transition-colors hover:bg-muted/40"
                  >
                    <td className="py-2.5 pr-4">
                      <span className="font-medium">{p.name}</span>
                    </td>
                    <td className="py-2.5 pr-4">
                      <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                        <span
                          className={cn(
                            "size-1.5 rounded-full",
                            p.enabled ? "bg-success" : "bg-muted-foreground/40",
                          )}
                          aria-hidden
                        />
                        {p.enabled ? "Enabled" : "Disabled"}
                      </span>
                    </td>
                    <td className="max-w-[280px] truncate py-2.5 pr-4 text-xs text-muted-foreground" title={triggers}>
                      {triggers}
                    </td>
                    <td className="py-2.5 pr-4 font-mono text-xs text-muted-foreground">v{p.latestVersion}</td>
                    <td className="py-2.5 pr-4">
                      {run ? (
                        <span
                          className="inline-flex items-center gap-1.5 text-xs text-muted-foreground"
                          title={run.type}
                        >
                          <span
                            className={cn(
                              "size-1.5 rounded-full",
                              run.level === "error"
                                ? "bg-destructive"
                                : run.level === "warn"
                                  ? "bg-warning"
                                  : "bg-success",
                            )}
                            aria-hidden
                          />
                          {formatRelativeTime(run.at)}
                        </span>
                      ) : (
                        <span className="text-xs text-muted-foreground/60">—</span>
                      )}
                    </td>
                    <td className="py-2.5 pr-0 text-right text-xs text-muted-foreground">
                      {formatRelativeTime(p.updatedAt)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {programsQ.data && eventsQ.error ? (
        <div className="mt-3 flex items-center gap-2 text-xs text-muted-foreground">
          Last run unavailable
          <Badge tone="outline">events</Badge>
        </div>
      ) : null}
    </div>
  );
}
