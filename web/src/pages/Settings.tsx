import { useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { Copy, Plus, RefreshCw, Trash2 } from "lucide-react";
import { api, type SecretMeta, type Settings, type TokenMeta } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage, useAsync, useCopy } from "@/lib/hooks";
import { formatTime } from "@/lib/utils";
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

function Section({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="border-t border-border pt-5">
      <div className="mb-3 flex items-center justify-between gap-3">
        <h2 className="text-xs font-medium text-muted-foreground">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4 py-1.5 text-xs">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="flex min-w-0 items-center gap-1.5 text-right">{children}</dd>
    </div>
  );
}

export function SettingsPage() {
  const settingsQ = useAsync((signal) => api<Settings>("/api/v1/settings", { signal }), []);
  const tokensQ = useAsync((signal) => api<{ tokens: TokenMeta[] }>("/api/v1/tokens", { signal }), []);
  const secretsQ = useAsync((signal) => api<{ secrets: SecretMeta[] }>("/api/v1/secrets", { signal }), []);
  const { copied, copy } = useCopy();

  const [tokenDialog, setTokenDialog] = useState(false);
  const [tokenName, setTokenName] = useState("");
  const [newToken, setNewToken] = useState("");
  const [tokenError, setTokenError] = useState("");
  const [tokenBusy, setTokenBusy] = useState(false);

  const [secretName, setSecretName] = useState("");
  const [secretValue, setSecretValue] = useState("");
  const [secretError, setSecretError] = useState("");
  const [secretBusy, setSecretBusy] = useState(false);

  const [confirm, setConfirm] = useState<{ kind: "token" | "secret"; id: string; name: string } | null>(null);
  const [confirmBusy, setConfirmBusy] = useState(false);

  const reload = () => {
    settingsQ.reload();
    tokensQ.reload();
    secretsQ.reload();
  };

  const createToken = async () => {
    const name = tokenName.trim();
    if (!name) return;
    setTokenBusy(true);
    setTokenError("");
    try {
      const res = await api<{ token: string }>("/api/v1/tokens", { method: "POST", body: { name } });
      setNewToken(res.token);
      setTokenName("");
      tokensQ.reload();
    } catch (err) {
      setTokenError(errorMessage(err));
    } finally {
      setTokenBusy(false);
    }
  };

  const closeTokenDialog = () => {
    setTokenDialog(false);
    setNewToken("");
    setTokenName("");
    setTokenError("");
  };

  const saveSecret = async (e: FormEvent) => {
    e.preventDefault();
    const name = secretName.trim();
    if (!/^[A-Za-z0-9_]{1,64}$/.test(name)) {
      setSecretError(t("Use letters, digits and underscores"));
      return;
    }
    if (!secretValue) {
      setSecretError(t("Value is required"));
      return;
    }
    setSecretBusy(true);
    setSecretError("");
    try {
      await api(`/api/v1/secrets/${encodeURIComponent(name)}`, { method: "PUT", body: { value: secretValue } });
      setSecretName("");
      setSecretValue("");
      secretsQ.reload();
    } catch (err) {
      setSecretError(errorMessage(err));
    } finally {
      setSecretBusy(false);
    }
  };

  const doConfirm = async () => {
    if (!confirm) return;
    setConfirmBusy(true);
    try {
      if (confirm.kind === "token") {
        await api(`/api/v1/tokens/${encodeURIComponent(confirm.id)}`, { method: "DELETE" });
        tokensQ.reload();
      } else {
        await api(`/api/v1/secrets/${encodeURIComponent(confirm.id)}`, { method: "DELETE" });
        secretsQ.reload();
      }
      setConfirm(null);
    } catch {
      setConfirm(null);
    } finally {
      setConfirmBusy(false);
    }
  };

  const settings = settingsQ.data;
  const settingsError = settingsQ.error;

  return (
    <div>
      <PageHeader title="Settings">
        <Button variant="outline" size="icon" onClick={reload} aria-label={t("Refresh")} title={t("Refresh")}>
          <RefreshCw />
        </Button>
      </PageHeader>

      {settingsError ? (
        <div className="flex items-center gap-3 py-6 text-sm text-destructive">
          {errorMessage(settingsError)}
          <Button variant="outline" size="sm" onClick={settingsQ.reload}>
            {t("Retry")}
          </Button>
        </div>
      ) : null}

      <div className="max-w-[760px] space-y-7">
        <Section title={t("Server")}>
          {settings ? (
            <dl className="divide-y divide-border/50">
              <Row label={t("Version")}>
                <span className="font-mono">{settings.version}</span>
              </Row>
              <Row label={t("Public URL")}>
                <span className="truncate font-mono text-2xs">{settings.publicUrl}</span>
              </Row>
              <Row label="APNs">
                {settings.apns.configured ? (
                  <>
                    <Badge tone="success">{t("Configured")}</Badge>
                    <span className="text-muted-foreground">
                      {settings.apns.environment}
                      {settings.apns.topic ? ` · ${settings.apns.topic}` : ""}
                    </span>
                  </>
                ) : (
                  <Badge tone="neutral">{t("Not configured")}</Badge>
                )}
              </Row>
              <Row label={t("Program timeout")}>
                <span className="font-mono">{settings.limits.programTimeoutMs} ms</span>
              </Row>
              <Row label={t("Memory limit")}>
                <span className="font-mono">{Math.round(settings.limits.memoryLimitBytes / (1024 * 1024))} MB</span>
              </Row>
              <Row label={t("Live Activity limit")}>
                <span className="font-mono">{settings.limits.liveActivityMaxBytes} bytes</span>
              </Row>
            </dl>
          ) : (
            <div className="text-xs text-muted-foreground">{t("Loading…")}</div>
          )}
        </Section>

        <Section
          title={t("Agent tokens")}
          action={
            <Button size="xs" variant="outline" onClick={() => setTokenDialog(true)}>
              <Plus />
              {t("Create token")}
            </Button>
          }
        >
          {tokensQ.error ? (
            <div className="text-xs text-destructive">{errorMessage(tokensQ.error)}</div>
          ) : (tokensQ.data?.tokens.length ?? 0) === 0 ? (
            <div className="text-xs text-muted-foreground">{t("No tokens")}</div>
          ) : (
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b border-border text-left text-muted-foreground">
                  <th className="py-1.5 pr-3 font-normal">{t("Name")}</th>
                  <th className="py-1.5 pr-3 font-normal">{t("Kind")}</th>
                  <th className="py-1.5 pr-3 font-normal">{t("Created")}</th>
                  <th className="py-1.5 pr-3 font-normal">{t("Status")}</th>
                  <th className="py-1.5 text-right font-normal" />
                </tr>
              </thead>
              <tbody>
                {(tokensQ.data?.tokens ?? []).map((token) => (
                  <tr key={token.id} className="border-b border-border/50">
                    <td className="py-2 pr-3 font-medium">{token.name}</td>
                    <td className="py-2 pr-3 font-mono text-muted-foreground">{token.kind}</td>
                    <td className="py-2 pr-3 text-muted-foreground">{formatTime(token.createdAt)}</td>
                    <td className="py-2 pr-3">
                      {token.revokedAt ? (
                        <Badge tone="neutral">{t("Revoked")}</Badge>
                      ) : (
                        <Badge tone="success">{t("Valid")}</Badge>
                      )}
                    </td>
                    <td className="py-2 text-right">
                      {!token.revokedAt && token.kind !== "admin" ? (
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={t("Revoke {name}", { name: token.name })}
                          title={t("Revoke")}
                          onClick={() => setConfirm({ kind: "token", id: token.id, name: token.name })}
                        >
                          <Trash2 />
                        </Button>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Section>

        <Section title={t("Data source credentials")}>
          <form onSubmit={saveSecret} className="mb-4 flex flex-wrap items-end gap-2">
            <div className="flex min-w-[150px] flex-1 flex-col gap-1.5">
              <Label htmlFor="secret-name">{t("Name")}</Label>
              <Input
                id="secret-name"
                value={secretName}
                onChange={(e) => setSecretName(e.target.value)}
                placeholder="GITHUB_TOKEN"
                spellCheck={false}
                className="font-mono text-xs"
              />
            </div>
            <div className="flex min-w-[180px] flex-[1.4] flex-col gap-1.5">
              <Label htmlFor="secret-value">{t("Value")}</Label>
              <Input
                id="secret-value"
                type="password"
                value={secretValue}
                onChange={(e) => setSecretValue(e.target.value)}
                autoComplete="off"
                className="font-mono text-xs"
              />
            </div>
            <Button type="submit" size="sm" variant="outline" disabled={secretBusy}>
              {t("Save")}
            </Button>
          </form>
          {secretError ? (
            <div role="alert" className="mb-2 text-xs text-destructive">
              {secretError}
            </div>
          ) : null}
          {secretsQ.error ? (
            <div className="text-xs text-destructive">{errorMessage(secretsQ.error)}</div>
          ) : (secretsQ.data?.secrets.length ?? 0) === 0 ? (
            <div className="text-xs text-muted-foreground">{t("No credentials")}</div>
          ) : (
            <table className="w-full text-xs">
              <tbody>
                {(secretsQ.data?.secrets ?? []).map((s) => (
                  <tr key={s.name} className="border-b border-border/50">
                    <td className="py-2 pr-3 font-mono">{s.name}</td>
                    <td className="py-2 pr-3 text-muted-foreground">{formatTime(s.updatedAt)}</td>
                    <td className="py-2 text-right">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t("Delete {name}", { name: s.name })}
                        title={t("Delete")}
                        onClick={() => setConfirm({ kind: "secret", id: s.name, name: s.name })}
                      >
                        <Trash2 />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Section>

        <Section title={t("Agent skill")}>
          <div className="flex items-center gap-1.5">
            <Input
              readOnly
              value={`${window.location.origin}/skill.md`}
              onFocus={(e) => e.currentTarget.select()}
              className="font-mono text-xs"
              aria-label={t("Skill URL")}
            />
            <Button
              variant="outline"
              size="sm"
              onClick={() => copy(`${window.location.origin}/skill.md`, "skill")}
            >
              <Copy />
              {copied === "skill" ? t("Copied") : t("Copy")}
            </Button>
          </div>
        </Section>
      </div>

      <Dialog open={tokenDialog} onOpenChange={(open) => (open ? setTokenDialog(true) : closeTokenDialog())}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Create agent token")}</DialogTitle>
          </DialogHeader>
          {newToken ? (
            <div className="space-y-3">
              <div className="rounded-md border border-border bg-muted/40 p-3">
                <div className="break-all font-mono text-xs leading-5">{newToken}</div>
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs text-muted-foreground">{t("Shown once.")}</span>
                <Button variant="outline" size="sm" onClick={() => copy(newToken, "new-token")}>
                  <Copy />
                  {copied === "new-token" ? t("Copied") : t("Copy")}
                </Button>
              </div>
            </div>
          ) : (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="token-name">{t("Name")}</Label>
              <Input
                id="token-name"
                value={tokenName}
                onChange={(e) => setTokenName(e.target.value)}
                placeholder="WorkBuddy"
                autoFocus
              />
              {tokenError ? (
                <p role="alert" className="text-xs text-destructive">
                  {tokenError}
                </p>
              ) : null}
            </div>
          )}
          <DialogFooter>
            {newToken ? (
              <Button size="sm" onClick={closeTokenDialog}>
                {t("Done")}
              </Button>
            ) : (
              <>
                <Button variant="outline" size="sm" onClick={closeTokenDialog}>
                  {t("Cancel")}
                </Button>
                <Button size="sm" onClick={createToken} disabled={tokenBusy || !tokenName.trim()}>
                  {t("Create")}
                </Button>
              </>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(confirm)} onOpenChange={(open) => !open && setConfirm(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {confirm?.kind === "token"
                ? t("Revoke {name}?", { name: confirm?.name ?? "" })
                : t("Delete {name}?", { name: confirm?.name ?? "" })}
            </DialogTitle>
            <DialogDescription>
              {confirm?.kind === "token"
                ? t("Requests using this token will be rejected.")
                : t("Programs using it will receive null.")}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" size="sm" onClick={() => setConfirm(null)}>
              {t("Cancel")}
            </Button>
            <Button variant="destructive" size="sm" onClick={doConfirm} disabled={confirmBusy}>
              {confirm?.kind === "token" ? t("Revoke") : t("Delete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
