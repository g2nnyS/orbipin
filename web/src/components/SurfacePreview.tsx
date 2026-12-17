import { useEffect, useState } from "react";
import type { CSSProperties, ReactNode } from "react";
import {
  AlertTriangle,
  Bell,
  Calendar,
  Check,
  Circle,
  Clock,
  Cloud,
  Download,
  FileText,
  Folder,
  GitBranch,
  Globe,
  GraduationCap,
  Heart,
  House,
  Info,
  KeyRound,
  Link2,
  Minus,
  Monitor,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Rocket,
  Settings,
  ShoppingCart,
  Square,
  Terminal,
  Upload,
  User,
  Wifi,
  X,
  Zap,
} from "lucide-react";
import type { ColorToken, VariantKey, ViewDocument, ViewNode } from "@/lib/api";
import { t } from "@/lib/i18n";
import { cn } from "@/lib/utils";

const textColor: Record<ColorToken, string> = {
  text: "var(--pv-text)",
  muted: "var(--pv-muted)",
  brand: "var(--pv-brand-text)",
  accent: "var(--pv-accent-text)",
  success: "var(--pv-success-text)",
  warning: "var(--pv-warning-text)",
  danger: "var(--pv-danger-text)",
};

const fillColor: Record<ColorToken, string> = {
  text: "var(--pv-text)",
  muted: "var(--pv-muted)",
  brand: "var(--pv-brand)",
  accent: "var(--pv-accent)",
  success: "var(--pv-success)",
  warning: "var(--pv-warning)",
  danger: "var(--pv-danger)",
};

const alignToItems: Record<string, CSSProperties["alignItems"]> = {
  leading: "flex-start",
  center: "center",
  trailing: "flex-end",
};

const textSizes: Record<string, { fontSize: number; lineHeight: string; fontFamily?: string }> = {
  title: { fontSize: 16, lineHeight: "24px" },
  body: { fontSize: 14, lineHeight: "20px" },
  caption: { fontSize: 12, lineHeight: "18px" },
  code: { fontSize: 13, lineHeight: "20px", fontFamily: "var(--font-mono)" },
};

const weightMap = { regular: 400, medium: 500, semibold: 600 };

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
  if (n === "xmark" || n.includes("xmark")) return X;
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
  if (n.includes("arrow.up")) return Upload;
  if (n.includes("desktop") || n.includes("computer")) return Monitor;
  if (n.includes("paperplane") || n.includes("rocket")) return Rocket;
  if (n.includes("arrow.clockwise") || n.includes("arrow.triangle")) return RefreshCw;
  if (n.includes("branch")) return GitBranch;
  return Circle;
}

function SymbolView({ node }: { node: ViewNode }) {
  const Icon = symbolIcon(node.name ?? "");
  const px = node.size === "large" ? 20 : node.size === "small" ? 12 : 16;
  return (
    <span
      className="inline-flex shrink-0 items-center"
      style={{ color: textColor[node.color ?? "text"] }}
      aria-hidden
    >
      <Icon size={px} strokeWidth={2} />
    </span>
  );
}

function TimerView({ node }: { node: ViewNode }) {
  const target = node.target ? new Date(node.target).getTime() : NaN;
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(id);
  }, []);
  let seconds = 0;
  if (!Number.isNaN(target)) {
    seconds = Math.floor(Math.abs((node.direction === "up" ? now - target : target - now) / 1000));
  } else {
    seconds = -1;
  }
  let label = "--:--";
  if (seconds >= 0) {
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    const s = seconds % 60;
    const pad = (n: number) => String(n).padStart(2, "0");
    label = h > 0 ? `${pad(h)}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
  }
  const style = textSizes[node.style ?? "body"];
  return (
    <span
      className="tabular-nums whitespace-nowrap"
      style={{
        color: textColor[node.color ?? "text"],
        fontSize: style.fontSize,
        lineHeight: style.lineHeight,
        fontFamily: style.fontFamily,
        fontWeight: weightMap[node.weight ?? (node.style === "title" ? "medium" : "regular")],
      }}
    >
      {label}
    </span>
  );
}

function ProgressBar({ value, color }: { value: number; color: ColorToken }) {
  const pct = Math.max(0, Math.min(1, value)) * 100;
  return (
    <div
      className="h-1.5 w-full overflow-hidden rounded-full"
      style={{ background: "var(--pv-surface-muted)" }}
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(pct)}
    >
      <div className="h-full rounded-full" style={{ width: `${pct}%`, background: fillColor[color] }} />
    </div>
  );
}

function GaugeView({ node }: { node: ViewNode }) {
  const value = Math.max(0, Math.min(1, node.value ?? 0));
  const color = node.color ?? "brand";
  if ((node.style ?? "circular") === "linear") {
    return <ProgressBar value={value} color={color} />;
  }
  const r = 17;
  const c = 2 * Math.PI * r;
  return (
    <span className="relative inline-flex size-11 shrink-0 items-center justify-center">
      <svg viewBox="0 0 44 44" className="size-11 -rotate-90">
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
        className="absolute text-2xs font-medium tabular-nums"
        style={{ color: "var(--pv-text)", fontSize: 11 }}
      >
        {Math.round(value * 100)}
      </span>
    </span>
  );
}

function BadgeView({ node }: { node: ViewNode }) {
  const tone = node.tone ?? "neutral";
  const styleMap: Record<string, CSSProperties> = {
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
  return (
    <span
      className="inline-flex w-fit shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium leading-[18px] whitespace-nowrap"
      style={styleMap[tone] ?? styleMap.neutral}
    >
      {node.text}
    </span>
  );
}

function ButtonView({ node }: { node: ViewNode }) {
  const style = node.style ?? "secondary";
  const base: CSSProperties = {
    fontSize: 12,
    lineHeight: "18px",
    fontWeight: 500,
    borderRadius: 8,
    padding: "5px 10px",
  };
  const styles: Record<string, CSSProperties> = {
    primary: { ...base, background: "var(--pv-brand)", color: "var(--pv-brand-on)" },
    secondary: {
      ...base,
      background: "var(--pv-surface-muted)",
      color: "var(--pv-text)",
      border: "1px solid var(--pv-border)",
    },
    plain: { ...base, background: "transparent", color: "var(--pv-brand-text)", padding: "4px 4px" },
  };
  return (
    <span
      className="inline-flex w-fit shrink-0 items-center gap-1 whitespace-nowrap"
      style={{ ...(styles[style] ?? styles.secondary), opacity: node.disabled ? 0.5 : 1 }}
      aria-hidden
    >
      {node.symbol ? <SymbolMini name={node.symbol} /> : null}
      {node.label}
    </span>
  );
}

function SymbolMini({ name }: { name: string }) {
  const Icon = symbolIcon(name);
  return <Icon size={12} strokeWidth={2.2} aria-hidden />;
}

function ToggleView({ node }: { node: ViewNode }) {
  const on = Boolean(node.isOn);
  return (
    <span className="flex w-full items-center justify-between gap-2" aria-hidden>
      <span className="flex min-w-0 items-center gap-1.5 text-sm" style={{ color: "var(--pv-text)" }}>
        {node.symbol ? <SymbolMini name={node.symbol} /> : null}
        <span className="truncate">{node.label}</span>
      </span>
      <span
        className="inline-flex h-4 w-7 shrink-0 items-center rounded-full p-0.5"
        style={{ background: on ? "var(--pv-brand)" : "var(--pv-neutral-soft)" }}
      >
        <span
          className="block size-3 rounded-full bg-white transition-transform"
          style={{ transform: on ? "translateX(12px)" : "translateX(0)" }}
        />
      </span>
    </span>
  );
}

function LinkView({ node }: { node: ViewNode }) {
  return (
    <span
      className="inline-flex w-fit shrink-0 items-center gap-1 text-xs font-medium underline-offset-2"
      style={{ color: "var(--pv-brand-text)", textDecoration: "underline", fontSize: 12, lineHeight: "18px" }}
      aria-hidden
    >
      {node.symbol ? <SymbolMini name={node.symbol} /> : null}
      {node.label}
    </span>
  );
}

function TextView({ node }: { node: ViewNode }) {
  const style = textSizes[node.style ?? "body"];
  const align = node.align === "center" ? "center" : node.align === "trailing" ? "right" : "left";
  const color = textColor[node.color ?? "text"];
  const maxLines = node.maxLines;
  const lineClampStyle: CSSProperties = maxLines
    ? {
        display: "-webkit-box",
        WebkitLineClamp: maxLines,
        WebkitBoxOrient: "vertical",
        overflow: "hidden",
      }
    : {};
  return (
    <span
      className="block max-w-full"
      style={{
        color,
        fontSize: style.fontSize,
        lineHeight: style.lineHeight,
        fontFamily: style.fontFamily,
        fontWeight: weightMap[node.weight ?? (node.style === "title" ? "medium" : "regular")],
        textAlign: align,
        whiteSpace: "pre-wrap",
        wordBreak: "break-word",
        ...lineClampStyle,
      }}
    >
      {node.text}
    </span>
  );
}

function NodeView({ node, isRoot }: { node: ViewNode; isRoot?: boolean }) {
  switch (node.type) {
    case "spacer":
      return <span className="min-h-1 min-w-1 flex-1" aria-hidden />;
    case "divider":
      return <span className="block h-px w-full" style={{ background: "var(--pv-border)" }} aria-hidden />;
    case "text":
      return <TextView node={node} />;
    case "symbol":
      return <SymbolView node={node} />;
    case "timer":
      return <TimerView node={node} />;
    case "progress":
      return <ProgressBar value={node.value ?? 0} color={node.color ?? "brand"} />;
    case "gauge":
      return <GaugeView node={node} />;
    case "badge":
      return <BadgeView node={node} />;
    case "button":
      return <ButtonView node={node} />;
    case "toggle":
      return <ToggleView node={node} />;
    case "link":
      return <LinkView node={node} />;
    case "stack": {
      const horizontal = node.direction === "horizontal";
      const gap = typeof node.gap === "number" ? node.gap : 0;
      const items = alignToItems[node.align ?? "leading"] ?? "flex-start";
      return (
        <div
          className={cn("flex", horizontal ? "flex-row" : "flex-col", (isRoot || !horizontal) && "w-full")}
          style={{
            flexDirection: horizontal ? "row" : "column",
            gap,
            alignItems: items,
            height: isRoot ? "100%" : undefined,
            minWidth: 0,
          }}
        >
          {(node.children ?? []).map((child, idx) => (
            <NodeView key={idx} node={child} />
          ))}
        </div>
      );
    }
    default:
      return null;
  }
}

export function SurfacePreview({
  view,
  variant,
  className,
}: {
  view: ViewDocument;
  variant: VariantKey;
  className?: string;
}) {
  const node = view?.variants?.[variant] ?? view?.root;
  if (!node) {
    return <div className={cn("flex items-center justify-center text-xs", className)}>{t("Empty")}</div>;
  }
  return (
    <div
      className={cn("surface-preview flex h-full w-full flex-col", className)}
      style={{ color: "var(--pv-text)", fontFamily: "var(--font-sans)" }}
    >
      <NodeView node={node} isRoot />
    </div>
  );
}

export function PreviewNode({ children }: { children: ReactNode }) {
  return <>{children}</>;
}
