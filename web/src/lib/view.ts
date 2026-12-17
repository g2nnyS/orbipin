/* View protocol (version 2) types, declarative resolver and presentation capabilities. */

export type NodeType =
  | "hstack"
  | "vstack"
  | "zstack"
  | "grid"
  | "spacer"
  | "divider"
  | "text"
  | "symbol"
  | "image"
  | "shape"
  | "timer"
  | "date"
  | "progress"
  | "gauge"
  | "sparkline"
  | "badge"
  | "button"
  | "toggle"
  | "link";

export type ColorToken = "text" | "muted" | "brand" | "accent" | "success" | "warning" | "danger";
export type TextStyle =
  | "largeTitle"
  | "title"
  | "headline"
  | "subheadline"
  | "body"
  | "callout"
  | "footnote"
  | "caption"
  | "code";
export type Weight = "regular" | "medium" | "semibold" | "bold";
export type FontDesign = "default" | "rounded" | "serif" | "monospaced";
export type Align = "leading" | "center" | "trailing";
export type HStackAlign = "top" | "center" | "bottom";
export type ZStackAlign =
  | "topLeading"
  | "top"
  | "topTrailing"
  | "leading"
  | "center"
  | "trailing"
  | "bottomLeading"
  | "bottom"
  | "bottomTrailing";
export type Tone = "neutral" | "brand" | "success" | "warning" | "danger";
export type SymbolSize = "small" | "medium" | "large";
export type ButtonStyle = "primary" | "secondary" | "plain";
export type GaugeStyle = "circular" | "linear";
export type SparklineStyle = "line" | "bar";
export type CornerRadiusToken = "none" | "small" | "medium" | "large" | "full";
export type ShapeCornerRadius = "small" | "medium" | "large";
export type ShapeKind = "rectangle" | "roundedRectangle" | "circle" | "capsule";
export type DateFormat = "time" | "date" | "relative" | "offset";

export type DataValue = string | number | boolean | number[];

export interface Ref {
  $ref: string;
}
export type Bound<T> = T | Ref;

export interface FrameSpec {
  width?: number | "fill";
  height?: number | "fill";
  minWidth?: number;
  maxWidth?: number;
  minHeight?: number;
  maxHeight?: number;
}

export type Condition =
  | {
      ref: string;
      op?: "truthy" | "exists" | "eq" | "ne" | "gt" | "gte" | "lt" | "lte";
      value?: string | number | boolean;
    }
  | { all: Condition[] }
  | { any: Condition[] }
  | { not: Condition };

export type ImageSourceWire =
  | { kind: "url"; url: Bound<string> }
  | { kind: "asset"; name: Bound<string> };
export type ImageSource = { kind: "url"; url: string } | { kind: "asset"; name: string };

/** Wire node: scalar value/style fields may be data bindings (`{"$ref": "key"}`). */
export interface ViewNode {
  type: NodeType;
  when?: Condition;
  frame?: FrameSpec;
  padding?: number;
  // layout
  children?: ViewNode[];
  gap?: number;
  align?: string;
  columns?: number;
  minLength?: number;
  // text / badge
  text?: Bound<string>;
  style?: Bound<string>;
  weight?: Bound<Weight>;
  design?: Bound<FontDesign>;
  color?: Bound<ColorToken>;
  maxLines?: number;
  tone?: Bound<Tone>;
  // symbol
  name?: Bound<string>;
  size?: Bound<SymbolSize>;
  // image
  source?: ImageSourceWire;
  fit?: "fit" | "fill";
  cornerRadius?: CornerRadiusToken;
  alt?: Bound<string>;
  // shape
  kind?: ShapeKind;
  opacity?: Bound<number>;
  // timer / date
  target?: Bound<string>;
  direction?: Bound<"down" | "up">;
  date?: Bound<string>;
  format?: Bound<DateFormat>;
  // progress / gauge / sparkline
  value?: Bound<number>;
  values?: Bound<number[]>;
  // interaction
  label?: Bound<string>;
  actionId?: Bound<string>;
  params?: Record<string, Bound<string>>;
  symbol?: Bound<string>;
  disabled?: Bound<boolean>;
  isOn?: Bound<boolean>;
  url?: Bound<string>;
}

/** Resolved node: identical shape with all bindings and conditions applied. */
export interface ResolvedNode {
  type: NodeType;
  frame?: FrameSpec;
  padding?: number;
  children?: ResolvedNode[];
  gap?: number;
  align?: string;
  columns?: number;
  minLength?: number;
  text?: string;
  style?: string;
  weight?: Weight;
  design?: FontDesign;
  color?: ColorToken;
  maxLines?: number;
  tone?: Tone;
  name?: string;
  size?: SymbolSize;
  source?: ImageSource;
  fit?: "fit" | "fill";
  cornerRadius?: CornerRadiusToken;
  alt?: string;
  kind?: ShapeKind;
  opacity?: number;
  target?: string;
  direction?: "down" | "up";
  date?: string;
  format?: DateFormat;
  value?: number;
  values?: number[];
  label?: string;
  actionId?: string;
  params?: Record<string, string>;
  symbol?: string;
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
  | "lockScreenCircular"
  | "lockScreenRectangular"
  | "lockScreenInline"
  | "islandMinimal"
  | "islandCompactLeading"
  | "islandCompactTrailing"
  | "islandExpandedLeading"
  | "islandExpandedTrailing"
  | "islandExpandedCenter"
  | "islandExpandedBottom"
  | "menuBar";

export const VARIANT_KEYS: VariantKey[] = [
  "widgetSmall",
  "widgetMedium",
  "widgetLarge",
  "widgetExtraLarge",
  "lockScreen",
  "lockScreenCircular",
  "lockScreenRectangular",
  "lockScreenInline",
  "islandMinimal",
  "islandCompactLeading",
  "islandCompactTrailing",
  "islandExpandedLeading",
  "islandExpandedTrailing",
  "islandExpandedCenter",
  "islandExpandedBottom",
  "menuBar",
];

export const EXPANDED_VARIANTS: VariantKey[] = [
  "islandExpandedLeading",
  "islandExpandedTrailing",
  "islandExpandedCenter",
  "islandExpandedBottom",
];

export interface ViewDocument {
  version: 2;
  data?: Record<string, DataValue>;
  root: ViewNode;
  variants?: Partial<Record<VariantKey, ViewNode>>;
}

export interface ResolvedView {
  root: ResolvedNode;
  variants: Partial<Record<VariantKey, ResolvedNode>>;
}

// MARK: - Data binding and condition resolution

function isRef(value: unknown): value is Ref {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const keys = Object.keys(value as Record<string, unknown>);
  return keys.length === 1 && keys[0] === "$ref";
}

function resolveValue(value: unknown, data: Record<string, DataValue>): unknown {
  if (isRef(value)) {
    return data[value.$ref];
  }
  if (Array.isArray(value)) {
    return value.map((item) => resolveValue(item, data));
  }
  if (value && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      out[key] = resolveValue(item, data);
    }
    return out;
  }
  return value;
}

function truthy(value: DataValue | undefined): boolean {
  if (value === undefined) return false;
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value !== 0;
  if (typeof value === "string") return value.length > 0;
  if (Array.isArray(value)) return value.length > 0;
  return false;
}

export function evaluateCondition(condition: Condition | undefined, data: Record<string, DataValue>): boolean {
  if (!condition) return true;
  if ("all" in condition) return condition.all.every((c) => evaluateCondition(c, data));
  if ("any" in condition) return condition.any.some((c) => evaluateCondition(c, data));
  if ("not" in condition) return !evaluateCondition(condition.not, data);
  const value = data[condition.ref];
  const op = condition.op ?? "truthy";
  if (op === "truthy") return truthy(value);
  if (op === "exists") return value !== undefined;
  if (op === "eq" || op === "ne") {
    if (value === undefined || condition.value === undefined) return false;
    if (typeof value === "number" && typeof condition.value === "number") {
      return op === "eq" ? value === condition.value : value !== condition.value;
    }
    if (typeof value !== typeof condition.value) return false;
    return op === "eq" ? value === condition.value : value !== condition.value;
  }
  if (typeof value !== "number" || typeof condition.value !== "number") return false;
  switch (op) {
    case "gt":
      return value > condition.value;
    case "gte":
      return value >= condition.value;
    case "lt":
      return value < condition.value;
    case "lte":
      return value <= condition.value;
  }
  return false;
}

function resolveNode(raw: ViewNode, data: Record<string, DataValue>): ResolvedNode | null {
  if (raw.when && !evaluateCondition(raw.when, data)) return null;
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(raw as unknown as Record<string, unknown>)) {
    if (key === "when") continue;
    if (key === "children") {
      const children = Array.isArray(value) ? (value as ViewNode[]) : [];
      out.children = children
        .map((child) => resolveNode(child, data))
        .filter((child): child is ResolvedNode => child !== null);
      continue;
    }
    if (key === "type" || key === "frame" || key === "padding" || key === "align" || key === "gap" || key === "columns" || key === "minLength" || key === "maxLines" || key === "fit" || key === "cornerRadius" || key === "kind") {
      out[key] = value;
      continue;
    }
    out[key] = resolveValue(value, data);
  }
  return out as unknown as ResolvedNode;
}

export function resolveView(raw: ViewDocument | null | undefined): ResolvedView {
  if (!raw || !raw.root) {
    return { root: { type: "vstack", children: [] }, variants: {} };
  }
  const data = raw.data ?? {};
  const root = resolveNode(raw.root, data) ?? { type: "vstack" as NodeType, children: [] };
  const variants: Partial<Record<VariantKey, ResolvedNode>> = {};
  if (raw.variants) {
    for (const key of VARIANT_KEYS) {
      const node = raw.variants[key];
      if (!node) continue;
      const resolved = resolveNode(node, data);
      if (resolved) variants[key] = resolved;
    }
  }
  return { root, variants };
}

// MARK: - Variant selection & capabilities

export function variantNode(view: ResolvedView, variant: VariantKey): ResolvedNode | null {
  const variants = view.variants;
  const explicit = variants[variant];
  if (explicit) return explicit;
  if (variant === "islandCompactTrailing") return null;
  if (variant === "islandCompactLeading") return variants.islandMinimal ?? view.root;
  if (EXPANDED_VARIANTS.includes(variant)) {
    const hasExpanded = EXPANDED_VARIANTS.some((key) => Boolean(variants[key]));
    if (hasExpanded) return null;
    if (variant === "islandExpandedBottom") return variants.lockScreen ?? view.root;
    return null;
  }
  return view.root;
}

export interface ExpandedRegion {
  position: "leading" | "trailing" | "center" | "bottom";
  variant: VariantKey;
  node: ResolvedNode;
}

export function expandedRegions(view: ResolvedView): ExpandedRegion[] {
  const map: [ExpandedRegion["position"], VariantKey][] = [
    ["leading", "islandExpandedLeading"],
    ["trailing", "islandExpandedTrailing"],
    ["center", "islandExpandedCenter"],
    ["bottom", "islandExpandedBottom"],
  ];
  const explicit = map
    .map(([position, variant]) => {
      const node = view.variants[variant];
      return node ? { position, variant, node } : null;
    })
    .filter((item): item is ExpandedRegion => item !== null);
  if (explicit.length > 0) return explicit;
  const fallback = view.variants.lockScreen ?? view.root;
  return [{ position: "bottom", variant: "islandExpandedBottom", node: fallback }];
}

export interface ViewCapabilities {
  /** Button and toggle controls execute actions. When false they render as static, non-interactive controls. */
  interactive: boolean;
  /** Link nodes navigate. When false they degrade to plain text. */
  links: boolean;
  /** Remote URL images render. When false they degrade to a neutral placeholder. */
  remoteImages: boolean;
  /** Text without explicit maxLines is truncated to one line. */
  singleLine: boolean;
  /** Inline lock screen widget: flatten the tree into a single text/label. */
  inlineSummary: boolean;
}

const WIDGET_VARIANTS: VariantKey[] = ["widgetSmall", "widgetMedium", "widgetLarge", "widgetExtraLarge"];

export function capabilitiesFor(variant: VariantKey): ViewCapabilities {
  if (WIDGET_VARIANTS.includes(variant)) {
    return { interactive: true, links: true, remoteImages: true, singleLine: false, inlineSummary: false };
  }
  switch (variant) {
    case "lockScreenCircular":
      return { interactive: true, links: false, remoteImages: true, singleLine: true, inlineSummary: false };
    case "lockScreenRectangular":
      return { interactive: true, links: true, remoteImages: true, singleLine: false, inlineSummary: false };
    case "lockScreenInline":
      return { interactive: false, links: false, remoteImages: false, singleLine: true, inlineSummary: true };
    case "lockScreen":
      return { interactive: true, links: true, remoteImages: false, singleLine: false, inlineSummary: false };
    case "islandMinimal":
    case "islandCompactLeading":
    case "islandCompactTrailing":
      return { interactive: false, links: false, remoteImages: false, singleLine: true, inlineSummary: false };
    case "islandExpandedLeading":
    case "islandExpandedTrailing":
    case "islandExpandedCenter":
    case "islandExpandedBottom":
      return { interactive: true, links: true, remoteImages: false, singleLine: false, inlineSummary: false };
    case "menuBar":
      return { interactive: false, links: false, remoteImages: false, singleLine: true, inlineSummary: false };
    default:
      return { interactive: false, links: false, remoteImages: false, singleLine: true, inlineSummary: false };
  }
}

// MARK: - Inline summary

export interface InlineSummary {
  text?: string;
  timer?: ResolvedNode;
  date?: ResolvedNode;
  symbol?: string;
}

/** Extracts the first text/timer/date and first SF Symbol in reading order for accessoryInline. */
export function extractInline(node: ResolvedNode, fallbackText: string): InlineSummary {
  const summary: InlineSummary = {};
  let foundText = false;
  function walk(current: ResolvedNode) {
    if (!summary.symbol && current.symbol && typeof current.symbol === "string") {
      summary.symbol = current.symbol;
    }
    if (!summary.symbol) {
      if (current.type === "symbol" && typeof current.name === "string") summary.symbol = current.name;
    }
    if (!foundText) {
      if (current.type === "text" && typeof current.text === "string" && current.text.length > 0) {
        summary.text = current.text;
        foundText = true;
      } else if (current.type === "badge" && typeof current.text === "string") {
        summary.text = current.text;
        foundText = true;
      } else if (current.type === "timer" && current.target) {
        summary.timer = current;
        foundText = true;
      } else if (current.type === "date" && current.date) {
        summary.date = current;
        foundText = true;
      } else if ((current.type === "button" || current.type === "toggle" || current.type === "link") && typeof current.label === "string") {
        summary.text = current.label;
        foundText = true;
      }
    }
    if (current.children) {
      for (const child of current.children) walk(child);
    }
  }
  walk(node);
  if (!foundText && fallbackText) summary.text = fallbackText;
  return summary;
}
