# 开发过程记录

## 2026-12-17

### 0. 规格与核对
- 通读 `OrbiPin.md`，明确三层时间解耦：创建时（Agent 部署）→ 运行时（Go Server 自主执行）→ 展示时（Apple 通用渲染器）。
- 新增设计语言、文案红线、通用场景定位、低耦合高内聚与 Apple 文档核对纪律。
- 核对 Apple 官方文档并写入 `docs/apple-capabilities.md`：
  - 小组件与 Live Activity 的 `Button` / `Toggle`、支持的尺寸与锁屏解锁限制。
  - `AppIntent` 在小部件扩展进程、`LiveActivityIntent` 在 App 进程；`perform()` 返回后系统强制重载 Timeline。
  - WidgetKit 推送（`widgets` push type）与 ActivityKit 推送（`liveactivity`、start/update/end、`attributes-type`、`input-push-token`）。
  - Live Activity 4 KB 数据上限、8h 活跃/锁屏 4h 保留；APNs JWT 20–60 分钟刷新窗口与 4096 字节请求上限。
- 实测确认 `MoeForge/moejs` 可用（纯 Go、ES Modules、Hook 调用、内存上限与 `Interrupt`），并按其 API 封装 `runtime.Engine`。

### 1. 协议（protocol/）
- 冻结 v1 契约：Program / Trigger / Surface / View / Event / Device / Token / 配对 / Webhook / 设置 / Secrets。
- 定义受控 View Schema（12 种节点原语，枚举与参数长度约束），并加入 JSON Schema 与示例 Surface。

### 2. Go Server
- 模块：`model`、`view`、`store`(SQLite/WAL)、`runtime`(moejs)、`core`(调度/投递/宿主)、`apns`、`api`、`webui`、`cron`。
- 持久化调度：`jobs` 幂等键（`trigger:<id>:<slot>`、`action:<id>:<requestId>`）、租约恢复、错过时间槽折叠为一次、过期任务 skip。
- 权限：`permissions.http` 主机白名单（含重定向校验）、`state`/`surfaces` 开关、`secrets` 白名单；程序无法自行扩权。
- APNs：ES256 JWT（45 分钟缓存）、HTTP/2、WidgetKit 与 ActivityKit 负载构造；未配置时记录 `skipped`。
- WebSocket 事件流、配对码、设备 Token、动作回传、Webhook、Token/凭据管理。
- Skill 托管：`skills/SKILL.md` 通过 `go:embed` 打包，`GET /skill.md` 与 `GET /api/v1/skill` 动态注入 Server URL。
- 修复：日志中间件包装 ResponseWriter 需实现 `http.Hijacker`（WebSocket 升级）；设备在线态仅由 WebSocket 连接决定。
- Live Activity 数据裁剪：仅保留 `root` 与 4 个 Live 变体参与 4 KB 校验与 APNs 投递，避免 widget 变体挤占额度。

### 3. 测试
- Go 测试覆盖：token/鉴权、程序生命周期、动作幂等、调度重启与错过槽位、租约恢复、Surface 过期/幂等、View/4 KB 校验、权限/fetch/secret、Webhook、WebSocket、APNs JWT/负载。
- `examples_test.go` 以模拟时钟与本地桩服务端到端验证课表与 Release 示例（含换教室、到课按钮、Live Activity 结束、ICS 同步失败、失败重试按钮、成功结束卡片）。

### 4. Web Dashboard
- React 19 + Vite + Tailwind + shadcn/ui 风格组件，五个页面 + 登录 + 实时 WebSocket 刷新。
- Programs：列表与最近执行、详情源码/权限/触发器/版本编辑与删除；Surfaces：多尺寸预览（小/中/大/锁屏/灵动岛/菜单栏）与结束；Devices：配对码弹窗、重命名/吊销；Events：实时过滤与 JSON 展开；Settings：Token、凭据、Skill URL、服务器状态。
- 视觉：中性色、细边框、紧凑密度、无渐变/发光/装饰卡片；浅/深色模式。
- i18n：英文与简体中文，按系统首选语言自动切换（`navigator.languages[0]`），`<html lang>` 同步；日期相对时间与触发器摘要本地化。
- 用 Playwright 实测中英文界面、实时连接（Live/实时）与截图走查；修复日志中间件导致的 WebSocket 500。

### 5. Examples
- `campus-schedule`：widget + Live Activity 分离 Surface；提前 10 分钟（早八 20 分钟）上岛；换教室更新并保留原教室；上课切下课倒计时；下课结束实时活动；我到了动作；ICS 解析与缓存回退；测试时钟徽章。
- `github-release`：轮询工作流运行；显示阶段/步骤与 Jobs 完成数；失败定位 job/step，提供重试失败与日志链接；成功结束卡片；同步失败保留上次视图并显示上次同步时间。

### 6. Apple 客户端
- SwiftUI Multiplatform + WidgetKit / ActivityKit / App Intents，本地化 en / zh-Hans（详见 `apple/README.md`）。真机签名、APNs 投递、锁屏交互等待真机验收。

### 7. 通用原生 Renderer 扩展（View v2）
- 核对 2026-10-13 版 Widgets / Live Activities HIG 与当前 Xcode 26.3 / iOS 26.2 SDK，补齐展示面约束：系统四尺寸（extraLarge 仅 iPad/Mac）、锁屏 accessory 三形态、Live Activity 必须全呈现支持、Lock Screen 160pt 截断、compact/minimal 28pt 受限宽度、无网络与 4KB/8h+4h 限制、菜单栏无 WidgetKit family（macOS 用 `MenuBarExtra`）、动态日期/计时由系统刷新、WidgetKit 视图白名单与远程图片限制。
- 协议升级为 View `version: 2`：新增布局 `hstack/vstack/zstack/grid`、内容 `image/shape`、数据 `date/sparkline` 与既有 `text/symbol/timer/progress/gauge/badge`、交互 `button/toggle/link`；支持 `data` + `{"$ref":…}` 声明式绑定与 `when` 条件显示（静态、无表达式/脚本）；`frame`/`padding` 通用尺寸约束；受控字体（9 档字号、4 字重、4 设计）、7 语义色、对齐/间距 token；16 个独立变体（Widget 四尺寸、锁屏三形态、Live Activity 锁屏、灵动岛 minimal/compact 左右/expanded 四区域、菜单栏）与明确回退规则。
- Server：重写 `view.Validate`（数据绑定解析与类型回查、条件语法/类型校验、frame 约束、image/shape 强制尺寸、URL scheme 白名单、节点/深度/子节点/条件数量限制）；Live Activity 过滤视图保留 `data` 与 7 个灵动岛变体并排除锁屏 widget 变体，4KB 校验对齐 Apple 文档。
- Web：新增 `lib/view.ts`（类型、绑定/条件解析、变体回退、能力约束、内联摘要），重写 `SurfacePreview` 覆盖全部原语与降级；Surfaces 页新增 12 种预览模式（含圆形/矩形/单行锁屏、灵动岛 compact 左右合并与 expanded 四区域、超大号），Playwright 逐模式截图走查。
- Apple：共享 `OrbiPinCore` 重写 `ViewDocument`（JSONValue 层解析绑定/条件、`ViewNode` 公共属性 + NodeKind、16 变体回退、能力矩阵 `OrbiViewCapabilities`、图片 URL 收集），新增 `ImageCache`（Timeline 预取、降采样 PNG 缓存）；`OrbiPinUI` 重写 `NodeView` 覆盖全部原生原语与降级、锁屏内联摘要；Widgets 扩展支持系统四尺寸 + accessory 三形态；Live Activity 按灵动岛四区域独立渲染；示例程序与样例 Surface 全量迁移 v2。
- 测试：Go 新增 View 绑定/条件/frame/新原语/4KB 用例；Apple 新增解析/绑定/回退/能力矩阵/全节点往返测试（macOS 逻辑测试 14 项通过），iOS App + Widgets 扩展构建通过；Web typecheck/build 通过。
