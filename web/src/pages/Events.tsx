import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Pause, Play, RefreshCw } from "lucide-react";
import { api, type OrbEvent, type ProgramSummary } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage, useAsync } from "@/lib/hooks";
import { useRealtime } from "@/lib/realtime";
import { cn, formatTime } from "@/lib/utils";
import { PageHeader } from "@/components/layout/AppShell";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/input";

const EVENT_TYPES = [
  "surface.published",
  "surface.updated",
  "surface.ended",
  "surface.expired",
  "action.received",
  "program.run",
  "program.failed",
  "program.log",
  "job.skipped",
  "delivery",
  "device.paired",
  "device.token_updated",
  "live_activity.started",
  "live_activity.ended",
];

export function EventsPage() {
  const [typeFilter, setTypeFilter] = useState("");
  const [programFilter, setProgramFilter] = useState("");
  const [live, setLive] = useState(true);
  const [expandedId, setExpandedId] = useState<string>("");
  const [events, setEvents] = useState<OrbEvent[]>([]);

  const liveRef = useRef(live);
  liveRef.current = live;

  const programsQ = useAsync(
    (signal) => api<{ programs: ProgramSummary[] }>("/api/v1/programs", { signal }),
    [],
  );

  const eventsQ = useAsync((signal) => {
    const params = new URLSearchParams({ limit: "200" });
    if (typeFilter) params.set("type", typeFilter);
    if (programFilter) params.set("programId", programFilter);
    return api<{ events: OrbEvent[] }>(`/api/v1/events?${params.toString()}`, { signal });
  }, [typeFilter, programFilter]);

  useEffect(() => {
    if (eventsQ.data) setEvents(eventsQ.data.events);
  }, [eventsQ.data]);

  useRealtime((msg) => {
    if (msg.type !== "event" || !liveRef.current) return;
    const ev = msg.event;
    if (typeFilter && ev.type !== typeFilter) return;
    if (programFilter && ev.programId !== programFilter) return;
    setEvents((prev) => {
      if (prev.some((e) => e.id === ev.id)) return prev;
      return [ev, ...prev].slice(0, 200);
    });
  });

  const programNames = useMemo(() => {
    const map = new Map<string, string>();
    (programsQ.data?.programs ?? []).forEach((p) => map.set(p.id, p.name));
    return map;
  }, [programsQ.data]);

  return (
    <div>
      <PageHeader title="Events">
        <Select
          aria-label={t("Filter by type")}
          value={typeFilter}
          onChange={(e) => setTypeFilter(e.target.value)}
          className="w-[168px]"
        >
          <option value="">{t("All types")}</option>
          {EVENT_TYPES.map((typeName) => (
            <option key={typeName} value={typeName}>
              {typeName}
            </option>
          ))}
        </Select>
        <Select
          aria-label={t("Filter by program")}
          value={programFilter}
          onChange={(e) => setProgramFilter(e.target.value)}
          className="w-[148px]"
        >
          <option value="">{t("All programs")}</option>
          {(programsQ.data?.programs ?? []).map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </Select>
        <Button
          variant={live ? "outline" : "secondary"}
          size="sm"
          onClick={() => setLive((v) => !v)}
          aria-pressed={live}
        >
          {live ? <Pause /> : <Play />}
          {live ? t("Live") : t("Paused")}
        </Button>
        <Button variant="outline" size="icon" onClick={eventsQ.reload} aria-label={t("Refresh")} title={t("Refresh")}>
          <RefreshCw />
        </Button>
      </PageHeader>

      {eventsQ.error ? (
        <div className="flex items-center gap-3 py-6 text-sm text-destructive">
          {errorMessage(eventsQ.error)}
          <Button variant="outline" size="sm" onClick={eventsQ.reload}>
            {t("Retry")}
          </Button>
        </div>
      ) : eventsQ.loading && !eventsQ.data && events.length === 0 ? (
        <div className="py-10 text-xs text-muted-foreground">{t("Loading…")}</div>
      ) : events.length === 0 ? (
        <div className="rounded-md border border-dashed border-border py-12 text-center text-xs text-muted-foreground">
          {t("No events")}
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px] text-sm">
            <thead>
              <tr className="border-b border-border text-left text-xs text-muted-foreground">
                <th className="w-6 py-2 pr-1 font-normal" aria-label={t("Expand")} />
                <th className="py-2 pr-4 font-normal">{t("Time")}</th>
                <th className="py-2 pr-4 font-normal">{t("Type")}</th>
                <th className="py-2 pr-4 font-normal">{t("Program")}</th>
                <th className="py-2 pr-4 font-normal">{t("Level")}</th>
                <th className="py-2 pr-0 font-normal">{t("Message")}</th>
              </tr>
            </thead>
            <tbody>
              {events.map((ev) => {
                const hasData = ev.data && Object.keys(ev.data).length > 0;
                const expanded = expandedId === ev.id;
                return (
                  <EventRows
                    key={ev.id}
                    ev={ev}
                    hasData={hasData}
                    expanded={expanded}
                    programName={ev.programId ? (programNames.get(ev.programId) ?? ev.programId) : ""}
                    onToggle={() => setExpandedId(expanded ? "" : ev.id)}
                  />
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function EventRows({
  ev,
  hasData,
  expanded,
  programName,
  onToggle,
}: {
  ev: OrbEvent;
  hasData: boolean;
  expanded: boolean;
  programName: string;
  onToggle: () => void;
}) {
  return (
    <>
      <tr
        onClick={() => hasData && onToggle()}
        className={cn("border-b border-border/60", hasData && "cursor-pointer hover:bg-muted/40")}
      >
        <td className="py-2 pr-1 text-muted-foreground">
          {hasData ? (
            expanded ? (
              <ChevronDown className="size-3.5" aria-hidden />
            ) : (
              <ChevronRight className="size-3.5" aria-hidden />
            )
          ) : null}
        </td>
        <td className="whitespace-nowrap py-2 pr-4 font-mono text-xs text-muted-foreground">
          {formatTime(ev.createdAt)}
        </td>
        <td className="whitespace-nowrap py-2 pr-4 font-mono text-xs">{ev.type}</td>
        <td className="max-w-[140px] truncate py-2 pr-4 text-xs text-muted-foreground" title={programName}>
          {programName || "—"}
        </td>
        <td className="py-2 pr-4">
          <span
            className={cn(
              "inline-flex items-center gap-1.5 text-xs",
              ev.level === "error"
                ? "text-destructive"
                : ev.level === "warn"
                  ? "text-warning"
                  : "text-muted-foreground",
            )}
          >
            <span
              className={cn(
                "size-1.5 rounded-full",
                ev.level === "error"
                  ? "bg-destructive"
                  : ev.level === "warn"
                    ? "bg-warning"
                    : "bg-muted-foreground/60",
              )}
              aria-hidden
            />
            {t(ev.level)}
          </span>
        </td>
        <td className="max-w-[380px] truncate py-2 text-xs text-muted-foreground" title={ev.message}>
          {ev.message || "—"}
        </td>
      </tr>
      {expanded ? (
        <tr className="border-b border-border/60 bg-muted/30">
          <td colSpan={6} className="px-3 py-3">
            <pre className="max-h-72 overflow-auto whitespace-pre-wrap break-all font-mono text-2xs leading-4 text-muted-foreground">
              {JSON.stringify(ev.data, null, 2)}
            </pre>
          </td>
        </tr>
      ) : null}
    </>
  );
}
