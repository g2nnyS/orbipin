# OrbiPin 运营统计

首批测试优先看两个问题。新用户能否在一天内创建第一张卡片？已有卡片的更新是否可靠？

## 获取报告

[orbipin-stats](../server/cmd/orbipin-stats/main.go) 在数据库主机上输出一份 JSON。它通过本地 PostgreSQL 对等认证连接，运行时不需要 Apple 或用户密钥。命令没有公网接口，不会向第三方发送数据。

在仓库根目录构建 Linux x86-64 版本。将生成的文件安装到主机的 `/usr/local/bin/orbipin-stats`。

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' \
  -o bin/orbipin-stats ./server/cmd/orbipin-stats
```

将仓库中的 `deploy/stats/` 一并复制到服务器。按需手动查询时以 `orbipin` 身份运行 CLI。系统会通过本地 Unix socket 与 PostgreSQL 对等认证，不需要另存数据库密码。

```sh
runuser -u orbipin -- /usr/local/bin/orbipin-stats
runuser -u orbipin -- /usr/local/bin/orbipin-stats -yesterday
```

默认的 `window` 是过去 24 小时。`-yesterday` 把它切换到上一个完整的 UTC 自然日，包含开始时刻，不含结束时刻。其余字段始终以查询时刻 `as_of_utc` 为准。所有比率取值范围为 0 到 1。分母为零时显示 `null`。

## 每日汇总

将二进制和安装目录放在主机上，由管理员执行以下命令。脚本会安装 CLI、启用定时器并立即生成一份前一天的报告。再次安装时会更新 CLI 和脚本。常规服务端二进制发布不包含运维工具。

```sh
sh deploy/stats/install.sh ./bin/orbipin-stats
systemctl list-timers orbipin-stats.timer
systemctl show orbipin-stats.service -p Result -p ExecMainStatus
ls -l /var/lib/orbipin-stats
```

每天 00:10 UTC，`orbipin-stats.service` 以普通服务账号查询昨日指标，将结果原子写入 `/var/lib/orbipin-stats/YYYY-MM-DD.json`。目录权限为 0700，文件权限为 0600，所有者均为 root。统计过程只走本地 PostgreSQL，禁止外部联网，未配置任何外部上报。不要把报告加入 Git、公共构建产物或公开路由。

用 `systemctl start orbipin-stats.service` 重试失败的汇总，同一 UTC 日的成功重跑会替换对应文件。失败时保留已有的完整报告。主机关机错过周期后，定时器恢复时只生成上一个完整 UTC 日的报告。排查失败时使用 `journalctl -u orbipin-stats.service`，停用使用 `systemctl disable --now orbipin-stats.timer`。

## 首张卡片

`accounts` 按仍存在的工作区去重。同一个人在 iPhone 和 Mac 登录、创建多个 Agent 或为一张卡片发布多个布局，各阶段仍只记一个账号。

| 字段 | 含义 |
| --- | --- |
| `signed_in` | 至少注册过一台设备的账号。退出登录仍保留历史。 |
| `issued_agent` | 这些账号中曾经签发 Agent 凭据的账号。 |
| `authenticated_agent` | 出现过 Agent 凭据使用记录的账号。私有 Skill 链接被读取也算一次，可能来自预取。 |
| `authenticated_agent_and_card` | 同时满足上一项且发布过至少一张卡片。无法从这些记录确定发布人和步骤先后。 |
| `active_card` | 当前有至少一条未过期、未暂停、未移除的活跃展示记录。 |
| `device_request_24h` | 过去 24 小时有设备或管理凭据请求。包括后台同步，不能用作日活人数。 |

`activation.ratio` 计算首次登录后 24 小时内发布过卡片的比例。分母只包含首次设备注册已满 24 小时的账号，分子按首次成功写入展示记录的时间计算，包含静态卡片。可在 `observed_for_24h` 和 `first_card_within_24h` 查看样本量。两项都是截至当前的累计人数。

若签发很多、鉴权很少，先排查复制接入指令和读取私有链接的体验。若鉴权后很少创建卡片，再检查 Agent 的发布、布局校验和脚本运行错误。服务端尚无桌面渲染或浏览回执，不能据此推断曝光、实际同步率或七日用户留存。

## 使用和可靠性

| 字段 | 含义 |
| --- | --- |
| `window.new_accounts` 和 `first_card_accounts` | 窗口内首次登录和首次发布卡片的人数。两组账号可能不同，两者相除不能代替激活率。 |
| `window.successful_job_accounts` | 至少成功执行一个任务的账号，包括自动运行。 |
| `window.successful_action_accounts` | 至少有一个按钮触发的任务成功完成的账号。未关联程序的按钮不在此列。 |
| `window.live_activity_registered_accounts` | 设备在窗口内首次登记了某次实时活动的账号。 |
| `window.jobs` | 按最终状态更新时间计数。成功率为完成数除以完成和失败总数。跳过单列，重试成功仍只算一次。 |
| `window.apns_attempts` | APNs 接受次数除以接受和失败总次数。每次重试单独计数。未发出的请求计入跳过，例如未配置密钥。 |
| `queue` | 当前到期等待执行数、最久等待秒数、租约过期数和到期待推送数。持续升高时排查调度及执行器。 |

Apple 接受请求后仍可能延迟或丢弃通知。实际推送状态可在 [Push Notifications Console](https://developer.apple.com/notifications/push-notifications-console/) 查看汇总趋势。安装、会话、崩溃和反馈使用 [TestFlight](https://developer.apple.com/help/app-store-connect/test-a-beta-version/testflight-overview/)。正式发布后可补看 [App Store Connect Analytics](https://developer.apple.com/app-store-connect/analytics/)，使用数据受共享意愿和隐私阈值限制。

## 隐私和留存

- [查询](../server/internal/store/stats.sql)在只读一致性快照中逐个绑定工作区，并保留行级安全策略。连接角色不能是超级用户或拥有 BYPASSRLS。默认沿用托管版数据库地址，可用 `ORBIPIN_DATABASE_URL` 指向独立测试库。
- 不增加埋点、数据表或用户级历史。报告不含账号标识、卡片内容、脚本、URL、令牌、请求参数或错误原文。命令本身不落盘。小样本汇总仍应仅供维护者查看。
- 删除账号后，下一次查询不再包含该账号。删除程序也可能级联清除任务。普通历史记录约保留三天，高频日志可能更早被清理。报告只统计查询时仍保存的记录，不能作为计费账本。
- 每次成功生成日报后，脚本清理距报告日期已满 30 天的旧日报。已导出的汇总不会因账号删除而重新计算。跨日对比应使用 `window`，多个自然日的人数相加不能得到周活人数。
