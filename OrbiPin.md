# OrbiPin 小驻

> 让你常用的 Agent，在你的 Apple 设备上创造真正会自己运行的原生卡片与微型应用。

**TRAE 大学生创造力大赛 · 校园生活方向 · 完整产品构想 · 2026-12-17**

## 1. 我们要解决什么问题

现在已经有很多好用的 Agent，例如 Codex、Claude Code、WorkBuddy、Astral。它们擅长理解需求、处理信息、编写代码，但用户依然需要打开 Agent 的界面才能看到结果。日常生活中的许多信息其实只需要抬眼看一下：下一节课去哪间教室、还有多久下课、仓库是否发布成功、家里设备是否正常。

OrbiPin 提供一个面向 Apple 生态的可编程中间层。用户保留自己喜欢的 Agent，只需让它学习一份 Skill，它就可以将信息发布到原生桌面小组件、锁屏、灵动岛和 Mac 菜单栏，也可以部署能够长期独立运行的自动化程序。

Agent 根据自然语言创造界面和业务逻辑；OrbiPin 负责执行、保存状态、推送和原生渲染。一次部署后，Agent 会话可以结束，自动化仍能继续工作。

**BYOA（Bring Your Own Agent）**：不绑定模型、Agent Harness 或其聊天界面。

## 2. 真实使用场景

### 校园课表

用户只需要告诉 Agent：

> 订阅我的课表。上课前十分钟把教室放到灵动岛上，上课后换成下课倒计时。如果临时换了教室，就把新教室突出显示。早八提前二十分钟，其他课照旧。

Agent 创建课表同步程序、时间触发规则和卡片界面，通过 OrbiPin API 部署。之后由 OrbiPin 自主运行，无须每天重新调用 LLM。

以 14:00–14:45 的《人工智能技术基础》为例（示例数据）：

| 时间 | iPhone · Mac 体验 |
| --- | --- |
| 课前 | 桌面小组件显示下一节课、时间、教室 |
| 13:50 | 自动启动实时活动，在灵动岛显示 A302 和上课倒计时 |
| 13:54 | 课表源更新为 B205；同一活动更新为新教室，展开可见原教室 |
| 14:00 | 切换为课程简称、下课倒计时与课程进度 |
| 14:45 | 结束实时活动，桌面小组件继续展示下一节课 |

iPhone 的实时活动可由 Apple Continuity 镜像至符合条件的 Mac。独立 Mac 小组件也可持续显示同一课程状态。倒计时使用系统原生时间组件，不需要每秒请求服务器。

课表导入采用用户授权的 ICS 订阅或其他受支持数据源；只有在课表源提供变化或用户手动覆盖时，才能确认临时换教室。APNs 到达和 WidgetKit 刷新受系统策略影响，示例时刻代表计划触发点，而非保证的送达时刻。

### GitHub Release

> 只盯 oines/astral 的 Release Workflow。开始发布时上岛，展示构建进度，发布失败时告诉我卡在哪一步，完成就结束这张卡片。

Agent 部署另一段程序，使用 GitHub Actions 的状态或 Webhook 更新活动。卡片包含项目名称、当前工作流阶段和已完成 Job 数量；不把 Job 数量冒充真实构建耗时百分比。

课表依赖时间与日历变化，Release 依赖外部事件。两者使用同一套客户端、UI 原语、API 和运行环境。它们是 Agent 部署的应用，OrbiPin 本身不维护校园课表或 GitHub 专属页面。

### 其他自然延伸

- Agent 工作时直接将任务进度投射到手机，用户可以通过卡片做出确认或取消等响应。
- HomeLab 服务状态、下载进度、家中设备温度作为原生小组件。
- 校园事务、学习计划、报名截止等个人事件，根据授权数据长期同步。

新增场景由 Agent 定义程序和 UI，不需要重新编译客户端，前提是 UI 和系统能力已包含在客户端支持的协议范围内。

## 3. 完整产品形态

| 组成 | 职责 | 交付方式 |
| --- | --- | --- |
| Go Server | API、程序托管、事件调度、脚本执行、持久化、设备管理、APNs | Go 单二进制 |
| Web Dashboard | 管理程序、设备、权限、卡片预览、执行记录 | 前端构建产物嵌入 Server |
| Apple App | 配对服务器、注册设备和推送 Token、共享状态、原生渲染、系统交互 | 一套 SwiftUI Multiplatform 工程，构建 iPhone、iPad、Mac 客户端及必要扩展 |
| Agent Skill | 告诉任意 Agent 如何发现能力、部署应用和管理界面 | SKILL.md 与 HTTP/JSON 接口文档 |

开发完整的 Web 管理端、Apple 原生客户端和 Go Runtime。各端围绕统一协议独立协作，交付范围不依赖传统人月估算。

### Web Dashboard

这是用户检查和管理 Agent 已部署应用的入口。保持管理功能完整，界面轻量。

| 页面 | 内容 |
| --- | --- |
| Programs | 程序列表、启停、编辑与版本、触发条件、权限、最近执行 |
| Surfaces | 当前卡片、目标设备、状态、紧凑/展开/桌面预览 |
| Devices | 配对、设备在线情况、已支持的系统能力、推送注册情况 |
| Events | 任务执行、错误、重试、状态变更、交互事件和推送记录 |
| Settings | Agent API Token、数据源凭据、服务器和 APNs 配置 |

程序详情应让用户明确 Agent 部署了什么、会何时执行、访问哪些数据，以及如何暂停、更新或删除程序。可复查的实际执行记录优先于装饰性统计图。

### Apple 原生客户端

使用同一套 SwiftUI Multiplatform 工程、模型与渲染器，针对 iPhone、iPad 和 Mac 提供各自系统支持的展示面。App 本体作为系统接入与设备配置入口，并非日常所有操作的必经页面。

- 首次扫描配对码或输入服务器地址，用设备凭据注册。
- 管理设备订阅的卡片、预览、程序启停及必要授权。
- 维护与系统推送对应的 Token 和本地缓存，按需向服务器同步。
- 内置 Widget/ActivityKit Extension，支持通用声明式原生视图。
- 通过已编译的 App Intent 实现通用按钮和开关，把动作发送回 Server。
- iPhone/iPad：系统小组件、锁屏、支持设备上的灵动岛和实时活动。
- macOS：原生桌面小组件、菜单栏与支持系统上的独立实时活动。iPhone 小组件与活动能通过 Continuity 自动镜像时直接利用系统能力，避免重复创建。无硬件灵动岛时使用系统提供的合适展示位置；必要时用菜单栏客户端补足旧系统能力。
- 用户应使用系统小组件选择器添加普通小组件、选择具体卡片。Agent 无法绕过系统自动固定任意桌面组件。

Apple 文档说明 macOS 27.3 起 Mac App 可以创建自己的 Live Activities，也支持从附近 iPhone 镜像活动。具体设备、系统版本、签名、推送能力和交互限制需要真机验收。

## 4. 系统拓扑

```text
 Codex / Claude Code / WorkBuddy / Astral       Web Dashboard
          │ SKILL.md + HTTPS API                    │ HTTPS / WS
          └─────────────────┬───────────────────────┘
                            ▼
                   OrbiPin Go Server
    ┌─────────────────────────────────────────────────┐
    │ HTTP API / Auth       Program Registry         │
    │ Scheduler / Triggers  moejs Runtime            │
    │ Surface State         Device Registry          │
    │ Event Dispatch        APNs Delivery            │
    │ SQLite（程序、状态、调度、事件、投递记录）       │
    └───────┬─────────────────┬─────────────────┬────┘
            │                 │                 │
      HTTP / Webhook     HTTPS / WSS       HTTP/2 TLS
            │                 │                 ▼
     ICS / GitHub /      Apple Client         APNs
      其他授权服务            │                 │
                       通用 SwiftUI Renderer    │
                            └─────────┬─────────┘
                                      ▼
                 iPhone / iPad / macOS 原生展示面
                       WidgetKit / ActivityKit
                         App Intents / Controls
                          Apple Continuity
```

Server 保持单进程，SQLite 是服务端权威状态源。对 App 和 Web 暴露同一业务数据；设备只是状态的展示和交互入口。进程内分发与可恢复的持久化调度即可协作，不需要独立微服务、外置消息队列或 Redis。

## 5. 核心抽象

| 对象 | 含义 |
| --- | --- |
| Program | Agent 编写并部署的 JS/TS 自动化程序，包含版本、许可和运行配置 |
| Trigger | 定时、周期、Webhook 或用户/设备事件 |
| Surface | 可发布、更新、结束的卡片实例，包含 UI、状态、目标与版本 |
| View | 由客户端原生组件组成的声明式界面定义 |
| Device | 已授权配对的 iPhone、iPad 或 Mac，记录可用展示能力与订阅 |
| Event | 触发条件、执行结果、交互动作、状态变化和投递反馈 |

支持两条路径：

1. **直接发布**：Agent 将工作状态实时写入 Surface，后续由发布方更新，结束或过期时收尾。
2. **程序托管**：Agent 部署 Program，由 Trigger 驱动脚本执行、维护 Surface。Agent 退出后仍持续运行。

两条路径使用相同的 Surface 状态接口，不为每个应用构造额外产品。

### moejs 与程序托管

moejs 是候选的纯 Go JavaScript 执行引擎，允许 Agent 动态部署业务逻辑，减少为每个应用启动独立 Node 进程或单独服务的需求。Go 负责持久化调度、凭据、权限、状态与推送。脚本只在事件触发时运行，结束后释放执行资源，业务状态通过宿主提供的存储接口持久化。

宿主能力覆盖授权 HTTP 请求、程序状态读写、注册定时触发、发布/结束 Surface 和记录事件。程序必须有清晰的数据源、权限和执行限额，敏感凭据由宿主使用，不能通过 UI 或日志泄漏。

moejs 仍需验证其成熟度、运行时资源限制及隔离能力，不把 JS 引擎本身视作经过审计的安全沙箱。具体的可信脚本授权、网络限制与隔离策略由工程设计确定。

### 声明式原生 UI

客户端预置一个通用 SwiftUI Renderer，接受紧凑的 JSON 组件树。Agent 定义布局和状态；设备解释支持的原语，将它们渲染为原生视图。

组件包括横纵叠层布局、Spacer、Text、SF Symbol、Timer、Progress、Gauge、状态标签、分割线、按钮、开关，以及受控的字号、配色、对齐和间距。每个 Surface 可分别描述小组件尺寸、灵动岛 minimal/compact/expanded、锁屏、菜单栏等适配形式。

允许同一份状态驱动不同尺寸和布局。用户发送的交互应被映射为显式动作 ID 与参数，经 Server 触发对应事件。客户端不执行 Agent 下发的任意 Swift/JS 代码。Live Activity 的静态与动态数据合计受约 4 KB 上限约束，界面和状态协议需保持精简；超出能力时要有明确错误及可用的降级展示。

## 6. 设备同步与网络

| 对象 | 机制 | 同步内容 |
| --- | --- | --- |
| Web Dashboard / Agent | HTTP(S) API，按需订阅事件 | 程序、状态、配置和事件 |
| 在线 Apple App | HTTPS + WebSocket | 全量/增量状态、设备注册、操作回传 |
| 普通桌面小组件 | WidgetKit Timeline + HTTPS；受支持版本可用 WidgetKit APNs 刷新 | 系统唤起扩展后获取最新 Surface，离线显示缓存 |
| Live Activity | ActivityKit APNs | Start / Update / End，推送紧凑的原生状态 |
| Mac 镜像实时活动 | Apple Continuity | 系统自动跨设备镜像 iPhone 活动 |
| 独立 Mac 实时活动 | 根据系统和 SDK 支持的 ActivityKit 能力；在线客户端同步 | Mac 本地活动状态及必要更新 |

普通 Widget 的 APNs 推送通知系统请求新的 Timeline，实际数据由扩展从 Server 获取。Live Activity 无法自行访问网络，依赖系统推送或 App 调用 ActivityKit 更新，数据必须满足系统限制。客户端发现状态缺失、版本落后或断线时重新拉取。推送不具备严格实时送达保证；服务器负责过期判断、重试与幂等处理，对可预知的倒计时交由系统显示。

Apple App 注册设备与推送相关 Token，并上传变化。iPhone 镜像活动不应被重复投递；真正独立的 Mac 活动和小组件则有各自设备记录。

### 网络部署

OrbiPin Server 不强制需要公网 IP。最低要求是客户端和 Agent 可以通过网络访问 Server 的 HTTPS Endpoint，同时 Server 可以出站连接 Apple APNs（TCP 443 或 2197，HTTP/2 + TLS）及经授权的外部数据源。可通过局域网、私有 VPN、HTTPS 反向代理或 Tunnel 跨网络访问。

APNs 自身不提供通用的双向数据通道。即使服务器位于家庭内网，已具备有效 Token 的实时活动可能继续收到推送，设备 Token 注册、普通小组件拉取、管理操作和按钮回传仍需要客户端能够访问服务器。接收第三方 Webhook 时需提供该服务可达的受控入口，否则可选授权轮询。

个人部署可运行在常在线 Mac mini、PVE 宿主或 VPS。Go 服务对外提供统一 HTTP 入口，内嵌 Web Dashboard，并由反向代理提供 TLS。APNs 凭据必须对应客户端签名身份，不能分发通用签名私钥；如果将来分发公共 App 并支持用户自托管，应另外设计授权的推送网关或自签名方式。

## 7. 工程形态

建议 Monorepo，以统一协议和共享代码降低跨端耦合。以下为构想分工，并非最终实现约束。

```text
orbipin/
├── server/       # Go API、Runtime、Scheduler、State、APNs
├── web/          # Web Dashboard；构建后嵌入 Go 二进制
├── apple/        # Xcode Multiplatform App 与 Widget Extensions
│   ├── OrbiPinApp/
│   ├── OrbiPinWidgets/
│   ├── OrbiPinCore/  # 网络、配对、状态
│   └── OrbiPinUI/    # 共用原生渲染器
├── protocol/     # API 与 UI Schema
├── skills/       # SKILL.md 和接口示例
├── examples/     # 校园课表、Release 等可部署程序
└── docs/
```

推荐技术为 Go + SQLite + moejs、React/TypeScript、SwiftUI + WidgetKit + ActivityKit + App Intents，以及 HTTP/JSON + APNs。架构细节、代码和调试在 TRAE 中完成，按赛事要求记录第三方依赖和开发过程。

## 8. 产品验收及比赛演示

完整交付范围包括 Go Runtime、Dashboard、iOS/iPadOS/macOS 原生 App、适配的系统扩展、声明式 UI、设备注册、同步、推送、交互、Skill 接入以及两类真实场景程序。不按固定人月估算或人为设置功能阶段。

完成标准以运行结果判断：用自然语言部署一个之前不存在的应用，无须重新编译 Apple 客户端；关闭 Agent 会话后，程序能因时间或外部事件变化而更新状态、结束活动。验证持久化调度在重启后不会重复创建活动，过期操作能够跳过，数据源失联可展示上次同步时间，授权可以撤销，权限不能由程序自行扩大。

**90 秒演示建议**

1. 在 TRAE 中输入课表需求，展示用户同意的数据源和访问权限。
2. Agent 部署程序，Dashboard 显示执行与设备订阅。
3. 关闭 Agent 会话，使用明确标注的压缩测试时间，让真机自动出现上课前提示。
4. 修改测试课表的教室，实时活动更新，随后展示下课倒计时；Mac 使用小组件或系统镜像查看同一状态。
5. 使用同一客户端展示真实 Release Workflow 更新与结束。两类界面从各自程序生成。

最有说服力的产品特性是：用户只说过一次的话，在对话结束后依然持续作用于自己的设备。

---

参考实现约束（Apple 官方文档）：

- [WidgetKit 更新机制](https://developer.apple.com/documentation/widgetkit/keeping-a-widget-up-to-date)
- [WidgetKit 推送](https://developer.apple.com/documentation/widgetkit/updating-widgets-with-widgetkit-push-notifications)
- [ActivityKit 远程启动与更新](https://developer.apple.com/documentation/activitykit/starting-and-updating-live-activities-with-activitykit-push-notifications)
- [Apple 各平台 WidgetKit 策略与 macOS Live Activity](https://developer.apple.com/documentation/widgetkit/developing-a-widgetkit-strategy)
- [Mac 上使用 iPhone 小组件](https://support.apple.com/en-ie/guide/mac-help/mchl52be5da5/27/mac/27)
- [APNs 服务端连接要求](https://developer.apple.com/documentation/usernotifications/sending-notification-requests-to-apns)
