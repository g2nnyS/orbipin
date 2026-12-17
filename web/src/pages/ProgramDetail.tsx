import { useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, Play, RefreshCw, Save, Trash2 } from "lucide-react";
import { api, triggerSummary, type OrbEvent, type ProgramDetail, type Trigger } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage, useAsync, useCopy } from "@/lib/hooks";
import { useRealtime } from "@/lib/realtime";
import { cn, formatRelativeTime, formatTime, shortId } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Input, Label, Textarea } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

function splitList(value: string): string[] {
  return value
    .split(/[,\n]/)
    .map((v) => v.trim())
    .filter(Boolean);
}

function editableTriggers(triggers: Trigger[]) {
  return triggers.map((t) => ({ kind: t.kind, config: t.config ?? {} }));
}

export function ProgramDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const { copied, copy } = useCopy();

  const detailQ = useAsync(
    (signal) => api<ProgramDetail>(`/api/v1/programs/${encodeURIComponent(id)}`, { signal }),
    [id],
  );
  const eventsQ = useAsync(
    (signal) => api<{ events: OrbEvent[] }>(`/api/v1/events?programId=${encodeURIComponent(id)}&limit=30`, { signal }),
    [id],
  );

  const [source, setSource] = useState("");
  const [hosts, setHosts] = useState("");
  const [secrets, setSecrets] = useState("");
  const [statePerm, setStatePerm] = useState(true);
  const [surfacesPerm, setSurfacesPerm] = useState(true);
  const [triggersText, setTriggersText] = useState("[]");
  const [baseline, setBaseline] = useState("");
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);

  const detail = detailQ.data;

  useEffect(() => {
    if (!detail) return;
    const s = detail.source;
    const h = detail.permissions.http.join(", ");
    const sec = detail.permissions.secrets.join(", ");
    const t = JSON.stringify(editableTriggers(detail.triggers), null, 2);
    setSource(s);
    setHosts(h);
    setSecrets(sec);
    setStatePerm(detail.permissions.state);
    setSurfacesPerm(detail.permissions.surfaces);
    setTriggersText(t);
    setBaseline(JSON.stringify({ s, h, sec, statePerm: detail.permissions.state, surfacesPerm: detail.permissions.surfaces, t }));
  }, [detail]);

  const reload = () => {
    detailQ.reload();
    eventsQ.reload();
  };

  useRealtime((msg) => {
    if (msg.type === "program.updated" && msg.program.id === id) {
      detailQ.reload();
      eventsQ.reload();
    } else if (msg.type === "program.deleted" && msg.programId === id) {
      navigate("/programs");
    } else if (msg.type === "event" && msg.event.programId === id) {
      eventsQ.reload();
    }
  });

  const currentSnapshot = JSON.stringify({
    s: source,
    h: hosts,
    sec: secrets,
    statePerm,
    surfacesPerm,
    t: triggersText,
  });
  const dirty = Boolean(detail) && currentSnapshot !== baseline;

  const webhookTriggers = useMemo(
    () => (detail?.triggers ?? []).filter((t) => t.kind === "webhook" && t.webhookUrl),
    [detail],
  );

  const flash = (message: string) => {
    setActionError("");
    setNotice(message);
    window.setTimeout(() => setNotice((cur) => (cur === message ? "" : cur)), 2400);
  };

  const save = async () => {
    if (!detail) return;
    setActionError("");
    let parsedTriggers: { kind: string; config: Record<string, unknown> }[];
    try {
      const parsed: unknown = JSON.parse(triggersText);
      if (!Array.isArray(parsed)) throw new Error(t("Triggers must be a JSON array"));
      parsedTriggers = parsed as { kind: string; config: Record<string, unknown> }[];
    } catch (err) {
      setActionError(err instanceof Error ? err.message : t("Invalid triggers JSON"));
      return;
    }
    setBusy(true);
    try {
      const updated = await api<ProgramDetail>(`/api/v1/programs/${encodeURIComponent(id)}`, {
        method: "PUT",
        body: {
          source,
          permissions: { http: splitList(hosts), state: statePerm, surfaces: surfacesPerm, secrets: splitList(secrets) },
          triggers: parsedTriggers,
        },
      });
      detailQ.setData(updated);
      flash(t("Saved"));
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const toggleEnabled = async (enabled: boolean) => {
    if (!detail) return;
    setActionError("");
    const previous = detail;
    detailQ.setData({ ...detail, enabled });
    try {
      const updated = await api<ProgramDetail>(`/api/v1/programs/${encodeURIComponent(id)}`, {
        method: "PATCH",
        body: { enabled },
      });
      detailQ.setData(updated);
    } catch (err) {
      detailQ.setData(previous);
      setActionError(errorMessage(err));
    }
  };

  const run = async () => {
    setActionError("");
    setBusy(true);
    try {
      await api(`/api/v1/programs/${encodeURIComponent(id)}/run`, { method: "POST", body: {} });
      flash(t("Run queued"));
      window.setTimeout(() => eventsQ.reload(), 600);
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    setActionError("");
    try {
      await api(`/api/v1/programs/${encodeURIComponent(id)}`, { method: "DELETE" });
      navigate("/programs");
    } catch (err) {
      setActionError(errorMessage(err));
      setBusy(false);
      setConfirmDelete(false);
    }
  };

  const loadVersion = (version: number) => {
    const v = detail?.versions.find((item) => item.version === version);
    if (!v) return;
    setSource(v.source);
    setHosts(v.permissions.http.join(", "));
    setSecrets(v.permissions.secrets.join(", "));
    setStatePerm(v.permissions.state);
    setSurfacesPerm(v.permissions.surfaces);
    flash(t("Loaded v{version}", { version }));
  };

  if (detailQ.error) {
    return (
      <div>
        <div className="mb-4">
          <Button variant="ghost" size="icon" onClick={() => navigate("/programs")} aria-label={t("Back to programs")}>
            <ArrowLeft />
          </Button>
        </div>
        <div className="flex items-center gap-3 text-sm text-destructive">
          {errorMessage(detailQ.error)}
          <Button variant="outline" size="sm" onClick={detailQ.reload}>
            {t("Retry")}
          </Button>
        </div>
      </div>
    );
  }

  if (!detail) {
    return <div className="py-10 text-xs text-muted-foreground">{t("Loading…")}</div>;
  }

  return (
    <div>
      <div className="mb-5 flex min-h-8 flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2">
          <Button variant="ghost" size="icon" onClick={() => navigate("/programs")} aria-label={t("Back to programs")}>
            <ArrowLeft />
          </Button>
          <h1 className="truncate text-base font-medium tracking-tight">{detail.name}</h1>
          <Badge tone="mono">v{detail.latestVersion}</Badge>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="mr-1 flex items-center gap-2 text-xs text-muted-foreground">
            <Switch
              checked={detail.enabled}
              onCheckedChange={toggleEnabled}
              aria-label={t("Program enabled")}
            />
            {detail.enabled ? t("Enabled") : t("Disabled")}
          </div>
          <Button variant="outline" size="sm" onClick={run} disabled={busy || !detail.enabled}>
            <Play />
            {t("Run")}
          </Button>
          <Button size="sm" onClick={save} disabled={!dirty || busy}>
            <Save />
            {t("Save")}
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={reload}
            aria-label={t("Refresh")}
            title={t("Refresh")}
          >
            <RefreshCw />
          </Button>
        </div>
      </div>

      {actionError ? (
        <div role="alert" className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {actionError}
        </div>
      ) : null}
      {notice ? (
        <div role="status" className="mb-4 rounded-md border border-border bg-muted px-3 py-2 text-xs text-muted-foreground">
          {notice}
        </div>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="min-w-0 space-y-7">
          <section>
            <div className="mb-2 flex items-center justify-between">
              <Label htmlFor="source">{t("Source")}</Label>
              <span className="font-mono text-2xs text-muted-foreground">
                v{detail.latestVersion} · {detail.updatedAt ? formatRelativeTime(detail.updatedAt) : ""}
              </span>
            </div>
            <Textarea
              id="source"
              value={source}
              onChange={(e) => setSource(e.target.value)}
              spellCheck={false}
              className="min-h-[380px] resize-y font-mono text-xs leading-5"
              aria-label="Program source"
            />
          </section>

          <section>
            <div className="mb-2 text-xs font-medium text-muted-foreground">{t("Versions")}</div>
            <div className="divide-y divide-border/60 border-y border-border/60">
              {detail.versions.map((v) => (
                <div key={v.version} className="flex items-center justify-between gap-3 py-2 text-xs">
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-foreground">v{v.version}</span>
                    <span className="text-muted-foreground">{formatTime(v.createdAt)}</span>
                  </div>
                  <Button variant="ghost" size="xs" onClick={() => loadVersion(v.version)}>
                    {t("Load")}
                  </Button>
                </div>
              ))}
            </div>
          </section>

          <section>
            <div className="mb-2 text-xs font-medium text-muted-foreground">{t("Recent activity")}</div>
            {eventsQ.loading && !eventsQ.data ? (
              <div className="text-xs text-muted-foreground">{t("Loading…")}</div>
            ) : (eventsQ.data?.events.length ?? 0) === 0 ? (
              <div className="border-y border-border/60 py-4 text-xs text-muted-foreground">{t("No runs yet")}</div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[520px] text-xs">
                  <thead>
                    <tr className="border-b border-border text-left text-muted-foreground">
                      <th className="py-1.5 pr-3 font-normal">{t("Time")}</th>
                      <th className="py-1.5 pr-3 font-normal">{t("Type")}</th>
                      <th className="py-1.5 pr-3 font-normal">{t("Level")}</th>
                      <th className="py-1.5 font-normal">{t("Message")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(eventsQ.data?.events ?? []).slice(0, 12).map((ev) => (
                      <tr key={ev.id} className="border-b border-border/50">
                        <td className="whitespace-nowrap py-1.5 pr-3 font-mono text-muted-foreground">
                          {formatTime(ev.createdAt)}
                        </td>
                        <td className="whitespace-nowrap py-1.5 pr-3 font-mono">{ev.type}</td>
                        <td className="py-1.5 pr-3">
                          <span
                            className={cn(
                              "inline-flex items-center gap-1",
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
                        <td className="max-w-[260px] truncate py-1.5 text-muted-foreground" title={ev.message}>
                          {ev.message || "—"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>

        <aside className="min-w-0 space-y-6">
          <section>
            <div className="mb-2 text-xs font-medium text-muted-foreground">{t("Details")}</div>
            <dl className="space-y-1.5 border-t border-border/60 pt-2 text-xs">
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">ID</dt>
                <dd className="truncate font-mono" title={detail.id}>
                  {shortId(detail.id, 10)}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">{t("Updated")}</dt>
                <dd>{formatRelativeTime(detail.updatedAt)}</dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-muted-foreground">{t("Created")}</dt>
                <dd>{formatRelativeTime(detail.createdAt)}</dd>
              </div>
            </dl>
          </section>

          <section>
            <div className="mb-2 text-xs font-medium text-muted-foreground">{t("Permissions")}</div>
            <div className="space-y-3 border-t border-border/60 pt-3">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="http-hosts">{t("Allowed hosts")}</Label>
                <Input
                  id="http-hosts"
                  value={hosts}
                  onChange={(e) => setHosts(e.target.value)}
                  placeholder="api.github.com, .example.com"
                  className="font-mono text-xs"
                  spellCheck={false}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="secret-names">{t("Secrets")}</Label>
                <Input
                  id="secret-names"
                  value={secrets}
                  onChange={(e) => setSecrets(e.target.value)}
                  placeholder="GITHUB_TOKEN"
                  className="font-mono text-xs"
                  spellCheck={false}
                />
              </div>
              <div className="flex items-center justify-between">
                <Label htmlFor="perm-state">{t("State")}</Label>
                <Switch id="perm-state" checked={statePerm} onCheckedChange={setStatePerm} />
              </div>
              <div className="flex items-center justify-between">
                <Label htmlFor="perm-surfaces">{t("Surfaces")}</Label>
                <Switch id="perm-surfaces" checked={surfacesPerm} onCheckedChange={setSurfacesPerm} />
              </div>
            </div>
          </section>

          <section>
            <div className="mb-2 flex items-center justify-between">
              <Label htmlFor="triggers-json">{t("Triggers")}</Label>
              <span className="text-2xs text-muted-foreground">{detail.triggers.length}</span>
            </div>
            <Textarea
              id="triggers-json"
              value={triggersText}
              onChange={(e) => setTriggersText(e.target.value)}
              spellCheck={false}
              className="min-h-[150px] resize-y font-mono text-xs leading-5"
            />
            {detail.triggers.length > 0 ? (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {detail.triggers.map((trigger) => (
                  <Badge key={trigger.id} tone="outline">
                    {triggerSummary(trigger)}
                    {trigger.nextRunAt ? ` · ${formatRelativeTime(trigger.nextRunAt)}` : ""}
                  </Badge>
                ))}
              </div>
            ) : null}
            {webhookTriggers.length > 0 ? (
              <div className="mt-3 space-y-2">
                {webhookTriggers.map((trigger) => (
                  <div key={trigger.id} className="flex items-center gap-1.5">
                    <Input
                      readOnly
                      value={trigger.webhookUrl ?? ""}
                      onFocus={(e) => e.currentTarget.select()}
                      className="h-7 font-mono text-2xs"
                      aria-label={t("Webhook URL")}
                    />
                    <Button
                      variant="outline"
                      size="xs"
                      onClick={() => copy(trigger.webhookUrl ?? "", trigger.id)}
                    >
                      {copied === trigger.id ? t("Copied") : t("Copy")}
                    </Button>
                  </div>
                ))}
              </div>
            ) : null}
          </section>

          <section className="border-t border-border/60 pt-4">
            <Button variant="destructive" size="sm" onClick={() => setConfirmDelete(true)} disabled={busy}>
              <Trash2 />
              {t("Delete program")}
            </Button>
          </section>
        </aside>
      </div>

      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Delete {name}?", { name: detail.name })}</DialogTitle>
            <DialogDescription>{t("Its active surfaces will be ended and pending jobs cancelled.")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setConfirmDelete(false)}>
              {t("Cancel")}
            </Button>
            <Button variant="destructive" size="sm" onClick={remove} disabled={busy}>
              {t("Delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
