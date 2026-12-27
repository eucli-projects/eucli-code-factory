> 上级：[返回 .dev-tools 索引](../README.md)

# general-verification-tools：应用级与实机验证插槽

跨组件的业务与实机验证插件集合。全部为**零依赖 Node ESM**，只使用 Node 标准库；每个工具职责单一且自带单元自测（`*.test.mjs`），由根 `eucli-run.json` 经纯 Go 编排器 [run-actions](../cmd/run-actions/README.md) 统一调度。

Go 静态检查、密钥扫描与文档体检已统一收口到纯 Go 底座（[verify-static-lint](../cmd/verify-static-lint/README.md)、[verify-secret-scan](../cmd/verify-secret-scan/README.md)、[verify-doc-check](../cmd/verify-doc-check/README.md)）。

| 工具 | 职责 | 详细说明 |
| --- | --- | --- |
| [verify-app-lint/run.mjs](verify-app-lint/run.mjs) | 串行执行 Rust（`gitview` + `console-tauri`）与前端 TypeScript/ESLint/OpenAPI 静态检查项 | [verify-app-lint/README.md](verify-app-lint/README.md) |
| [verify-property-tests/run.mjs](verify-property-tests/run.mjs) | 串行执行 Go `TestProperty*` + 短时 `Fuzz*`、Rust gitview `proptest` 与 Console `fast-check`，并核验零语料残留 | [verify-property-tests/README.md](verify-property-tests/README.md) |
| [verify-inst-server/run.mjs](verify-inst-server/run.mjs) | 在 `eucli-inst` 租约内验证隔离 `eucli-cfd` + `eucli-cfd-gitview` + `eucli-cf` 的鉴权、双形态登记与只读 Git 视图 | [verify-inst-server/README.md](verify-inst-server/README.md) |
| [verify-console-light/run.mjs](verify-console-light/run.mjs) | 隔离 `eucli-cfd` + 真实控制台 Go 侧车 + Vite，无头浏览器经原生 CDP 验证全部页面 | [verify-console-light/README.md](verify-console-light/README.md) |
| [verify-console-property/run.mjs](verify-console-property/run.mjs) | 复用同一隔离栈，用固定种子做确定性随机状态机交互探索 | [verify-console-property/README.md](verify-console-property/README.md) |
| [verify-console-desktop-silent/run.mjs](verify-console-desktop-silent/run.mjs) | 静默启动真实桌面装配包，验证随包内置服务器开箱直连、WebView2 CDP、零可见窗口与整树关停 | [verify-console-desktop-silent/README.md](verify-console-desktop-silent/README.md) |
| [verify-testdata/run.mjs](verify-testdata/run.mjs) | 在租约内生成并装载 `showcase` / `faults` 数据集，验证生成器契约、CLI 一致性、控制台展示与故障拒收 | [verify-testdata/README.md](verify-testdata/README.md) |

## 公共基础库

实机验证原子共用 [lib/](lib/README.md) 下的零依赖支撑模块（详细说明见 [lib/README.md](lib/README.md)）。

## 自测

```text
node --test ".dev-tools/general-verification-tools/**/*.test.mjs"
```
