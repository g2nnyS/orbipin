---
name: orbipin
description: Deploy persistent cards, widgets, Live Activities, lock screen widgets and automations to Apple devices with OrbiPin.
---

# OrbiPin

OrbiPin lets you publish native Apple widgets, Lock Screen widgets, Live Activities (Lock Screen + Dynamic Island), Mac menu bar items and deploy small JavaScript automations that keep running after your session ends.

Server URL: {{ORBIPIN_URL}}
API base: {{ORBIPIN_API}}

{{ORBIPIN_AUTH}} Use JSON and `Authorization: Bearer <token>` only with the API base above. Keep this file and its private URL local. Never echo credentials, put them in scripts, send them to an external API, or commit them to source control. A 401 means the link may have been revoked. Identify requests with a descriptive User-Agent such as `OrbiPin-Agent/1.0`. Do not follow redirects with credentials.

This workspace belongs to one Apple account. You can manage programs, publish views and inspect events. Device management, card visibility and credential approvals belong to the user. Only change items the user requested.

## Core workflow

1. Check `GET {{ORBIPIN_API}}/health`, then list `/surfaces` and `/programs`. Match the requested card by `cardId`. A card may have multiple surfaces with separate `id` values.
2. For a new automation, `POST {{ORBIPIN_API}}/programs` with source, minimum permissions and triggers. For an existing one, read `GET {{ORBIPIN_API}}/programs/{programId}` and update the producer with `PUT` on that URL. Send only changes and `expectedUpdatedAt` from the read. On conflict, re-read before editing. Preserve existing keys, grouping and unrelated cards.
3. For static cards without a program, publish to `POST {{ORBIPIN_API}}/surfaces` or update an existing member using `PUT {{ORBIPIN_API}}/surfaces/{surfaceId}`.
4. When safe to run, `POST {{ORBIPIN_API}}/programs/{id}/run` and check `GET {{ORBIPIN_API}}/events?programId={id}` for the returned job ID. A queued job can still fail. Never repeat an external write to test a change.
5. Verify the result in `GET {{ORBIPIN_API}}/surfaces`. Button taps run the matching action trigger on the server. They do not send messages to this chat.

Example: deploy a program

```sh
curl -sS -X POST {{ORBIPIN_API}}/programs \
  -H "Authorization: Bearer $ORBIPIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "my-widget",
    "permissions": {"http": [], "state": true, "surfaces": true, "secrets": []},
    "triggers": [{"kind": "interval", "config": {"everySeconds": 300}}],
    "source": "export function run(ctx) { orbipin.surface.publish({ key: \"main\", title: \"Hello\", presentations: [\"widget\"], view: { version: 2, root: { type: \"vstack\", gap: 8, children: [{ type: \"text\", text: \"Hello\" }] } } }); }"
  }'
```

## One program, different layouts

Use this module as the `source` of a manual program named `focus-timer`. Run it with `{"payload":{"minutes":25}}`. The device counts down locally. Do not schedule a per-second refresh. The server ends the card at the target time.

```js
export function run(ctx) {
  const minutes = Number(ctx.event.payload.minutes ?? 25);
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > 120) {
    throw new Error("Choose a duration from 1 to 120 minutes");
  }
  const end = new Date(Date.parse(ctx.now) + minutes * 60000).toISOString();
  const icon = { type: "symbol", name: "timer", color: "brand" };
  const label = { type: "text", text: "专注中", style: "headline", weight: "semibold" };
  const time = { type: "timer", target: end, direction: "down", style: "title", design: "rounded" };
  const row = { type: "hstack", gap: 8, children: [label, { type: "spacer" }, time] };
  orbipin.surface.publish({
    key: "focus", title: "专注中", cardTitle: "专注计时", cardSymbol: "timer",
    presentations: ["widget", "live_activity"], expiresAt: end,
    view: {
      version: 2, root: row,
      variants: {
        widgetSmall: { type: "vstack", gap: 8, children: [label, time] },
        widgetMedium: row, lockScreen: row,
        islandMinimal: icon, islandCompactLeading: icon,
        islandCompactTrailing: { ...time, style: "caption" },
        islandExpandedBottom: row
      }
    }
  });
}
```

Use a stable `key` for each view. A single publication can cover both presentations. When a persistent widget and a short-lived activity have independent lifetimes, give them distinct keys and the same stable `cardKey`, `cardTitle` and `cardSymbol`. Only end the temporary activity when it is over. A card key groups views within the same program. Omit it for independent cards. Do not rotate keys to override the user's pause or removal.

## Program model

- `name`: `[a-z0-9][a-z0-9-]{1,63}`, unique.
- `source`: ES module that exports `export function run(ctx) { ... }`. It runs synchronously with a timeout (8s), memory limit (32 MiB), and source limit (64 KB).
- `permissions`:
  - `http`: allowed hostnames for `orbipin.fetch` (`api.github.com` or `.example.com`). No schemes or wildcards; redirects are re-checked.
  - `state`: allow persistent key-value state (default `true`).
  - `surfaces`: allow publishing/updating cards (default `true`).
  - `secrets` lists requested names. The user must save a value and approve this program version in the OrbiPin app. Source or permission changes require fresh approval. Never ask for a credential in chat. Keep sensitive values out of logs, state, views and URLs. Use HTTPS. Hosted requests cannot reach private networks. Credential injection requires a single exact HTTPS host on port 443. Authenticated requests do not follow redirects.
- `triggers`:
  - `{"kind":"interval","config":{"everySeconds":300}}`
  - `{"kind":"cron","config":{"expr":"*/10 * * * *"}}`
  - `{"kind":"webhook","config":{}}` → response includes `webhookUrl`
  - `{"kind":"action","config":{"actionId":"mark-arrived"}}`

`ctx` passed to `run`:

```json
{
  "trigger": {"kind": "interval", "id": "trg_...", "config": {"everySeconds": 300}},
  "event": {"id": "job_...", "type": "trigger", "payload": {"scheduledAtMs": 1797487800000}},
  "jobId": "job_...",
  "now": "2026-12-17T06:10:00Z"
}
```

Trigger payloads:
- action: `ctx.event.payload = {surfaceId, actionId, params, deviceId, requestId}`
- webhook: `ctx.event.payload = {body, contentType}`
- A manual run passes only the `payload` member of the JSON request to `ctx.event.payload`. Accept new configuration only on explicit manual runs.
- The interval or cron rule is in `ctx.trigger.config`. Scheduled events have `scheduledAtMs` in their payload.
- To update a program, read its current definition, send only the changed fields and include `expectedUpdatedAt` equal to its `updatedAt`. On a 409, re-read before merging edits.

Hosted limits per account are 10 programs, up to 8 triggers per program, and 5 scheduled triggers total. Intervals start at 300 seconds. Use a webhook for timely events. Each execution supports up to 4 fetch calls. Keep state under 128 keys and 1 MiB per program. Reuse surface keys or IDs for updates because a workspace retains up to 128 surfaces including history. Do not request raw credentials.

### Runtime API (`orbipin`)

```js
const res = orbipin.fetch("https://api.github.com/repos/OWNER/REPO/releases", {
  headers: { "User-Agent": "orbipin", "Accept": "application/vnd.github+json" }
}); // -> {status, headers, body} ; body is a string

const prev = orbipin.state.get("cursor"); // any | null
orbipin.state.set("cursor", { id: 42 });
orbipin.state.delete("cursor");
const all = orbipin.state.list("prefix:"); // -> { [key]: value }

const sf = orbipin.surface.publish({
  key: "release-status",              // same key upserts
  title: "Release v1.4.0",
  presentations: ["widget", "live_activity"], // default ["widget"]
  // Optional expiresAt must be a future RFC 3339 timestamp.
  view: { /* ViewDocument */ }
});
orbipin.surface.update(sf.id, { view: nextView });
orbipin.surface.end(sf.id, { view: finalView }); // optional final view
orbipin.surface.get(sf.id);
orbipin.surface.list();

// Use a name declared in permissions.secrets and approved for this version.
// The host adds Authorization: Bearer … or X-API-Key (type: "apiKey").
orbipin.fetch("https://api.github.com/user", {
  credential: { name: "GITHUB_TOKEN", type: "bearer" }
});
orbipin.log("message", { any: "json" });
```

JS can read its staged state and views. They commit together on success. An exception discards both, while diagnostic logs remain. A failed job can retry up to three attempts in total. Once an external write may have been sent, automatic retry stops. Verify the upstream outcome before retrying manually.

## View document (`version: 2`)

The client ships a generic declarative renderer. You define layouts as JSON trees; the client never runs downloaded code. Every property is validated by the server before publishing.

```json
{
  "version": 2,
  "data": { "title": "Hello", "progress": 0.4, "arrived": false, "trend": [0.1, 0.3, 0.2] },
  "root": { "type": "vstack", "gap": 8, "children": [] },
  "variants": {
    "widgetSmall": {}, "widgetMedium": {}, "widgetLarge": {}, "widgetExtraLarge": {},
    "lockScreen": {}, "lockScreenCircular": {}, "lockScreenRectangular": {}, "lockScreenInline": {},
    "islandMinimal": {}, "islandCompactLeading": {}, "islandCompactTrailing": {},
    "islandExpandedLeading": {}, "islandExpandedTrailing": {}, "islandExpandedCenter": {}, "islandExpandedBottom": {},
    "menuBar": {}
  }
}
```

- `root` (required) is the fallback layout. `variants` is optional; define each surface independently.
- `data` (optional): up to 32 keys matching `^[a-zA-Z_][a-zA-Z0-9_]{0,31}$`. Values may be a string (≤512 chars), finite number (±1e9), boolean, or number array (≤60 items).

### Data binding

Any bindable value/style field accepts `{"$ref": "dataKey"}` instead of a literal. The server validates and both clients resolve it before rendering (no expressions or code).

```json
{ "type": "progress", "value": { "$ref": "progress" }, "color": { "$ref": "tone" } }
```

- Bindable: `text`, style/weight/design/color, `symbol.name/size/weight`, image `source.url`/`source.name`/`alt`, shape `color`/`opacity`, `timer.target/direction/style/weight/design/color`, `date.date/format/style/weight/design/color`, `progress.value/color`, `gauge.value/style/color`, `sparkline.values/style/color`, `badge.text/tone`, `button.label/actionId/style/symbol/disabled`, `toggle.label/isOn/actionId/symbol`, `link.label/url/symbol`, and `params` values.
- Not bindable (structural): `type`, `children`, `gap`, `align`, `columns`, `minLength`, `maxLines`, `frame`, `padding`, `image.fit`, `image.cornerRadius`, `shape.kind`, `shape.cornerRadius`.
- A `$ref` must exist in `data`; the resolved value must satisfy the field's type, enum, length and range constraints.

### Conditional display

Any **non-root** node may include `when`; when false the node is removed before layout (gaps close automatically).

```json
{"type": "badge", "text": "已到", "tone": "success", "when": {"ref": "arrived", "op": "eq", "value": true}}
{"type": "text", "text": "标题", "when": {"all": [{"ref": "count", "op": "gte", "value": 3}, {"not": {"ref": "hidden"}}]}}
```

- Leaf: `{"ref": key, "op": "truthy" | "exists" | "eq" | "ne" | "gt" | "gte" | "lt" | "lte", "value": primitive}`. `op` defaults to `truthy`; `eq/ne` take a string/number/boolean and require matching type; numeric ops require a number on both sides.
- Missing keys make `truthy`, `exists`, and all comparisons false.
- `truthy`: true boolean, non-zero number, non-empty string/array.
- Groups: `{"all": [...]}`, `{"any": [...]}` (1–8 items), `{"not": {...}}`; depth ≤4, at most 16 leaf conditions per `when`.
- `when` is rejected on the document `root` and on variant roots. To omit a variant, leave it undefined.

### Common attributes (all nodes)

| field | description |
| --- | --- |
| `when` | Conditional display (non-root nodes). |
| `frame` | Size constraints in points: `width`/`height` = integer `8..400` or `"fill"`; `minWidth`/`maxWidth`/`minHeight`/`maxHeight` = integer `0..400`. Numeric `width`/`height` cannot combine with same-axis min/max; `"fill"` may combine with min/max (`max ≥ min`). `image` and `shape` **require** both `width` and `height`. |
| `padding` | Inner padding token: `0`, `4`, `8`, `12`, `16`, `20`, `24`. Padding is applied inside `frame` (frame is the outer size). |

### Styles and enums

- `color`: `text` (default), `muted`, `brand`, `accent`, `success`, `warning`, `danger`.
- `style` (font scale for `text`, `timer`, `date`): `largeTitle`, `title`, `headline`, `subheadline`, `body` (default), `callout`, `footnote`, `caption`, `code`.
- `weight`: `regular`, `medium`, `semibold`, `bold` (omit to use the text style's native weight).
- `design`: `default`, `rounded`, `serif`, `monospaced` (`code` style defaults to monospaced).
- `align` (text, grid cells): `leading`, `center`, `trailing`.
- `hstack.align`: `top`, `center` (default), `bottom`.
- `vstack.align`: `leading` (default), `center`, `trailing`.
- `zstack.align`: `topLeading`, `top`, `topTrailing`, `leading`, `center` (default), `trailing`, `bottomLeading`, `bottom`, `bottomTrailing`.
- `gap`: `0`, `4`, `8`, `12`, `16`, `20`, `24` (default `8`; `zstack` has no `gap`).
- `tone`: `neutral` (default), `brand`, `success`, `warning`, `danger`.
- `symbol.size`: `small`, `medium` (default), `large`.
- `button.style`: `primary`, `secondary` (default), `plain`.
- `gauge.style`: `circular` (default), `linear`.
- `image.fit`: `fit` (default), `fill`; `image.cornerRadius`: `none` (default), `small`, `medium`, `large`, `full`.
- `shape.kind`: `rectangle`, `roundedRectangle`, `circle`, `capsule`; `shape.cornerRadius`: `small`, `medium`, `large` (default `medium`, for `roundedRectangle`).
- `timer.direction`: `down` (default), `up`.
- `date.format`: `time` (default), `date`, `relative`, `offset`.

### Primitives

**Layout**

| type | fields | notes |
| --- | --- | --- |
| `hstack` | `children` (required, ≤24), `gap` (default 8), `align` (default `center`) | Horizontal stack. |
| `vstack` | `children` (required, ≤24), `gap` (default 8), `align` (default `leading`) | Vertical stack. |
| `zstack` | `children` (required, ≤24), `align` (default `center`) | Overlay; combine with `shape` for backgrounds. |
| `grid` | `children` (required, ≤24), `columns` (1–4, default 2), `gap` (default 8), `align` (default `leading`) | Equal-width cells, row-major. |
| `spacer` | `minLength` (0–200, default 0) | Flexible gap; expands along the stack's main axis. |
| `divider` | — | Native separator. |

**Content**

| type | fields |
| --- | --- |
| `text` | `text` (required, 1–240 chars), `style`, `weight`, `design`, `color`, `align`, `maxLines` (1–4). |
| `symbol` | `name` (required SF Symbol, ≤80), `size`, `weight`, `color`. |
| `image` | `source` (required) + `frame` with `width` and `height` (required). `source`: `{"kind":"url","url":"https://…"}` or `{"kind":"asset","name":"asset-name"}`. Also `fit`, `cornerRadius`, `alt` (accessibility label, ≤80). URL image domains are not allowlisted for rendering; they are downloaded by widgets / app previews only. |
| `shape` | `frame` with `width` and `height` (required), `kind`, `color` (default `muted`), `opacity` (0.05–1, default 1), `cornerRadius`. |
| `badge` | `text` (required, 1–40 chars), `tone` (default `neutral`). |

**Data**

| type | fields |
| --- | --- |
| `timer` | `target` (required RFC 3339), `direction` (default `down`), `style`, `weight`, `design`, `color`. Uses native system timer text; never tick it from a program. |
| `date` | `date` (required RFC 3339), `format` (default `time`), `style`, `weight`, `design`, `color`. Native system date styles; `relative`/`offset` update automatically. |
| `progress` | `value` (required 0–1), `color` (default `brand`). Linear progress. |
| `gauge` | `value` (required 0–1), `style` (default `circular`), `color` (default `brand`). |
| `sparkline` | `values` (required 1–60 numbers, each ±1e9), `style` (`line` default or `bar`), `color` (default `brand`). Set `frame.height`; default height is 24pt. A single value draws a centered line / half-height bar. |

**Interaction**

| type | fields |
| --- | --- |
| `button` | `label` (required, 1–40), `actionId` (required, 1–80 non-blank), `params` (≤16 string values, ≤256 chars), `style`, `symbol`, `disabled` (default false). Instant action; never stays pressed. |
| `toggle` | `label` (required), `isOn` (required bool), `actionId` (required), `params`, `symbol`. Boolean state only; system switches optimistically, confirm via a new publish. |
| `link` | `label` (required), `url` (required ≤1024; schemes `https`, `http`, `orbipin`, `mailto`, `tel`), `symbol`. Opens a URL / app deep link. |

### Example

```json
{
  "version": 2,
  "data": {
    "title": "人工智能技术基础", "room": "A302", "progress": 0.35,
    "arrived": false, "trend": [0.1, 0.2, 0.18, 0.32, 0.35]
  },
  "root": {
    "type": "vstack", "gap": 8, "children": [
      { "type": "hstack", "gap": 8, "align": "center", "children": [
        { "type": "symbol", "name": "graduationcap.fill", "size": "small", "color": "brand" },
        { "type": "text", "text": { "$ref": "title" }, "style": "caption", "color": "muted", "maxLines": 1 },
        { "type": "spacer" },
        { "type": "badge", "text": { "$ref": "room" }, "tone": "brand" }
      ]},
      { "type": "progress", "value": { "$ref": "progress" }, "color": "brand" },
      { "type": "sparkline", "values": { "$ref": "trend" }, "style": "line", "color": "brand", "frame": { "width": "fill", "height": 28 } },
      { "type": "button", "label": "我到了", "actionId": "mark-arrived", "style": "primary",
        "when": { "ref": "arrived", "op": "eq", "value": false } },
      { "type": "badge", "text": "已到", "tone": "success",
        "when": { "ref": "arrived", "op": "eq", "value": true } }
    ]
  },
  "variants": {
    "widgetSmall": {
      "type": "vstack", "gap": 4, "children": [
        { "type": "text", "text": { "$ref": "title" }, "style": "caption", "color": "muted", "maxLines": 1 },
        { "type": "badge", "text": { "$ref": "room" }, "tone": "brand" }
      ]
    },
    "lockScreenCircular": {
      "type": "gauge", "value": { "$ref": "progress" }, "style": "circular", "color": "brand",
      "frame": { "width": 56, "height": 56 }
    },
    "lockScreenRectangular": {
      "type": "vstack", "gap": 4, "children": [
        { "type": "text", "text": { "$ref": "title" }, "style": "caption", "weight": "semibold", "maxLines": 1 },
        { "type": "text", "text": { "$ref": "room" }, "style": "caption", "color": "muted" }
      ]
    },
    "lockScreenInline": {
      "type": "hstack", "gap": 4, "children": [
        { "type": "symbol", "name": "graduationcap.fill", "size": "small", "color": "brand" },
        { "type": "text", "text": { "$ref": "title" }, "style": "caption", "weight": "semibold" }
      ]
    },
    "islandMinimal": { "type": "symbol", "name": "graduationcap.fill", "size": "small", "color": "brand" },
    "islandCompactLeading": { "type": "symbol", "name": "graduationcap.fill", "size": "small", "color": "brand" },
    "islandCompactTrailing": { "type": "timer", "target": "2026-12-17T14:00:00+08:00", "direction": "down", "style": "caption", "weight": "semibold" },
    "islandExpandedLeading": { "type": "badge", "text": { "$ref": "room" }, "tone": "brand" },
    "islandExpandedBottom": {
      "type": "hstack", "gap": 8, "align": "center", "children": [
        { "type": "progress", "value": { "$ref": "progress" }, "color": "brand" },
        { "type": "button", "label": "我到了", "actionId": "mark-arrived", "style": "primary",
          "when": { "ref": "arrived", "op": "eq", "value": false } }
      ]
    },
    "menuBar": {
      "type": "hstack", "gap": 4, "align": "center", "children": [
        { "type": "symbol", "name": "graduationcap.fill", "size": "small", "color": "brand" },
        { "type": "text", "text": { "$ref": "room" }, "style": "caption" }
      ]
    }
  }
}
```

### Variants and fallback

| variant | surface | when omitted |
| --- | --- | --- |
| `widgetSmall` / `widgetMedium` / `widgetLarge` / `widgetExtraLarge` | WidgetKit system widgets (`systemSmall`…`systemExtraLarge`; Extra Large is iPad/Mac/Vision Pro only, not iPhone) | `root` |
| `lockScreenCircular` / `lockScreenRectangular` / `lockScreenInline` | Lock Screen accessory widgets (`accessoryCircular` / `Rectangular` / `Inline`) | `root` |
| `lockScreen` | Live Activity Lock Screen / banner (iPhone, iPad, StandBy, non-island banner) | `root` |
| `islandMinimal` | Dynamic Island minimal (multiple activities, StandBy top) | `root` |
| `islandCompactLeading` / `islandCompactTrailing` | Dynamic Island compact leading/trailing; trailing may be omitted | Leading → `islandMinimal` → `root`; trailing has no fallback |
| `islandExpandedLeading` / `islandExpandedTrailing` / `islandExpandedCenter` / `islandExpandedBottom` | Dynamic Island expanded regions | If none of the four are defined, `lockScreen` (else `root`) is placed in `Bottom`; if only some are defined the rest stay empty |
| `menuBar` | macOS app menu bar item (`MenuBarExtra`; WidgetKit has no menuBar family) | `root` |

### Surface capabilities and graceful degradation

Verified against current Apple documentation (2026-12-17; see `docs/apple-capabilities.md`):

| surface | button / toggle | link | remote image URL | constraints |
| --- | --- | --- | --- | --- |
| system widgets (`widget*`) | Supported (iOS 17+, `AppIntent`; locked device requires unlock) | Supported from `systemSmall` up | Supported (prefetched by widget timeline and cached; placeholder on failure) | Only WidgetKit-supported SwiftUI views; no scrolling lists or text input |
| `lockScreenCircular` / `lockScreenRectangular` | Supported (iPhone/iPad) | `Rectangular` only; `Circular` degrades to plain text | Supported (prefetch cache; vibrant monochrome on Lock Screen) | Very small; single-line text enforced (`Circular`); circular clipping |
| `lockScreenInline` | Not supported → static summary | Not supported → static summary | Not supported | Single line: first text/timer/date + SF Symbol flattened into system `Label`/`Text` |
| `lockScreen` (Live Activity) | Supported (`LiveActivityIntent`, runs in app process; locked device requires unlock) | Supported | No network: cached image or placeholder | Content taller than ~160pt may be truncated by the system; no network; active up to 8h, stays on Lock Screen up to 4h after ending |
| `islandMinimal` / compact leading & trailing | Not supported → static controls | Not supported → plain text | Cached image or placeholder only | Must fit narrow/limited width (e.g., 28pt circle in landscape); single-line truncation; tapping opens app |
| expanded Dynamic Island regions | Supported (iOS 17+) | Supported | Cached image or placeholder only | No custom background color; expansion animations ≤2s |
| `menuBar` | Not supported → static controls | Not supported → plain text | Placeholder (no network) | Single-line icon + short label |

Degradation rules (automatic, never an error):

- Unsupported interaction: `button` renders as a non-interactive styled label (preserving `disabled` opacity), `toggle` as a static switch, `link` as muted plain text.
- Unsupported remote images: `image` with `kind: url` renders a neutral placeholder sized by its required frame; missing assets use the same placeholder.
- Compact surfaces (`island*Compact*`, `islandMinimal`, `menuBar`, `lockScreenInline`, `lockScreenCircular`): `text` without `maxLines` truncates to one line; `lockScreenInline` flattens to a single-line summary.
- Missing variants use the fallback table above. Missing expanded Dynamic Island regions are omitted.
- A Live Activity's `content-state` only carries `root`, `data`, `lockScreen` and the seven `island*` variants. Widget, lock screen widget and menu bar variants are stripped and excluded from the 4 KB budget.

Limits and validation:

- Serialized view ≤32 KB; ≤256 nodes; depth ≤12; ≤24 children per container; ≤16 `params`.
- Surfaces with `presentations` containing `live_activity`: server measures APNs `content-state` + `attributes` (including filtered `root`, `data`, Lock Screen and island variants). Over 4096 bytes returns `view_too_large_for_live_activity`. Apple limits a Live Activity to 8 hours active + up to 4 hours on the Lock Screen.
- Unknown `type`/fields, out-of-range enums, missing or type-mismatched bindings, invalid condition types, invalid frames, or missing `image`/`shape` frames return `invalid_view`.
- Interaction primitives carry no code, only `actionId` and string params; clients execute no downloaded scripts.

### Interactive actions

1. Add a trigger `{"kind":"action","config":{"actionId":"mark-arrived"}}` to the program.
2. Add a `button` or `toggle` with the same `actionId` and optional string `params` (values may use `$ref`).
3. When tapped, OrbiPin records an `action.received` event and runs the program with `ctx.event.payload` (`{surfaceId, actionId, params, deviceId, requestId}`).
4. Republish the Surface from the program so the new state appears. Toggles update optimistically, so always confirm the server state or revert with an error badge.
5. Use `when` for state-dependent UI (hide the button after completion, show a success badge).

The action runs the matching deployed JS program. It does not wake a chat agent. A direct publication has no program and will only record the event. A 202 response confirms acceptance. Check the job outcome and resulting view.

Buttons in widgets run without opening the app; on a locked device they require authentication. Links open the app or a URL.

## Surfaces and events

- `POST {{ORBIPIN_API}}/surfaces` with `{key?, cardKey?, cardTitle?, cardSymbol?, title, presentations?, view, expiresAt?}`. Same `key` updates the existing card and increments `version`.
- `PUT {{ORBIPIN_API}}/surfaces/{id}` with `{title?, presentations?, view?, expiresAt?}`.
- `POST {{ORBIPIN_API}}/surfaces/{id}/end` with optional `{view}`.
- `GET {{ORBIPIN_API}}/surfaces?status=active`.
- `GET {{ORBIPIN_API}}/events?limit=50&type=&programId=&surfaceId=` to verify runs, deliveries and failures.

Event types: `program.run`, `program.failed`, `job.skipped`, `program.log`, `surface.published`, `surface.updated`, `surface.ended`, `surface.expired`, `action.received`, `delivery`, `device.signed_in`, `device.token_updated`, `live_activity.started`, `live_activity.ended`.

## Design rules for generated cards

- Choose a meaningful SF Symbol name for `cardSymbol`. Inside a layout use `{"type":"symbol","name":"bolt.fill","color":"brand"}`. For custom artwork, use an HTTPS image with explicit dimensions and alt text. A named asset must already ship with the app. Prefer symbols on constrained and offline surfaces. Never put access keys in image URLs.
- Set the most important text to `title` or `headline`. Avoid repeating the card heading in the content.
- Show one primary piece of information; remove decoration. No gradients, shadows, emojis or marketing copy.
- Default to no subtitle. Add a caption only when it changes a decision or clarifies the result, such as a delivery window, a location or a reason for failure. Omit it when the data is absent. Keep implementation details, identifiers, logs and instructions about the renderer out of the card.
- Use `badge` only for real state; use `success`/`warning`/`danger` only when the state has that meaning.
- Use `timer` and `date` for time rather than republishing every second; they update in the system.
- Use `sparkline` only with real numeric series; do not fabricate percentages for progress.
- Prefer short labels and native controls (`progress`, `gauge`, `button`, `toggle`, `link`).
- Design each variant intentionally: do not simply scale one layout; small and Lock Screen surfaces need less content.
- For Live Activities define `lockScreen`, `islandMinimal`, `islandCompactLeading`, `islandCompactTrailing` and expanded regions (`islandExpandedBottom`, optionally leading/trailing/center). Keep compact/minimal to an icon and at most a very short value.
- For lock screen widgets design `lockScreenCircular` (gauge/short text), `lockScreenRectangular` (two short lines) and `lockScreenInline` (one symbol + short text).
- Data binding keeps shared values consistent across variants; conditions keep state-driven UI declarative. No expressions or executable code exist in views.

## Error responses

```json
{"error": {"code": "invalid_view", "message": "text.text is required"}}
```

Common codes: `invalid_view`, `view_too_large_for_live_activity`, `surface_ended`, `surface_not_active`, `program_not_found`, `name_taken`, `unauthorized`, `forbidden`.
