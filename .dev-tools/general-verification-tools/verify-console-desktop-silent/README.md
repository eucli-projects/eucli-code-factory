> 上级：[返回通用验证工具索引](../README.md)

# verify-console-desktop-silent：控制台完整静默桌面档

在 `eucli-inst` 租约内复制一份真实桌面装配包（含随包内置的 `eucli-cfd` 与 `eucli-cfd-gitview`），注入隔离 `APPDATA`/`LOCALAPPDATA`、数据目录与 WebView2 缓存，在**无 `connection.toml`** 的初始状态下以零可见窗口姿态启动，验证开箱即用内置服务器自动拉起与直连、WebView2 CDP 诊断、数据落点与整树统一关停。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/4 WebView2 CDP、内置服务器开箱直连与隐藏窗口 | 无预先配置时自动拉起随包内置 `eucli-cfd` 并直达「仓库与开发空间」总览页；「连接设置」页显示「内置服务器」、租约数据目录与打码 Key（零明文泄露）；主程序、Go 侧车与内置 `eucli-cfd` 均来自租约副本；连续采样面向用户的顶层可见窗口数为 0 |
| 2/4 数据与单实例状态 | `single-instance.json` 与 WebView2 数据目录均落在租约隔离目录内 |
| 3/4 零 console error / 零 pageerror | 控制台错误、未捕获异常与 error 级日志均为 0 |
| 4/4 统一关停 | 控制端点 `close` 后主进程、Go 侧车、内置 `eucli-cfd` 与 WebView2 整树退净、CDP 端口关闭、单实例状态清理 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-desktop-silent/run.mjs [--skip-build] [--app-dir <装配包目录>]
```
