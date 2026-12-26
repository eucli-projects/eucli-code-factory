> 上级：[返回 .dev-tools 索引](../README.md)

# general-verification-tools：通用验证工具

跨组件的验证工具集合。全部为**零依赖 Node ESM**，只使用 Node 标准库；每个工具职责单一，既能单独运行，也能由根 `eucli-run.json` 的动作自由叠层。

| 工具 | 职责 | 详细说明 |
| --- | --- | --- |
| [verify-static-lint/run.mjs](verify-static-lint/run.mjs) | 串行执行 Go、Rust 与前端 TypeScript 的全部静态检查项 | [verify-static-lint/README.md](verify-static-lint/README.md) |
| [verify-secret-scan/run.mjs](verify-secret-scan/run.mjs) | 以 gitleaks 扫描 `dir`、`staged`、`git` 三种范围的密钥泄漏 | [verify-secret-scan/README.md](verify-secret-scan/README.md) |
| [verify-inst-server/run.mjs](verify-inst-server/run.mjs) | 在 `eucli-inst` 租约内验证隔离 `eucli-cfd` + `eucli-cfd-gitview` + `eucli-cf` 的鉴权、双形态登记与只读 Git 视图 | [verify-inst-server/README.md](verify-inst-server/README.md) |
| [verify-console-light/run.mjs](verify-console-light/run.mjs) | 隔离 `eucli-cfd` + 真实控制台 Go 侧车 + Vite，无头浏览器经原生 CDP 验证全部页面 | [verify-console-light/README.md](verify-console-light/README.md) |
| [verify-console-property/run.mjs](verify-console-property/run.mjs) | 复用同一隔离栈，用固定种子做确定性随机状态机交互探索（25 步，13 项覆盖） | [verify-console-property/README.md](verify-console-property/README.md) |
| [verify-console-desktop-silent/run.mjs](verify-console-desktop-silent/run.mjs) | 静默启动真实桌面装配包，验证随包内置服务器开箱直连、WebView2 CDP、零可见窗口与整树关停 | [verify-console-desktop-silent/README.md](verify-console-desktop-silent/README.md) |
| [verify-testdata/run.mjs](verify-testdata/run.mjs) | 在租约内生成并装载 `showcase` / `faults` 数据集，验证生成器契约、CLI 一致性、控制台展示与故障拒收 | [verify-testdata/README.md](verify-testdata/README.md) |
| [verify-property-tests/run.mjs](verify-property-tests/run.mjs) | 串行执行 Go `TestProperty*` + 短时 `Fuzz*`、Rust gitview `proptest` 与 Console `fast-check`，并核验零语料残留 | [verify-property-tests/README.md](verify-property-tests/README.md) |
| [run-eucli-actions.mjs](run-eucli-actions.mjs) | 读取根 `eucli-run.json`，按给定顺序串行执行动作 | 本文件「动作编排器」一节 |

## 公共基础库

实机验证原子共用 [lib/](lib/) 下的零依赖模块：

| 模块 | 职责 |
| --- | --- |
| [lib/cdp.mjs](lib/cdp.mjs) | 原生 CDP：启动无头 Chromium/Edge、附着页面、控制台/异常/error 日志采集与 DOM 助手 |
| [lib/process-probe.mjs](lib/process-probe.mjs) | 端口开关探测、进程树枚举与终止、Win32 顶层可见窗口枚举 |
| [lib/runtime.mjs](lib/runtime.mjs) | 仓库根断言、`git status` 快照、环境变量清洗、子进程执行、`eucli-inst` 租约核验与证据落盘 |
| [lib/binaries.mjs](lib/binaries.mjs) | 按需构建并定位全部 Go/Rust 产物与桌面装配包（含随包内置 `eucli-cfd` 与 `eucli-cfd-gitview`） |
| [lib/cfd-stack.mjs](lib/cfd-stack.mjs) | 隔离 `eucli-cfd` 栈的共用启动：复制租约内二进制、setup、常驻 serve、鉴权探活（OpenAPI v5） |
| [lib/cf-client.mjs](lib/cf-client.mjs) | 真实 `eucli-cf` CLI 与带 Key 的 HTTP 接口助手 |
| [lib/console-stack.mjs](lib/console-stack.mjs) | 控制台轻量直连栈的共用启动：外部连接配置、真实 Go 侧车、Vite 浏览器直连适配层 |
| [lib/atom.mjs](lib/atom.mjs) | 实机原子共用的 `eucli-inst run` 托管调用与收尾硬核验 |

## 动作编排器

`run-eucli-actions.mjs` 从仓库根 `eucli-run.json` 读取动作并按给定顺序串行执行，任一动作失败立即中断并透传退出码（参数或清单错误为 `2`）。

```text
node .dev-tools/general-verification-tools/run-eucli-actions.mjs version-check
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-static verify-unit
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-all
```
