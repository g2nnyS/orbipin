# OrbiPin Protocol v1

Server、Web Dashboard、Apple 客户端与 Agent Skill 共同遵守的唯一契约。所有 JSON 字段使用 camelCase，时间为 RFC 3339 UTC 字符串（毫秒可省略）。

## 认证

三种 Bearer Token，均通过 `Authorization: Bearer <token>` 传递：

| 类型 | 前缀 | 获取方式 | 权限 |
| --- | --- | --- | --- |
| admin | `op_adm_` | 服务端首次启动打印并写入 `<data-dir>/bootstrap-token` | 全部 API |
| agent | `op_agt_` | admin 在 Settings 或 `POST /api/v1/tokens` 创建 | Agent API（程序、卡片、事件、设备、配对码） |
| device | `op_dev_` | 设备配对 `POST /api/v1/pair` | 设备态接口、动作回传、推送 Token 注册 |

WebSocket 可通过 `?token=<token>` 传递（浏览器无法为 WebSocket 设置 Header）。
内部错误统一格式：

```json
{"error": {"code": "unauthorized", "message": "invalid token"}}
```

## View 文档

声明式原生界面。客户端预置渲染器只解释以下原语，不执行任何下发代码。

```json
{
  "version": 1,
  "root": { "type": "stack", "direction": "vertical", "gap": 8, "children": [] },
  "variants": {
    "widgetSmall": { "...": "Node" },
    "widgetMedium": {},
    "widgetLarge": {},
    "widgetExtraLarge": {},
    "lockScreen": {},
    "islandMinimal": {},
    "islandCompact": {},
    "islandExpanded": {},
    "menuBar": {}
  }
}
```

`variants` 可选；某形态未提供时使用 `root`。

### 颜色与样式枚举

- `color`：`text`（默认）、`muted`、`brand`、`accent`、`success`、`warning`、`danger`
- `style`（文本）：`title`、`body`（默认）、`caption`、`code`
- `weight`：`regular`（默认）、`medium`、`semibold`
- `align`：`leading`（默认）、`center`、`trailing`
- `gap`：`0 | 4 | 8 | 12 | 16 | 20 | 24`（默认 0）

### 节点类型

| type | 字段 | 说明 |
| --- | --- | --- |
| `stack` | `direction`: `vertical`（默认）\|`horizontal`；`gap`；`align`；`children`: Node[] | 横纵叠层 |
| `spacer` | 无 | 弹性占位 |
| `text` | `text`；`style`；`weight`；`color`；`align`；`maxLines`（1–3） | 文本 |
| `symbol` | `name`（SF Symbol）；`size`: `small`\|`medium`\|`large`；`color` | SF Symbol（Web 预览用等价字符/占位图标） |
| `timer` | `target`（RFC 3339）；`direction`: `down`（默认）\|`up`；`style`；`weight`；`color` | 系统原生计时文本，不逐秒请求服务器 |
| `progress` | `value`（0–1）；`color` | 线性进度条 |
| `gauge` | `value`（0–1）；`style`: `circular`（默认）\|`linear`；`color` | 仪表 |
| `badge` | `text`；`tone`: `neutral`（默认）\|`brand`\|`success`\|`warning`\|`danger` | 状态标签，仅用于状态语义 |
| `divider` | 无 | 分割线 |
| `button` | `label`；`actionId`；`params`（`Record<string,string>`，可选）；`style`: `primary`\|`secondary`（默认）\|`plain`；`symbol`（可选）；`disabled`（可选） | 瞬时动作；交互转为动作事件回传 Server |
| `toggle` | `label`；`isOn`（bool）；`actionId`；`params`（可选）；`symbol`（可选） | 开/关；仅用于布尔状态 |
| `link` | `label`；`url`；`symbol`（可选） | 打开 URL / App 深链 |

约束：

- 单文档序列化后不超过 32 KB。
- 当 Surface `presentations` 含 `live_activity` 时，服务端按 Apple 推送格式计算 `content-state` 与 `attributes` 的序列化体积；超过 4096 字节返回错误 `view_too_large_for_live_activity`（含实际字节数）。
- 程序只能引用受支持节点；未知 `type`、枚举值越界、`params` 超过 16 项均返回 `invalid_view`。
- 交互原语不携带代码，只有 `actionId` 与字符串参数。

完整 JSON Schema 见 `schema/view.schema.json`。

## Surface

```json
{
  "id": "srf_...",
  "programId": null,
  "key": "next-class",
  "title": "人工智能技术基础",
  "presentations": ["widget", "live_activity"],
  "view": { "version": 1, "root": { "type": "spacer" } },
  "status": "active",
  "version": 1,
  "expiresAt": null,
  "createdAt": "2026-12-17T06:00:00Z",
  "updatedAt": "2026-12-17T06:00:00Z",
  "endedAt": null
}
```

- `presentations` 取值：`widget`、`live_activity`，至少一项。
- `key` 用于发布方幂等发布：同一归属（同程序，或同为直接发布）下相同 `key` 的 `POST /api/v1/surfaces` 会更新现有 Surface 并递增 `version`，不会新建。
- `status`：`active` | `ended`。`expiresAt` 到期后由服务端结束并广播。
- 更新 / 结束均递增 `version`。实时活动每次状态或视图变化通过本地更新或 APNs 投递。

### 实时活动状态映射

Apple 端 `OrbiPinActivityAttributes`：

```json
{ "surfaceId": "srf_..." }
```

`OrbiPinActivityAttributes.ContentState`（APNs `content-state` 必须与此结构一致）：

```json
{
  "surfaceId": "srf_...",
  "version": 3,
  "title": "人工智能技术基础",
  "view": { "version": 1, "root": {} },
  "updatedAt": "2026-12-17T06:10:00Z"
}
```

当 Surface 同时包含 `widget` 与 `live_activity` 时，Live Activity 的 `view` 只携带 `root` 以及 `lockScreen` / `islandMinimal` / `islandCompact` / `islandExpanded` 变体；`widgetSmall` / `widgetMedium` / `widgetLarge` / `widgetExtraLarge` / `menuBar` 变体不会进入 `content-state`，也不计入 4 KB 限制。

## API

### 公共与 Skill 分发

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/v1/health` | 无需认证，返回 `{"ok":true,"time":"..."}` |
| `GET /skill.md` | 无需认证，返回供 Agent 阅读的 SKILL.md；服务端会把模板中的 `{{ORBIPIN_URL}}`、`{{ORBIPIN_API}}` 替换为当前可访问的 Server 地址（优先 `ORBIPIN_PUBLIC_URL`，否则按请求推导） |
| `GET /api/v1/skill` | 无需认证，返回 `{"url": "<base>/skill.md", "markdown": "..."}`，便于 Agent 以 JSON 发现 Skill |

消费方 Agent 只需要从部署好的 Server 拉取 `/skill.md`，其中已经包含它应调用的完整 API Base URL。

### Programs

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/v1/programs` | 程序摘要列表 `{programs: ProgramSummary[]}` |
| `POST /api/v1/programs` | 创建程序（含初始版本、触发器、权限），返回 `ProgramDetail` |
| `GET /api/v1/programs/{id}` | `ProgramDetail`，含最新源码与全部版本 |
| `PUT /api/v1/programs/{id}` | 更新：`source` 存在时创建新版本；`triggers` 存在时整体替换；`permissions`/`enabled`/`name` 可选 |
| `PATCH /api/v1/programs/{id}` | 仅更新 `enabled` / `name` |
| `DELETE /api/v1/programs/{id}` | 删除程序，结束其全部 Surface，取消未执行任务 |
| `POST /api/v1/programs/{id}/run` | 手动触发，body `{payload?: object}`，返回 `202 {jobId}` |

`POST /api/v1/programs` 请求：

```json
{
  "name": "campus-schedule",
  "source": "export function run(ctx) { ... }",
  "permissions": {
    "http": ["api.github.com"],
    "state": true,
    "surfaces": true,
    "secrets": ["GITHUB_TOKEN"]
  },
  "triggers": [
    {"kind": "interval", "config": {"everySeconds": 60}},
    {"kind": "cron", "config": {"expr": "*/10 * * * *"}},
    {"kind": "webhook", "config": {}},
    {"kind": "action", "config": {"actionId": "mark-arrived"}}
  ],
  "enabled": true
}
```

- `name` 唯一，匹配 `[a-z0-9][a-z0-9-]{1,63}`。
- `permissions.http` 为主机白名单（允许子域匹配规则：精确主机或 `.example.com` 后缀）；`state` 默认 `true`，`surfaces` 默认 `true`；`secrets` 列出可读取的凭据名。
- Trigger `kind`：`interval`（`everySeconds >= 1`）、`cron`（标准 5 段）、`webhook`（生成 `webhookUrl`）、`action`（`actionId`）。
- 程序运行上下文 `ctx`：

```json
{
  "trigger": {"kind": "interval", "id": "trg_...", "config": {}},
  "event": {"id": "evt_...", "type": "trigger", "payload": {}},
  "jobId": "job_...",
  "now": "2026-12-17T06:10:00Z"
}
```

Program 脚本是 ES Module，必须导出 `export function run(ctx)`（同步执行，宿主提供同步 `orbipin` API）：

```js
orbipin.fetch(url, { method?, headers?, body? })   // -> {status, headers, body}
orbipin.state.get(key)                              // -> any | null
orbipin.state.set(key, value)                       // -> true
orbipin.state.delete(key)                           // -> true
orbipin.state.list(prefix?)                         // -> { [key]: value }
orbipin.surface.publish({ key?, title, presentations?, view, expiresAt? }) // -> Surface
orbipin.surface.update(id, { title?, presentations?, view?, expiresAt? })  // -> Surface
orbipin.surface.end(id, { view? })                  // -> Surface
orbipin.surface.get(id)                             // -> Surface | null
orbipin.surface.list()                              // -> Surface[]
orbipin.secret(name)                                // -> string | null
orbipin.log(message, data?)                         // -> true
```

### Surfaces

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/v1/surfaces?status=active` | `{surfaces: Surface[]}` |
| `POST /api/v1/surfaces` | 发布 Surface（agent/admin）；body `{key?, title, presentations?, view, expiresAt?}` |
| `GET /api/v1/surfaces/{id}` | Surface |
| `PUT /api/v1/surfaces/{id}` | 更新 `{title?, presentations?, view?, expiresAt?}` |
| `POST /api/v1/surfaces/{id}/end` | 结束 `{view?}`（可带最终视图） |

### Events 与 WebSocket

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/v1/events?limit=100&before=<id>&type=&programId=&surfaceId=` | `{events: Event[]}`，按时间倒序 |
| `GET /api/v1/ws?token=<token>` | WebSocket 实时消息 |

Event：

```json
{
  "id": "evt_...",
  "type": "program.run",
  "level": "info",
  "programId": "prg_...",
  "surfaceId": null,
  "deviceId": null,
  "message": "completed",
  "data": {},
  "createdAt": "2026-12-17T06:10:00Z"
}
```

事件类型：`surface.published`、`surface.updated`、`surface.ended`、`surface.expired`、`action.received`、`program.run`、`program.failed`、`job.skipped`、`program.log`、`delivery`、`device.paired`、`device.token_updated`、`live_activity.started`、`live_activity.ended`。

WebSocket 服务端消息：

```json
{"type":"surface.updated","surface":{...}}
{"type":"surface.ended","surface":{...}}
{"type":"event","event":{...}}
{"type":"device.updated","device":{...}}
{"type":"program.updated","program":{...}}
```

客户端收到 `surface.*` 后应更新缓存 / 重载小组件并协调 Live Activity；重连后通过 HTTP 拉取最新状态，不依赖不丢消息保证。

### Devices 与配对

| 方法与路径 | 说明 |
| --- | --- |
| `POST /api/v1/pairing-codes` | 生成一次性配对码 `{code, expiresAt}`（10 分钟有效） |
| `POST /api/v1/pair` | 无需认证：`{code, name, platform, model?, osVersion?, capabilities?}` → `{device, token}` |
| `GET /api/v1/devices` | `{devices: Device[]}` |
| `PATCH /api/v1/devices/{id}` | 修改 `{name?}` |
| `DELETE /api/v1/devices/{id}` | 吊销设备及 Token，结束其 Live Activity 记录 |
| `GET /api/v1/device/state` | 设备认证：`{device, surfaces, serverTime}`，仅未过期 active Surface |
| `POST /api/v1/device/push-tokens` | 设备认证：`{kind: "app"\|"widget"\|"live_activity_start", token}` |
| `POST /api/v1/device/live-activities` | 设备认证：`{surfaceId, activityId, pushToken}` |
| `DELETE /api/v1/device/live-activities/{activityId}` | 设备认证 |
| `POST /api/v1/actions` | 设备认证：`{surfaceId, actionId, params?, requestId?}` → `202 {eventId, jobId?, triggered}` |

Device：

```json
{
  "id": "dev_...",
  "name": "iPhone",
  "platform": "ios",
  "model": "iPhone 17 Pro",
  "osVersion": "26.0",
  "capabilities": {"widgets": true, "liveActivities": true, "dynamicIsland": true},
  "online": true,
  "lastSeenAt": "2026-12-17T06:10:00Z",
  "createdAt": "2026-12-17T05:00:00Z",
  "revokedAt": null,
  "push": {"app": false, "widget": true, "liveActivityStart": true, "updatedAt": "..."}
}
```

### Webhook

`POST /api/v1/hooks/{key}`，无需认证，body 为任意 JSON（≤ 64 KB）。命中 enabled 的 `webhook` Trigger 后入队并返回 `202 {"accepted": true}`；未知 key 返回 404。

### Settings、Token 与凭据（admin）

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/v1/settings` | `{version, serverTime, publicUrl, apns:{configured, environment, topic}, limits:{...}}` |
| `GET /api/v1/tokens` | Token 元数据列表（不含明文） |
| `POST /api/v1/tokens` | `{name}` → 创建 agent token，返回一次明文 `{id, name, kind, token, createdAt}` |
| `DELETE /api/v1/tokens/{id}` | 吊销非 admin Token |
| `GET /api/v1/secrets` | 凭据名称列表 `{secrets: [{name, updatedAt}]}`（不返回值） |
| `PUT /api/v1/secrets/{name}` | `{value}` 写入或覆盖 |
| `DELETE /api/v1/secrets/{name}` | 删除 |

## 服务端执行与权限

- Program 在独立 Runtime（moejs，纯 Go）中执行；每次运行有超时（默认 8 秒）、内存上限（默认 32 MiB）与源码上限（64 KB）。
- 状态、Surface、凭据访问都按 `programId` 隔离；`fetch` 仅允许 `permissions.http` 白名单主机（含重定向校验），响应体上限 1 MiB。
- 程序自身无法修改权限、触发凭据或访问其他程序数据。
- 调度任务带唯一幂等键：`trigger:<triggerId>:<scheduledAtMs>` 或 `action:<triggerId>:<requestId>`；重启后租约过期可恢复，同一任务不会重复入队。
- 错过的时间槽只补一次最新槽位，不批量补跑；过期任务标记 `skipped`。
- APNs 未配置时投递记录标记 `skipped`（dry-run），不伪造成功。
