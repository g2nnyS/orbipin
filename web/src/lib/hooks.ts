import { useCallback, useEffect, useRef, useState } from "react";
import type { DependencyList } from "react";
import { ApiError } from "./api";
import { t } from "./i18n";

export function useAsync<T>(loader: (signal: AbortSignal) => Promise<T>, deps: DependencyList) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<ApiError | Error | null>(null);
  const [loading, setLoading] = useState(true);
  const [tick, setTick] = useState(0);
  const loaderRef = useRef(loader);
  loaderRef.current = loader;

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    loaderRef
      .current(ctrl.signal)
      .then((result) => {
        if (ctrl.signal.aborted) return;
        setData(result);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (ctrl.signal.aborted) return;
        if ((err as Error)?.name === "AbortError") return;
        setError(err as Error);
        setLoading(false);
      });
    return () => ctrl.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick]);

  const reload = useCallback(() => setTick((t) => t + 1), []);
  return { data, error, loading, reload, setData };
}

export function useCopy(timeout = 1400) {
  const [copied, setCopied] = useState<string | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const copy = useCallback(
    async (text: string, key = "default") => {
      try {
        await navigator.clipboard.writeText(text);
        setCopied(key);
        if (timer.current) window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => setCopied(null), timeout);
      } catch {
        setCopied(null);
      }
    },
    [timeout],
  );
  useEffect(() => () => {
    if (timer.current) window.clearTimeout(timer.current);
  }, []);
  return { copied, copy };
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.code) {
      case "network_error":
        return t("Cannot reach server");
      case "unauthorized":
        return t("Unauthorized");
      case "invalid_code":
        return t("Pairing code is invalid or expired");
      case "program_disabled":
        return t("Program is disabled");
      case "surface_ended":
        return t("Surface has ended");
      case "surface_not_active":
        return t("Surface is not active");
      case "program_not_found":
        return t("Program not found");
      case "device_not_found":
        return t("Device not found");
      default:
        return err.message || err.code;
    }
  }
  if (err instanceof Error) return err.message;
  return t("Something went wrong");
}
