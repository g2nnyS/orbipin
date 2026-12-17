import { useEffect, useMemo, useState } from "react";
import type { CSSProperties } from "react";
import { RefreshCw, Square } from "lucide-react";
import { api, type ProgramSummary, type Surface, type VariantKey } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage, useAsync, useCopy } from "@/lib/hooks";
import { useRealtime } from "@/lib/realtime";
import { cn, formatRelativeTime, formatTime } from "@/lib/utils";
import { PageHeader } from "@/components/layout/AppShell";
import {
  IslandCompactPreview,
  IslandExpandedPreview,
  SurfacePreview,
} from "@/components/SurfacePreview";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

type PreviewMode = {
  key: string;
  label: string;
  variant?: VariantKey;
  kind?: "compact" | "expanded";
  width: number;
  height: number;
  padding: number;
  radius: number;
  island?: boolean;
};

const MODES: PreviewMode[] = [
  { key: "small", label: "Small", variant: "widgetSmall", width: 170, height: 170, padding: 14, radius: 22 },
  { key: "medium", label: "Medium", variant: "widgetMedium", width: 360, height: 170, padding: 16, radius: 24 },
  { key: "large", label: "Large", variant: "widgetLarge", width: 360, height: 380, padding: 18, radius: 26 },
  { key: "xlarge", label: "Extra Large", variant: "widgetExtraLarge", width: 360, height: 300, padding: 18, radius: 26 },
  { key: "lock", label: "Lock Screen", variant: "lockScreen", width: 360, height: 160, padding: 16, radius: 24 },
  { key: "circular", label: "Circular", variant: "lockScreenCircular", width: 92, height: 92, padding: 14, radius: 46 },
  { key: "rectangular", label: "Rectangular", variant: "lockScreenRectangular", width: 170, height: 78, padding: 12, radius: 16 },
  { key: "inline", label: "Inline", variant: "lockScreenInline", width: 280, height: 34, padding: 8, radius: 17 },
  { key: "minimal", label: "Minimal", variant: "islandMinimal", width: 88, height: 34, padding: 8, radius: 17, island: true },
  { key: "compact", label: "Compact", kind: "compact", width: 286, height: 38, padding: 10, radius: 19, island: true },
  { key: "expanded", label: "Expanded", kind: "expanded", width: 360, height: 190, padding: 14, radius: 28, island: true },
  { key: "menu", label: "Menu Bar", variant: "menuBar", width: 300, height: 30, padding: 5, radius: 6 },
];

const islandVars = {
  "--pv-text": "#F5F5F7",
  "--pv-muted": "#A1A1AA",
  "--pv-surface": "#000000",
  "--pv-surface-muted": "#262626",
  "--pv-border": "rgba(255, 255, 255, 0.14)",
  "--pv-brand": "#32F08C",
  "--pv-brand-soft": "#0E3B25",
  "--pv-brand-text": "#E5FFF2",
  "--pv-brand-on": "#004D26",
  "--pv-neutral-soft": "#333336",
  "--pv-success-text": "#7EF0BD",
  "--pv-warning-text": "#FFD98A",
  "--pv-danger-text": "#FFAAA3",
  "--pv-accent-text": "#CCFBF1",
} as CSSProperties;

export function SurfacesPage() {
  const [filter, setFilter] = useState<"active" | "ended" | "all">("active");
  const [selectedId, setSelectedId] = useState<string>("");
  const [mode, setMode] = useState<string>("medium");
  const [confirmEnd, setConfirmEnd] = useState(false);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState("");
  const { copied, copy } = useCopy();

  const surfacesQ = useAsync(
    (signal) => api<{ surfaces: Surface[] }>("/api/v1/surfaces?limit=200", { signal }),
    [],
  );
  const programsQ = useAsync(
    (signal) => api<{ programs: ProgramSummary[] }>("/api/v1/programs", { signal }),
    [],
  );

  useRealtime((msg) => {
    if (msg.type === "surface.updated" || msg.type === "surface.ended" || msg.type === "program.deleted") {
      surfacesQ.reload();
    }
  });

  const all = useMemo(() => surfacesQ.data?.surfaces ?? [], [surfacesQ.data]);
  const filtered = useMemo(
    () => all.filter((s) => (filter === "all" ? true : s.status === filter)),
    [all, filter],
  );
  const programNames = useMemo(() => {
    const map = new Map<string, string>();
    (programsQ.data?.programs ?? []).forEach((p) => map.set(p.id, p.name));
    return map;
  }, [programsQ.data]);

  useEffect(() => {
    if (selectedId && all.some((s) => s.id === selectedId)) return;
    const next = filtered[0] ?? all[0];
    setSelectedId(next?.id ?? "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [all, filter]);

  const selected = all.find((s) => s.id === selectedId) ?? null;
  const activeMode = MODES.find((m) => m.key === mode) ?? MODES[1];

  const endSurface = async () => {
    if (!selected) return;
    setBusy(true);
    setActionError("");
    try {
      await api(`/api/v1/surfaces/${encodeURIComponent(selected.id)}/end`, { method: "POST", body: {} });
      setConfirmEnd(false);
      surfacesQ.reload();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageHeader title="Surfaces">
        <div className="inline-flex rounded-md bg-muted p-0.5" role="group" aria-label={t("Status filter")}>
          {(["active", "ended", "all"] as const).map((key) => (
            <button
              key={key}
              type="button"
              aria-pressed={filter === key}
              onClick={() => setFilter(key)}
              className={cn(
                "h-7 rounded px-2.5 text-xs font-medium transition-colors",
                filter === key ? "bg-surface text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {t(key === "active" ? "Active" : key === "ended" ? "Ended" : "All")}
            </button>
          ))}
        </div>
        <Button variant="outline" size="icon" onClick={surfacesQ.reload} aria-label={t("Refresh")} title={t("Refresh")}>
          <RefreshCw />
        </Button>
      </PageHeader>

      {surfacesQ.error ? (
        <div className="flex items-center gap-3 py-6 text-sm text-destructive">
          {errorMessage(surfacesQ.error)}
          <Button variant="outline" size="sm" onClick={surfacesQ.reload}>
            {t("Retry")}
          </Button>
        </div>
      ) : surfacesQ.loading && !surfacesQ.data ? (
        <div className="py-10 text-xs text-muted-foreground">{t("Loading…")}</div>
      ) : all.length === 0 ? (
        <div className="rounded-md border border-dashed border-border py-12 text-center text-xs text-muted-foreground">
          {t("No surfaces")}
        </div>
      ) : (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_420px]">
          <div className="min-w-0">
            {filtered.length === 0 ? (
              <div className="rounded-md border border-dashed border-border py-10 text-center text-xs text-muted-foreground">
                {t("No surfaces")}
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[560px] text-sm">
                  <thead>
                    <tr className="border-b border-border text-left text-xs text-muted-foreground">
                      <th className="py-2 pr-4 font-normal">{t("Title")}</th>
                      <th className="py-2 pr-4 font-normal">{t("Program")}</th>
                      <th className="py-2 pr-4 font-normal">{t("Presentations")}</th>
                      <th className="py-2 pr-4 font-normal">{t("Status")}</th>
                      <th className="py-2 pr-0 text-right font-normal">{t("Updated")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filtered.map((sf) => (
                      <tr
                        key={sf.id}
                        onClick={() => setSelectedId(sf.id)}
                        className={cn(
                          "cursor-pointer border-b border-border/60 transition-colors hover:bg-muted/40",
                          selectedId === sf.id && "bg-muted/60",
                        )}
                      >
                        <td className="py-2.5 pr-4">
                          <div className="flex items-center gap-2">
                            <span className="max-w-[180px] truncate font-medium">{sf.title}</span>
                            <span className="font-mono text-2xs text-muted-foreground">v{sf.version}</span>
                          </div>
                        </td>
                        <td className="max-w-[130px] truncate py-2.5 pr-4 text-xs text-muted-foreground">
                          {sf.programId ? (programNames.get(sf.programId) ?? t("Program")) : t("Direct")}
                        </td>
                        <td className="py-2.5 pr-4">
                          <div className="flex flex-wrap gap-1">
                            {sf.presentations.includes("widget") ? <Badge tone="outline">{t("Widget")}</Badge> : null}
                            {sf.presentations.includes("live_activity") ? (
                              <Badge tone="outline">{t("Live Activity")}</Badge>
                            ) : null}
                          </div>
                        </td>
                        <td className="py-2.5 pr-4">
                          <span className="inline-flex items-center gap-1.5 text-xs">
                            <span
                              className={cn(
                                "size-1.5 rounded-full",
                                sf.status === "active" ? "bg-success" : "bg-muted-foreground/40",
                              )}
                              aria-hidden
                            />
                            {sf.status === "active" ? t("Active") : t("Ended")}
                          </span>
                        </td>
                        <td className="py-2.5 pr-0 text-right text-xs text-muted-foreground">
                          {formatRelativeTime(sf.updatedAt)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <aside className="min-w-0">
            {selected ? (
              <div className="rounded-lg border border-border bg-surface p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <h2 className="truncate text-sm font-medium">{selected.title}</h2>
                    <Badge tone="mono">v{selected.version}</Badge>
                    <Badge tone={selected.status === "active" ? "success" : "neutral"}>
                      {selected.status === "active" ? t("Active") : t("Ended")}
                    </Badge>
                  </div>
                  {selected.status === "active" ? (
                    <Button variant="outline" size="xs" onClick={() => setConfirmEnd(true)}>
                      <Square />
                      {t("End")}
                    </Button>
                  ) : null}
                </div>

                <div className="mb-3 flex flex-wrap gap-1" role="tablist" aria-label={t("Preview size")}>
                  {MODES.map((m) => (
                    <button
                      key={m.key}
                      type="button"
                      role="tab"
                      aria-selected={mode === m.key}
                      onClick={() => setMode(m.key)}
                      className={cn(
                        "h-7 rounded-md px-2.5 text-xs font-medium transition-colors",
                        mode === m.key
                          ? "bg-muted text-foreground"
                          : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
                      )}
                    >
                      {t(m.label)}
                    </button>
                  ))}
                </div>

                <div className="flex min-h-[340px] items-center justify-center overflow-x-auto rounded-md border border-border bg-muted/30 p-5">
                  <div
                    className="shrink-0 overflow-hidden border"
                    style={{
                      width: activeMode.width,
                      height: activeMode.height,
                      padding: activeMode.padding,
                      borderRadius: activeMode.radius,
                      background: activeMode.island ? "#000" : "var(--pv-surface)",
                      borderColor: "var(--pv-border)",
                      boxShadow: "0 1px 3px rgba(0,0,0,0.08)",
                      ...(activeMode.island ? islandVars : {}),
                    }}
                  >
                    {activeMode.kind === "compact" ? (
                      <IslandCompactPreview view={selected.view} fallbackText={selected.title} />
                    ) : activeMode.kind === "expanded" ? (
                      <IslandExpandedPreview view={selected.view} fallbackText={selected.title} />
                    ) : activeMode.variant ? (
                      <SurfacePreview
                        view={selected.view}
                        variant={activeMode.variant}
                        fallbackText={selected.title}
                      />
                    ) : null}
                  </div>
                </div>

                <dl className="mt-4 space-y-1.5 border-t border-border/60 pt-3 text-xs">
                  <div className="flex items-center justify-between gap-3">
                    <dt className="shrink-0 text-muted-foreground">ID</dt>
                    <dd className="flex min-w-0 items-center gap-1.5">
                      <span className="truncate font-mono">{selected.id}</span>
                      <button
                        type="button"
                        onClick={() => copy(selected.id, "id")}
                        className="shrink-0 text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
                      >
                        {copied === "id" ? t("Copied") : t("Copy")}
                      </button>
                    </dd>
                  </div>
                  <div className="flex items-center justify-between gap-3">
                    <dt className="text-muted-foreground">{t("Program")}</dt>
                    <dd className="truncate">
                      {selected.programId ? (programNames.get(selected.programId) ?? selected.programId) : t("Direct")}
                    </dd>
                  </div>
                  {selected.key ? (
                    <div className="flex items-center justify-between gap-3">
                      <dt className="text-muted-foreground">Key</dt>
                      <dd className="truncate font-mono">{selected.key}</dd>
                    </div>
                  ) : null}
                  <div className="flex items-center justify-between gap-3">
                    <dt className="text-muted-foreground">{t("Updated")}</dt>
                    <dd>{formatTime(selected.updatedAt)}</dd>
                  </div>
                  {selected.expiresAt ? (
                    <div className="flex items-center justify-between gap-3">
                      <dt className="text-muted-foreground">{t("Expires")}</dt>
                      <dd>{formatTime(selected.expiresAt)}</dd>
                    </div>
                  ) : null}
                  {selected.endedAt ? (
                    <div className="flex items-center justify-between gap-3">
                      <dt className="text-muted-foreground">{t("Ended at")}</dt>
                      <dd>{formatTime(selected.endedAt)}</dd>
                    </div>
                  ) : null}
                </dl>

                {actionError ? (
                  <div role="alert" className="mt-3 text-xs text-destructive">
                    {actionError}
                  </div>
                ) : null}
              </div>
            ) : (
              <div className="rounded-md border border-dashed border-border py-12 text-center text-xs text-muted-foreground">
                {t("Select a surface")}
              </div>
            )}
          </aside>
        </div>
      )}

      <Dialog open={confirmEnd} onOpenChange={setConfirmEnd}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("End {title}?", { title: selected?.title ?? "" })}</DialogTitle>
            <DialogDescription>{t("The surface will disappear from devices.")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setConfirmEnd(false)}>
              {t("Cancel")}
            </Button>
            <Button variant="destructive" size="sm" onClick={endSurface} disabled={busy}>
              {t("End surface")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
