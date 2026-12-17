import { useEffect, useMemo, useState } from "react";
import type { CSSProperties, ReactNode } from "react";
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  ArrowUpRight,
  Battery,
  Bell,
  Calendar,
  Check,
  ChevronRight,
  Circle,
  Clock,
  Cloud,
  Download,
  FileText,
  Flag,
  Folder,
  GitBranch,
  Globe,
  GraduationCap,
  Heart,
  House,
  Image as ImageIcon,
  Info,
  KeyRound,
  Link2,
  Lock,
  MapPin,
  Minus,
  Monitor,
  Moon,
  Music,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Rocket,
  Server,
  Settings,
  Shield,
  ShoppingCart,
  Square,
  Star,
  Sun,
  Terminal,
  Thermometer,
  Trash2,
  Upload,
  User,
  Wifi,
  X,
  Zap,
} from "lucide-react";
import type {
  ColorToken,
  FontDesign,
  ResolvedNode,
  VariantKey,
  ViewDocument,
  ViewCapabilities,
  Weight,
} from "@/lib/view";
import {
  capabilitiesFor,
  extractInline,
  expandedRegions,
  resolveView,
  variantNode,
} from "@/lib/view";
import { lang, t } from "@/lib/i18n";
import { cn } from "@/lib/utils";

// MARK: - Palette & typography

const textColor: Record<string, string> = {
  text: "var(--pv-text)",
  muted: "var(--pv-muted)",
  brand: "var(--pv-brand-text)",
  accent: "var(--pv-accent-text)",
  success: "var(--pv-success-text)",
  warning: "var(--pv-warning-text)",
  danger: "var(--pv-danger-text)",
};

const fillColor: Record<string, string> = {
  text: "var(--pv-text)",
  muted: "var(--pv-muted)",
  brand: "var(--pv-brand)",
  accent: "var(--pv-accent)",
  success: "var(--pv-success)",
  warning: "var(--pv-warning)",
  danger: "var(--pv-danger)",
};

const weightMap: Record<string, number> = {
  regular: 400,
  medium: 500,
  semibold: 600,
  bold: 700,
};

interface FontSpec {
  size: number;
  line: string;
  weight: number;
  family?: "mono";
}

const fontStyles: Record<string, FontSpec> = {
  largeTitle: { size: 24, line: "28px", weight: 600 },
  title: { size: 19, line: "24px", weight: 600 },
  headline: { size: 15, line: "20px", weight: 600 },
  subheadline: { size: 14, line: "19px", weight: 500 },
  body: { size: 14, line: "20px", weight: 400 },
  callout: { size: 13, line: "18px", weight: 400 },
  footnote: { size: 11, line: "15px", weight: 400 },
  caption: { size: 11, line: "14px", weight: 500 },
  code: { size: 12, line: "18px", weight: 400, family: "mono" },
};

function fontStyle(
  style?: string,
  weight?: Weight,
  design?: FontDesign,
): CSSProperties {
  const key = style && fontStyles[style] ? style : "body";
  const spec = fontStyles[key];
  const fontWeight = weight && weightMap[weight] ? weightMap[weight] : spec.weight;
  let fontFamily: string | undefined;
  if (design === "rounded") {
    fontFamily = 'ui-rounded, "SF Pro Rounded", "Hiragino Maru Gothic ProN", system-ui, sans-serif';
  } else if (design === "serif") {
    fontFamily = 'ui-serif, "New York", "Songti SC", Georgia, serif';
  } else if (design === "monospaced" || key === "code") {
    fontFamily = "var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace)";
  }
  return {
    fontSize: spec.size,
    lineHeight: spec.line,
    fontWeight,
    fontFamily,
  };
}

const RADIUS: Record<string, number> = {
  none: 0,
  small: 8,
  medium: 12,
  large: 20,
  full: 999,
};

// MARK: - Symbols

function symbolIcon(name: string) {
  const n = name.toLowerCase();
  if (n.includes("graduationcap")) return GraduationCap;
  if (n.includes("checkmark")) return Check;
  if (n.includes("bell")) return Bell;
  if (n.includes("calendar")) return Calendar;
  if (n.includes("clock")) return Clock;
  if (n.includes("key")) return KeyRound;
  if (n.includes("doc") || n.includes("text")) return FileText;
  if (n.includes("terminal")) return Terminal;
  if (n.includes("folder")) return Folder;
  if (n.includes("globe") || n.includes("network")) return Globe;
  if (n.includes("house") || n.includes("home")) return House;
  if (n.includes("heart")) return Heart;
  if (n.includes("wifi")) return Wifi;
  if (n.includes("bolt") || n.includes("zap")) return Zap;
  if (n.includes("play")) return Play;
  if (n.includes("pause")) return Pause;
  if (n.includes("stop")) return Square;
  if (n.includes("xmark")) return X;
  if (n.includes("plus")) return Plus;
  if (n.includes("minus")) return Minus;
  if (n.includes("exclamation") || n.includes("warning")) return AlertTriangle;
  if (n.includes("info")) return Info;
  if (n.includes("person")) return User;
  if (n.includes("gear")) return Settings;
  if (n.includes("cart")) return ShoppingCart;
  if (n.includes("link")) return Link2;
  if (n.includes("cloud")) return Cloud;
  if (n.includes("arrow.down")) return Download;
  if (n.includes("arrow.up.right") || n.includes("arrow.up.forward")) return ArrowUpRight;
  if (n.includes("arrow.up")) return Upload;
  if (n.includes("arrow.down")) return ArrowDown;
  if (n.includes("arrow.right") || n.includes("chevron.right")) return ChevronRight;
  if (n.includes("desktop") || n.includes("computer")) return Monitor;
  if (n.includes("paperplane") || n.includes("rocket")) return Rocket;
  if (n.includes("arrow.clockwise") || n.includes("arrow.triangle")) return RefreshCw;
  if (n.includes("branch")) return GitBranch;
  if (n.includes("mappin") || n.includes("location") || n.includes("pin")) return MapPin;
  if (n.includes("photo") || n.includes("image")) return ImageIcon;
  if (n.includes("moon")) return Moon;
  if (n.includes("sun")) return Sun;
  if (n.includes("thermometer")) return Thermometer;
  if (n.includes("battery")) return Battery;
  if (n.includes("server")) return Server;
  if (n.includes("lock")) return Lock;
  if (n.includes("shield")) return Shield;
  if (n.includes("trash")) return Trash2;
  if (n.includes("star")) return Star;
  if (n.includes("flag")) return Flag;
  if (n.includes("music")) return Music;
  if (n.includes("arrow.down.circle")) return Download;
  if (n.includes("arrow.up.circle")) return ArrowUp;
  return Circle;
}

function strokeWidthFor(weight?: Weight): number {
  switch (weight) {
    case "bold":
      return 2.5;
    case "semibold":
      return 2.2;
    case "medium":
      return 2;
    default:
      return 1.8;
  }
}

function SymbolGlyph({ name, size = 16, weight }: { name: string; size?: number; weight?: Weight }) {
  const Icon = symbolIcon(name);
  return <Icon size={size} strokeWidth={strokeWidthFor(weight)} aria-hidden />;
}

// MARK: - Layout box helpers

type Axis = "row" | "column" | "grid" | null;

interface NodeBoxOptions {
  parentAxis?: Axis;
  isRoot?: boolean;
}

function nodeBox(node: ResolvedNode, opts: NodeBoxOptions): CSSProperties {
  const s: CSSProperties = { boxSizing: "border-box", minWidth: 0 };
  if (node.padding) s.padding = node.padding;
  const f = node.frame;
  if (f) {
    if (f.width === "fill") {
      if (opts.parentAxis === "row" && !opts.isRoot) {
        s.flex = "1 1 0%";
        s.width = 0;
      } else {
        s.width = "100%";
      }
      if (f.minWidth !== undefined) s.minWidth = f.minWidth;
      if (f.maxWidth !== undefined) s.maxWidth = f.maxWidth;
    } else if (typeof f.width === "number") {
      s.width = f.width;
      s.flexShrink = 0;
    } else {
      if (f.minWidth !== undefined) s.minWidth = f.minWidth;
      if (f.maxWidth !== undefined) s.maxWidth = f.maxWidth;
    }
    if (f.height === "fill") {
      s.height = "100%";
      if (opts.parentAxis === "column" || opts.isRoot) {
        s.flexGrow = 1;
        s.minHeight = 0;
      }
      if (f.minHeight !== undefined) s.minHeight = f.minHeight;
      if (f.maxHeight !== undefined) s.maxHeight = f.maxHeight;
    } else if (typeof f.height === "number") {
      s.height = f.height;
      s.flexShrink = 0;
    } else {
      if (f.minHeight !== undefined) s.minHeight = f.minHeight;
      if (f.maxHeight !== undefined) s.maxHeight = f.maxHeight;
    }
  }
  return s;
}

function applyRootLayout(node: ResolvedNode, style: CSSProperties, isRoot?: boolean): CSSProperties {
  if (!isRoot) return style;
  if (node.type === "vstack") {
    style.width = style.width ?? "100%";
    style.flex = style.flex ?? "1 1 auto";
    style.minHeight = 0;
  } else if (node.type === "hstack" || node.type === "grid") {
    style.width = style.width ?? "100%";
  } else if (node.type === "zstack") {
    style.width = style.width ?? "100%";
    style.flex = style.flex ?? "1 1 auto";
    style.minHeight = 0;
  }
  return style;
}

function stretchInColumn(node: ResolvedNode, parentAxis: Axis | undefined, style: CSSProperties) {
  if (parentAxis === "column" && !style.width) {
    if (node.type === "hstack" || node.type === "vstack" || node.type === "grid" || node.type === "divider") {
      style.width = "100%";
    }
  }
}

const hAlignMap: Record<string, CSSProperties["alignItems"]> = {
  top: "flex-start",
  center: "center",
  bottom: "flex-end",
};

const vAlignMap: Record<string, CSSProperties["alignItems"]> = {
  leading: "flex-start",
  center: "center",
  trailing: "flex-end",
};

const zPlaceMap: Record<string, { justify: CSSProperties["justifyContent"]; align: CSSProperties["alignItems"] }> = {
  topLeading: { justify: "flex-start", align: "flex-start" },
  top: { justify: "center", align: "flex-start" },
  topTrailing: { justify: "flex-end", align: "flex-start" },
  leading: { justify: "flex-start", align: "center" },
  center: { justify: "center", align: "center" },
  trailing: { justify: "flex-end", align: "center" },
  bottomLeading: { justify: "flex-start", align: "flex-end" },
  bottom: { justify: "center", align: "flex-end" },
  bottomTrailing: { justify: "flex-end", align: "flex-end" },
};

const justifyMap: Record<string, CSSProperties["justifyContent"]> = {
  leading: "flex-start",
  center: "center",
  trailing: "flex-end",
};

// MARK: - Content primitives

function TextView({ node, env, opts }: { node: ResolvedNode; env: Env; opts: NodeBoxOptions }) {
  const caps = env.caps;
  const fs = fontStyle(node.style, node.weight, node.design);
  const align = node.align === "center" ? "center" : node.align === "trailing" ? "right" : "left";
  const maxLines = node.maxLines ?? (caps.singleLine ? 1 : undefined);
  const style: CSSProperties = {
    ...nodeBox(node, opts),
    ...fs,
    color: textColor[node.color ?? "text"],
    textAlign: align,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    wordBreak: "break-word",
  };
  if (maxLines) {
    style.display = "-webkit-box";
    style.WebkitLineClamp = maxLines;
    style.WebkitBoxOrient = "vertical";
    style.overflow = "hidden";
  }
  return <div style={style}>{node.text}</div>;
}

function SymbolView({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const px = node.size === "large" ? 22 : node.size === "small" ? 13 : 17;
  const style: CSSProperties = {
    ...nodeBox(node, opts),
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
    color: textColor[node.color ?? "text"],
    flexShrink: 0,
  };
  return (
    <span style={style} aria-hidden>
      <SymbolGlyph name={node.name ?? ""} size={px} weight={node.weight} />
    </span>
  );
}

function ImageNode({ node, env, opts }: { node: ResolvedNode; env: Env; opts: NodeBoxOptions }) {
  const [failed, setFailed] = useState(false);
  const radius = RADIUS[node.cornerRadius ?? "none"] ?? 0;
  const showImage = node.source?.kind === "url" && env.caps.remoteImages && !failed;
  const base = nodeBox(node, opts);
  const style: CSSProperties = {
    ...base,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    overflow: "hidden",
    borderRadius: radius,
    background: showImage ? "transparent" : "var(--pv-surface-muted)",
    flexShrink: base.flexShrink ?? 0,
  };
  return (
    <div style={style} role="img" aria-label={node.alt ?? ""}>
      {showImage ? (
        <img
          src={(node.source as { kind: "url"; url: string }).url}
          alt={node.alt ?? ""}
          draggable={false}
          onError={() => setFailed(true)}
          style={{
            width: "100%",
            height: "100%",
            objectFit: node.fit === "fill" ? "cover" : "contain",
            display: "block",
          }}
        />
      ) : (
        <ImageIcon size={18} style={{ color: "var(--pv-muted)" }} aria-hidden />
      )}
    </div>
  );
}

function ShapeView({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const kind = node.kind ?? "rectangle";
  let radius = 0;
  if (kind === "circle") radius = 9999;
  else if (kind === "capsule") radius = 9999;
  else if (kind === "roundedRectangle") radius = RADIUS[node.cornerRadius ?? "medium"] ?? 12;
  const base = nodeBox(node, opts);
  const style: CSSProperties = {
    ...base,
    background: fillColor[node.color ?? "muted"],
    opacity: node.opacity ?? 1,
    borderRadius: radius,
    flexShrink: base.flexShrink ?? 0,
  };
  return <div style={style} aria-hidden />;
}

function BadgeView({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const tone = node.tone ?? "neutral";
  const toneStyle: Record<string, CSSProperties> = {
    neutral: { background: "var(--pv-neutral-soft)", color: "var(--pv-text)" },
    brand: { background: "var(--pv-brand-soft)", color: "var(--pv-brand-text)" },
    success: {
      background: "color-mix(in srgb, var(--pv-success) 16%, transparent)",
      color: "var(--pv-success-text)",
    },
    warning: {
      background: "color-mix(in srgb, var(--pv-warning) 18%, transparent)",
      color: "var(--pv-warning-text)",
    },
    danger: {
      background: "color-mix(in srgb, var(--pv-danger) 16%, transparent)",
      color: "var(--pv-danger-text)",
    },
  };
  const base = nodeBox(node, opts);
  return (
    <div
      style={{
        ...base,
        display: "inline-flex",
        alignItems: "center",
        width: base.width ?? "fit-content",
        flexShrink: base.flexShrink ?? 0,
        minWidth: 0,
      }}
    >
      <span
        style={{
          display: "inline-flex",
          alignItems: "center",
          borderRadius: 999,
          padding: "2px 8px",
          fontSize: 11,
          lineHeight: "16px",
          fontWeight: 500,
          whiteSpace: "nowrap",
          overflow: "hidden",
          textOverflow: "ellipsis",
          maxWidth: "100%",
          ...(toneStyle[tone] ?? toneStyle.neutral),
        }}
      >
        {node.text}
      </span>
    </div>
  );
}

// MARK: - Data primitives

function pad2(n: number) {
  return String(n).padStart(2, "0");
}

function formatDuration(totalSeconds: number, showHours: boolean): string {
  const seconds = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (showHours) return `${h}:${pad2(m)}:${pad2(s)}`;
  return `${pad2(m)}:${pad2(s)}`;
}

function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(id);
  }, [intervalMs]);
  return now;
}

function TimerNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const now = useNow(500);
  const target = node.target ? Date.parse(node.target) : NaN;
  let label = "--:--";
  if (!Number.isNaN(target)) {
    const direction = node.direction ?? "down";
    if (direction === "down") {
      const remainingMs = Math.max(0, target - now);
      label = formatDuration(Math.ceil(remainingMs / 1000), remainingMs >= 3_600_000);
    } else {
      label = formatDuration(Math.floor(Math.max(0, now - target) / 1000), true);
    }
  }
  const style: CSSProperties = {
    ...nodeBox(node, opts),
    ...fontStyle(node.style, node.weight, node.design),
    color: textColor[node.color ?? "text"],
    fontVariantNumeric: "tabular-nums",
    whiteSpace: "nowrap",
  };
  return <div style={style}>{label}</div>;
}

function relativeParts(diffMs: number) {
  const abs = Math.abs(diffMs);
  if (abs < 60_000) return { value: Math.round(diffMs / 1000), unit: "second" as const };
  if (abs < 3_600_000) return { value: Math.round(diffMs / 60_000), unit: "minute" as const };
  if (abs < 86_400_000) return { value: Math.round(diffMs / 3_600_000), unit: "hour" as const };
  return { value: Math.round(diffMs / 86_400_000), unit: "day" as const };
}

function offsetUnitLabel(unit: "second" | "minute" | "hour" | "day"): string {
  if (lang === "zh") {
    if (unit === "second") return "秒";
    if (unit === "minute") return "分";
    if (unit === "hour") return "时";
    return "天";
  }
  if (unit === "second") return "sec";
  if (unit === "minute") return "min";
  if (unit === "hour") return "hr";
  return "day";
}

function formatDate(node: ResolvedNode, now: number): string {
  const ms = node.date ? Date.parse(node.date) : NaN;
  if (Number.isNaN(ms)) return "—";
  switch (node.format ?? "time") {
    case "time":
      return new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" }).format(ms);
    case "date":
      return new Intl.DateTimeFormat(undefined, { year: "numeric", month: "short", day: "numeric" }).format(ms);
    case "offset": {
      const diff = ms - now;
      const parts = relativeParts(diff);
      const sign = diff >= 0 ? "-" : "+";
      return `${sign}${Math.abs(parts.value)} ${offsetUnitLabel(parts.unit)}`;
    }
    case "relative": {
      const parts = relativeParts(ms - now);
      return new Intl.RelativeTimeFormat(undefined, { numeric: "auto" }).format(parts.value, parts.unit);
    }
  }
}

function DateNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const live = (node.format ?? "time") === "relative" || node.format === "offset";
  const now = useNow(live ? 1000 : 60_000);
  const style: CSSProperties = {
    ...nodeBox(node, opts),
    ...fontStyle(node.style, node.weight, node.design),
    color: textColor[node.color ?? "text"],
    whiteSpace: "nowrap",
  };
  return (
    <div style={style}>
      <time dateTime={node.date}>{formatDate(node, now)}</time>
    </div>
  );
}

function ProgressTrack({ value, color }: { value: number; color: ColorToken }) {
  const pct = Math.max(0, Math.min(1, value)) * 100;
  return (
    <div
      style={{
        height: 6,
        width: "100%",
        overflow: "hidden",
        borderRadius: 999,
        background: "var(--pv-surface-muted)",
      }}
    >
      <div style={{ height: "100%", width: `${pct}%`, borderRadius: 999, background: fillColor[color] }} />
    </div>
  );
}

function ProgressNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const base = nodeBox(node, opts);
  const inRow = opts.parentAxis === "row";
  const style: CSSProperties = {
    ...base,
    width: base.width ?? (inRow ? undefined : "100%"),
    flex: base.flex ?? (inRow ? "1 1 0%" : undefined),
    minWidth: base.minWidth ?? (inRow ? 40 : 0),
    display: "flex",
    alignItems: "center",
  };
  return (
    <div
      style={style}
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(Math.max(0, Math.min(1, node.value ?? 0)) * 100)}
    >
      <ProgressTrack value={node.value ?? 0} color={node.color ?? "brand"} />
    </div>
  );
}

function GaugeNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const value = Math.max(0, Math.min(1, node.value ?? 0));
  const color = node.color ?? "brand";
  const base = nodeBox(node, opts);
  if ((node.style ?? "circular") === "linear") {
    const style: CSSProperties = {
      ...base,
      width: base.width ?? (opts.parentAxis === "row" ? undefined : "100%"),
      flex: base.flex ?? (opts.parentAxis === "row" ? "1 1 0%" : undefined),
      minWidth: base.minWidth ?? 40,
      display: "flex",
      alignItems: "center",
    };
    return (
      <div style={style} role="img" aria-label={`${Math.round(value * 100)}%`}>
        <ProgressTrack value={value} color={color} />
      </div>
    );
  }
  const side = typeof node.frame?.height === "number" ? node.frame.height : 44;
  const style: CSSProperties = {
    ...base,
    width: base.width ?? side,
    height: base.height ?? side,
    flexShrink: base.flexShrink ?? 0,
    position: "relative",
    display: "inline-flex",
    alignItems: "center",
    justifyContent: "center",
  };
  const r = 17;
  const c = 2 * Math.PI * r;
  return (
    <div style={style} role="img" aria-label={`${Math.round(value * 100)}%`}>
      <svg viewBox="0 0 44 44" style={{ width: "100%", height: "100%", transform: "rotate(-90deg)" }}>
        <circle cx="22" cy="22" r={r} fill="none" stroke="var(--pv-surface-muted)" strokeWidth="4" />
        <circle
          cx="22"
          cy="22"
          r={r}
          fill="none"
          stroke={fillColor[color]}
          strokeWidth="4"
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={c * (1 - value)}
        />
      </svg>
      <span
        style={{
          position: "absolute",
          fontSize: 11,
          fontWeight: 500,
          fontVariantNumeric: "tabular-nums",
          color: "var(--pv-text)",
        }}
      >
        {Math.round(value * 100)}
      </span>
    </div>
  );
}

function SparklineNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const values = node.values && node.values.length > 0 ? node.values : [0];
  const min = Math.min(...values);
  const max = Math.max(...values);
  const span = max - min;
  const norm = (v: number) => (span === 0 ? 0.5 : (v - min) / span);
  const color = fillColor[node.color ?? "brand"];
  const base = nodeBox(node, opts);
  const height = base.height ?? 24;
  const style: CSSProperties = {
    ...base,
    height,
    width: base.width ?? (opts.parentAxis === "row" ? undefined : "100%"),
    flex: base.flex ?? (opts.parentAxis === "row" ? "1 1 0%" : undefined),
    minWidth: base.minWidth ?? 32,
    display: "flex",
    alignItems: "stretch",
  };
  const single = values.length === 1;
  return (
    <div style={style} aria-hidden>
      <svg
        viewBox="0 0 100 30"
        preserveAspectRatio="none"
        style={{ width: "100%", height: "100%", overflow: "visible", display: "block" }}
      >
        {(node.style ?? "line") === "line" ? (
          single ? (
            <line
              x1="0"
              y1="15"
              x2="100"
              y2="15"
              stroke={color}
              strokeWidth="2"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
            />
          ) : (
            <polyline
              fill="none"
              stroke={color}
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
              points={values
                .map((v, i) => `${(i / (values.length - 1)) * 100},${26 - norm(v) * 22}`)
                .join(" ")}
            />
          )
        ) : (
          values.map((v, i) => {
            const slot = 100 / values.length;
            const w = Math.max(2, slot * 0.6);
            const h = Math.max(2, norm(v) * 24);
            const x = i * slot + (slot - w) / 2;
            return <rect key={i} x={x} y={28 - h} width={w} height={h} rx="1" fill={color} />;
          })
        )}
      </svg>
    </div>
  );
}

// MARK: - Interactive primitives

function SymbolMini({ name, weight }: { name: string; weight?: Weight }) {
  return <SymbolGlyph name={name} size={12} weight={weight} />;
}

function ButtonNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const styleKey = node.style ?? "secondary";
  const baseStyle: CSSProperties = {
    fontSize: 12,
    lineHeight: "18px",
    fontWeight: 500,
    borderRadius: 8,
    padding: "5px 10px",
    display: "inline-flex",
    alignItems: "center",
    gap: 4,
    whiteSpace: "nowrap",
  };
  const variants: Record<string, CSSProperties> = {
    primary: { ...baseStyle, background: "var(--pv-brand)", color: "var(--pv-brand-on)" },
    secondary: {
      ...baseStyle,
      background: "var(--pv-surface-muted)",
      color: "var(--pv-text)",
      border: "1px solid var(--pv-border)",
    },
    plain: { ...baseStyle, background: "transparent", color: "var(--pv-brand-text)", padding: "4px 4px" },
  };
  const base = nodeBox(node, opts);
  return (
    <div
      style={{
        ...base,
        display: "inline-flex",
        alignItems: "center",
        width: base.width ?? "fit-content",
        flexShrink: base.flexShrink ?? 0,
      }}
      aria-disabled={node.disabled ? true : undefined}
    >
      <span style={{ ...(variants[styleKey] ?? variants.secondary), opacity: node.disabled ? 0.45 : 1 }}>
        {node.symbol ? <SymbolMini name={node.symbol} /> : null}
        {node.label}
      </span>
    </div>
  );
}

function ToggleNode({ node, opts }: { node: ResolvedNode; opts: NodeBoxOptions }) {
  const on = Boolean(node.isOn);
  const base = nodeBox(node, opts);
  const style: CSSProperties = {
    ...base,
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: 8,
    width: base.width ?? (opts.parentAxis === "column" || opts.isRoot ? "100%" : undefined),
    minWidth: base.minWidth ?? 80,
  };
  return (
    <div style={style} aria-disabled>
      <span
        style={{
          display: "flex",
          minWidth: 0,
          alignItems: "center",
          gap: 6,
          fontSize: 13,
          lineHeight: "18px",
          fontWeight: 500,
          color: "var(--pv-text)",
        }}
      >
        {node.symbol ? (
          <span style={{ color: "var(--pv-brand-text)", display: "inline-flex" }}>
            <SymbolMini name={node.symbol} />
          </span>
        ) : null}
        <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{node.label}</span>
      </span>
      <span
        style={{
          display: "inline-flex",
          height: 18,
          width: 30,
          flexShrink: 0,
          alignItems: "center",
          borderRadius: 999,
          padding: 2,
          background: on ? "var(--pv-brand)" : "var(--pv-neutral-soft)",
        }}
      >
        <span
          style={{
            display: "block",
            width: 14,
            height: 14,
            borderRadius: 999,
            background: "#fff",
            transform: on ? "translateX(12px)" : "translateX(0)",
          }}
        />
      </span>
    </div>
  );
}

function LinkNode({ node, env, opts }: { node: ResolvedNode; env: Env; opts: NodeBoxOptions }) {
  const interactive = env.caps.links;
  const base = nodeBox(node, opts);
  return (
    <div
      style={{
        ...base,
        display: "inline-flex",
        alignItems: "center",
        width: base.width ?? "fit-content",
        flexShrink: base.flexShrink ?? 0,
      }}
    >
      <span
        style={{
          display: "inline-flex",
          alignItems: "center",
          gap: 4,
          fontSize: 12,
          lineHeight: "18px",
          fontWeight: 500,
          whiteSpace: "nowrap",
          color: interactive ? "var(--pv-brand-text)" : "var(--pv-muted)",
          textDecoration: interactive ? "underline" : "none",
          textUnderlineOffset: 2,
        }}
      >
        {node.symbol ? <SymbolMini name={node.symbol} /> : null}
        {node.label}
      </span>
    </div>
  );
}

// MARK: - Node dispatcher

interface Env {
  caps: ViewCapabilities;
}

function NodeView({
  node,
  env,
  parentAxis,
  isRoot,
}: {
  node: ResolvedNode;
  env: Env;
  parentAxis?: Axis;
  isRoot?: boolean;
}) {
  const opts: NodeBoxOptions = { parentAxis, isRoot };

  switch (node.type) {
    case "hstack": {
      const style = nodeBox(node, opts);
      stretchInColumn(node, parentAxis, style);
      applyRootLayout(node, style, isRoot);
      const gap = typeof node.gap === "number" ? node.gap : 8;
      return (
        <div
          style={{
            ...style,
            display: "flex",
            flexDirection: "row",
            gap,
            alignItems: hAlignMap[node.align ?? "center"] ?? "center",
            justifyContent: "flex-start",
            minWidth: 0,
          }}
        >
          {(node.children ?? []).map((child, idx) => (
            <NodeView key={idx} node={child} env={env} parentAxis="row" />
          ))}
        </div>
      );
    }
    case "vstack": {
      const style = nodeBox(node, opts);
      stretchInColumn(node, parentAxis, style);
      applyRootLayout(node, style, isRoot);
      const gap = typeof node.gap === "number" ? node.gap : 8;
      return (
        <div
          style={{
            ...style,
            display: "flex",
            flexDirection: "column",
            gap,
            alignItems: vAlignMap[node.align ?? "leading"] ?? "flex-start",
            minWidth: 0,
          }}
        >
          {(node.children ?? []).map((child, idx) => (
            <NodeView key={idx} node={child} env={env} parentAxis="column" />
          ))}
        </div>
      );
    }
    case "zstack": {
      const style = nodeBox(node, opts);
      stretchInColumn(node, parentAxis, style);
      applyRootLayout(node, style, isRoot);
      const align = zPlaceMap[node.align ?? "center"] ?? zPlaceMap.center;
      return (
        <div
          style={{
            ...style,
            display: "grid",
            gridTemplateColumns: "minmax(0, 1fr)",
            gridTemplateRows: "minmax(0, 1fr)",
            minWidth: 0,
          }}
        >
          {(node.children ?? []).map((child, idx) => (
            <div
              key={idx}
              style={{
                gridArea: "1 / 1",
                display: "flex",
                justifyContent: align.justify,
                alignItems: align.align,
                minWidth: 0,
                minHeight: 0,
              }}
            >
              <NodeView node={child} env={env} parentAxis="grid" />
            </div>
          ))}
        </div>
      );
    }
    case "grid": {
      const style = nodeBox(node, opts);
      stretchInColumn(node, parentAxis, style);
      applyRootLayout(node, style, isRoot);
      const gap = typeof node.gap === "number" ? node.gap : 8;
      const columns = Math.max(1, Math.min(4, node.columns ?? 2));
      const justify = justifyMap[node.align ?? "leading"] ?? "flex-start";
      return (
        <div
          style={{
            ...style,
            display: "grid",
            gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`,
            gap,
            alignItems: "start",
            minWidth: 0,
          }}
        >
          {(node.children ?? []).map((child, idx) => (
            <div
              key={idx}
              style={{
                minWidth: 0,
                display: "flex",
                justifyContent: justify,
                width: "100%",
              }}
            >
              <NodeView node={child} env={env} parentAxis="grid" />
            </div>
          ))}
        </div>
      );
    }
    case "spacer": {
      const min = typeof node.minLength === "number" ? node.minLength : 0;
      const style: CSSProperties = {
        ...nodeBox(node, opts),
        flex: "1 1 0%",
        minWidth: Math.max(1, min),
        minHeight: Math.max(1, min),
      };
      return <div style={style} aria-hidden />;
    }
    case "divider": {
      const style = nodeBox(node, opts);
      if (parentAxis === "row") {
        style.width = style.width ?? 1;
        style.height = style.height ?? "auto";
        style.alignSelf = style.alignSelf ?? "stretch";
        style.minHeight = style.minHeight ?? 16;
        style.background = "var(--pv-border)";
      } else {
        style.width = style.width ?? "100%";
        style.height = style.height ?? 1;
        style.background = "var(--pv-border)";
      }
      return <div style={style} aria-hidden />;
    }
    case "text":
      return <TextView node={node} env={env} opts={opts} />;
    case "symbol":
      return <SymbolView node={node} opts={opts} />;
    case "image":
      return <ImageNode node={node} env={env} opts={opts} />;
    case "shape":
      return <ShapeView node={node} opts={opts} />;
    case "timer":
      return <TimerNode node={node} opts={opts} />;
    case "date":
      return <DateNode node={node} opts={opts} />;
    case "progress":
      return <ProgressNode node={node} opts={opts} />;
    case "gauge":
      return <GaugeNode node={node} opts={opts} />;
    case "sparkline":
      return <SparklineNode node={node} opts={opts} />;
    case "badge":
      return <BadgeView node={node} opts={opts} />;
    case "button":
      return <ButtonNode node={node} opts={opts} />;
    case "toggle":
      return <ToggleNode node={node} opts={opts} />;
    case "link":
      return <LinkNode node={node} env={env} opts={opts} />;
    default:
      return null;
  }
}

// MARK: - Inline summary

function InlineSummaryView({
  node,
  fallbackText,
}: {
  node: ResolvedNode;
  fallbackText: string;
}) {
  const summary = extractInline(node, fallbackText);
  return (
    <div
      style={{
        display: "inline-flex",
        width: "100%",
        height: "100%",
        alignItems: "center",
        gap: 4,
        overflow: "hidden",
        whiteSpace: "nowrap",
      }}
    >
      {summary.symbol ? (
        <span style={{ display: "inline-flex", color: "var(--pv-brand-text)", flexShrink: 0 }}>
          <SymbolGlyph name={summary.symbol} size={13} weight="semibold" />
        </span>
      ) : null}
      {summary.timer ? (
        <TimerNode
          node={{ ...summary.timer, style: summary.timer.style ?? "caption", weight: summary.timer.weight ?? "semibold" }}
          opts={{}}
        />
      ) : summary.date ? (
        <DateNode
          node={{ ...summary.date, style: summary.date.style ?? "caption", weight: summary.date.weight ?? "semibold" }}
          opts={{}}
        />
      ) : (
        <span
          style={{
            fontSize: 12,
            lineHeight: "16px",
            fontWeight: 600,
            overflow: "hidden",
            textOverflow: "ellipsis",
            color: "var(--pv-text)",
            flexShrink: 1,
          }}
        >
          {summary.text}
        </span>
      )}
    </div>
  );
}

// MARK: - Public preview

export function SurfacePreview({
  view,
  variant,
  className,
  fallbackText = "",
  hideEmpty = false,
}: {
  view: ViewDocument;
  variant: VariantKey;
  className?: string;
  fallbackText?: string;
  hideEmpty?: boolean;
}) {
  const resolved = useMemo(() => resolveView(view), [view]);
  const node = variantNode(resolved, variant);
  const caps = useMemo(() => capabilitiesFor(variant), [variant]);

  if (!node) {
    if (hideEmpty) return null;
    return (
      <div className={cn("flex h-full w-full items-center justify-center text-xs", className)} style={{ color: "var(--pv-muted)" }}>
        {t("Empty")}
      </div>
    );
  }

  const env: Env = { caps };

  if (caps.inlineSummary) {
    return (
      <div
        className={cn("surface-preview flex h-full w-full items-center", className)}
        style={{ color: "var(--pv-text)", fontFamily: "var(--font-sans)" }}
      >
        <InlineSummaryView node={node} fallbackText={fallbackText} />
      </div>
    );
  }

  return (
    <div
      className={cn("surface-preview flex h-full w-full flex-col", className)}
      style={{
        color: "var(--pv-text)",
        fontFamily: "var(--font-sans)",
        alignItems: "flex-start",
        justifyContent: "flex-start",
      }}
    >
      <NodeView node={node} env={env} parentAxis={null} isRoot />
    </div>
  );
}

/** Preview helper: combines the compact leading and trailing Dynamic Island regions. */
export function IslandCompactPreview({
  view,
  fallbackText = "",
}: {
  view: ViewDocument;
  fallbackText?: string;
}) {
  const resolved = useMemo(() => resolveView(view), [view]);
  const leading = variantNode(resolved, "islandCompactLeading");
  const trailing = variantNode(resolved, "islandCompactTrailing");
  const leadingEnv: Env = { caps: capabilitiesFor("islandCompactLeading") };
  const trailingEnv: Env = { caps: capabilitiesFor("islandCompactTrailing") };
  return (
    <div
      className="flex h-full w-full items-center justify-between gap-3 overflow-hidden"
      style={{ color: "var(--pv-text)", fontFamily: "var(--font-sans)" }}
      aria-label={fallbackText || undefined}
    >
      {leading ? <NodeView node={leading} env={leadingEnv} parentAxis={null} /> : null}
      {trailing ? <NodeView node={trailing} env={trailingEnv} parentAxis={null} /> : null}
    </div>
  );
}

/** Preview helper: renders a single expanded Dynamic Island region. */
export function IslandExpandedPreview({
  view,
  fallbackText = "",
}: {
  view: ViewDocument;
  fallbackText?: string;
}) {
  const resolved = useMemo(() => resolveView(view), [view]);
  const regions = expandedRegions(resolved);
  const regionMap = new Map(regions.map((r) => [r.position, r]));
  const leading = regionMap.get("leading");
  const trailing = regionMap.get("trailing");
  const center = regionMap.get("center");
  const bottom = regionMap.get("bottom");
  const renderRegion = (region: { variant: VariantKey; node: ResolvedNode } | undefined, key: string) => {
    if (!region) return null;
    const caps = capabilitiesFor(region.variant);
    return (
      <div key={key} className="surface-preview min-w-0" style={{ color: "var(--pv-text)", fontFamily: "var(--font-sans)" }}>
        <NodeView node={region.node} env={{ caps }} parentAxis={null} />
      </div>
    );
  };
  return (
    <div
      className="flex h-full w-full flex-col gap-2 overflow-hidden"
      aria-label={fallbackText || undefined}
    >
      {(leading || trailing) && (
        <div className="flex w-full items-start justify-between gap-2">
          {renderRegion(leading, "leading")}
          {renderRegion(trailing, "trailing")}
        </div>
      )}
      {renderRegion(center, "center")}
      {renderRegion(bottom, "bottom")}
    </div>
  );
}

export function PreviewNode({ children }: { children: ReactNode }) {
  return <>{children}</>;
}
