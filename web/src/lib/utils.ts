import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { t } from "./i18n";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatRelativeTime(iso?: string | null, now = Date.now()) {
  if (!iso) return "—";
  const ts = new Date(iso).getTime();
  if (Number.isNaN(ts)) return "—";
  const diff = ts - now;
  const abs = Math.abs(diff);
  if (abs < 45_000) return diff <= 0 ? t("just now") : t("in <1 min");
  const minutes = Math.round(abs / 60_000);
  if (minutes < 60) return diff < 0 ? t("{n}m ago", { n: minutes }) : t("in {n}m", { n: minutes });
  const hours = Math.round(minutes / 60);
  if (hours < 24) return diff < 0 ? t("{n}h ago", { n: hours }) : t("in {n}h", { n: hours });
  const days = Math.round(hours / 24);
  return diff < 0 ? t("{n}d ago", { n: days }) : t("in {n}d", { n: days });
}

export function formatTime(iso?: string | null) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function shortId(id?: string | null, len = 8) {
  if (!id) return "—";
  return id.length > len + 4 ? `${id.slice(0, 3)}…${id.slice(-len)}` : id;
}
