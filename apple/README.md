# OrbiPin Apple 客户端

iOS 与 macOS 共享同一套核心与渲染层，只由薄壳完成系统集成。渲染器只解释 Server 下发的声明式 View 文档，不执行任何客户端动态代码。

## 目录结构

| 路径 | 目标 | 说明 |
| --- | --- | --- |
| `OrbiPinCore/Sources` | `OrbiPinCore`（iOS + macOS） | 协议模型、View v2 解析/数据绑定/条件求值、展示面能力约束、远程图片缓存、API 客户端、设备会话、WebSocket、共享存储、Live Activity Attributes、动作执行 |
| `OrbiPinUI/Sources` | `OrbiPinUI`（iOS + macOS） | 通用原生 SwiftUI Renderer（全部布局/内容/数据/交互原语 + 降级）、语义色板与排版、按钮/开关标签、锁屏内联摘要 |
| `OrbiPinApp/Sources` | `OrbiPin`（iOS App） | 配对、卡片列表、Live Activity 协调、APNs 注册 |
| `OrbiPinWidgets/Sources` | `OrbiPinWidgets`（iOS Widget Extension） | 系统小组件（四尺寸）、锁屏 accessory 小组件（圆形/矩形/单行）、Live Activity（锁屏 + 灵动岛各区域）、Widget 配置 Intent |
| `OrbiPinMacWidgets/Sources` | `OrbiPinMacWidgets`（macOS Widget Extension） | macOS 桌面小组件（四尺寸），复用同一套 Widget 实现与配置 Intent |
| `OrbiPinIntents` | App / Widgets / Mac Widgets 共享 | 预编译 `AppIntent` / `LiveActivityIntent`（`LiveActivityIntent` 仅 iOS），用于 Widget 与实时活动内的交互 |
| `OrbiPinMac/Sources` | `OrbiPin`（macOS App） | 配对、卡片预览、`MenuBarExtra` 菜单栏入口 |
| `OrbiPinApp/Resources/Assets.xcassets`、`OrbiPinMac/Resources/Assets.xcassets` | App 资源 | AppIcon（iOS 单尺寸 1024、macOS 全尺寸）与品牌 `AccentColor` |
| `OrbiPinWidgets/Resources/Assets.xcassets` | Widget 资源 | 与 App 一致的品牌 `AccentColor` |
| `OrbiPinCore/Tests` | `OrbiPinCoreTests` / `OrbiPinCoreTestsMac` | View 解析与绑定/条件/回退、能力矩阵、编解码、实时活动 ContentState、请求构造、共享存储等单元测试 |
| `project.yml` | XcodeGen 工程定义 | 修改后执行 `xcodegen generate` 重新生成 `OrbiPin.xcodeproj` |

## 构建与测试

```bash
cd apple
xcodegen generate
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin \
  -destination 'platform=iOS Simulator,name=iPhone 17 Pro' build CODE_SIGNING_ALLOWED=NO

# 共享核心逻辑测试（macOS 目的地，不依赖模拟器服务）
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' test CODE_SIGNING_ALLOWED=NO
```

iOS 单元测试 Target（`OrbiPinCoreTests`）位于 `OrbiPin` scheme；在 CoreSimulator 服务正常的本机可运行 `xcodebuild test -scheme OrbiPin`。本环境模拟器测试宿主存在 `DTServiceHubClient` 连接问题，因此以共享核心的 macOS 逻辑测试 + iOS 全量构建验证。

macOS 目标（内含桌面小组件扩展 `OrbiPinMacWidgets.appex`）：

```bash
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' build CODE_SIGNING_ALLOWED=NO
```

工程配置说明：

- App 的 Info.plist 已启用 `NSSupportsLiveActivities`；`aps-environment` 通过 `APS_ENVIRONMENT` 构建变量按配置注入（Debug = `development`，Release = `production`）。
- 品牌色在 `OrbiPinUI` 中以显式动态色（浅色 `#377659` / 深色 `#59B185`）实现，App、Widget 与 Live Activity 渲染一致，不依赖各 Bundle 的 accent color 解析。
- 签名与 App Group / 推送能力需要在 Xcode 中为四个 Target（`OrbiPinApp`、`OrbiPinWidgets`、`OrbiPinMac`、`OrbiPinMacWidgets`）选择自己的 Team，并在 Apple Developer 后台配置对应 Bundle ID（`com.orbipin.app`、`com.orbipin.app.widgets`、`com.orbipin.mac`、`com.orbipin.mac.widgets`）与 App Group `group.com.orbipin.app`（需同时启用 iOS 与 macOS）。

## 模拟器验证记录

已在 iPhone 17 Pro（iOS 26.3）模拟器配合本机 Server 完成端到端走查：

- 配对流程（服务器地址 + 配对码）成功：配对码输入仅允许数字、最多 6 位并在第 6 位自动提交，成功后触觉反馈；WebSocket 连接态与推送注册态正常显示；Server 发布新 Surface 后 App 列表实时更新并渲染 View v2 原语（symbol/text/badge/timer/date/progress/sparkline/toggle/button）。
- App 内 `toggle` 切换即时乐观更新（AX 状态 0 → 1），同时回传 `POST /api/v1/actions`（202）；失败时回滚本地开关状态。
- Live Activity 在锁屏与灵动岛正常呈现：锁屏卡片使用 `lockScreen` 变体并显示品牌色进度条与按钮，`LiveActivityIntent` 按钮点击回传 `POST /api/v1/actions`（Server 记录 `action.received`）；灵动岛 compact leading 显示 SF Symbol、compact trailing 显示系统计时器。
- macOS App 使用 Computer Use 实际配对并渲染卡片列表（品牌色进度条/徽章/Sparkline），配对页居中、品牌色主按钮。
- 小组件四尺寸与锁屏三形态通过共享 `OrbiPinUI` 渲染快照核对；系统小组件上屏需首页长按添加（Computer Use 不支持长按手势），留待手动确认。

## 工作机制

1. **配对**：输入 Server 地址与一次性配对码，`POST /api/v1/pair` 获取设备 Token，写入 App Group 共享存储。
2. **同步**：`DeviceSession` 建立 WebSocket 并维护连接状态；收到 `surface.updated` / `surface.ended` 后更新缓存并通知各展示面；重连后通过 `GET /api/v1/device/state` 全量同步，不依赖消息不丢。
3. **View v2 解析**：`ViewDocument` 解码时按 `data` 解析 `{"$ref": …}` 绑定值并求值 `when` 条件（被隐藏的节点直接从树中移除）；`ViewVariants` 按协议回退规则选择展示面布局（`islandCompactTrailing` 可缺省，展开态无定义时回退 `lockScreen` 到 `bottom`）。
4. **通用 Renderer**：`NodeView` 用原生 SwiftUI 渲染 `hstack/vstack/zstack/grid/spacer/divider`、`text/symbol/image/shape/badge`、`timer/date/progress/gauge/sparkline`、`button/toggle/link`，统一处理 `frame` / `padding` / 字体设计（`default`/`rounded`/`serif`/`monospaced`）/ 语义色；品牌色由 `OrbiPalette.brandColor` 显式提供动态色，App、Widget 与 Live Activity 表现一致。
5. **能力约束与降级**：`OrbiViewCapabilities` 按展示面派生能力（交互、Link、远程图片、单行、内联折叠）。不支持的按钮/开关降级为静态控件，Link 降级为普通文本，远程图片降级为 `photo` 占位图；锁屏单行形态折叠为系统 `Label`/`Text` 摘要。
6. **Widget**：`AppIntentTimelineProvider` 拉取设备状态，通过 `WidgetFamily.orbiVariant` 选择系统四尺寸或锁屏三形态变体（macOS 扩展仅暴露四尺寸系统 Widget）；Timeline 加载阶段用 `ImageCache` 预取并降采样远程图片到共享容器（超时/失败回退占位）。Widget 内按钮与开关使用预编译 `OrbiPinActionIntent` 回传 `POST /api/v1/actions`。
7. **Live Activity**：`OrbiPinActivityAttributes` 仅含 `surfaceId`；`ContentState` 字段与服务端 APNs `content-state` 严格一致（`surfaceId`、`version`、`title`、`view`、`updatedAt`）。`ContentState.view` 使用 `ViewDocument.liveActivityView` 仅保留 `root`、`data`、`lockScreen` 与 7 个灵动岛变体，并保留原始 `data`/`$ref` 绑定不展开，与服务端 4 KB 校验口径一致（样例编码后约 3.8 KB，满足 Apple 4 KB 上限）。锁屏使用 `lockScreen` 变体；灵动岛分别使用 `islandMinimal`、`islandCompactLeading/Trailing` 与 `islandExpandedLeading/Trailing/Center/Bottom` 四个独立区域；交互使用 `LiveActivityIntent`。
8. **系统计时与日期**：`timer` 使用 `Text(timerInterval:pauseTime:countsDown:showsHours:)`，`date` 的 `relative`/`offset` 使用 `Text(date, style:)`，均由系统自动刷新，不轮询服务器；`sparkline` 使用 SwiftUI `Shape` 绘制。
9. **语言**：资源按系统语言自动切换英文与简体中文（`en.lproj`、`zh-Hans.lproj`），应用内不提供手动语言开关。

完整的 View 协议、能力约束与降级规则见 [protocol/README.md](../protocol/README.md) 与 [docs/apple-capabilities.md](../docs/apple-capabilities.md)。
