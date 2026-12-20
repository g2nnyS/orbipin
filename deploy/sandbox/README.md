# 脚本沙箱

托管服务通过 Unix socket 调用独立的脚本进程。每次执行由一个新的 gVisor 实例处理，包括源码编译、模块初始化和函数调用。进程退出后才向服务端报告完成。服务端仍负责权限检查、外部请求、数据校验和事务提交。沙箱没有直接网络访问，也没有读取密钥原文的 RPC。

## 部署

在 Linux 上安装 gVisor 的 `runsc` 到 `/usr/local/bin/runsc`。需要内核允许非特权用户命名空间。以下是每个版本目录中沙箱需要的文件。目录和文件由 root 控制，服务账户只有读和执行权限。

```sh
mkdir -p "$release/rootfs"
CGO_ENABLED=0 go build -trimpath -o "$release/orbipin-sandboxd" ./server/cmd/orbipin-sandboxd
CGO_ENABLED=0 go build -trimpath -o "$release/rootfs/runner" ./server/cmd/orbipin-runner
cp deploy/sandbox/config.json "$release/config.json"
```

`rootfs/` 里只放 `runner`。服务通过 `/opt/orbipin/current` 指向当前版本。首次部署在服务器上以 root 运行 `deploy/sandbox/install.sh`。API 的 systemd 单元使用 `SupplementaryGroups=orbipin-sandbox` 访问 `/run/orbipin-sandbox/runner.sock`。切换版本后执行 `systemctl restart orbipin-sandbox.service`。在开始接收请求前，通过以下命令验证两个连续任务的宿主回调。

```sh
systemd-run --quiet --wait --collect --pipe -p User=orbipin \
  -p SupplementaryGroups=orbipin-sandbox /usr/bin/python3 "$PWD/deploy/sandbox/check.py"
```

## 执行边界

- 单核主机运行一个预热空实例。API 的 8 秒预算包含等待，进程内的 JS 内存上限为 32 MiB。独立 systemd 单元限制整个沙箱进程组的内存、CPU 和任务数。进程失去响应时，监控计时器让 systemd 回收完整进程组。
- 单次执行最多 128 次宿主调用，其中最多 4 次网络请求、16 次日志、16 次视图写入、4 次列表读取。单条消息上限 2 MiB，双向累计 8 MiB，均按序列化后大小计算。
- 本地运行 `go test -race ./server/internal/runtime ./server/internal/sandbox`。在专用测试主机上，可设置 `ORBIPIN_TEST_SANDBOX_SOCKET=/run/orbipin-sandbox/runner.sock`，用 `go test -count=1 -run '^TestIsolated' ./server/internal/runtime` 测试真实沙箱的权限、超时、回收和失败处理。
