# OrbiPin

让你常用的 Agent 为 iPhone、iPad 和 Mac 创建小组件与实时活动。

> “这是我的课表订阅链接。桌面上显示下一节课和教室，提前 15 分钟在灵动岛提醒我。上课后，把倒计时换成距离下课还有多久。”

Agent 可以为这句话创建一张卡片。第二天想加上教学楼的位置，直接在原来的对话里告诉它。聊天结束后，OrbiPin 会继续运行你设置的自动化。

## 从第一张卡片开始

1. 在 OrbiPin 里通过 Apple 登录。新设备使用同一个 Apple 账号即可看到已有卡片。
2. 选择「接入 Agent」，给它起个名字，点「复制接入指令」。
3. 把指令发给能读取链接并调用 HTTP 接口的 Agent，告诉它你希望看到什么。
4. 在 App 里预览卡片。要放到桌面，在系统的小组件图库中添加 OrbiPin，再选择这张卡片。

接入指令包含一条私密链接，只交给你信任的 Agent。在 App 中吊销某个 Agent 后，它的链接和访问权限一起失效，已经创建的卡片可以继续运行。

**当前阶段**　iOS 正在通过 TestFlight 进行内部测试，仅限受邀账号。实时活动的启动、推送和小组件实际刷新时间由系统调度，无法保证在某一分钟准时出现。

## 可以做什么

| 你想看到的内容 | 示例 |
| --- | --- |
| 下一节课、教室变化、到课确认 | [读取课程或 ICS 日历](examples/campus-schedule/program.js) |
| GitHub Actions 当前步骤、失败原因和重试按钮 | [跟踪版本发布](examples/github-release/program.js) |
| 构建失败时通知我，同一次失败只提醒一次 | [普通通知](skills/SKILL.md#notifications) |
| 锁屏和灵动岛上同步倒计时 | [专注计时器](skills/SKILL.md) |

这些示例使用同一套接口。Agent 可以直接发布一张静态卡片，也可以编写 JavaScript 解析外部数据，定义定时更新、Webhook 和按钮操作。按钮触发卡片自己的程序，无需保持聊天窗口在线。

支持执行本地程序的 Agent 可以在提交前用模拟数据预览卡片和通知。预览工具在 Agent 所在的 Linux、macOS 或 Windows 上运行。你不需要在 iPhone 上安装其他工具。

提醒条件和文案由 Agent 写在自动化里。登录后，iPhone 会请求系统通知权限。允许后即可接收提醒，不必逐个开启程序。通知可能出现在锁屏上，避免写入敏感内容。

外部 API 密钥请在 App 的「凭据」中保存，并核对程序版本和目标域名后再授权。不要将密钥贴进聊天、脚本或公开仓库。

[隐私政策](https://orbipin.oines.dev/privacy) · [使用帮助](https://orbipin.oines.dev/support)

## 开发

- [Agent Skill 模板](skills/SKILL.md)介绍如何创建、编辑和运行卡片。[在线协议说明](https://orbipin.oines.dev/skill.md)可直接阅读，不含个人授权。
- [跨平台本地预览](server/cmd/orbipin-check/README.md)介绍怎样检查脚本和 PNG。[工具分发](deploy/preview/README.md)说明怎样更新各个平台的预览程序。
- [视图协议](protocol/README.md)描述布局、图标、数据绑定和不同尺寸的展示方式。
- [运行示例](examples/README.md)提供手动部署与测试方法。
- [Apple 客户端](apple/README.md)介绍 Xcode 工程、模拟器测试、签名与分发。
- [服务架构](docs/architecture.md)和[部署指南](deploy/README.md)说明账号隔离、脚本执行和单机发布流程。
- [服务健康检查](docs/operations.md)、[产品统计口径](docs/metrics.md)和[本机 Grafana 面板](deploy/analytics/README.md)供维护者排查问题。
- [小组件用量与账号权益](docs/widget-allowance.md)说明同一张卡片在多个设备或尺寸中如何计数。内测期间不收费。

使用 Go 1.26 运行服务端测试。PostgreSQL 集成测试需要独立的测试数据库，详见部署指南。

```sh
go test ./...
go vet ./...
```

在安装了 Xcode 和 XcodeGen 的 Mac 上构建 iOS 模拟器版本。

```sh
make apple
```
