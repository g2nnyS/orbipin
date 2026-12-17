# OrbiPin Apple 客户端

iOS 与 macOS 共享同一套核心与渲染层，只由薄壳完成系统集成。渲染器只解释 Server 下发的声明式 View 文档，不执行任何客户端动态代码。

## 目录结构

| 路径 | 目标 | 说明 |
| --- | --- | --- |
| `OrbiPinCore/Sources` | `OrbiPinCore`（iOS + macOS） | 协议模型、View 文档解析、API 客户端、设备会话、WebSocket、共享存储、Live Activity Attributes、动作执行 |
| `OrbiPinUI/Sources` | `OrbiPinUI`（iOS + macOS） | 原生 SwiftUI Renderer、语义色板、字体排版、按钮/开关标签 |
| `OrbiPinApp/Sources` | `OrbiPin`（iOS App） | 配对、卡片列表、Live Activity 协调、APNs 注册 |
| `OrbiPinWidgets/Sources` | `OrbiPinWidgets`（iOS Widget Extension） | 桌面/锁屏 Widget、Live Activity（锁屏 + 灵动岛）、Widget 配置 Intent |
| `OrbiPinIntents` | App / Widgets 共享 | 预编译 `AppIntent` / `LiveActivityIntent`，用于 Widget 与实时活动内的交互 |
| `OrbiPinMac/Sources` | `OrbiPin`（macOS App） | 配对、卡片预览、菜单栏入口 |
| `OrbiPinCore/Tests` | `OrbiPinCoreTests` | View 文档解析/编码、实时活动 ContentState、请求构造、共享存储等单元测试 |
| `project.yml` | XcodeGen 工程定义 | 修改后执行 `xcodegen generate` 重新生成 `OrbiPin.xcodeproj` |

## 构建与测试

```bash
cd apple
xcodegen generate
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' build CODE_SIGNING_ALLOWED=NO
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' test CODE_SIGNING_ALLOWED=NO
```

macOS 目标：

```bash
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' build CODE_SIGNING_ALLOWED=NO
```

签名与 App Group / 推送能力需要在 Xcode 中为各 Target 选择自己的 Team，并在 Apple Developer 后台配置对应 Bundle ID（`com.orbipin.app`、`com.orbipin.app.widgets`、`com.orbipin.mac`）。

## 工作机制

1. **配对**：输入 Server 地址与一次性配对码，`POST /api/v1/pair` 获取设备 Token，写入 App Group 共享存储。
2. **同步**：`DeviceSession` 建立 WebSocket 并维护连接状态；收到 `surface.updated` / `surface.ended` 后更新缓存并通知各展示面；重连后通过 `GET /api/v1/device/state` 全量同步，不依赖消息不丢。
3. **Widget**：`AppIntentTimelineProvider` 拉取设备状态，按 Widget Family 选择 `widgetSmall` / `widgetMedium` / `widgetLarge` / `widgetExtraLarge` 变体（缺省回退 `root`）；Widget 内按钮与开关使用预编译 `OrbiPinActionIntent` 回传 `POST /api/v1/actions`。
4. **Live Activity**：`OrbiPinActivityAttributes` 仅含 `surfaceId`；`ContentState` 字段与服务端 APNs `content-state` 严格一致（`surfaceId`、`version`、`title`、`view`、`updatedAt`）。锁屏使用 `lockScreen` 变体，灵动岛使用 `islandMinimal` / `islandCompact` / `islandExpanded` 变体；交互使用 `LiveActivityIntent`。
5. **系统计时**：`timer` 节点使用 SwiftUI `Text(timerInterval:countsDown:showsHours:)`，由系统按秒刷新，不轮询服务器。
6. **语言**：资源按系统语言自动切换英文与简体中文（`en.lproj`、`zh-Hans.lproj`），应用内不提供手动语言开关。

完整的 View 协议、能力约束与降级规则见 [protocol/README.md](../protocol/README.md) 与 [docs/apple-capabilities.md](../docs/apple-capabilities.md)。
