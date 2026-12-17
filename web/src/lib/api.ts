/* Protocol v1 types and HTTP client. */
import { t } from "./i18n";

export type NodeType =
  | "stack"
  | "spacer"
  | "divider"
  | "text"
  | "symbol"
  | "timer"
  | "progress"
  | "gauge"
  | "badge"
  | "button"
  | "toggle"
  | "link";

export type ColorToken = "text" | "muted" | "brand" | "accent" | "success" | "warning" | "danger";
export type TextStyle = "title" | "body" | "caption" | "code";
export type Weight = "regular" | "medium" | "semibold";
export type Align = "leading" | "center" | "trailing";

export interface ViewNode {
  type: NodeType;
  // stack / timer
  direction?: "vertical" | "horizontal" | "down" | "up";
  gap?: number;
  align?: Align;
  children?: ViewNode[];
  // text / badge / button / toggle / link
  text?: string;
  style?: TextStyle | "circular" | "linear";
  weight?: Weight;
  color?: ColorToken;
  maxLines?: number;
  // symbol / button / toggle / link
  name?: string;
  size?: "small" | "medium" | "large";
  symbol?: string;
  // timer
  target?: string;
  // progress / gauge
  value?: number;
  // badge
  tone?: "neutral" | "brand" | "success" | "warning" | "danger";
  // button / toggle / link
  label?: string;
  actionId?: string;
  params?: Record<string, string>;
  disabled?: boolean;
  isOn?: boolean;
  url?: string;
}

export type VariantKey =
  | "widgetSmall"
  | "widgetMedium"
  | "widgetLarge"
  | "widgetExtraLarge"
  | "lockScreen"
  | "islandMinimal"
  | "islandCompact"
  | "islandExpanded"
  | "menuBar";

export interface ViewDocument {
  version: 1;
  root: ViewNode;
  variants?: Partial<Record<VariantKey, ViewNode>>;
}

export interface Permissions {
  http: string[];
  state: boolean;
  surfaces: boolean;
  secrets: string[];
}

export interface Trigger {
  id: string;
  kind: "interval" | "cron" | "webhook" | "action" | string;
  config: Record<string, unknown>;
  enabled: boolean;
  nextRunAt?: string | null;
  webhookUrl?: string;
}

export interface ProgramSummary {
  id: string;
  name: string;
  enabled: boolean;
  latestVersion: number;
  permissions: Permissions;
  triggers: Trigger[];
  createdAt: string;
  updatedAt: string;
}

export interface ProgramVersion {
  version: number;
  source: string;
  permissions: Permissions;
  createdAt: string;
}

export interface ProgramDetail extends ProgramSummary {
  source: string;
  versions: ProgramVersion[];
}

export interface Surface {
  id: string;
  programId: string | null;
  key: string | null;
  title: string;
  presentations: ("widget" | "live_activity" | string)[];
  view: ViewDocument;
  status: "active" | "ended";
  version: number;
  expiresAt: string | null;
  createdAt: string;
  updatedAt: string;
  endedAt: string | null;
}

export interface OrbEvent {
  id: string;
  type: string;
  level: "info" | "warn" | "error" | string;
  programId: string | null;
  surfaceId: string | null;
  deviceId: string | null;
  message: string;
  data: Record<string, unknown>;
  createdAt: string;
}

export interface DeviceCapabilities {
  widgets?: boolean;
  liveActivities?: boolean;
  dynamicIsland?: boolean;
  lockScreen?: boolean;
  menuBar?: boolean;
}

export interface Device {
  id: string;
  name: string;
  platform: string;
  model: string;
  osVersion: string;
  capabilities: DeviceCapabilities;
  online: boolean;
  lastSeenAt: string | null;
  createdAt: string;
  revokedAt: string | null;
  push: {
    app: boolean;
    widget: boolean;
    liveActivityStart: boolean;
    updatedAt: string | null;
  };
}

export interface TokenMeta {
  id: string;
  name: string;
  kind: string;
  createdAt: string;
  revokedAt: string | null;
}

export interface SecretMeta {
  name: string;
  updatedAt: string;
}

export interface Settings {
  version: string;
  serverTime: string;
  publicUrl: string;
  apns: { configured: boolean; environment: string; topic: string | null };
  limits: {
    programTimeoutMs: number;
    memoryLimitBytes: number;
    liveActivityMaxBytes: number;
    maxViewBytes: number;
  };
}

export type WsMessage =
  | { type: "hello"; serverTime: string }
  | { type: "surface.updated"; surface: Surface }
  | { type: "surface.ended"; surface: Surface }
  | { type: "event"; event: OrbEvent }
  | { type: "device.updated"; device: Device }
  | { type: "program.updated"; program: ProgramDetail }
  | { type: "program.deleted"; programId: string };

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

const TOKEN_KEY = "orbipin.token";

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) ?? "";
}

export function setToken(token: string) {
  if (token) localStorage.setItem(TOKEN_KEY, token);
  else localStorage.removeItem(TOKEN_KEY);
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  signal?: AbortSignal;
}

export async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const token = getToken();
  const headers: Record<string, string> = {};
  if (token) headers.Authorization = `Bearer ${token}`;
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await fetch(path, {
      method: options.method ?? "GET",
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
      signal: options.signal,
    });
  } catch (err) {
    if ((err as Error).name === "AbortError") throw err;
    throw new ApiError(0, "network_error", "Cannot reach server");
  }
  if (res.status === 204) return undefined as T;
  let payload: unknown = undefined;
  const text = await res.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = undefined;
    }
  }
  if (!res.ok) {
    const errObj = (payload as { error?: { code?: string; message?: string } } | undefined)?.error;
    if (res.status === 401) {
      throw new ApiError(401, errObj?.code ?? "unauthorized", errObj?.message ?? "Unauthorized");
    }
    throw new ApiError(res.status, errObj?.code ?? "request_failed", errObj?.message ?? `Request failed (${res.status})`);
  }
  return payload as T;
}

export function wsUrl(token: string) {
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${window.location.host}/api/v1/ws?token=${encodeURIComponent(token)}`;
}

export function triggerSummary(trigger: Trigger): string {
  switch (trigger.kind) {
    case "interval": {
      const secs = Number(trigger.config?.everySeconds ?? 0);
      if (secs >= 86400) return t("every {n}d", { n: secs / 86400 });
      if (secs >= 3600) return t("every {n}h", { n: secs / 3600 });
      if (secs >= 60) return t("every {n}m", { n: secs / 60 });
      return t("every {n}s", { n: secs });
    }
    case "cron":
      return `cron ${String(trigger.config?.expr ?? "")}`;
    case "webhook":
      return "webhook";
    case "action":
      return t("action {id}", { id: String(trigger.config?.actionId ?? "") });
    default:
      return trigger.kind;
  }
}
