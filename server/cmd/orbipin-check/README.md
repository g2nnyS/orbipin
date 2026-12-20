# 在发布前检查卡片

在仓库根目录用 Go 1.26 构建。专用标签省去 SQLite 驱动，普通开发也可以直接用 `go run ./server/cmd/orbipin-check`。

```sh
go build -tags orbipin_check -trimpath -ldflags='-s -w' -o bin/orbipin-check ./server/cmd/orbipin-check
bin/orbipin-check --help
echo '{"version":2,"root":{"type":"text","text":"下一班车还有 3 分钟"}}' | bin/orbipin-check -
```

`orbipin-check [--fixture FILE] [--manifest FILE] program.js|view.json|-` 支持以下输入。

- JavaScript 文件导出 `run(ctx)`，独立运行一次。可选的清单使用[示例格式](../../../examples/github-release/manifest.json)，仅检查声明和权限，不会根据清单另读脚本或启动定时器。没有清单时默认开放状态和视图，只允许模拟响应中出现的主机。
- JSON 可以是一份 View v2、一份包含 `title` 和 `view` 的发布请求，或 `GET /api/v1/surfaces` 返回的 `{"surfaces":[...]}`。JSON 只执行校验。裸视图补充标题和小组件布局类型，已有记录保留 ID 和版本。
- `-` 从标准输入读取，以左大括号开头时按 JSON 处理。校验通过后标准输出只有 `{"surfaces":[...]}`。每项使用与 App 相同的 [Surface](../../internal/model/model.go) 模型，可直接交给原生渲染器。没有发布内容时数组为空。日志和错误在标准错误流，失败时不输出部分卡片，退出码非零。

## 复现一次执行

```sh
cat > /tmp/orbipin-demo.json <<'JSON'
{
  "now": "2026-12-17T13:55:00+08:00",
  "event": {
    "type": "manual",
    "payload": {
      "config": {
        "courses": [{
          "id": "m1", "title": "设计基础", "location": "A302",
          "start": "2026-12-17T14:00:00+08:00",
          "end": "2026-12-17T14:45:00+08:00"
        }]
      }
    }
  }
}
JSON
bin/orbipin-check --manifest examples/campus-schedule/manifest.json \
    --fixture /tmp/orbipin-demo.json examples/campus-schedule/program.js
```

如需模拟按钮和外部接口，可用以下 fixture。所有字段均可省略，默认手动执行，`ctx.now` 为当前时间。时间用 RFC 3339 表达。动作的参数放入 `event.payload.params`，Webhook 用 `event.type = "webhook"` 与 `payload.body`。模拟请求按 HTTP 方法和完整 URL 匹配，响应体为字符串。未声明的方法默认为 GET，未声明的状态码默认为 200。

```json
{
  "now": "2026-12-20T10:00:00Z",
  "event": {"type":"action","payload":{"actionId":"inc","params":{"step":"2"}}},
  "state": {"n":5},
  "http": [{"method":"GET","url":"https://example.invalid/read","status":200,"body":"{\"count\":7}"}]
}
```

## 执行边界

检查器使用 moejs、托管版宿主调用限额和真实视图校验，脚本上限 64 KiB，执行期限 8 秒，JS 内存上限 32 MiB。HTTP 调用只返回 fixture 数据，未经声明的 URL 会报错。命名授权使用模拟值，不能读取真实凭据。脚本无法访问进程环境、持久数据库或推送服务。

本机版本在进程内运行，未启用生产环境的 gVisor 系统隔离。只用它检查可信来源的代码，使用脱敏样本。不要把令牌或私密链接放进 fixture、脚本或预览输出。检查通过只表示本次输入能运行并发布有效结构，外部接口、真实授权与 Apple 设备显示仍需分别验证。
