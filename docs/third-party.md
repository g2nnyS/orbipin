# 第三方依赖

## Server (Go)

| 依赖 | 用途 | 说明 |
| --- | --- | --- |
| `modernc.org/sqlite` | 内嵌 SQLite | 纯 Go 实现，`CGO_ENABLED=0` 可构建单二进制 |
| `github.com/MoeForge/moejs` v0.1.1 | JS 运行时 | 纯 Go ES Module 运行时；按版本缓存 Module，每次运行独立 Runtime，设置 32 MiB 内存上限与 8s 超时；不将引擎视为安全沙箱 |
| `github.com/gorilla/websocket` | WebSocket | Dashboard 与 Apple 客户端的实时事件流 |
| 标准库 `net/http` | HTTP/2 APNs 客户端、ES256 JWT | 无额外 APNs SDK；按官方文档实现 token-based 认证 |

APNs 未配置时不会发起外部请求；配置后仅连接 Apple 文档列出的 sandbox/production 主机（HTTP/2 + TLS 1.2+）。

## Web Dashboard

| 依赖 | 用途 |
| --- | --- |
| React 19 + TypeScript + Vite 6 | 前端框架与构建 |
| Tailwind CSS 3.4 | 原子样式与 Design Tokens 映射 |
| shadcn/ui 组件模式（`components/ui/*`） | Button / Input / Badge / Switch / Dialog / Tabs，基于 Radix Primitives |
| `@radix-ui/react-dialog`、`react-switch`、`react-tabs`、`react-slot` | 无障碍交互原语 |
| `lucide-react` | 图标 |
| `class-variance-authority`、`clsx`、`tailwind-merge` | 变体与类名合并 |

Dashboard 自实现 View 预览渲染器（`src/components/SurfacePreview.tsx`），与 Apple 端渲染器共享语义色与组件语义。

## Apple 客户端

- 仅使用系统框架：SwiftUI、WidgetKit、ActivityKit、App Intents、Foundation、Network/URLSession。
- 构建工具：XcodeGen（生成 `.xcodeproj`，不进入运行时依赖）。
- 本地化：`Localizable.xcstrings` / `Localizable.strings`（English、zh-Hans）。

## 开发与测试工具

- Go `testing`、`httptest`；`server/internal/api/*_test.go` 覆盖协议、调度、动作、权限、WebSocket 与示例程序。
- TypeScript `tsc` 类型检查；Vite 生产构建。
- Playwright（仅本地验证使用，不进入仓库依赖）用于 Dashboard 中英文界面与 WebSocket 实测。
- Xcode `xcodebuild` 用于 iOS 模拟器构建与测试。

## 资产与许可

- 项目内未引入需署名许可的图片、字体或音频资产；界面字体使用系统字体。
- 示例程序中的课表时间为演示数据，不来自真实个人日历。
