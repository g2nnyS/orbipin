# Apple 平台能力核对

核对日期：2026-12-17。所有实现决策以本表为准；标注「待真机验证」的项不以推测代替结论。

## 交互（小组件 / 实时活动）

来源：[Adding interactivity to widgets and Live Activities](https://developer.apple.com/documentation/widgetkit/adding-interactivity-to-widgets-and-live-activities)

| 结论 | 状态 |
| --- | --- |
| 小组件和 Live Activity 支持 `Button` / `Toggle`，无需启动 App 即可执行功能 | 文档已确认 |
| 支持交互的小组件尺寸：`systemSmall`、`systemMedium`、`systemLarge`、`systemExtraLarge`、`systemExtraLargePortrait`；iPhone/iPad 上 `accessoryCircular`、`accessoryRectangular` | 文档已确认 |
| Live Activity 可在展开态与锁屏态放置按钮或开关 | 文档已确认 |
| 设备锁定时按钮/开关不可用，需认证解锁后才会执行 | 文档已确认 |
| 小组件交互使用 `AppIntent`，默认在小组件扩展进程执行；Live Activity 交互使用 `LiveActivityIntent`，在 App 进程执行 | 文档已确认 |
| `perform()` 返回后系统重载小组件 Timeline；按钮没有保持按下状态，开/关语义用 `Toggle` | 文档已确认 |
| `Toggle` 乐观更新，需以服务端结果校正，并处理超时/失败 | 文档已确认 |
| Mac 上点击 iPhone 小组件按钮会转发到 iPhone 执行，再同步 Timeline 回来，延迟更明显；`invalidatableContent(_:)` 用于等待态 | 文档已确认 |
| 打开 App 应使用 `Link` / `widgetURL`，而非按钮 | 文档已确认 |
| Controls（控制中心 / 锁屏 / Action button）同样基于 App Intents；本次版本不实现 | 文档已确认能力存在 |

## 推送

### WidgetKit 推送

来源：[Updating widgets with WidgetKit push notifications](https://developer.apple.com/documentation/widgetkit/updating-widgets-with-widgetkit-push-notifications)

- 请求头：`apns-push-type: widgets`，`apns-topic: <bundleID>.push-type.widgets`
- Payload：`{"aps": {"content-changed": true}}`
- 推送只是让 WidgetKit 重载 Timeline，扩展被唤醒后自行拉取数据；无实时送达保证，系统受预算限制。
- 需要在小组件扩展 target 启用推送能力，并通过 `WidgetPushHandler` 获取 Token（不能用 UserNotifications 为小组件注册）。

### ActivityKit 推送

来源：[Starting and updating Live Activities with ActivityKit push notifications](https://developer.apple.com/documentation/activitykit/starting-and-updating-live-activities-with-activitykit-push-notifications)

- 请求头：`apns-push-type: liveactivity`，`apns-topic: <bundleID>.push-type.liveactivity`，`apns-priority: 5` 或 `10`
- `aps` 内 `timestamp` 为 Unix 秒；更新 / 结束分别设置 `event: update` / `end`；`content-state` 必须与 `ActivityAttributes.ContentState` 的默认 JSON 编码一致（不得使用自定义 JSON 编码策略）。
- 启动：`event: start`，包含 `attributes-type`、`attributes`、`content-state`；文档建议包含 `alert`；iOS 18+ 可附加 `input-push-token: 1` 以接收新的更新 Token。
- 更新 Token：从 `activity.pushTokenUpdates` 异步获取，可能变化；启动 Token：从 `Activity.pushToStartTokenUpdates` 获取（iOS 17.2+ 才支持推送启动）。
- 推送结束时系统唤醒小组件扩展渲染 UI。
- 服务端无法保证送达；过期的 Live Activity 推送会被系统忽略。

### Live Activity 数据约束

来源：[Displaying live data with Live Activities](https://developer.apple.com/documentation/activitykit/displaying-live-data-with-live-activities)

- 静态属性与动态数据的合计大小不能超过 **4 KB**（含更新与推送数据）。
- 文档同时说明 Live Activity 最长活跃 8 小时，之后系统结束并从灵动岛移除，锁屏上最多再保留 4 小时。

## APNs 连接

来源：[Establishing a token-based connection to APNs](https://developer.apple.com/documentation/usernotifications/establishing-a-token-based-connection-to-apns)、[Sending notification requests to APNs](https://developer.apple.com/documentation/usernotifications/sending-notification-requests-to-apns)

- 使用 HTTP/2 + TLS 1.2+；开发服务器与生产服务器分开；端口 443 或 2197。
- Token-based 认证：JWT 头 `alg: ES256`、`kid: <KeyID>`；载荷 `iss: <TeamID>`、`iat: <unix 秒>`；用 `.p8` 私钥签名。
- Token 刷新：文档要求不快于每 20 分钟、不慢于每 60 分钟；实现取 45 分钟。
- 请求体最大 **4096 字节**，不可压缩。
- 设备 Token 注册接口与请求头细节以官方文档为准；本实现严格依赖上述字段。

## 平台与系统版本（待真机核对）

- OrbiPin.md 提到 macOS 27.3 起 Mac App 可创建独立 Live Activities；本次实现未启用独立 Mac Live Activity，macOS 端提供菜单栏与桌面小组件入口。
- 签名、App Groups、推送能力已在工程中配置；实际投递与锁屏交互行为以真机验收为准。

## 真机验收清单

- [ ] 小组件按钮点击在解锁态触发 `AppIntent`，服务端收到动作并回传新状态
- [ ] Toggle 乐观更新后，服务端失败/超时可回退显示
- [ ] iPhone 小组件在 Mac 上交互的延迟与等待态（`invalidatableContent`）
- [ ] Live Activity 推送启动 / 更新 / 结束，`content-state` 与 Swift 模型解码一致
- [ ] Live Activity 4 KB 上限：超限时服务端拒绝并返回明确错误
- [ ] 锁屏态按钮需解锁才执行
- [ ] WidgetKit 推送触发 Timeline 重载
- [ ] APNs Token 刷新与失效处理
