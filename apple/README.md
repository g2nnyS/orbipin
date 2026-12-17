# OrbiPin Apple 客户端

iOS 与 macOS 共享同一套核心与渲染层，只由薄壳完成系统集成。渲染器只解释 Server 下发的声明式 View 文档，不执行任何客户端动态代码。

## 目录结构

| 路径 | 目标 | 说明 |
| --- | --- | --- |
| `OrbiPinCore/Sources` | `OrbiPinCore`（iOS + macOS） | 协议模型、View v2 解析/数据绑定/条件求值、展示面能力约束、远程图片缓存、API 客户端、设备会话、WebSocket、共享存储、Live Activity Attributes、动作执行 |
| `OrbiPinUI/Sources` | `OrbiPinUI`（iOS + macOS） | 通用原生 SwiftUI Renderer（全部布局/内容/数据/交互原语 + 降级）、语义色板与排版、按钮/开关标签、锁屏内联摘要 |
| `OrbiPinApp/Sources` | `OrbiPin`（iOS App） | 配对、卡片列表、Live Activity 协调、APNs 注册 |
| `OrbiPinWidgets/Sources` | `OrbiPinWidgets`（iOS Widget Extension） | 系统小组件（四尺寸）、锁屏 accessory 小组件（圆形/矩形/单行）、Live Activity（锁屏 + 灵动岛各区域）、Widget 配置 Intent |
| `OrbiPinIntents` | App / Widgets 共享 | 预编译 `AppIntent` / `LiveActivityIntent`，用于 Widget 与实时活动内的交互 |
| `OrbiPinMac/Sources` | `OrbiPin`（macOS App） | 配对、卡片预览、`MenuBarExtra` 菜单栏入口 |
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

macOS 目标：

```bash
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' build CODE_SIGNING_ALLOWED=NO
```

签名与 App Group / 推送能力需要在 Xcode 中为各 Target 选择自己的 Team，并在 Apple Developer 后台配置对应 Bundle ID（`com.orbipin.app`、`com.orbipin.app.widgets`、`com.orbipin.mac`）。

## 工作机制

1. **配对**：输入 Server 地址与一次性配对码，`POST /api/v1/pair` 获取设备 Token，写入 App Group 共享存储。
2. **同步**：`DeviceSession` 建立 WebSocket 并维护连接状态；收到 `surface.updated` / `surface.ended` 后更新缓存并通知各展示面；重连后通过 `GET /api/v1/device/state` 全量同步，不依赖消息不丢。
3. **View v2 解析**：`ViewDocument` 解码时按 `data` 解析 `{"$ref": …}` 绑定值并求值 `when` 条件（被隐藏的节点直接从树中移除）；`ViewVariants` 按协议回退规则选择展示面布局（`islandCompactTrailing` 可缺省，展开态无定义时回退 `lockScreen` 到 `bottom`）。
4. **通用 Renderer**：`NodeView` 用原生 SwiftUI 渲染 `hstack/vstack/zstack/grid/spacer/divider`、`text/symbol/image/shape/badge`、`timer/date/progress/gauge/sparkline`、`button/toggle/link`，统一处理 `frame` / `padding` / 字体设计（`default`/`rounded`/`serif`/`monospaced`）/ 语义色。
5. **能力约束与降级**：`OrbiViewCapabilities` 按展示面派生能力（交互、Link、远程图片、单行、内联折叠）。不支持的按钮/开关降级为静态控件，Link 降级为普通文本，远程图片降级为 `photo` 占位图；锁屏单行形态折叠为系统 `Label`/`Text` 摘要。
6. **Widget**：`AppIntentTimelineProvider` 拉取设备状态，通过 `WidgetFamily.orbiVariant` 选择系统四尺寸或锁屏三形态变体；Timeline 加载阶段用 `ImageCache` 预取并降采样远程图片到共享容器（超时/失败回退占位）。Widget 内按钮与开关使用预编译 `OrbiPinActionIntent` 回传 `POST /api/v1/actions`。
7. **Live Activity**：`OrbiPinActivityAttributes` 仅含 `surfaceId`；`ContentState` 字段与服务端 APNs `content-state` 严格一致（`surfaceId`、`version`、`title`、`view`、`updatedAt`）。锁屏使用 `lockScreen` 变体；灵动岛分别使用 `islandMinimal`、`islandCompactLeading/Trailing` 与 `islandExpandedLeading/Trailing/Center/Bottom` 四个独立区域；交互使用 `LiveActivityIntent`。
8. **系统计时与日期**：`timer` 使用 `Text(timerInterval:pauseTime:countsDown:showsHours:)`，`date` 的 `relative`/`offset` 使用 `Text(date, style:)`，均由系统自动刷新，不轮询服务器；`sparkline` 使用 SwiftUI `Shape` 绘制。
9. **语言**：资源按系统语言自动切换英文与简体中文（`en.lproj`、`zh-Hans.lproj`），应用内不提供手动语言开关。

完整的 View 协议、能力约束与降级规则见 [protocol/README.md](../protocol/README.md) 与 [docs/apple-capabilities.md](../docs/apple-capabilities.md)。
