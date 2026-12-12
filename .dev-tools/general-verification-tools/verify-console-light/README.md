> 上级：[返回通用验证工具索引](../README.md)

# verify-console-light：控制台轻量界面直连档

在 `eucli-inst` 租约内同时拉起隔离 `eucli-cfd`、真实 `eucli-cf-console` Go 侧车与 Vite（受控浏览器直连适配层），用无头 Chromium/Edge 经原生 CDP 走完总览、开发空间四个标签页、体系反馈、指南与连接设置。

## 隔离方式

- 清单：[launch/eucli-inst-console.toml](../../../launch/eucli-inst-console.toml)，申请 `api`（隔离 `eucli-cfd`）与 `web`（Vite）两个命名端口，`[protect] git_clean = true`。
- 托管进程：清单内的 `stack` 进程运行 [harness.mjs](harness.mjs) 的 `supervise` 模式：
  1. 把构建产物复制到租约 `bin/`，执行 `eucli-cfd setup` 并常驻 serve；
  2. 用真实 `eucli-cf` 建演示空间、任务、分支、PR、反馈，并在分支工作树造出已暂存/未暂存/未跟踪改动；
  3. 用租约数据目录启动真实 Go 侧车（`connection.toml` 指向隔离 `eucli-cfd`），把就绪地址写入租约内的开发端点文件；
  4. 以 `EUCLI_CF_CONSOLE_BROWSER_DIRECT=1` 启动 Vite，缓存目录改道租约临时目录。
- 被测命令：`eucli-inst run -- ... harness.mjs verify` 启动无头浏览器；浏览器进程由验证进程自己收尾。
- 租约结束时 Job Object 终止整个托管栈。

## 浏览器直连适配层

`eucli-cf-console/vite.config.ts` 仅在 `EUCLI_CF_CONSOLE_BROWSER_DIRECT=1` 且 Vite 处于 `serve` 模式时：

- 注册只读端点 `/__eucli_cf_console_dev_endpoint`，从 `EUCLI_CF_CONSOLE_DEV_ENDPOINT_FILE`（或 `URL`/`TOKEN` 环境变量）读取真实侧车地址与会话令牌；
- 把 `@tauri-apps/api/core`、`@tauri-apps/api/event`、`@tauri-apps/api/window` 别名指向 `src/shell/browserDirect/`；
- 把 `cacheDir` 改道到 `EUCLI_CF_CONSOLE_VITE_CACHE_DIR`。

正常 Tauri 开发与正式构建不设置该变量，完全不加载适配层；别名目标、serve 限定与端点注册由 `eucli-cf-console/scripts/tests/dev-protocol.test.mjs` 与治理契约测试共同约束。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/6 无头浏览器与总览页 | WebView/CDP 挂载、控制台外壳连接真实侧车、总览页展示隔离开发空间与状态 |
| 2/6 分支与 PR 标签页 | 分支名、实例身份、PR 徽标；PR 卡片标题与 Markdown 描述 |
| 3/6 Git 标签页 | 切到演示分支后看到已暂存/未暂存文件、diff 渲染；切到提交历史后看到提交并展开文件 |
| 4/6 任务标签页 | 任务编号、名称与进行中状态 |
| 5/6 体系反馈与指南 | 反馈内容与分类；指南目录至少三项且正文有实际内容 |
| 6/6 连接设置与最终诊断 | Key 只显示打码值、不出现明文；服务器地址为隔离端口；侧车/Vite/GitView 进程来自租约；0 console error、0 pageerror、0 error 级日志 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-light/run.mjs
node .dev-tools/general-verification-tools/verify-console-light/run.mjs --skip-build
```

- 退出码：`0` 全部通过；非零为失败原因。
- 证据：`<eucli-inst 数据目录>/evidence/eucli-code-factory-inst-console/<租约>/verify-console-light.evidence.json`。

## 前置条件

- 本机 `eucli-inst` 服务端可达且客户端已连接。
- 已安装 `eucli-cf-console` 依赖（`pnpm --dir eucli-cf-console install`）。
- 本机安装 Edge 或 Chrome；可用 `EUCLI_CF_BROWSER` 指定浏览器可执行文件。
- 首次运行会编译 Go、Rust 产物；`--skip-build` 仅复用已有产物。
