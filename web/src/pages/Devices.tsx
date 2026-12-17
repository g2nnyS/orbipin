import { useEffect, useMemo, useState } from "react";
import { Laptop, Pencil, Plus, RefreshCw, Smartphone, Tablet, UserX } from "lucide-react";
import { api, type Device } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage, useAsync, useCopy } from "@/lib/hooks";
import { useRealtime } from "@/lib/realtime";
import { cn, formatRelativeTime, formatTime } from "@/lib/utils";
import { PageHeader } from "@/components/layout/AppShell";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Input, Label } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

function PlatformIcon({ platform }: { platform: string }) {
  if (platform === "macos") return <Laptop className="size-3.5" />;
  if (platform === "ipados") return <Tablet className="size-3.5" />;
  return <Smartphone className="size-3.5" />;
}

function PushItem({ label, active }: { label: string; active: boolean }) {
  return (
    <span className="inline-flex items-center gap-1 text-2xs text-muted-foreground" title={t("{label} push", { label })}>
      <span className={cn("size-1.5 rounded-full", active ? "bg-success" : "bg-muted-foreground/30")} aria-hidden />
      {label}
    </span>
  );
}

function formatCountdown(ms: number) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, "0")}`;
}

export function DevicesPage() {
  const devicesQ = useAsync(
    (signal) => api<{ devices: Device[] }>("/api/v1/devices", { signal }),
    [],
  );
  const { copied, copy } = useCopy();

  const [pairOpen, setPairOpen] = useState(false);
  const [pairCode, setPairCode] = useState("");
  const [pairExpires, setPairExpires] = useState<number>(0);
  const [pairError, setPairError] = useState("");
  const [now, setNow] = useState(() => Date.now());
  const [renameTarget, setRenameTarget] = useState<Device | null>(null);
  const [renameValue, setRenameValue] = useState("");
  const [revokeTarget, setRevokeTarget] = useState<Device | null>(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState("");

  useRealtime((msg) => {
    if (msg.type === "device.updated") devicesQ.reload();
  });

  useEffect(() => {
    if (!pairOpen) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [pairOpen]);

  const generateCode = async () => {
    setPairError("");
    try {
      const res = await api<{ code: string; expiresAt: string }>("/api/v1/pairing-codes", { method: "POST" });
      setPairCode(res.code);
      setPairExpires(new Date(res.expiresAt).getTime());
      setNow(Date.now());
    } catch (err) {
      setPairError(errorMessage(err));
    }
  };

  const openPair = () => {
    setPairOpen(true);
    setPairCode("");
    setPairExpires(0);
    void generateCode();
  };

  const devices = useMemo(() => devicesQ.data?.devices ?? [], [devicesQ.data]);
  const serverUrl = window.location.origin;

  const rename = async () => {
    if (!renameTarget) return;
    const name = renameValue.trim();
    if (!name) return;
    setBusy(true);
    setActionError("");
    try {
      await api(`/api/v1/devices/${encodeURIComponent(renameTarget.id)}`, { method: "PATCH", body: { name } });
      setRenameTarget(null);
      devicesQ.reload();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const revoke = async () => {
    if (!revokeTarget) return;
    setBusy(true);
    setActionError("");
    try {
      await api(`/api/v1/devices/${encodeURIComponent(revokeTarget.id)}`, { method: "DELETE" });
      setRevokeTarget(null);
      devicesQ.reload();
    } catch (err) {
      setActionError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <PageHeader title="Devices">
        <Button variant="outline" size="icon" onClick={devicesQ.reload} aria-label={t("Refresh")} title={t("Refresh")}>
          <RefreshCw />
        </Button>
        <Button size="sm" onClick={openPair}>
          <Plus />
          {t("Pair device")}
        </Button>
      </PageHeader>

      {actionError ? (
        <div role="alert" className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {actionError}
        </div>
      ) : null}

      {devicesQ.error ? (
        <div className="flex items-center gap-3 py-6 text-sm text-destructive">
          {errorMessage(devicesQ.error)}
          <Button variant="outline" size="sm" onClick={devicesQ.reload}>
            {t("Retry")}
          </Button>
        </div>
      ) : devicesQ.loading && !devicesQ.data ? (
        <div className="py-10 text-xs text-muted-foreground">{t("Loading…")}</div>
      ) : devices.length === 0 ? (
        <div className="rounded-md border border-dashed border-border py-12 text-center text-xs text-muted-foreground">
          {t("No devices")}
        </div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px] text-sm">
            <thead>
              <tr className="border-b border-border text-left text-xs text-muted-foreground">
                <th className="py-2 pr-4 font-normal">{t("Device")}</th>
                <th className="py-2 pr-4 font-normal">{t("Status")}</th>
                <th className="py-2 pr-4 font-normal">{t("Push")}</th>
                <th className="py-2 pr-4 font-normal">{t("Paired")}</th>
                <th className="py-2 pr-0 text-right font-normal">{t("Actions")}</th>
              </tr>
            </thead>
            <tbody>
              {devices.map((d) => {
                const revoked = Boolean(d.revokedAt);
                return (
                  <tr key={d.id} className="border-b border-border/60">
                    <td className="py-2.5 pr-4">
                      <div className="flex items-center gap-2">
                        <span className="text-muted-foreground" aria-hidden>
                          <PlatformIcon platform={d.platform} />
                        </span>
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span className="max-w-[180px] truncate font-medium">{d.name}</span>
                            {revoked ? <Badge tone="neutral">{t("Revoked")}</Badge> : null}
                          </div>
                          <div className="truncate text-2xs text-muted-foreground">
                            {[d.model, d.osVersion].filter(Boolean).join(" · ") || d.platform}
                          </div>
                        </div>
                      </div>
                    </td>
                    <td className="py-2.5 pr-4">
                      <span className="inline-flex items-center gap-1.5 text-xs" title={d.lastSeenAt ? formatTime(d.lastSeenAt) : undefined}>
                        <span
                          className={cn(
                            "size-1.5 rounded-full",
                            revoked ? "bg-muted-foreground/30" : d.online ? "bg-success" : "bg-muted-foreground/40",
                          )}
                          aria-hidden
                        />
                        {revoked
                          ? "—"
                          : d.online
                            ? t("Online")
                            : d.lastSeenAt
                              ? t("Offline · {time}", { time: formatRelativeTime(d.lastSeenAt) })
                              : t("Never seen")}
                      </span>
                    </td>
                    <td className="py-2.5 pr-4">
                      <div className="flex flex-wrap items-center gap-2.5">
                        <PushItem label={t("App")} active={d.push.app} />
                        <PushItem label={t("Widget")} active={d.push.widget} />
                        <PushItem label={t("Live Activity")} active={d.push.liveActivityStart} />
                      </div>
                    </td>
                    <td className="py-2.5 pr-4 text-xs text-muted-foreground">{formatRelativeTime(d.createdAt)}</td>
                    <td className="py-2.5 pr-0">
                      <div className="flex items-center justify-end gap-1">
                        {!revoked ? (
                          <>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t("Rename {name}", { name: d.name })}
                              title={t("Rename")}
                              onClick={() => {
                                setRenameTarget(d);
                                setRenameValue(d.name);
                              }}
                            >
                              <Pencil />
                            </Button>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t("Revoke {name}", { name: d.name })}
                              title={t("Revoke")}
                              onClick={() => setRevokeTarget(d)}
                            >
                              <UserX />
                            </Button>
                          </>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      <Dialog open={pairOpen} onOpenChange={setPairOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Pair device")}</DialogTitle>
            <DialogDescription>{t("Enter this code in the OrbiPin app.")}</DialogDescription>
          </DialogHeader>
          {pairError ? (
            <p role="alert" className="text-xs text-destructive">
              {pairError}
            </p>
          ) : (
            <div className="space-y-4">
              <div className="rounded-md border border-border bg-muted/40 py-4 text-center">
                <div className="font-mono text-2xl font-medium tracking-[0.35em]" aria-label={t("Pairing code")}>
                  {pairCode || "······"}
                </div>
                <div className="mt-1.5 text-xs text-muted-foreground">
                  {pairExpires
                    ? t("Expires in {time}", { time: formatCountdown(pairExpires - now) })
                    : t("Generating…")}
                </div>
              </div>
              <div>
                <Label htmlFor="pair-server">{t("Server URL")}</Label>
                <div className="mt-1.5 flex items-center gap-1.5">
                  <Input id="pair-server" readOnly value={serverUrl} className="font-mono text-xs" />
                  <Button variant="outline" size="sm" onClick={() => copy(serverUrl, "server")}>
                    {copied === "server" ? t("Copied") : t("Copy")}
                  </Button>
                </div>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={generateCode}>
              {t("New code")}
            </Button>
            <Button size="sm" onClick={() => setPairOpen(false)}>
              {t("Done")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(renameTarget)} onOpenChange={(open) => !open && setRenameTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Rename device")}</DialogTitle>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="device-name">{t("Name")}</Label>
            <Input
              id="device-name"
              value={renameValue}
              onChange={(e) => setRenameValue(e.target.value)}
              maxLength={64}
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setRenameTarget(null)}>
              {t("Cancel")}
            </Button>
            <Button size="sm" onClick={rename} disabled={busy || !renameValue.trim()}>
              {t("Save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(revokeTarget)} onOpenChange={(open) => !open && setRevokeTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Revoke {name}?", { name: revokeTarget?.name ?? "" })}</DialogTitle>
            <DialogDescription>{t("The device token stops working immediately.")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setRevokeTarget(null)}>
              {t("Cancel")}
            </Button>
            <Button variant="destructive" size="sm" onClick={revoke} disabled={busy}>
              {t("Revoke")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
