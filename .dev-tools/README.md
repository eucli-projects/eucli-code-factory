> 上级：[返回总入口](../README.md)

# `.dev-tools`：开发工具与纯 Go 测试治理底座

本目录与产品源码及正式发版链路物理隔离。通用测试与治理底座对齐 `eucli-test-base`（版本以根目录 [`eucli-templates.json`](../eucli-templates.json) 为单一事实源；纯标准库 Go 模块 `eucli-repodesk-devtools`，零第三方依赖）；仓库专属的 CLI 打包发布工具（`release/eucli-rdd/`）、多场景 Git/服务端测试数据生成器（`eucli-testdata/`）及前端/Rust/桌面实机验证原子（`general-verification-tools/`）挂载在同一隔离区内协同工作。

## 一、纯 Go 底座支撑与编排（对齐 `eucli-test-base`）

| 模块 / 命令 | 干嘛的 | 什么时候用 |
| --- | --- | --- |
| [common/](common/README.md) | 零依赖公共底座（自隔离、进程树、造数引擎、CI 路由、日志滚动归档、动作调度与预览原语） | 新增或扩展验证原子与业务造数主题时 |
| [cmd/run-actions/](cmd/run-actions/README.md) | 跨平台读取 `eucli-run.json` 顺序或有界并行编排薄封装动作 | 本地或云端 CI 触发组合验证入口时 |
| [cmd/ci-route/](cmd/ci-route/README.md) | 将 `verify-all` / `verify-instances` 默认路由到云端 CI（结束后自动归档日志）并保留 `*-local` 离线兜底 | 触发重型验证或排查云端路由时 |
| [cmd/ci-logs/](cmd/ci-logs/README.md) | 云端测试与发版运行日志本机 100 次滚动归档工具（`ci-logs-sync`） | 增量补拉最近 100 次云端日志与汇总索引用于定期复盘时 |
| [cmd/eucli-testdata/](cmd/eucli-testdata/README.md) | **推荐日常开发与排障使用**：纯 Go 通用测试数据即代码引擎（`list` / `generate` / `clean`） | 运行底座造数自检或扩展纯 Go 确定性造数主题时 |
| [cmd/verify-doc-check/](cmd/verify-doc-check/README.md) | `edm` 严格一跳文档体检原子与双项负向反证 | 验证文档树零死链、规范命名与一跳直达时 |
| [cmd/verify-secret-scan/](cmd/verify-secret-scan/README.md) | `gitleaks` 三模式脱敏密钥扫描原子与陷阱反证 | 验证工作区、暂存区与全历史零凭据泄露时 |
| [cmd/verify-static-lint/](cmd/verify-static-lint/README.md) | Go 静态门禁原子（`gofmt` + `go build` + `go vet` + `golangci-lint`，覆盖仓内全部 3 个 Go 模块） | 验证全仓 Go 编译、类型与广义 Lint 基线时 |
| [cmd/verify-ssot/](cmd/verify-ssot/README.md) | 跨清单版本一致性通用基线与单一事实源按仓定制引导原子 | 校验多清单版本单一事实源并核查跨边界一致性时 |
| [cmd/verify-lint-baseline/](cmd/verify-lint-baseline/README.md) | 递归多栈（Rust/TS/Python）严格 Lint 配置基线（`LINT-09/10/11`）与定制引导原子 | 核对多栈严格 Lint 配置与多子包扩展覆盖时 |
| [cmd/verify-timeout-baseline/](cmd/verify-timeout-baseline/README.md) | 全仓 Go 与 JS/TS 一刀切硬编码超时基线（`AP-01`）与定制引导原子 | 拦截裸写硬编码超时字面量并核查跨语言超时治理时 |
| [cmd/verify-build-cache/](cmd/verify-build-cache/README.md) | 云端构建缓存互通、预装工具链命中与编译期压缩静态门禁（`CACHE-01~04`，已定型摘牌） | 核对云端 CI 与发版工作流缓存互通及防缓存脱靶时 |
| [cmd/verify-test-system/](cmd/verify-test-system/README.md) | 测试与治理体系合规元自检原子（含 `SIZE-01`、`CI-01/02`、`ISO-*`、`TPL-01`） | 校验仓库测试体系自身是否遵守全部硬规范时 |
| [cmd/verify-isolation/](cmd/verify-isolation/README.md) | 底座自隔离会话、并发、锁/端口冲突与孙进程树清零验收原子 | 校验隔离底座与零污染承诺时 |
| [cmd/verify-testdata/](cmd/verify-testdata/README.md) | 底座造数目录与确定性/增量/守卫/回收验收及模板基线定制引导原子（含 `--static` 快检与 `--json`） | 校验测试数据引擎契约并在快检/全检中提醒接入真实业务造数主题时 |
| [cmd/verify-repro-build/](cmd/verify-repro-build/README.md) | 双目录独立缓存逐字节 SHA-256 可复现构建验收原子（核验 `eucli-rd` CLI 可复现构建） | 校验构建可复现性与工作区零污染时 |
| [cmd/verify-benchmark/](cmd/verify-benchmark/README.md) | 预热多轮中位数/P95 与基线回归性能验收原子 | 验证绝对耗时上限或防止性能静默退化时 |

## 二、按仓定制占位入口

以下 5 颗与本仓真实风险场景对应、尚未落地专属自动化门禁的占位入口通过 `verify-placeholders` 接入 `verify-instances-local`（其余 5 颗中 `verify-build-cache` 已定型摘牌进入静态门禁，`verify-functional`、`verify-service-auth`、`verify-extension-install`、`verify-frontend-governance` 已由本仓既有单测/属性测试/实机原子与治理棘轮覆盖或不适用，故已裁剪）：

| 占位入口 | 对应场景 |
| --- | --- |
| [cmd/verify-data-migration/](cmd/verify-data-migration/README.md) | 数据迁移与故障恢复安全（`server.toml` v1→v3 备份回滚与坏备份故障演练） |
| [cmd/verify-subprocess-safety/](cmd/verify-subprocess-safety/README.md) | 子进程限流与进程树安全终止（`eucli-rdd-gitview` 与桌面侧车输出限流与防洪） |
| [cmd/verify-security-policy/](cmd/verify-security-policy/README.md) | 安全策略判定验证（`fileview`/`gitview`/外部链接守卫统一对抗矩阵） |
| [cmd/verify-path-centralization/](cmd/verify-path-centralization/README.md) | 路径与文件名函数化归口（配置/数据/画像/启动文件去硬拼接门禁） |
| [cmd/verify-visual-tokens/](cmd/verify-visual-tokens/README.md) | 视觉色号与间距设计令牌化（`eucli-repodesk-desktop` 样式令牌静态门禁） |

## 三、仓库专属工具与实机插件

| 路径 | 用途 |
| --- | --- |
| [eucli-testdata/README.md](eucli-testdata/README.md) | 业务测试数据生成器：基底服务数据 + 固定 Git 场景 + 双形态登记状态 + 批量多工作树 + 故障样本 |
| [release/eucli-rdd/README.md](release/eucli-rdd/README.md) | `eucli-rd` CLI 的正式构建校验与体系仓库版本号管理 |
| [general-verification-tools/README.md](general-verification-tools/README.md) | 前端/Rust 静态检查插槽、多栈属性/模糊测试聚合与 `eucli-inst` 隔离实机验收原子 |

## 常用执行入口

```text
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
go -C .dev-tools run ./cmd/run-actions --root .. verify-static
go -C .dev-tools run ./cmd/run-actions --root .. verify-unit
go -C .dev-tools run ./cmd/run-actions --root .. verify-all-local
go -C .dev-tools run ./cmd/run-actions --root .. verify-e2e
```
