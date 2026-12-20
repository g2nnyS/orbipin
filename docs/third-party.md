# 第三方依赖

## Go 服务器与命令行

运行 `make build` 生成单个 `bin/orbipin`。直接依赖及间接依赖版本见 [go.mod](../go.mod)，模块校验和见 [go.sum](../go.sum)。

| 直接依赖 | 用途 |
| --- | --- |
| `modernc.org/sqlite` | 内嵌 SQLite，保存设备、程序、卡片、运行状态与待投递任务 |
| `github.com/MoeForge/moejs` | 执行自动化脚本。每次调用使用独立运行环境，默认内存上限 32 MiB，超时 8 秒 |
| `github.com/gorilla/websocket` | 向已授权设备和 Agent 发送实时变更通知 |
| `github.com/boombuler/barcode/qr` | 在服务器本机生成首次设置和恢复二维码 |
| `github.com/mattn/go-isatty` | 判断输入和输出是否连接到终端，防止后台启动时自动打印设置链接 |

APNs 客户端使用 Go 标准库处理 HTTP/2、TLS 和签名。未配置 APNs 时，推送记录为跳过。脚本的网络访问另由[出站策略](../server/internal/core/egress.go)控制。

## Apple 客户端

客户端使用 Apple 系统框架。SwiftUI、WidgetKit、ActivityKit 和 App Intents 负责界面、小组件、实时活动与按钮操作。Security 提供钥匙串存储。Core Image 在设备上生成邀请二维码，支持扫码的设备使用 VisionKit 和 AVFoundation 识别配对码。

[XcodeGen 配置](../apple/project.yml)定义工程和目标。XcodeGen 仅用于生成工程，构建及测试步骤见 [Apple 客户端说明](../apple/README.md)。
