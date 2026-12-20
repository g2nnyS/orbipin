# 单机部署

托管版使用一台 Debian 13 x86-64 主机。Caddy 接收 HTTPS，API 和 PostgreSQL 只监听本机。API 以 `orbipin` 运行，JS 执行进程使用独立的 `orbipin-sandbox` 身份。域名、Apple 应用标识和 App Group 在客户端、服务端与开发者后台必须一致。

## 日常发布

合并到 `main` 后，[CI](../.github/workflows/ci.yml) 测试发生变化的模块。检查成功会触发 [Deploy hosted API](../.github/workflows/deploy.yml)。在 GitHub 核对来源提交并批准 `production`。发布只使用最新的主分支代码，重新构建 Linux 二进制，不接收 PR 的构建产物。也可以在主分支手动触发。

发布账号的 SSH 公钥绑定固定命令，无法打开交互式终端。接收端按固定路径和大小上限读取四个文件，校验完整性，切换版本后依次重启沙箱和 API。启动检查失败时尝试恢复上一份可运行版本。数据库迁移仍需单独保证向后兼容。公网检查失败时先区分 CDN、源站与应用问题，避免误回退。

```sh
python3 deploy/smoke.py
systemctl status orbipin orbipin-sandbox caddy postgresql
journalctl -u orbipin -u orbipin-sandbox --since '10 minutes ago'
```

健康检查只验证 HTTP。发布后还应确认设备收到卡片、Webhook 更新、按钮响应、Agent 吊销和实时活动生命周期。登录、App Store 和 TestFlight 的凭据清单见 [Apple 发布](../apple/README.md)。

## 域名与首次安装

将域名指向主机，允许 80 和 443 入站。Cloudflare 代理开启时，允许 ACME 的 HTTP 验证路径，源站取得证书后选择 Full (strict)。不要为身份、API、Webhook 或 Skill 路径添加强制缓存。私密 Skill 链接和 Webhook 路径本身就是凭证，请勿记录原始请求 URL。使用其他域名时同步修改 [Caddyfile](Caddyfile)、`ORBIPIN_PUBLIC_URL`、Apple 客户端和验收脚本。

先在开发机执行 `make release` 和 `ssh-keygen -t ed25519 -f <仓库外的专用部署密钥路径>`。在主机安装 PostgreSQL 17、Caddy、sudo、Python 3、curl 和 [gVisor 官方稳定版 runsc](https://gvisor.dev/docs/user_guide/install/)。将仓库里的 `deploy/`、`bin/release/` 和**部署公钥**复制到主机的受控目录。以下初始化命令仅用于新主机，使用 root 在该目录运行。

```sh
# 如 runsc 已安装在 /usr/bin，提供沙箱配置约定的路径。
test -x /usr/local/bin/runsc || ln -s /usr/bin/runsc /usr/local/bin/runsc
bash deploy/bootstrap.sh
cp -R bin/release /opt/orbipin/releases/initial
chown -R root:root /opt/orbipin/releases/initial
ln -s /opt/orbipin/releases/initial /opt/orbipin/current
bash deploy/sandbox/install.sh
bash deploy/install-release.sh "$PWD/deploy.pub"
systemctl start orbipin
python3 deploy/sandbox/check.py
```

初始化脚本只在主密钥不存在时生成 32 个随机字节。生产环境请另行妥善保管 `/etc/orbipin/vault.key`。数据库和密钥缺一都会影响恢复。服务端的普通二进制更新由工作流完成。涉及 systemd 单元、Caddy、发布接收脚本和运维密钥的更改需要管理员单独安装。

在 GitHub 创建三个仅允许 `main` 的环境 `production`、`testflight`、`appstore`。设置所有者为必选审批人，独立维护时允许自审。仅在 `production` 保存以下 Environment Secrets。

| 名称 | 内容 |
| --- | --- |
| `DEPLOY_HOST` | 能直连源站 SSH 的地址，不能使用被代理的 HTTP 域名 |
| `DEPLOY_KNOWN_HOSTS` | 经已有可信 SSH 连接核实的主机名与主机公钥行 |
| `DEPLOY_SSH_KEY` | 仅限受限发布账号的私钥 |

## 配置 Apple 服务

原生登录校验使用 Apple 的公开签名密钥和允许的 App ID。使用 Apple 登录前，在开发者后台启用相应权益。登录密钥用于删除账号时向 Apple 撤销授权，APNs 密钥用于推送。两者用途不同，均不写入 Git 或 App 包。

在主机的 `/etc/orbipin/keys/` 中分别放入 `signin.p8` 和 `push.p8`，目录权限 0700，密钥权限 0600，归 root 所有。systemd 会把文件映射为服务专用凭据。将已经配置的项目写入 `/etc/orbipin/production.env`，把示例中的占位文本替换为实际标识。尚未配置的项目请整组省略。

```dotenv
ORBIPIN_APPLE_TEAM_ID=<TEAM_ID>
ORBIPIN_SIGNIN_KEY_ID=<SIGN_IN_KEY_ID>
ORBIPIN_SIGNIN_KEY_FILE=/run/credentials/orbipin.service/apple_signin.p8
ORBIPIN_APNS_KEY_ID=<PUSH_KEY_ID>
ORBIPIN_APNS_KEY_FILE=/run/credentials/orbipin.service/apple_push.p8
ORBIPIN_APNS_ENV=production
```

执行 `systemctl restart orbipin` 后检查启动日志。TestFlight 使用 production 推送，开发签名使用 sandbox。未配置 APNs 时推送会被跳过。未配置登录撤销凭据时，用户删除账号后可在 Apple 账号设置中手动移除授权。

## 集成测试

使用独立的空白 PostgreSQL 17 测试库。连接角色须为数据库所有者，不能有 SUPERUSER 或 BYPASSRLS。不要让测试目录或发布脚本指向生产数据库。

```sh
export ORBIPIN_TEST_POSTGRES='postgres://orbipin@localhost/orbipin_test?sslmode=disable'
go vet ./...
go test -race -p 1 ./...
```

在 Linux 沙箱主机上可以将 `ORBIPIN_TEST_SOCKET` 指向测试沙箱 socket，再运行 `go test ./server/internal/api -run TestHostedAccounts`。测试用 Apple 身份提供器只存在于测试二进制中。真实设备的签名、推送和系统调度需要单独验收。

## 异机备份与恢复演练

[备份脚本](backup.sh)从可信 SSH 主机读取 PostgreSQL 自定义格式导出流，直接交给 [age](https://age-encryption.org/) 加密。每日一个文件，成功后才替换当天文件并清理由该脚本命名、超过七天的归档。建议使用仅允许执行数据库导出命令的独立 SSH 凭据。运行备份的机器只需要接收方公钥，恢复私钥和 `vault.key` 需分别保管。不要在公开的 GitHub Actions 上执行数据库备份。

```sh
export ORBIPIN_BACKUP_HOST=orbipin-backup
export ORBIPIN_BACKUP_RECIPIENT="$(age-keygen -y /secure/backup.agekey)"
export ORBIPIN_BACKUP_DIR="$HOME/Library/Application Support/OrbiPin/Backups"
./deploy/backup.sh
```

在隔离环境先用 `age -d -i /secure/backup.agekey backup.dump.age | pg_restore --list` 检查目录，再恢复到新的空数据库，核对表、权限和账号边界。不要覆盖运行中的数据库。脚本只备份业务库，不包含 Apple 私钥、主机配置与凭据加密密钥。

## 每日自动快照

[定时器](backup/orbipin-backup.timer)每天 UTC 01:40 在数据库主机执行 `pg_dump -Fc` 并直接使用 age 接收方公钥加密。出错保留前一次成功快照。每个归档上限 2 GiB，磁盘剩余不足 3 GiB 时任务会失败，需及时处理。成功后保留最近约三天文件。源站本地快照可用于误操作恢复，不能覆盖整机丢失。

在可信的恢复设备上安装 age，使用 `age-keygen -o backup.agekey` 生成私钥，并运行 `age-keygen -y backup.agekey > recipient` 导出接收方。仅将 `recipient` 传到服务器，确保服务器的 age 版本支持该公钥类型。在主机以 root 执行以下命令。

```sh
bash deploy/backup/install.sh /secure/recipient
systemctl list-timers orbipin-backup.timer
journalctl -u orbipin-backup.service --no-pager -n 10
```

建议定期拉取 `/var/backups/orbipin/*.dump.age` 到另一台设备，并保留凭据主密钥的离线加密副本。恢复前用 `age -d -i backup.agekey file.dump.age | pg_restore --list` 验证归档。恢复演练使用独立集群和空库。不要把已删除的用户数据直接从旧快照带回生产环境。
