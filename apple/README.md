# OrbiPin Apple 客户端

iPhone、iPad 和 Mac 在同一个 App 里查看卡片、接入 Agent 和管理自动化。JavaScript 在服务器上运行，客户端用 SwiftUI 渲染 [View v2 文档](../protocol/README.md#view-文档)。

## 登录和退出

首次打开时点“通过 Apple 登录”。同一 Apple 账号可在 iPhone、iPad 和 Mac 访问同一个工作区，无需配对或指定服务端。默认服务地址为 `https://orbipin.oines.dev`。旧版自托管凭据不会发送给托管服务，也不会迁移旧工作区的数据。

- 添加设备只需在新设备登录。通过“设置 → 设备”给设备改名或移除其他设备。
- 在“设置”退出登录，当前设备和小组件会清除本机登录信息及卡片缓存，其他设备不变。离线时可只清除本机数据，之后需要在设备列表中移除旧记录。
- “设置 → 删除账号”要求再次通过 Apple 验证。服务端确认删除后，所有设备和 Agent 的访问权限都将失效。需要手动撤销 Apple 授权时，前往 Apple 账号的“通过 Apple 登录”选择 OrbiPin。

## 从接入 Agent 到第一张卡片

在首页点「接入 Agent」，或打开「设置 → Agent → 接入 Agent」。输入名称，生成并复制接入指令，交给你信任的 Agent。指令里有可直接访问工作区的私有 Skill 链接，App 只在创建时展示一次。需要停止访问时，在 Agent 列表中点「吊销」。已发布的自动化仍会运行。

把想看的内容、更新时机和需要的按钮告诉 Agent。首页「获取创建指令」或右上角的加号可以复制示例需求。发布后，同一个 `cardId` 的多个展示面会合并为一张卡片。点标题进入详情，可复制针对现有卡片的修改指令。

## 哪些操作会影响其他设备

| 操作 | 影响 |
| --- | --- |
| 暂停或恢复展示 | 所有设备同步。暂停时隐藏卡片内容并停止交互，来源程序仍会运行 |
| 更改展示位置 | 所有设备共享偏好。全部关闭时只在 App 内查看。系统位置还取决于卡片提供的布局和设备支持 |
| 移除卡片 | 所有设备都隐藏该卡片，后续发布同一身份也不会重新出现。可从「设置 → 已移除卡片」恢复 |
| 停用自动化 | 程序停止运行，关联卡片暂停。恢复展示无法替代重新启用自动化 |
| 固定 Mac 菜单栏卡片 | 只改变这台 Mac 的选择。菜单栏也可自动选择 |
| 添加系统小组件 | 在各设备的主屏幕或桌面手动添加 OrbiPin，再编辑小组件选择卡片 |

在“设置”中还可管理以下内容。

- **凭据**可新增、替换和删除外部服务密钥。已保存的值无法回读。授权前应检查自动化代码和请求域名。
- **自动化**可查看代码、触发条件和权限，启停、立即运行、回滚或删除程序。回滚会取回旧代码和权限，保留当前触发条件和启停状态。代码或权限变更后，需要重新审核凭据授权。
- **运行记录**可查看失败、按钮事件和诊断日志。

## 开发与验证

最低系统为 iOS 17、macOS 14。在仓库的 `apple/` 目录执行以下命令。工程定义在 `project.yml`，变更目标、源文件或资源后用 XcodeGen 重新生成工程。

```sh
xcodegen generate
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPin \
  -destination 'generic/platform=iOS Simulator' build CODE_SIGN_IDENTITY=-
xcodebuild -project OrbiPin.xcodeproj -scheme OrbiPinMac \
  -destination 'platform=macOS' test CODE_SIGNING_ALLOWED=NO
```

iOS 测试使用 `OrbiPin` scheme 和本机已安装的模拟器。共享测试覆盖登录与账号删除协议、钥匙串故障、私有凭据隔离、并发同步、布局降级和动作构造。Apple 账号登录、APNs 送达、系统小组件和灵动岛交互还需要在支持的设备上验证。

真机签名需为 `OrbiPinApp`、`OrbiPinWidgets`、`OrbiPinMac`、`OrbiPinMacWidgets` 选择开发团队，并配置相应 Bundle ID 和共享 App Group `group.com.orbipin.app`。iOS 推送通过 `APS_ENVIRONMENT` 区分 Debug 的 `development` 与 Release 的 `production`。

### 代码分工

| 路径 | 职责 |
| --- | --- |
| `OrbiPinCore/Sources` | 协议模型、登录与管理客户端、Keychain、设备会话、快照合并、卡片分组、布局选择 |
| `OrbiPinShared` | 双端共享的首页、详情、设置、管理页面、自动化与中英文资源 |
| `OrbiPinUI/Sources` | 原生节点渲染、色彩和排版、SF Symbol 回退、交互控件与紧凑布局 |
| `OrbiPinApp/Sources`、`OrbiPinMac/Sources` | iOS 实时活动与推送，Mac 窗口和菜单栏 |
| `OrbiPinWidgets`、`OrbiPinMacWidgets`、`OrbiPinIntents` | 小组件时间线、Live Activity、按钮和开关对应的 App Intent |
| `OrbiPinCore/Tests` | iOS 和 Mac 共享单元测试 |

### 凭据、同步与展示

登录和删除账号时，客户端从服务端请求一次性 nonce，传给 AuthenticationServices，提交 Apple 身份令牌及授权码。登录不请求姓名或邮箱。只向固定 HTTPS 地址发起请求，拒绝凭证重定向。客户端在前台及收到 Apple 授权变更通知时检查授权状态。

设备令牌存放在 App Group 钥匙串中，供本机小组件和 App Intent 访问。主 App 的管理凭据单独存放在私有钥匙串，两个令牌均不进入共享偏好。任一保存失败都会回滚登录。重启后以服务端的设备状态确认管理权限，退出或撤销设备会清理本机凭据和卡片快照。

WebSocket 推送更新，重连或收到 `cards.changed` 后用 `GET /api/v1/device/state` 重新同步。`SurfaceState` 按 ID 和版本合并快照与增量，防止旧响应覆盖新内容。小组件优先按 `cardId` 选择，兼容旧 `surfaceId`。暂停或移除后，已选小组件不会自动改为另一张卡片。

系统展示优先使用专用变体。缺少布局或空间不足时，`CompactLayout` 与 `OrbiPinFittingView` 选择图标、计时器或短摘要。iOS 26 起可通过 `WidgetPushHandler` 登记小组件推送。实时活动只携带必要的视图子集，保留原始绑定以控制载荷大小。详见 [Apple 展示能力](../docs/apple-capabilities.md)。

App、小组件和实时活动按钮都以原始 `surfaceId` 和 `actionId` 提交动作。HTTP 202 表示服务器已收到请求。匹配的自动化负责处理动作并更新卡片，Skill 不会自动唤起聊天中的 Agent。字段和授权范围见[协议](../protocol/README.md)。
