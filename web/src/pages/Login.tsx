import { useState } from "react";
import type { FormEvent } from "react";
import { ArrowRight } from "lucide-react";
import { api, setToken as storeToken, type Settings } from "@/lib/api";
import { t } from "@/lib/i18n";
import { errorMessage } from "@/lib/hooks";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";

export function Login({
  onConnected,
  initialError,
}: {
  onConnected: () => void;
  initialError?: string;
}) {
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(initialError ?? "");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const token = value.trim();
    if (!token) {
      setError(t("Enter an admin token"));
      return;
    }
    setBusy(true);
    setError("");
    try {
      storeToken(token);
      await api<Settings>("/api/v1/settings");
      onConnected();
    } catch (err) {
      storeToken("");
      const status = (err as { status?: number }).status;
      setError(status === 403 ? t("Admin token required") : errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-full items-center justify-center px-4">
      <form onSubmit={submit} className="w-full max-w-[340px]">
        <div className="mb-6 text-base font-semibold tracking-tight">OrbiPin</div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="token">{t("Admin token")}</Label>
          <Input
            id="token"
            name="token"
            type="password"
            autoComplete="off"
            autoFocus
            spellCheck={false}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="op_adm_…"
            className="font-mono"
            aria-invalid={Boolean(error)}
            aria-describedby={error ? "token-error" : "token-hint"}
          />
          {error ? (
            <p id="token-error" role="alert" className="text-xs text-destructive">
              {error}
            </p>
          ) : (
            <p id="token-hint" className="text-xs text-muted-foreground">
              {t("Stored in {path} on first start.", { path: "data/bootstrap-token" })}
            </p>
          )}
        </div>
        <Button type="submit" className="mt-4 w-full" disabled={busy}>
          {busy ? t("Checking…") : t("Connect")}
          <ArrowRight />
        </Button>
      </form>
    </div>
  );
}
