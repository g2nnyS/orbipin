/* Demo mode: in-browser mock API, mock realtime stream and seeded data.
   Enabled only when building with VITE_ORBIPIN_DEMO=1 so production builds stay unchanged. */
import type {
  Device,
  OrbEvent,
  Permissions,
  ProgramDetail,
  ProgramSummary,
  SecretMeta,
  Settings,
  Surface,
  TokenMeta,
  Trigger,
  ViewDocument,
  WsMessage,
} from "./api";
import { CAMPUS_SAMPLE_VIEW } from "./mock-fixtures";
import { CAMPUS_SOURCE, RELEASE_SOURCE } from "./mock-programs";

export const DEMO_MODE = import.meta.env.VITE_ORBIPIN_DEMO === "1";

const nowIso = () => new Date().toISOString();
const ago = (seconds: number) => new Date(Date.now() - seconds * 1000).toISOString();
const later = (seconds: number) => new Date(Date.now() + seconds * 1000).toISOString();
const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T;

const origin = typeof window !== "undefined" ? window.location.origin : "https://orbipin.example.com";

const releaseView: ViewDocument = {
  version: 2,
  data: {
    repo: "oines/astral",
    workflow: "release.yml",
    phase: "失败",
    phaseTone: "danger",
    progressColor: "danger",
    progress: 0.6,
    jobs: "3 / 5 Jobs",
    failure: "失败于 test · pnpm test",
    failed: true,
    trend: [0.18, 0.3, 0.22, 0.42, 0.5, 0.62, 0.58],
  },
  root: {
    type: "vstack",
    gap: 12,
    children: [
      {
        type: "hstack",
        gap: 8,
        align: "center",
        children: [
          { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
          { type: "text", text: { $ref: "repo" }, style: "headline", maxLines: 1 },
          { type: "spacer" },
          { type: "badge", text: { $ref: "phase" }, tone: { $ref: "phaseTone" } },
        ],
      },
      {
        type: "hstack",
        gap: 8,
        align: "center",
        children: [
          { type: "text", text: { $ref: "workflow" }, style: "callout", color: "muted" },
          { type: "spacer" },
          { type: "text", text: { $ref: "jobs" }, style: "footnote", color: "muted" },
        ],
      },
      { type: "progress", value: { $ref: "progress" }, color: { $ref: "progressColor" } },
      {
        type: "sparkline",
        values: { $ref: "trend" },
        style: "line",
        color: "brand",
        frame: { width: "fill", height: 28 },
      },
      {
        type: "hstack",
        gap: 8,
        align: "center",
        children: [
          {
            type: "text",
            text: { $ref: "failure" },
            style: "footnote",
            color: "danger",
            when: { ref: "failed", op: "eq", value: true },
          },
          { type: "spacer" },
          { type: "link", label: "查看日志", url: "https://github.com/oines/astral/actions", symbol: "arrow.up.right" },
        ],
      },
      {
        type: "hstack",
        gap: 8,
        align: "center",
        children: [
          {
            type: "button",
            label: "重试失败",
            actionId: "retry-failed",
            style: "primary",
            symbol: "arrow.clockwise",
            when: { ref: "failed", op: "eq", value: true },
          },
          { type: "spacer" },
          { type: "badge", text: "Release Workflow", tone: "neutral" },
        ],
      },
    ],
  },
  variants: {
    widgetSmall: {
      type: "vstack",
      gap: 6,
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        { type: "text", text: { $ref: "repo" }, style: "subheadline", weight: "semibold", maxLines: 1 },
        { type: "badge", text: { $ref: "phase" }, tone: { $ref: "phaseTone" } },
      ],
    },
    widgetMedium: {
      type: "vstack",
      gap: 8,
      children: [
        {
          type: "hstack",
          gap: 8,
          align: "center",
          children: [
            { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
            { type: "text", text: { $ref: "repo" }, style: "headline", maxLines: 1 },
            { type: "spacer" },
            { type: "badge", text: { $ref: "phase" }, tone: { $ref: "phaseTone" } },
          ],
        },
        {
          type: "hstack",
          gap: 8,
          align: "center",
          children: [
            { type: "text", text: { $ref: "failure" }, style: "footnote", color: "muted", maxLines: 1 },
            { type: "spacer" },
            { type: "text", text: { $ref: "jobs" }, style: "caption", color: "muted" },
          ],
        },
        { type: "progress", value: { $ref: "progress" }, color: { $ref: "progressColor" } },
        {
          type: "sparkline",
          values: { $ref: "trend" },
          style: "line",
          color: "brand",
          frame: { width: "fill", height: 24 },
        },
      ],
    },
    widgetLarge: {
      type: "vstack",
      gap: 10,
      children: [
        {
          type: "hstack",
          gap: 8,
          align: "center",
          children: [
            { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
            { type: "text", text: { $ref: "repo" }, style: "headline", maxLines: 1 },
            { type: "spacer" },
            { type: "badge", text: { $ref: "phase" }, tone: { $ref: "phaseTone" } },
          ],
        },
        {
          type: "grid",
          columns: 2,
          gap: 8,
          children: [
            {
              type: "vstack",
              gap: 2,
              children: [
                { type: "text", text: "工作流", style: "caption", color: "muted" },
                { type: "text", text: { $ref: "workflow" }, style: "body", weight: "medium" },
              ],
            },
            {
              type: "vstack",
              gap: 2,
              children: [
                { type: "text", text: "进度", style: "caption", color: "muted" },
                { type: "text", text: { $ref: "jobs" }, style: "body", weight: "medium" },
              ],
            },
          ],
        },
        { type: "sparkline", values: { $ref: "trend" }, style: "bar", color: "accent", frame: { width: "fill", height: 36 } },
        { type: "divider" },
        {
          type: "hstack",
          gap: 8,
          align: "center",
          children: [
            { type: "text", text: { $ref: "failure" }, style: "footnote", color: "danger" },
            { type: "spacer" },
            { type: "button", label: "重试失败", actionId: "retry-failed", style: "primary", symbol: "arrow.clockwise" },
          ],
        },
      ],
    },
    lockScreenCircular: { type: "gauge", value: { $ref: "progress" }, style: "circular", color: { $ref: "progressColor" } },
    lockScreenRectangular: {
      type: "hstack",
      gap: 8,
      align: "center",
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        {
          type: "vstack",
          gap: 2,
          children: [
            { type: "text", text: { $ref: "repo" }, style: "subheadline", weight: "semibold", maxLines: 1 },
            { type: "text", text: { $ref: "jobs" }, style: "caption", color: "muted", maxLines: 1 },
          ],
        },
      ],
    },
    lockScreenInline: {
      type: "hstack",
      gap: 4,
      align: "center",
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        { type: "text", text: { $ref: "repo" }, style: "body", weight: "medium", maxLines: 1 },
      ],
    },
    islandMinimal: { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
    islandCompactLeading: {
      type: "hstack",
      gap: 4,
      align: "center",
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        { type: "text", text: { $ref: "phase" }, style: "caption", weight: "semibold", maxLines: 1 },
      ],
    },
    islandCompactTrailing: { type: "text", text: { $ref: "jobs" }, style: "caption", weight: "semibold", maxLines: 1 },
    islandExpandedLeading: {
      type: "hstack",
      gap: 4,
      align: "center",
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        { type: "badge", text: { $ref: "phase" }, tone: { $ref: "phaseTone" } },
      ],
    },
    islandExpandedTrailing: { type: "text", text: { $ref: "workflow" }, style: "caption", color: "muted", maxLines: 1 },
    islandExpandedBottom: {
      type: "vstack",
      gap: 8,
      children: [
        {
          type: "hstack",
          gap: 8,
          align: "center",
          children: [
            { type: "text", text: { $ref: "failure" }, style: "footnote", color: "text", maxLines: 1 },
            { type: "spacer" },
            { type: "button", label: "重试失败", actionId: "retry-failed", style: "primary", symbol: "arrow.clockwise" },
          ],
        },
        { type: "progress", value: { $ref: "progress" }, color: { $ref: "progressColor" } },
      ],
    },
    menuBar: {
      type: "hstack",
      gap: 4,
      align: "center",
      children: [
        { type: "symbol", name: "arrow.triangle.branch", size: "small", color: "brand" },
        { type: "text", text: { $ref: "repo" }, style: "caption", maxLines: 1 },
      ],
    },
  },
};

const endedView: ViewDocument = {
  version: 2,
  root: {
    type: "vstack",
    gap: 8,
    children: [
      {
        type: "hstack",
        gap: 8,
        align: "center",
        children: [
          { type: "symbol", name: "checkmark.seal.fill", size: "small", color: "success" },
          { type: "text", text: "oines/astral · v1.3.0", style: "headline", maxLines: 1 },
          { type: "spacer" },
          { type: "badge", text: "已发布", tone: "success" },
        ],
      },
      { type: "text", text: "Release 已发布，卡片已归档", style: "footnote", color: "muted" },
    ],
  },
};

function createPrograms(): ProgramDetail[] {
  const campusPermissions: Permissions = { http: [], state: true, surfaces: true, secrets: [] };
  const releasePermissions: Permissions = {
    http: ["api.github.com"],
    state: true,
    surfaces: true,
    secrets: ["GITHUB_TOKEN"],
  };
  const campusTriggers: Trigger[] = [
    { id: "trg_campus_interval", kind: "interval", config: { everySeconds: 30 }, enabled: true, nextRunAt: later(18) },
    { id: "trg_campus_action", kind: "action", config: { actionId: "mark-arrived" }, enabled: true },
  ];
  const releaseTriggers: Trigger[] = [
    { id: "trg_release_webhook", kind: "webhook", config: {}, enabled: true, webhookUrl: `${origin}/api/v1/hooks/release_watch` },
    { id: "trg_release_interval", kind: "interval", config: { everySeconds: 60 }, enabled: true, nextRunAt: later(42) },
    { id: "trg_release_action", kind: "action", config: { actionId: "retry-failed" }, enabled: true },
  ];
  return [
    {
      id: "prg_campus_schedule",
      name: "campus-schedule",
      enabled: true,
      latestVersion: 3,
      permissions: campusPermissions,
      triggers: campusTriggers,
      createdAt: ago(86400 * 3),
      updatedAt: ago(1800),
      source: CAMPUS_SOURCE,
      versions: [
        { version: 3, source: CAMPUS_SOURCE, permissions: campusPermissions, createdAt: ago(1800) },
        { version: 2, source: CAMPUS_SOURCE, permissions: campusPermissions, createdAt: ago(86400) },
        { version: 1, source: CAMPUS_SOURCE, permissions: campusPermissions, createdAt: ago(86400 * 2) },
      ],
    },
    {
      id: "prg_github_release",
      name: "github-release",
      enabled: true,
      latestVersion: 2,
      permissions: releasePermissions,
      triggers: releaseTriggers,
      createdAt: ago(86400 * 2),
      updatedAt: ago(7200),
      source: RELEASE_SOURCE,
      versions: [
        { version: 2, source: RELEASE_SOURCE, permissions: releasePermissions, createdAt: ago(7200) },
        { version: 1, source: RELEASE_SOURCE, permissions: releasePermissions, createdAt: ago(86400 * 2) },
      ],
    },
  ];
}

function createSurfaces(): Surface[] {
  return [
    {
      id: "srf_campus_next",
      programId: "prg_campus_schedule",
      key: "ai-class-next",
      title: "人工智能技术基础",
      presentations: ["widget", "live_activity"],
      view: clone(CAMPUS_SAMPLE_VIEW),
      status: "active",
      version: 3,
      expiresAt: null,
      createdAt: ago(3600),
      updatedAt: ago(15),
      endedAt: null,
    },
    {
      id: "srf_release_astral",
      programId: "prg_github_release",
      key: "release-astral",
      title: "oines/astral · Release",
      presentations: ["widget", "live_activity"],
      view: clone(releaseView),
      status: "active",
      version: 2,
      expiresAt: null,
      createdAt: ago(9000),
      updatedAt: ago(30),
      endedAt: null,
    },
    {
      id: "srf_release_prev",
      programId: "prg_github_release",
      key: "release-astral-v1-3",
      title: "oines/astral · v1.3.0",
      presentations: ["widget"],
      view: clone(endedView),
      status: "ended",
      version: 1,
      expiresAt: null,
      createdAt: ago(86400),
      updatedAt: ago(8400),
      endedAt: ago(8400),
    },
  ];
}

function createDevices(): Device[] {
  return [
    {
      id: "dev_iphone_17_pro",
      name: "iPhone 17 Pro",
      platform: "ios",
      model: "iPhone 17 Pro",
      osVersion: "26.3",
      capabilities: { widgets: true, liveActivities: true, dynamicIsland: true, lockScreen: true, menuBar: false },
      online: true,
      lastSeenAt: ago(8),
      createdAt: ago(86400 * 2),
      revokedAt: null,
      push: { app: true, widget: true, liveActivityStart: true, updatedAt: ago(120) },
    },
    {
      id: "dev_mac",
      name: "Mac",
      platform: "macos",
      model: "Mac",
      osVersion: "26.2",
      capabilities: { widgets: true, liveActivities: false, dynamicIsland: false, lockScreen: false, menuBar: true },
      online: true,
      lastSeenAt: ago(25),
      createdAt: ago(86400 * 5),
      revokedAt: null,
      push: { app: false, widget: false, liveActivityStart: false, updatedAt: null },
    },
    {
      id: "dev_ipad_pro",
      name: "iPad Pro",
      platform: "ipados",
      model: "iPad Pro 13-inch",
      osVersion: "26.3",
      capabilities: { widgets: true, liveActivities: true, dynamicIsland: false, lockScreen: true, menuBar: false },
      online: false,
      lastSeenAt: ago(3600),
      createdAt: ago(86400 * 7),
      revokedAt: null,
      push: { app: true, widget: false, liveActivityStart: false, updatedAt: ago(3600) },
    },
  ];
}

function createTokens(): TokenMeta[] {
  return [
    { id: "tok_admin", name: "Admin", kind: "admin", createdAt: ago(86400 * 10), revokedAt: null },
    { id: "tok_workbuddy", name: "WorkBuddy", kind: "agent", createdAt: ago(86400 * 2), revokedAt: null },
    { id: "tok_astral", name: "Astral Agent", kind: "agent", createdAt: ago(86400 * 5), revokedAt: null },
  ];
}

function createSecrets(): SecretMeta[] {
  return [
    { name: "GITHUB_TOKEN", updatedAt: ago(7200) },
    { name: "ICS_SUBSCRIPTION_URL", updatedAt: ago(86400) },
  ];
}

function createSettings(): Settings {
  return {
    version: "1.0.0",
    serverTime: nowIso(),
    publicUrl: origin,
    apns: { configured: true, environment: "sandbox", topic: "com.orbipin.app" },
    limits: {
      programTimeoutMs: 8000,
      memoryLimitBytes: 33554432,
      liveActivityMaxBytes: 4096,
      maxViewBytes: 32768,
    },
  };
}

function event(
  id: string,
  type: string,
  level: OrbEvent["level"],
  createdAt: string,
  message: string,
  extra: Partial<Pick<OrbEvent, "programId" | "surfaceId" | "deviceId" | "data">> = {},
): OrbEvent {
  return {
    id,
    type,
    level,
    programId: extra.programId ?? null,
    surfaceId: extra.surfaceId ?? null,
    deviceId: extra.deviceId ?? null,
    message,
    data: extra.data ?? {},
    createdAt,
  };
}

function createEvents(): OrbEvent[] {
  return [
    event("evt_01", "program.run", "info", ago(12), "按间隔触发器执行，课表无变化", { programId: "prg_campus_schedule" }),
    event("evt_02", "surface.updated", "info", ago(15), "surface.updated · 人工智能技术基础", {
      programId: "prg_campus_schedule",
      surfaceId: "srf_campus_next",
      data: { version: 3 },
    }),
    event("evt_03", "delivery", "info", ago(18), "APNs 推送投递成功 · liveactivity update", {
      surfaceId: "srf_campus_next",
      deviceId: "dev_iphone_17_pro",
    }),
    event("evt_04", "action.received", "info", ago(420), "mark-arrived · 我到了", {
      programId: "prg_campus_schedule",
      surfaceId: "srf_campus_next",
      data: { actionId: "mark-arrived" },
    }),
    event("evt_05", "surface.updated", "info", ago(560), "教室变更 A302 → B205，保留原教室提示", {
      programId: "prg_campus_schedule",
      surfaceId: "srf_campus_next",
    }),
    event("evt_06", "live_activity.started", "info", ago(600), "已为「人工智能技术基础」启动实时活动", {
      programId: "prg_campus_schedule",
      surfaceId: "srf_campus_next",
    }),
    event("evt_07", "program.log", "info", ago(1800), "config updated · 3 courses", {
      programId: "prg_campus_schedule",
    }),
    event("evt_08", "job.skipped", "info", ago(3600), "过期任务已跳过", { programId: "prg_campus_schedule" }),
    event("evt_09", "surface.updated", "warn", ago(8880), "发布失败：test · pnpm test", {
      programId: "prg_github_release",
      surfaceId: "srf_release_astral",
    }),
    event("evt_10", "action.received", "info", ago(8700), "retry-failed · 重试失败任务", {
      programId: "prg_github_release",
      surfaceId: "srf_release_astral",
      data: { actionId: "retry-failed" },
    }),
    event("evt_11", "live_activity.started", "info", ago(9000), "Release Workflow 开始发布，启动实时活动", {
      programId: "prg_github_release",
      surfaceId: "srf_release_astral",
    }),
    event("evt_12", "live_activity.ended", "info", ago(8400), "发布成功 v1.3.0，实时活动结束", {
      programId: "prg_github_release",
      surfaceId: "srf_release_prev",
    }),
    event("evt_13", "surface.ended", "info", ago(8400), "卡片已归档", {
      programId: "prg_github_release",
      surfaceId: "srf_release_prev",
    }),
    event("evt_14", "program.failed", "warn", ago(10000), "GitHub API 限流，稍后重试", {
      programId: "prg_github_release",
    }),
    event("evt_15", "surface.published", "info", ago(10200), "发布卡片「人工智能技术基础」", {
      programId: "prg_campus_schedule",
      surfaceId: "srf_campus_next",
    }),
    event("evt_16", "device.paired", "info", ago(172800), "iPhone 17 Pro 已配对", { deviceId: "dev_iphone_17_pro" }),
    event("evt_17", "device.token_updated", "info", ago(86400 * 2), "更新设备推送 Token", { deviceId: "dev_iphone_17_pro" }),
  ];
}

const store = {
  programs: createPrograms(),
  surfaces: createSurfaces(),
  devices: createDevices(),
  tokens: createTokens(),
  secrets: createSecrets(),
  events: createEvents(),
};

function summary(program: ProgramDetail): ProgramSummary {
  return {
    id: program.id,
    name: program.name,
    enabled: program.enabled,
    latestVersion: program.latestVersion,
    permissions: clone(program.permissions),
    triggers: clone(program.triggers),
    createdAt: program.createdAt,
    updatedAt: program.updatedAt,
  };
}

function fail(message: string, code: string, status: number): never {
  const err = new Error(message) as Error & { code: string; status: number };
  err.code = code;
  err.status = status;
  throw err;
}

let eventCounter = 100;
function addMockEvent(input: {
  type: string;
  level?: OrbEvent["level"];
  programId?: string | null;
  surfaceId?: string | null;
  deviceId?: string | null;
  message: string;
  data?: Record<string, unknown>;
}): OrbEvent {
  eventCounter += 1;
  const ev: OrbEvent = {
    id: `evt_live_${eventCounter}`,
    type: input.type,
    level: input.level ?? "info",
    programId: input.programId ?? null,
    surfaceId: input.surfaceId ?? null,
    deviceId: input.deviceId ?? null,
    message: input.message,
    data: input.data ?? {},
    createdAt: nowIso(),
  };
  store.events.unshift(ev);
  store.events = store.events.slice(0, 240);
  emit({ type: "event", event: clone(ev) });
  return ev;
}

type DemoListener = (msg: WsMessage) => void;
const demoListeners = new Set<DemoListener>();

function emit(msg: WsMessage) {
  demoListeners.forEach((listener) => listener(msg));
}

let demoTimer: number | undefined;
let heartbeat = 0;

export function subscribeDemoRealtime(listener: DemoListener): () => void {
  demoListeners.add(listener);
  if (demoListeners.size === 1 && typeof window !== "undefined") {
    demoTimer = window.setInterval(() => {
      heartbeat += 1;
      const messages = [
        "按间隔触发器执行，课表无变化",
        "按间隔触发器执行，已同步课程数据",
        "桌面小组件 Timeline 刷新完成",
      ];
      addMockEvent({
        type: "program.run",
        level: "info",
        programId: "prg_campus_schedule",
        message: messages[heartbeat % messages.length],
      });
      store.surfaces = store.surfaces.map((sf) =>
        sf.id === "srf_campus_next" ? { ...sf, updatedAt: nowIso() } : sf,
      );
    }, 14000);
  }
  return () => {
    demoListeners.delete(listener);
    if (demoListeners.size === 0 && demoTimer !== undefined) {
      window.clearInterval(demoTimer);
      demoTimer = undefined;
    }
  };
}

interface MockRequestOptions {
  method?: string;
  body?: unknown;
}

export async function mockApi<T>(path: string, options: MockRequestOptions = {}): Promise<T> {
  const method = (options.method ?? "GET").toUpperCase();
  const url = new URL(path, "https://demo.local");
  const seg = url.pathname.split("/").filter(Boolean);
  const resource = seg[2] ?? "";
  const id = seg[3] ? decodeURIComponent(seg[3]) : "";
  const body = (options.body ?? {}) as Record<string, unknown>;

  if (resource === "settings" && method === "GET") {
    return { ...createSettings(), serverTime: nowIso() } as T;
  }

  if (resource === "programs") {
    if (method === "GET" && !id) {
      return { programs: store.programs.map(summary) } as T;
    }
    if (method === "GET" && id) {
      const program = store.programs.find((p) => p.id === id);
      if (!program) fail("Program not found", "program_not_found", 404);
      return clone(program) as T;
    }
    if (method === "PUT" && id) {
      const program = store.programs.find((p) => p.id === id);
      if (!program) fail("Program not found", "program_not_found", 404);
      const permissions = (body.permissions as Permissions | undefined) ?? program.permissions;
      const triggers = Array.isArray(body.triggers)
        ? (body.triggers as Trigger[]).map((trigger, index) => ({
            id: `trg_${id}_${Date.now()}_${index}`,
            kind: String(trigger.kind ?? "interval"),
            config: (trigger.config as Record<string, unknown> | undefined) ?? {},
            enabled: true,
          }))
        : program.triggers;
      const source = typeof body.source === "string" ? body.source : program.source;
      program.latestVersion += 1;
      program.updatedAt = nowIso();
      program.source = source;
      program.permissions = permissions;
      program.triggers = triggers;
      program.versions = [
        { version: program.latestVersion, source, permissions, createdAt: program.updatedAt },
        ...program.versions,
      ];
      addMockEvent({
        type: "program.log",
        level: "info",
        programId: program.id,
        message: `配置已保存并发布 v${program.latestVersion}`,
      });
      emit({ type: "program.updated", program: clone(program) });
      return clone(program) as T;
    }
    if (method === "PATCH" && id) {
      const program = store.programs.find((p) => p.id === id);
      if (!program) fail("Program not found", "program_not_found", 404);
      if (typeof body.enabled === "boolean") program.enabled = body.enabled;
      program.updatedAt = nowIso();
      emit({ type: "program.updated", program: clone(program) });
      return clone(program) as T;
    }
    if (method === "POST" && id && seg[4] === "run") {
      const program = store.programs.find((p) => p.id === id);
      if (!program) fail("Program not found", "program_not_found", 404);
      if (!program.enabled) fail("Program is disabled", "program_disabled", 400);
      addMockEvent({ type: "program.run", level: "info", programId: program.id, message: "手动运行完成" });
      return { jobId: `job_demo_${Date.now()}` } as T;
    }
    if (method === "DELETE" && id) {
      const index = store.programs.findIndex((p) => p.id === id);
      if (index >= 0) store.programs.splice(index, 1);
      store.surfaces = store.surfaces.filter((s) => s.programId !== id);
      emit({ type: "program.deleted", programId: id });
      return undefined as T;
    }
  }

  if (resource === "surfaces") {
    if (method === "GET" && !id) {
      const status = url.searchParams.get("status");
      const limit = Number(url.searchParams.get("limit") ?? "0");
      let list = store.surfaces;
      if (status) list = list.filter((s) => s.status === status);
      if (limit > 0) list = list.slice(0, limit);
      return { surfaces: clone(list) } as T;
    }
    if (method === "POST" && id && seg[4] === "end") {
      const surface = store.surfaces.find((s) => s.id === id);
      if (!surface) fail("Surface not found", "surface_not_found", 404);
      surface.status = "ended";
      surface.endedAt = nowIso();
      surface.updatedAt = surface.endedAt;
      surface.version += 1;
      addMockEvent({
        type: "surface.ended",
        level: "info",
        programId: surface.programId,
        surfaceId: surface.id,
        message: `卡片已结束：${surface.title}`,
      });
      emit({ type: "surface.ended", surface: clone(surface) });
      return clone(surface) as T;
    }
  }

  if (resource === "events" && method === "GET") {
    const type = url.searchParams.get("type");
    const programId = url.searchParams.get("programId");
    const surfaceId = url.searchParams.get("surfaceId");
    const deviceId = url.searchParams.get("deviceId");
    const level = url.searchParams.get("level");
    const limit = Number(url.searchParams.get("limit") ?? "200");
    let list = [...store.events].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
    if (type) list = list.filter((e) => e.type === type);
    if (programId) list = list.filter((e) => e.programId === programId);
    if (surfaceId) list = list.filter((e) => e.surfaceId === surfaceId);
    if (deviceId) list = list.filter((e) => e.deviceId === deviceId);
    if (level) list = list.filter((e) => e.level === level);
    if (limit > 0) list = list.slice(0, limit);
    return { events: clone(list) } as T;
  }

  if (resource === "devices") {
    if (method === "GET" && !id) {
      return { devices: clone(store.devices) } as T;
    }
    if (method === "PATCH" && id) {
      const device = store.devices.find((d) => d.id === id);
      if (!device) fail("Device not found", "device_not_found", 404);
      const name = typeof body.name === "string" ? body.name.trim() : "";
      if (!name || name.length > 64) fail("Name must be 1..64 characters", "invalid_name", 400);
      device.name = name;
      emit({ type: "device.updated", device: clone(device) });
      return clone(device) as T;
    }
    if (method === "DELETE" && id) {
      const device = store.devices.find((d) => d.id === id);
      if (!device) fail("Device not found", "device_not_found", 404);
      device.revokedAt = nowIso();
      device.online = false;
      emit({ type: "device.updated", device: clone(device) });
      return undefined as T;
    }
  }

  if (resource === "pairing-codes" && method === "POST") {
    const code = String(Math.floor(100000 + Math.random() * 900000));
    return { code, expiresAt: new Date(Date.now() + 10 * 60 * 1000).toISOString() } as T;
  }

  if (resource === "tokens") {
    if (method === "GET") return { tokens: clone(store.tokens) } as T;
    if (method === "POST") {
      const name = typeof body.name === "string" ? body.name.trim() : "";
      if (!name) fail("Name is required", "invalid_name", 400);
      const idNew = `tok_${Date.now()}`;
      const tokenMeta: TokenMeta = { id: idNew, name, kind: "agent", createdAt: nowIso(), revokedAt: null };
      store.tokens.push(tokenMeta);
      return { id: idNew, token: `op_agt_demo_${Math.random().toString(36).slice(2, 14)}` } as T;
    }
    if (method === "DELETE" && id) {
      const token = store.tokens.find((t) => t.id === id);
      if (token) token.revokedAt = nowIso();
      return undefined as T;
    }
  }

  if (resource === "secrets") {
    if (method === "GET") return { secrets: clone(store.secrets) } as T;
    if (method === "PUT" && id) {
      const existing = store.secrets.find((s) => s.name === id);
      if (existing) existing.updatedAt = nowIso();
      else store.secrets.push({ name: id, updatedAt: nowIso() });
      return { name: id, updatedAt: nowIso() } as T;
    }
    if (method === "DELETE" && id) {
      store.secrets = store.secrets.filter((s) => s.name !== id);
      return undefined as T;
    }
  }

  fail(`Demo mode has no mock for ${method} ${url.pathname}`, "not_found", 404);
}
