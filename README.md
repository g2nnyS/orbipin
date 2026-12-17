# OrbiPin

面向 Apple 生态的 Agent 可编程中间层（BYOA）：Agent 通过 Skill 部署程序与声明式界面，OrbiPin 负责执行、保存状态、APNs 推送和原生渲染；会话结束后，程序继续在小组件、锁屏、灵动岛、实时活动与 Mac 菜单栏上运行。

完整构想见 [OrbiPin.md](OrbiPin.md)。校园课表只是参赛演示场景之一，产品本身不包含任何垂直功能。

## 仓库结构

```text
orbipin/
├── server/        Go 单二进制：HTTP API、WebSocket、SQLite、调度、moejs 运行时、APNs、内嵌 Dashboard
├── web/           React + TypeScript + Tailwind + shadcn/ui 风格 Dashboard
├── apple/         SwiftUI Multiplatform 客户端、WidgetKit / ActivityKit 扩展、App Intents
├── protocol/      API 与 View Schema（JSON Schema + 样例）
├── skills/        SKILL.md（由 Go Server 在 /skill.md 动态注入本机 URL 后提供）
├── examples/      campus-schedule、github-release 与部署脚本
└── docs/          Apple 能力核对、第三方依赖、开发日志
```

## 快速开始

环境：Go 1.25+、Node 20+ / pnpm、Xcode 26+（仅构建 Apple 客户端需要）。

```sh
make build                 # 构建 Dashboard、复制到 server 内嵌目录、编译 bin/orbipin
./bin/orbipin -addr :8787  # 首次启动会生成 data/bootstrap-token 并打印
```

1. 打开 `http://127.0.0.1:8787`，用 `data/bootstrap-token` 登录 Dashboard。
2. Agent 只需要拉取并阅读 `http://<server>/skill.md`（或 `GET /api/v1/skill` 获取 JSON），其中已包含实际 API Base URL。
3. 部署示例：

```sh
export ORBIPIN_URL=http://127.0.0.1:8787
export ORBIPIN_TOKEN="$(cat data/bootstrap-token)"
node examples/deploy.mjs campus-schedule --config "$(cat examples/campus-schedule/schedule.json)"
node examples/deploy.mjs github-release --config '{"repo":"oines/astral","workflow":"release.yml"}'
```

## 配置

| 环境变量 / 参数 | 说明 |
| --- | --- |
| `ORBIPIN_ADDR` / `-addr` | 监听地址，默认 `:8787` |
| `ORBIPIN_DATA_DIR` / `-data-dir` | 数据目录，默认 `./data`，SQLite 为 `orbipin.db` |
| `ORBIPIN_PUBLIC_URL` / `-public-url` | 对外地址，用于注入 `/skill.md`、Webhook 链接；留空则按请求 Host 推导 |
| `ORBIPIN_ADMIN_TOKEN` / `-admin-token` | 首次启动自定义管理员 Token（否则随机生成） |
| `ORBIPIN_APNS_KEY_FILE` / `-apns-key-file` | APNs `.p8` 私钥路径 |
| `ORBIPIN_APNS_KEY_ID` / `-apns-key-id` | Key ID |
| `ORBIPIN_APNS_TEAM_ID` / `-apns-team-id` | Team ID |
| `ORBIPIN_APNS_TOPIC` / `-apns-topic` | 客户端 Bundle ID（用于 `.push-type.widgets` / `.push-type.liveactivity`） |
| `ORBIPIN_APNS_ENV` / `-apns-env` | `sandbox`（默认）或 `production` |

未配置 APNs 时服务仍可完整运行：每次投递都会在 Events / delivery 日志中记录为 `skipped`，不伪造成功。

## 设计约定

- **通用内核**：Server、Dashboard、Apple 客户端不包含任何场景专属逻辑；所有场景都是 Program + View + Trigger。
- **声明式原生 UI（View v2）**：客户端只解释 `protocol/schema/view.schema.json` 的通用原语，不执行 Agent 下发的代码；未知节点或越界字段返回 `invalid_view`。
- **通用原生 Renderer**：布局 `hstack/vstack/zstack/grid/spacer/divider`、内容 `text/symbol/image/shape/badge`、数据 `timer/date/progress/gauge/sparkline`、交互 `button/toggle/link`；支持 `data` + `$ref` 声明式数据绑定、`when` 条件显示、`frame/padding` 尺寸约束、受控字体/颜色/对齐与 16 个独立展示面变体（Widget 四尺寸、锁屏三形态、Live Activity 锁屏、灵动岛 7 个区域/形态、菜单栏）。Web 预览与 Apple 原生端共用同一套能力约束与降级规则。
- **交互**：按钮/开关通过预编译 App Intent 回传 `actionId + params`；Server 记录 `action.received` 并触发对应 `action` Trigger。
- **Live Activity 4 KB**：只计算 `root`、`data`、`lockScreen` 与 7 个灵动岛变体；超限返回 `view_too_large_for_live_activity`。
- **文档核对**：Apple 平台能力结论见 [docs/apple-capabilities.md](docs/apple-capabilities.md)，未验证项明确标出。
- **低耦合高内聚**：各端围绕 `protocol/` 协作；`server/internal/runtime.Host` 隔离运行时与业务；Dashboard 与 Apple 端均只通过 HTTP/WS 访问 Server。

## 本地化（i18n）

- Web Dashboard 与 Apple 客户端支持 **English / 简体中文**，按系统语言自动选择（系统首选语言为中文 → 中文，否则英文），不提供手动切换。
- Web 通过 `navigator.languages[0]` 判断并设置 `<html lang>`；Apple 端使用 `en` + `zh-Hans` 本地化资源，覆盖 App、小组件配置、App Intent 与 Live Activity 文案。
- 卡片内容属于 Agent 数据，不做翻译。Server API 错误码与 `/skill.md` 保持英文，面向开发者与 Agent。

## 测试与验证

```sh
go test ./...              # 协议校验、调度幂等/重启/租约恢复、权限、动作、WebSocket、示例程序端到端
cd web && pnpm typecheck && pnpm build
cd apple && xcodegen generate && xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' build CODE_SIGNING_ALLOWED=NO
cd apple && xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' test CODE_SIGNING_ALLOWED=NO   # 共享核心逻辑测试
```

Apple 客户端结构、签名/APNs 配置、构建命令与真机待验证项见 [apple/README.md](apple/README.md)。

## 文档

- [protocol/README.md](protocol/README.md) — 协议与 View v2 完整契约
- [docs/apple-capabilities.md](docs/apple-capabilities.md) — Apple 能力核对与真机清单
- [examples/README.md](examples/README.md) — 示例程序与配置
- [docs/third-party.md](docs/third-party.md) — 第三方依赖记录
- [docs/development-log.md](docs/development-log.md) — 开发过程记录
