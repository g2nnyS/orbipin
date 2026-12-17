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

声明式原生界面（当前 `version: 2`）。客户端预置渲染器只解释以下原语，不执行任何下发代码；数据绑定与条件显示均为静态声明，不含表达式或脚本。

```json
{
  "version": 2,
  "data": { "title": "…", "progress": 0.35, "arrived": false },
  "root": { "type": "vstack", "gap": 8, "children": [] },
  "variants": {
    "widgetSmall": { "...": "Node" },
    "widgetMedium": {},
    "widgetLarge": {},
    "widgetExtraLarge": {},
    "lockScreen": {},
    "lockScreenCircular": {},
    "lockScreenRectangular": {},
    "lockScreenInline": {},
    "islandMinimal": {},
    "islandCompactLeading": {},
    "islandCompactTrailing": {},
    "islandExpandedLeading": {},
    "islandExpandedTrailing": {},
    "islandExpandedCenter": {},
    "islandExpandedBottom": {},
    "menuBar": {}
  }
}
```

- `root` 必填，作为未提供对应变体时的通用布局。
- `variants` 可选；Agent 可为每个展示面（Widget 尺寸、锁屏、灵动岛各区域、菜单栏）独立定义布局。
- `data` 可选：最多 32 个键，键名匹配 `^[a-zA-Z_][a-zA-Z0-9_]{0,31}$`；值只能是字符串（≤512 字符）、有限数字（±1e9）、布尔或数字数组（≤60 项）。
- **数据绑定**：可绑定属性可写成 `{"$ref": "dataKey"}`，服务端校验与客户端渲染前都会替换为 `data` 中对应值。绑定键必须存在，解析后的值必须满足字段类型、枚举、长度与范围约束。`gap`、`align`、`columns`、`minLength`、`frame`、`padding`、`maxLines`、`fit`、`cornerRadius`、`shape.kind` 属于结构字段，不可绑定；`button`/`toggle` 的 `params` 值也支持 `$ref`（解析后必须是字符串）。
- **条件显示**：任意**非根**节点可带 `when`；条件为 false 时该节点在布局前被移除（间距随之收缩）。根节点与变体根节点不允许 `when`。

```json
{"ref": "arrived", "op": "eq", "value": false}
{"all": [{"ref": "score", "op": "gte", "value": 60}, {"not": {"ref": "hidden"}}]}
```

- `op`：`truthy`（默认）、`exists`、`eq`、`ne`、`gt`、`gte`、`lt`、`lte`。
- `ref` 指向 `data` 键；键缺失时 `exists`、`truthy` 与所有比较均为 false。
- `truthy`：布尔真、非零数字、非空字符串、非空数组为真。
- `eq`/`ne` 仅比较字符串/数字/布尔且类型必须一致；`gt`/`gte`/`lt`/`lte` 仅用于数字。
- 组合：`{"all": [...]}`、`{"any": [...]}`（1–8 项）、`{"not": {...}}`；嵌套深度 ≤4，单个 `when` 最多 16 个叶条件。
- 校验时，若 `ref` 指向的键存在，操作与 value 类型必须与该 `data` 值匹配。

### 通用属性

所有节点均支持：

| 字段 | 说明 |
| --- | --- |
| `when` | 条件显示（仅非根节点） |
| `frame` | 尺寸约束：`width`/`height` 为 `8..400` 整数点值或 `"fill"`（占满可用空间）；`minWidth`/`maxWidth`/`minHeight`/`maxHeight` 为 `0..400` 整数。数值 `width`/`height` 不能与同轴 `min/max` 同用；`"fill"` 可配合 `min/max`；`max ≥ min`。`image` 与 `shape` 必须同时给出 `width` 与 `height`。 |
| `padding` | 内边距 token：`0 | 4 | 8 | 12 | 16 | 20 | 24`；先加内边距再应用外框 `frame`。 |

### 样式与枚举

- `color`：`text`（默认）、`muted`、`brand`、`accent`、`success`、`warning`、`danger`
- `style`（文本/计时/日期字体）：`largeTitle`、`title`、`headline`、`subheadline`、`body`（默认）、`callout`、`footnote`、`caption`、`code`
- `weight`：`regular`、`medium`、`semibold`、`bold`（省略时使用该文本样式的系统默认字重，例如 `headline` 为 semibold）
- `design`：`default`（默认）、`rounded`、`serif`、`monospaced`
- `align`（文本/网格）：`leading`（默认）、`center`、`trailing`
- `hstack.align`：`top`、`center`（默认）、`bottom`
- `vstack.align`：`leading`（默认）、`center`、`trailing`
- `zstack.align`：`topLeading`、`top`、`topTrailing`、`leading`、`center`（默认）、`trailing`、`bottomLeading`、`bottom`、`bottomTrailing`
- `gap`：`0 | 4 | 8 | 12 | 16 | 20 | 24`（布局默认 8；`zstack` 无 `gap`）
- `tone`：`neutral`（默认）、`brand`、`success`、`warning`、`danger`
- `symbol.size`：`small`、`medium`（默认）、`large`
- `button.style`：`primary`、`secondary`（默认）、`plain`
- `gauge.style`：`circular`（默认）、`linear`
- `image.fit`：`fit`（默认）、`fill`；`image.cornerRadius`：`none`（默认）、`small`、`medium`、`large`、`full`
- `shape.kind`：`rectangle`（默认）、`roundedRectangle`、`circle`、`capsule`；`shape.cornerRadius`：`small`、`medium`、`large`（默认 `medium`，仅圆角矩形使用）
- `timer.direction`：`down`（默认）、`up`
- `date.format`：`time`（默认）、`date`、`relative`、`offset`

### 原语

布局：

| type | 字段 | 说明 |
| --- | --- | --- |
| `hstack` | `children`（必填，≤24）；`gap`（默认 8）；`align`（默认 `center`） | 水平栈 |
| `vstack` | `children`（必填，≤24）；`gap`（默认 8）；`align`（默认 `leading`） | 垂直栈 |
| `zstack` | `children`（必填，≤24）；`align`（默认 `center`） | 叠放；可配合 `shape` 作为背景 |
| `grid` | `children`（必填，≤24）；`columns`（1–4，默认 2）；`gap`（默认 8）；`align`（默认 `leading`） | 等宽网格，行优先排列 |
| `spacer` | `minLength`（0–200，默认 0） | 弹性占位；栈内沿主轴扩展，单独/叠放时双向扩展 |
| `divider` | — | 系统分割线 |

内容：

| type | 字段 |
| --- | --- |
| `text` | `text`（必填，1–240 字符）；`style`；`weight`；`design`；`color`；`align`；`maxLines`（1–4） |
| `symbol` | `name`（必填，SF Symbol 名，≤80）；`size`；`weight`；`color` |
| `image` | `source`（必填）与 `frame`（必填，含 `width`/`height`）：`{"kind":"url","url":"https://…"}` 或 `{"kind":"asset","name":"资源名"}`；`fit`；`cornerRadius`；`alt`（无障碍标签，≤80） |
| `shape` | `frame`（必填，含 `width`/`height`）；`kind`；`color`（默认 `muted`）；`opacity`（0.05–1，默认 1）；`cornerRadius` |
| `badge` | `text`（必填，1–40 字符）；`tone`（默认 `neutral`） |

数据：

| type | 字段 |
| --- | --- |
| `timer` | `target`（必填，RFC 3339）；`direction`；`style`；`weight`；`design`；`color`。使用系统原生计时文本（SwiftUI `Text(timerInterval:…)`），不轮询服务器。 |
| `date` | `date`（必填，RFC 3339）；`format`（默认 `time`）；`style`；`weight`；`design`；`color`。使用系统日期样式；`relative`/`offset` 由系统自动刷新。 |
| `progress` | `value`（必填，0–1）；`color`（默认 `brand`） |
| `gauge` | `value`（必填，0–1）；`style`（默认 `circular`）；`color`（默认 `brand`） |
| `sparkline` | `values`（必填，1–60 个数字，每项 ±1e9）；`style`（`line` 默认 \| `bar`）；`color`（默认 `brand`）；建议设置 `frame.height`（缺省按 24pt 高度渲染）；单值时画中线/半高柱。 |

交互：

| type | 字段 |
| --- | --- |
| `button` | `label`（必填，1–40 字符）；`actionId`（必填，1–80，非空白）；`params`（≤16 项，字符串值 ≤256）；`style`；`symbol`；`disabled`（默认 false）。瞬时动作，不保持按下状态。 |
| `toggle` | `label`（必填）；`isOn`（必填 bool）；`actionId`（必填）；`params`；`symbol`。仅用于布尔状态；系统乐观切换，以服务端回传状态为准。 |
| `link` | `label`（必填）；`url`（必填，≤1024；允许 `https`、`http`、`orbipin`、`mailto`、`tel`）；`symbol`。 |

### 变体与降级

| 变体 | 展示面 | 缺失时回退 |
| --- | --- | --- |
| `widgetSmall` / `widgetMedium` / `widgetLarge` / `widgetExtraLarge` | WidgetKit 系统小组件（`systemSmall`…`systemExtraLarge`；extraLarge 仅 iPad/Mac/Vision Pro，iPhone 不支持） | `root` |
| `lockScreenCircular` / `lockScreenRectangular` / `lockScreenInline` | 锁屏 accessory 小组件（`accessoryCircular` / `Rectangular` / `Inline`） | `root` |
| `lockScreen` | Live Activity 锁屏 / 横幅（iPhone、iPad、StandBy、非灵动岛设备横幅） | `root` |
| `islandMinimal` | 灵动岛最简形态（多活动并存、StandBy 顶部） | `root` |
| `islandCompactLeading` / `islandCompactTrailing` | 灵动岛紧凑态左右区域；`Trailing` 缺失时不渲染 | `Leading` → `islandMinimal` → `root`；`Trailing` 无回退 |
| `islandExpandedLeading` / `Trailing` / `Center` / `Bottom` | 灵动岛展开态四个独立区域 | 四者都未定义时把 `lockScreen`（否则 `root`）放入 `Bottom`；仅定义部分时其余留空 |
| `menuBar` | macOS App 菜单栏状态项（`MenuBarExtra`；WidgetKit 没有 menuBar family） | `root` |

### 展示面能力约束与合理降级

按当前 Apple 官方文档（核对日期 2026-12-17，详见 `docs/apple-capabilities.md`）：

| 展示面 | 按钮/开关 | 链接 (`link`) | 远程图片 URL | 约束 |
| --- | --- | --- | --- | --- |
| 系统 Widget 四尺寸 | 支持（iOS 17+，`AppIntent`；锁屏设备需解锁） | `systemSmall` 及以上支持 | 支持（Widget 时间线加载时预取并缓存，失败显示占位） | 仅 WidgetKit 支持的 SwiftUI 视图；无滚动列表/文本输入 |
| `lockScreenCircular` / `lockScreenRectangular` | 支持（iPhone/iPad） | 仅 `Rectangular`；`Circular` 降级为静态文本 | 支持（预取缓存；锁屏 vibrant 单色渲染） | 空间极小；强制单行文本；`Circular` 圆形裁切 |
| `lockScreenInline` | 不支持 → 静态摘要 | 不支持 → 静态摘要 | 不支持 | 单行：提取节点树第一个文本/计时/日期与 SF Symbol，输出系统 `Label`/`Text` |
| `lockScreen`（Live Activity） | 支持（`LiveActivityIntent`，App 进程执行；锁屏设备需解锁） | 支持 | 不联网：显示本地缓存图，否则占位 | 高度超过 160pt 可能被系统截断；无网络；活跃上限 8 小时，结束后锁屏最多保留 4 小时 |
| `islandMinimal` / 紧凑态左右区域 | 不支持 → 静态标签 | 不支持 → 静态文本 | 仅本地缓存图，否则占位 | 受限宽度需适配 28pt 圆形区域；单行截断；点击整块打开 App |
| 灵动岛展开态四区域 | 支持（iOS 17+） | 支持 | 仅本地缓存图，否则占位 | 不可自定义背景色；动画 ≤2s |
| `menuBar` | 不支持 → 静态标签 | 不支持 → 静态文本 | 占位（不联网） | 单行图标 + 短文本；macOS App 状态项 |

通用降级规则：

- 不支持交互的展示面：`button` 渲染为静态标签（保留 `disabled` 透明度），`toggle` 渲染为不可点击的静态开关，`link` 渲染为普通文本；节点保留，布局稳定。
- 不支持远程图片的展示面：`image`（`kind: url`）渲染为带尺寸约束的中性圆角占位（SF Symbol `photo` / 等价图标）；`asset` 缺失时同样占位。
- 紧凑/单行展示面（`island*Compact*`、`islandMinimal`、`menuBar`、`lockScreenInline`、`lockScreenCircular`）：未指定 `maxLines` 的 `text` 默认单行截断；`lockScreenInline` 折叠为单行摘要；其余元素由系统或渲染器省略，不报错。
- 未知/缺失变体按上表回退，不因缺少某个展示面布局而拒绝 Surface。
- Live Activity `content-state` 只携带 `root`、`data`、`lockScreen` 与 7 个灵动岛变体；`widget*`、`lockScreenCircular/Rectangular/Inline`、`menuBar` 不进入实时活动载荷，也不计入 4 KB 限制。

约束与校验：

- 单文档序列化后 ≤32 KB；节点总数 ≤256；嵌套深度 ≤12；单容器子节点 ≤24；`params` ≤16 项。
- Surface 含 `live_activity` 时，服务端按 Apple 推送格式计算 `content-state` 与 `attributes` 的序列化体积（含过滤后的 `root`、`data`、锁屏与灵动岛变体）；超过 4096 字节返回 `view_too_large_for_live_activity`（含实际字节数）。
- 未知 `type`/字段、枚举越界、绑定缺失或解析后类型不符、条件类型不符、帧约束非法、`image`/`shape` 缺少 `frame` 等均返回 `invalid_view`。
- 交互原语不携带代码，只有 `actionId` 与字符串参数；客户端不执行任何下发脚本。

完整 JSON Schema 见 `schema/view.schema.json`，示例见 `examples/sample-surface.json`。

## Surface

```json
{
  "id": "srf_...",
  "programId": null,
  "key": "next-class",
  "title": "人工智能技术基础",
  "presentations": ["widget", "live_activity"],
  "view": { "version": 2, "root": { "type": "spacer" } },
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
  "view": { "version": 2, "root": {} },
  "updatedAt": "2026-12-17T06:10:00Z"
}
```

当 Surface 同时包含 `widget` 与 `live_activity` 时，Live Activity 的 `view` 只携带 `root`、`data` 以及 `lockScreen`、`islandMinimal`、`islandCompactLeading`、`islandCompactTrailing`、`islandExpandedLeading`、`islandExpandedTrailing`、`islandExpandedCenter`、`islandExpandedBottom` 变体；`widget*`、`lockScreenCircular/Rectangular/Inline`、`menuBar` 不会进入 `content-state`，也不计入 4 KB 限制。

客户端本地创建 Live Activity 时同样编码上述过滤后的原始视图 JSON（保留 `data` 与 `$ref`，不展开绑定值），因此客户端实际编码体积与服务端的 4 KB 校验口径一致。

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
