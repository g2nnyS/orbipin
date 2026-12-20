# 在 Mac 上预览卡片

`orbipin-render` 复用 App 的 SwiftUI 预览与本机 SF Symbols，适用于 macOS 14 及以上版本。使用 Xcode 26 在仓库根目录构建并测试。

```sh
swift build -c release --package-path apple --product orbipin-render
swift test -c release --package-path apple
bin=$(swift build -c release --package-path apple --show-bin-path)
echo '{"version":2,"root":{"type":"text","text":"下一班车还有 3 分钟"}}' |
  "$bin/orbipin-render" - /tmp/orbipin-example --appearance both
open /tmp/orbipin-example/overview.png
```

命令为 `orbipin-render <文件或 -> <输出目录> [--appearance light|dark|both]`。支持裸 View v2、单条发布记录以及 `{"surfaces":[...]}`。裸视图同时预览小组件和实时活动。发布记录未提供 `presentations` 时默认预览小组件。共享 `cardId` 或 `cardKey` 的展示面按 App 规则组合。输入上限 1 MiB，每份视图最多 32 KiB，每批最多 32 条展示记录、12 张卡片。

默认同时输出浅色和深色预览。打开 `overview.png` 查看总览，按 `manifest.json` 索引检查单张 2 倍分辨率 PNG。文件名使用顺序编号，建议每次使用新目录。缺少目录时自动创建。

独立二进制只依赖系统框架，不加载 App 账号、网络或图片缓存。图片节点显示占位图，交互控件只显示样式。渲染使用代表性尺寸和本机字体，实际设备上仍需检查系统裁切、动态字号、推送与交互。检查脚本或校验服务端协议可先使用 [orbipin-check](../../server/cmd/orbipin-check/README.md)。
