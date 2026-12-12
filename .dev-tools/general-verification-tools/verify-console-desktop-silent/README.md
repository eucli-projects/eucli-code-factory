> 上级：[返回通用验证工具索引](../README.md)

# verify-console-desktop-silent：控制台完整静默桌面档

在 `eucli-inst` 租约内复制一份真实桌面装配包，注入隔离 `APPDATA`/`LOCALAPPDATA`、数据目录与 WebView2 缓存，以零可见窗口姿态启动，附着 WebView2 CDP 验证界面、真实 Go 侧车、数据落点与统一关停。

## 隔离方式

- 清单：[launch/eucli-inst-console-desktop.toml](../../../launch/eucli-inst-console-desktop.toml)，申请 `cdp` 命名端口，`[protect] git_clean = true`。
- 托管进程：清单内的 `stack` 进程运行 [harness.mjs](harness.mjs) 的 `supervise` 模式：
  1. 把 `eucli-cf-console/dist-app/v5-windows-dev/package` 复制到租约 `{{dir.temp}}/desktop-app/`；
  2. 在副本旁写入 `launch.local.json`，实例名按租约区分，`dataDir` 指向租约数据目录；
  3. 注入 `APPDATA`、`LOCALAPPDATA`、`FW_APP_DATA_DIR`、`WEBVIEW2_USER_DATA_FOLDER` 与 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=<cdp>`；
  4. 以 `--fw-action hide` 启动，确认 WebView2 CDP 挂载后打印 `STACK_READY`。
- 被测命令：`eucli-inst run -- ... harness.mjs verify` 附着 CDP 完成验证，并通过控制端点 `close` 走统一关停。
- 租约结束时 Job Object 终止整个托管栈。

## 装配包构建

入口 `run.mjs` 自动检测 `dist-app/v5-windows-dev/package` 是否缺失或陈旧（对比 `eucli-cf-console/src/`、`src-tauri/src/`、`eucli-code-factory/cmd/eucli-cf-console/`、`eucli-code-factory/internal/console/` 的修改时间），陈旧时执行 `pnpm --dir eucli-cf-console run build:app:dev`：

- 深工作树下把 Cargo 目标目录重定向到系统临时目录，并在 `src-tauri/target` 建立目录联接，既规避 `LNK1104`，也保持装配脚本的固定产物路径；
- 构建前快照 `src-tauri/gen/schemas/*.json`，结束后恢复被 `tauri-build` 改写的已跟踪文件。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/5 WebView2 CDP 与隐藏窗口 | CDP 页面目标、控制台外壳与连接设置页（证明真实 Go 侧车已连接）；主程序与侧车路径来自租约副本；WebView2 内核进程存在；连续采样面向用户的顶层可见窗口数为 0 |
| 2/5 数据与单实例状态 | `single-instance.json` 落在注入的 `LOCALAPPDATA` 下且 PID 与主进程一致；WebView2 数据目录落在租约数据目录并有实际内容 |
| 3/5 零 console error / 零 pageerror | 控制台错误、未捕获异常与 error 级日志均为 0 |
| 4/5 统一关停 | 控制端点 `close` 返回成功；主进程树退净、CDP 端口关闭、单实例状态被清理 |

Win32 窗口统计会排除带 `WS_EX_TOOLWINDOW` 或 `WS_EX_NOACTIVATE` 的辅助窗口（WebView2 输入法覆盖层、Tao 事件目标窗口），它们不是应用主窗口；被排除的窗口类别会写入证据。

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-desktop-silent/run.mjs
node .dev-tools/general-verification-tools/verify-console-desktop-silent/run.mjs --skip-build
node .dev-tools/general-verification-tools/verify-console-desktop-silent/run.mjs --app-dir <装配包目录>
```

- `--app-dir` 指向包含 `fw-app.json` 与主程序的装配包目录，默认 `eucli-cf-console/dist-app/v5-windows-dev/package`。
- 退出码：`0` 全部通过；非零为失败原因。
- 证据：`<eucli-inst 数据目录>/evidence/eucli-code-factory-inst-console-desktop/<租约>/verify-console-desktop-silent.evidence.json`。

## 前置条件

- 本机 `eucli-inst` 服务端可达且客户端已连接。
- 已安装 `eucli-cf-console` 依赖与 WebView2 Runtime。
- 首次或源码更新后会执行完整的 dev 装配构建；`--skip-build` 只使用已有装配包。
