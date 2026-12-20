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

## 准备 Apple Developer 账号

1. 在 Identifiers 为 `com.orbipin.app` 启用 Sign in with Apple、App Groups 和 Push Notifications。为 `com.orbipin.app.widgets` 启用 App Groups 和 Push Notifications，两个目标都关联 `group.com.orbipin.app`。
2. 如果也签发 Mac 版，把 `com.orbipin.mac` 的 Sign in with Apple 与 iOS 主 App 分组，确保同一账号对应相同身份。Mac 和 `com.orbipin.mac.widgets` 也加入同一 App Group。仅 iOS 目标参与下述发布。
3. 在 App Store Connect 创建与主 App 匹配的应用记录。配置服务端允许的 Apple 客户端 ID、Sign in with Apple 撤销凭据与 APNs 生产凭据。TestFlight 走生产推送。登录授权密钥和推送密钥均留在服务端。
4. 本机发布时，在 Xcode → Settings → Accounts 登录有分发权限的团队账号。GitHub Actions 使用下文的手动签名流程。
5. 在真机验证首次登录、另一台设备登录、移除设备、注销、重新登录、删除账号，并在实际锁屏与桌面检查活动和推送。模拟器构建和单元测试无法替代这些验证。

## 发布到 TestFlight

请先在 App Store Connect 核对最新构建号。1.0 (1) 已经用于内部测试，同一版本请使用新的构建号。[内测专用包](https://developer.apple.com/help/app-store-connect/test-a-beta-version/add-internal-testers/)只能分配给内部测试组。要邀请外部用户或提交 App Review，需重新上传一个普通 TestFlight 构建，不能把内测包直接转为正式版。

第一次上传使用 iOS 26.2 SDK，Apple 已给出升级提醒。按 [Apple 提交要求](https://developer.apple.com/app-store/submitting/)，2027 年 4 月起上传的 iOS 构建需要 iOS 27 或更新的 SDK。请在此之前升级本机和 CI 使用的 Xcode，用 `xcrun --sdk iphoneos --show-sdk-version` 核对。最低支持系统仍为 iOS 17。

### 本机自动签名

在仓库根目录运行[本机发布脚本](scripts/local_release.py)。脚本使用已登录的 Xcode 账号，团队 ID 也可通过 `--team-id` 指定。

```sh
export ORBIPIN_APPLE_TEAM_ID='<你的开发团队 ID>'
python3 -B apple/scripts/local_release.py 1.0 2 --upload
```

`--upload` 会在归档后上传内测专用包及调试符号。省略该参数只生成本机归档。前两个参数分别是版本号和构建号。脚本不会自动改号，并校验主 App、小组件的标识、版本和 dSYM。归档与调试符号留在 `~/Library/Developer/Xcode/Archives/日期/`，可通过 Xcode → Window → Organizer 找到。

脚本拒绝覆盖已有归档，并检查本机其他日期的同版本、同构建号记录。其他机器和 CI 上的上传记录仍以 App Store Connect 为准。若已经归档或上传中断，先查 Apple 的处理状态。确认未收到时，可从 Organizer 选择对应归档，用 TestFlight Internal Only 重试。

### GitHub Actions 手动签名

为 iOS 主 App 和小组件分别创建 App Store Connect 分发描述文件，使用同一张 Apple Distribution 证书。用钥匙串访问导出包含私钥、受密码保护的 `.p12` 文件。更改能力或轮换证书后需重新生成描述文件。

[发布工作流](../.github/workflows/apple-release.yml)只接受 `main` 上的手动触发。在 GitHub 的 Settings → Environments 创建 `testflight` 和 `appstore`，两者都只允许 `main` 分支，`appstore` 设置必选审核人。独立开发者自己审核时保留自审。合入前特别检查工作流、Xcode 工程和构建脚本的修改。

以下均为 **Environment secrets**。两个环境分别使用独立的 App Store Connect [团队 API 密钥](https://developer.apple.com/help/app-store-connect/get-started/app-store-connect-api/)，上传使用 Developer 权限，正式提审使用 App Manager。团队密钥在对应角色下可访问团队其他 App。限制可审批人员，发现泄露立即吊销。

| 名称 | 环境 | 内容 |
| --- | --- | --- |
| `ASC_KEY_ID` | 两者 | 对应环境的 Key ID |
| `ASC_ISSUER_ID` | 两者 | 团队的 Issuer ID |
| `ASC_KEY_P8_BASE64` | 两者 | 对应私钥 `.p8` 文件的 Base64 |
| `IOS_DISTRIBUTION_P12_BASE64` | testflight | Apple Distribution `.p12` 的 Base64 |
| `IOS_DISTRIBUTION_PASSWORD` | testflight | `.p12` 的导出密码 |
| `IOS_APP_PROFILE_BASE64` | testflight | iOS 主 App 的 `.mobileprovision` 的 Base64 |
| `IOS_WIDGETS_PROFILE_BASE64` | testflight | iOS 小组件的 `.mobileprovision` 的 Base64 |

在本机用 `base64 < "$FILE" | gh secret set ASC_KEY_P8_BASE64 --env testflight` 可直接从文件写入对应环境。替换文件、名称和环境即可录入其他 Base64 凭据。不要把私钥、证书、令牌、签名包放进仓库、工作流输入或公开制品。

在 Actions → iOS release → Run workflow 选择 `main`，输入版本号、构建号，并选择发布目标。

| 目标 | 操作 |
| --- | --- |
| `internal`（默认） | 上传内测专用包，仅限内部 TestFlight 测试组 |
| `testflight` | 上传可供内测、外测或后续提审的包。此步骤不自动邀请用户或提审 |
| `appstore` | 选择已上传、可提审且完成测试的同一构建，提交 App Review |

两个上传选项都使用 `testflight` 环境。在一次性 macOS Runner 的临时钥匙串中导入签名身份，归档主 App 和小组件，直接[上传 App Store Connect](https://developer.apple.com/help/app-store-connect/manage-builds/upload-builds/)。签名包不发布为 GitHub 制品。Apple 处理完成后，在 App Store Connect 配置测试组、出口合规和外部测试审核。

### 正式提审

在 App Store Connect 准备对应版本的页面、截图、[隐私政策](https://orbipin.oines.dev/privacy)、[支持页面](https://orbipin.oines.dev/support)和审核信息，将发布方式设为手动。选择 `appstore` 后，审批通过才会按 Bundle ID、iOS 平台、版本号和构建号查找有效、未过期且[可正式送审的构建](https://developer.apple.com/documentation/appstoreconnectapi/buildaudiencetype)。脚本只将目标版本加入新建的[审核提交](https://developer.apple.com/documentation/appstoreconnectapi/review-submissions)，不会重打包或替换已选的其他构建。若提交中断，先检查审核草稿。通过审核后手动发布。

### 隐私与加密

[隐私清单](OrbiPinShared/PrivacyInfo.xcprivacy)声明使用 UserDefaults 的原因，并列出与账号关联的数据。用户 ID 和产品交互用于 App 功能与分析，设备 ID、其他用户内容和其他诊断数据用于 App 功能。当前未声明跨应用跟踪。发布前还需按实际服务和第三方 SDK 在 App Store Connect 核对[隐私申报](https://developer.apple.com/app-store/app-privacy-details/)。

iOS App 仅使用系统提供的加密功能，`ITSAppUsesNonExemptEncryption` 设为 `false`。引入其他加密实现前请重新核对 [Apple 加密文档要求](https://developer.apple.com/help/app-store-connect/reference/app-information/export-compliance-documentation-for-encryption/)。

发布工具的离线测试可在仓库根目录执行 `python3 -B -m unittest discover -s apple/scripts`，无需 Apple 凭据。
