> 上级：[返回 .dev-tools 索引](../README.md)

# general-verification-tools：通用验证工具

跨组件的验证工具集合。全部为**零依赖 Node ESM**，只使用 Node 标准库；每个工具职责单一，既能单独运行，也能由根 `eucli-run.json` 的动作自由叠层。

| 工具 | 职责 | 详细说明 |
| --- | --- | --- |
| [verify-static-lint/run.mjs](verify-static-lint/run.mjs) | 串行执行 Go、Rust 与前端 TypeScript 的全部静态检查项 | [verify-static-lint/README.md](verify-static-lint/README.md) |
| [verify-secret-scan/run.mjs](verify-secret-scan/run.mjs) | 以 gitleaks 扫描 `dir`、`staged`、`git` 三种范围的密钥泄漏 | [verify-secret-scan/README.md](verify-secret-scan/README.md) |
| [verify-inst-server/run.mjs](verify-inst-server/run.mjs) | 在 `eucli-inst` 租约内验证隔离 `eucli-cfd` + `eucli-cfd-gitview` + `eucli-cf` 的鉴权、工作流与 Git 视图 | [verify-inst-server/README.md](verify-inst-server/README.md) |
| [verify-console-light/run.mjs](verify-console-light/run.mjs) | 隔离 `eucli-cfd` + 真实控制台 Go 侧车 + Vite，无头浏览器经原生 CDP 验证全部页面 | [verify-console-light/README.md](verify-console-light/README.md) |
| [verify-console-property/run.mjs](verify-console-property/run.mjs) | 复用同一隔离栈，用固定种子做确定性随机状态机交互探索（30 步，23 项覆盖） | [verify-console-property/README.md](verify-console-property/README.md) |
| [verify-console-desktop-silent/run.mjs](verify-console-desktop-silent/run.mjs) | 静默启动真实桌面装配包，验证 WebView2 CDP、零可见窗口、数据落点与统一关停 | [verify-console-desktop-silent/README.md](verify-console-desktop-silent/README.md) |
| [verify-testdata/run.mjs](verify-testdata/run.mjs) | 在租约内生成并装载 `showcase` / `faults` 数据集，验证生成器契约、CLI 一致性、控制台展示与故障拒收 | [verify-testdata/README.md](verify-testdata/README.md) |
| [verify-property-tests/run.mjs](verify-property-tests/run.mjs) | 串行执行 Go `TestProperty*` + 短时 `Fuzz*`、Rust gitview `proptest` 与 Console `fast-check`，并核验零语料残留 | [verify-property-tests/README.md](verify-property-tests/README.md) |
| [run-eucli-actions.mjs](run-eucli-actions.mjs) | 读取根 `eucli-run.json`，按给定顺序串行执行动作 | 本文件「动作编排器」一节 |

## 公共基础库

五个实机验证原子共用 [lib/](lib/) 下的零依赖模块，避免各写一套：

| 模块 | 职责 |
| --- | --- |
| [lib/cdp.mjs](lib/cdp.mjs) | 原生 CDP：启动无头 Chromium/Edge、读取 `DevToolsActivePort`、附着页面、带 `AbortSignal` 的 `navigate()`、控制台/异常/error 日志采集、等待点击等 DOM 助手 |
| [lib/process-probe.mjs](lib/process-probe.mjs) | 端口开关探测、进程树枚举与终止、Win32 顶层可见窗口枚举（同时枚举当前桌面与交互桌面，并区分面向用户的窗口与工具窗口） |
| [lib/runtime.mjs](lib/runtime.mjs) | 仓库根断言、`git status` 快照、环境变量清洗、子进程执行、`eucli-inst` 租约核验与证据落盘 |
| [lib/binaries.mjs](lib/binaries.mjs) | 按需构建并定位 `eucli-cfd`、`eucli-cf`、控制台后台、测试数据生成器与 `eucli-cfd-gitview`；深工作树自动重定向 Cargo 目标目录；桌面装配包陈旧检测、构建与 schema 快照恢复 |
| [lib/cfd-stack.mjs](lib/cfd-stack.mjs) | 隔离 `eucli-cfd` 栈的共用启动：复制租约内二进制、setup、常驻 serve、鉴权探活 |
| [lib/cf-client.mjs](lib/cf-client.mjs) | 真实 `eucli-cf` CLI 与带 Key 的 HTTP 接口助手 |
| [lib/console-stack.mjs](lib/console-stack.mjs) | 控制台轻量直连栈的共用启动：连接配置、真实 Go 侧车、Vite 浏览器直连适配层与开发端点核验 |
| [lib/atom.mjs](lib/atom.mjs) | 五个原子共用的 `eucli-inst run` 托管调用与收尾硬核验（端口关闭、本次租约释放、工作区前后一致；其他会话的并发租约只提示不触碰） |

## 隔离原则

- 所有实机原子只在 `eucli-inst` 租约内申请随机端口与隔离目录，全程剥离外部 `EUCLI_CF_*` 环境变量。
- 服务端口、数据目录、WebView2 缓存与单实例状态全部落在租约内；宿主机常驻 `eucli-cfd`（`:9371`）与用户默认配置目录不被访问。
- 托管进程由 `eucli-inst` 的 Windows Job Object 持有，租约结束时整棵进程树由内核终止；验证收尾仍会主动核验端口关闭与本次租约释放。同一台机器上其他会话持有的并发租约不属于本次验证，只提示不触碰。
- 证据写入 `eucli-inst` 证据目录，运行产物只落在系统临时目录。

## 动作编排器

`run-eucli-actions.mjs` 只做编排，不内置任何检查逻辑：

- 从仓库根 `eucli-run.json` 读取动作；动作可以是命令字符串，也可以是带 `command` 与 `artifact` 的对象。
- 按命令行给出的顺序串行执行，经 shell 运行，保留命令里的 glob 引号（交给 `node --test` 等工具自行展开）。
- 任一动作失败立即中断，并透传该动作的非零退出码。
- `--list` 列出全部动作与命令；`--manifest <路径>` 可改用其他清单。

```text
node .dev-tools/general-verification-tools/run-eucli-actions.mjs version-check
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-fast
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-static verify-unit
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-console-fast
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-all
```

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 全部动作通过 |
| 非零 | 首个失败动作的退出码；参数或清单错误为 `2` |
