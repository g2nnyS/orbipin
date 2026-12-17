---
name: orbipin
description: Deploy persistent cards, widgets, Live Activities and automations to Apple devices through a self-hosted OrbiPin server.
---

# OrbiPin

OrbiPin lets you publish native Apple widgets, Lock Screen cards, Dynamic Island Live Activities and Mac menu bar items, and deploy small JavaScript automations that keep running after your session ends.

Server URL: {{ORBIPIN_URL}}
API base: {{ORBIPIN_API}}

All requests use JSON and `Authorization: Bearer <token>`. Use the agent token provided by the user (never print it or embed it in program source).

## Core workflow

1. Check the server is reachable: `GET {{ORBIPIN_API}}/health`.
2. Create or update a program with `POST {{ORBIPIN_API}}/programs` or `PUT {{ORBIPIN_API}}/programs/{id}`.
3. Run it once with `POST {{ORBIPIN_API}}/programs/{id}/run` and inspect `GET {{ORBIPIN_API}}/events`.
4. Inspect cards with `GET {{ORBIPIN_API}}/surfaces`.
5. For direct publishing without a program, use `POST {{ORBIPIN_API}}/surfaces`.

Example: deploy a program

```sh
curl -sS -X POST {{ORBIPIN_API}}/programs \
  -H "Authorization: Bearer $ORBIPIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "my-widget",
    "permissions": {"http": [], "state": true, "surfaces": true, "secrets": []},
    "triggers": [{"kind": "interval", "config": {"everySeconds": 300}}],
    "source": "export function run(ctx) { orbipin.surface.publish({ key: \"main\", title: \"Hello\", presentations: [\"widget\"], view: { version: 1, root: { type: \"text\", text: \"Hello\", style: \"body\" } } }); }"
  }'
```

## Program model

- `name`: `[a-z0-9][a-z0-9-]{1,63}`, unique.
- `source`: ES module that exports `export function run(ctx) { ... }`. It runs synchronously with a timeout (8s), memory limit (32 MiB), and source limit (64 KB).
- `permissions`:
  - `http`: allowed hostnames for `orbipin.fetch` (`api.github.com` or `.example.com`). No schemes or wildcards; redirects are re-checked.
  - `state`: allow persistent key-value state (default `true`).
  - `surfaces`: allow publishing/updating cards (default `true`).
  - `secrets`: names readable with `orbipin.secret(name)`.
- `triggers`:
  - `{"kind":"interval","config":{"everySeconds":60}}`
  - `{"kind":"cron","config":{"expr":"*/10 * * * *"}}`
  - `{"kind":"webhook","config":{}}` → response includes `webhookUrl`
  - `{"kind":"action","config":{"actionId":"mark-arrived"}}`

`ctx` passed to `run`:

```json
{
  "trigger": {"kind": "interval", "id": "trg_...", "config": {"everySeconds": 60}},
  "event": {"id": "job_...", "type": "trigger", "payload": {}},
  "jobId": "job_...",
  "now": "2026-12-17T06:10:00Z"
}
```

Trigger payloads:
- action: `ctx.event.payload = {surfaceId, actionId, params, deviceId, requestId}`
- webhook: `ctx.event.payload = {body, contentType}`
- manual run: body sent to `/programs/{id}/run` is placed in `ctx.event.payload`.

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
  expiresAt: "2026-12-17T15:00:00Z",  // optional
  view: { /* ViewDocument */ }
});
orbipin.surface.update(sf.id, { view: nextView });
orbipin.surface.end(sf.id, { view: finalView }); // optional final view
orbipin.surface.get(sf.id);
orbipin.surface.list();

orbipin.secret("GITHUB_TOKEN"); // null when unavailable or not permitted
orbipin.log("message", { any: "json" });
```

Failures throw JavaScript errors; let them surface so the job retries (up to 3 attempts).

## View document

```json
{
  "version": 1,
  "root": { "type": "text", "text": "Hello" },
  "variants": {
    "widgetSmall": { "...": "node" },
    "widgetMedium": {},
    "widgetLarge": {},
    "lockScreen": {},
    "islandMinimal": {},
    "islandCompact": {},
    "islandExpanded": {},
    "menuBar": {}
  }
}
```

When a variant is omitted, clients fall back to `root`.

Node types and fields:

| type | fields |
| --- | --- |
| `stack` | `direction`: `vertical`\|`horizontal`; `gap`: 0/4/8/12/16/20/24; `align`: `leading`\|`center`\|`trailing`; `children` |
| `spacer` | — |
| `divider` | — |
| `text` | `text`; `style`: `title`\|`body`\|`caption`\|`code`; `weight`: `regular`\|`medium`\|`semibold`; `color`; `align`; `maxLines` 1–3 |
| `symbol` | `name` (SF Symbol); `size`: `small`\|`medium`\|`large`; `color` |
| `timer` | `target` (RFC 3339); `direction`: `down`\|`up`; `style`; `weight`; `color` — system-native timer, do not tick manually |
| `progress` | `value` 0–1; `color` |
| `gauge` | `value` 0–1; `style`: `circular`\|`linear`; `color` |
| `badge` | `text`; `tone`: `neutral`\|`brand`\|`success`\|`warning`\|`danger` |
| `button` | `label`; `actionId`; `params` (string map); `style`: `primary`\|`secondary`\|`plain`; `symbol`; `disabled` |
| `toggle` | `label`; `isOn`; `actionId`; `params`; `symbol` |
| `link` | `label`; `url`; `symbol` |

`color`: `text` (default), `muted`, `brand`, `accent`, `success`, `warning`, `danger`.

Rules:
- Only these primitives; unknown fields or values are rejected with `invalid_view`.
- Cards designed for `live_activity` must keep static + dynamic data within 4 KB; the server rejects larger views with `view_too_large_for_live_activity`. Put detailed content in the widget variant and keep Live Activity variants compact.
- Use `timer` for countdowns instead of updating text every second.
- Use `button` for one-shot actions and `toggle` only for boolean state. A button never stays pressed.
- Keep actions meaningful and few (1–2 per card). Destructive or irreversible actions should open the app via `link` instead of one-tap buttons.
- Do not fake progress percentages. Use real numbers from the data source.

### Interactive actions

1. Add a trigger `{"kind":"action","config":{"actionId":"mark-arrived"}}` to the program.
2. Add a `button` or `toggle` with the same `actionId` and optional string `params`.
3. When the user taps it, OrbiPin records an `action.received` event and runs the program with `ctx.event.payload`.
4. Update the Surface from the program so the new state appears on the card. Toggles update optimistically, so always publish the confirmed state on success and the previous state (or an error badge) on failure.

Buttons in widgets run without opening the app; on a locked device they require unlock. If an action needs the app UI, use `link` with an `orbipin://` or https URL.

## Surfaces and events

- `POST {{ORBIPIN_API}}/surfaces` with `{key?, title, presentations?, view, expiresAt?}`. Same `key` updates the existing card and increments `version`.
- `PUT {{ORBIPIN_API}}/surfaces/{id}` with `{title?, presentations?, view?, expiresAt?}`.
- `POST {{ORBIPIN_API}}/surfaces/{id}/end` with optional `{view}`.
- `GET {{ORBIPIN_API}}/surfaces?status=active`.
- `GET {{ORBIPIN_API}}/events?limit=50&type=&programId=&surfaceId=` to verify runs, deliveries and failures.

Event types you will see: `program.run`, `program.failed`, `job.skipped`, `program.log`, `surface.published`, `surface.updated`, `surface.ended`, `surface.expired`, `action.received`, `delivery`, `device.paired`, `live_activity.started`.

## Design rules for generated cards

- Show one primary piece of information; remove decoration.
- No filler subtitles, slogans or explanations; do not explain how to use the card.
- Never display internal identifiers, schema names or logs in a card.
- Use `badge` only for real state; use `--color` semantics (success/warning/danger) only for state that has that meaning.
- Prefer short labels and native timer/progress components.
- Widget variants should adapt to `widgetSmall`, `widgetMedium`, `widgetLarge`; Live Activity must define `lockScreen`, `islandCompact` and `islandExpanded` where relevant.

## Error responses

```json
{"error": {"code": "invalid_view", "message": "text.text is required"}}
```

Common codes: `invalid_view`, `view_too_large_for_live_activity`, `surface_ended`, `surface_not_active`, `program_not_found`, `name_taken`, `unauthorized`, `forbidden`.
