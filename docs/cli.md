# 托管服务命令

在新设备上打开 OrbiPin，使用同一 Apple 账号登录即可找回卡片。需要移除丢失的设备时，进入其他已登录设备的「设置 → 设备」。以下命令供开发和运维使用。

## 构建与测试

在仓库根目录使用 Go 1.26 运行。

```sh
make build
go vet ./...
go test -race ./...
make release
```

`make build` 只生成本机的 `bin/orbipin`。部署到 Linux x86-64 时使用 `make release`，它会将 API、沙箱监控进程、独立脚本程序和 OCI 配置写入 `bin/release/`。

集成测试使用专用的临时 PostgreSQL 17 数据库，连接角色须拥有该库且没有 `SUPERUSER` 和 `BYPASSRLS` 权限。将连接串保存到 `ORBIPIN_TEST_POSTGRES` 后执行 `go test -race -p 1 -count=1 ./...`。串行运行各包，避免调度器消费另一组测试的任务。设置 `ORBIPIN_TEST_SOCKET` 可同时接入[真实沙箱](../deploy/sandbox/README.md)。不要使用生产数据库。

## 服务配置

[API 服务](../deploy/orbipin.service)从 `/etc/orbipin/production.env` 读取配置，systemd 通过凭据目录提供密钥文件。服务启动时检查数据库和沙箱。检查不通过时不会对外提供 API。

| 环境变量 | 用途 |
| --- | --- |
| `ORBIPIN_ADDR` | 仅允许回环地址，默认 `127.0.0.1:8787` |
| `ORBIPIN_PUBLIC_URL` | 供 Agent Skill 和 Webhook 使用的 HTTPS 基址，默认 `https://orbipin.oines.dev` |
| `ORBIPIN_DATABASE_URL` | 默认以 `orbipin` 用户通过 `/var/run/postgresql` 连接本机同名数据库 |
| `ORBIPIN_SOCKET` | 沙箱 Unix socket，默认 `/run/orbipin-sandbox/runner.sock` |
| `ORBIPIN_VAULT_KEY_FILE` | 默认使用 systemd 提供的 `vault.key`，文件须为 32 字节。生产源文件为 `/etc/orbipin/vault.key` |
| `ORBIPIN_IOS_ID`、`ORBIPIN_MAC_ID` | 允许登录的 App 标识，默认 `com.orbipin.app` 和 `com.orbipin.mac` |
| `ORBIPIN_APPLE_TEAM_ID` | Apple 开发团队 ID |
| `ORBIPIN_SIGNIN_KEY_ID`、`ORBIPIN_SIGNIN_KEY_FILE` | 删除账号时向 Apple 撤销授权所需的密钥 ID 和文件路径 |
| `ORBIPIN_APNS_KEY_ID`、`ORBIPIN_APNS_KEY_FILE`、`ORBIPIN_APNS_ENV` | APNs 密钥 ID、文件路径和环境。TestFlight 使用默认的 `production`，开发签名使用 `sandbox` |

首次配置可参考[主机初始化脚本](../deploy/bootstrap.sh)和[沙箱安装说明](../deploy/sandbox/README.md)。备份 PostgreSQL 时单独保存凭据加密密钥，丢失或替换它会导致既有的第三方凭据无法解密。代理日志应排除私有 Skill 路径、Webhook 密钥和授权头。

## 验证已部署的版本

```sh
systemctl status orbipin-sandbox.service orbipin.service
curl --fail --silent --show-error https://orbipin.oines.dev/api/v1/health
```

健康接口只报告 HTTP 服务是否响应。Apple 登录、跨设备同步、推送和撤销授权需要分别验证。
