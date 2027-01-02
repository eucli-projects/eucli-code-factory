# eucli-repodesk

`eucli-repodesk`（简称 **RepoDesk**）是多分支仓库登记与只读 Git 视图工具集，包含协议规范、Go 核心实现（独立服务端 `eucli-rdd`、CLI `eucli-rd`、桌面端本地桥接进程 `eucli-repodesk-backend`）、只读 Git 视图引擎（`eucli-rdd-gitview`）以及随包内置服务端的 `fast-window` 桌面客户端（`eucli-repodesk`，源码位于 `eucli-repodesk-desktop/`）。

**职责边界**
- 负责：以零配置方式识别并登记多分支 `xxx-dev-space` 目录布局与任意普通本地 Git 仓库；只读展示全部工作树与本地分支、提交历史、未提交工作区改动（已暂存 / 未暂存 / 未跟踪）与文件 diff；支持桌面端内置服务器开箱直连与外部独立 `eucli-rdd` 服务切换。
- 不负责：分支创建或退役、工作树变更、文件模板改写、端口分配、PR 看板、任务管理、体系反馈或任何写入 Git 对象的操作。

## 场景速查

- **快速本地自检（全静态门禁 + 全量单测/属性测试）**：`go -C .dev-tools run ./cmd/run-actions --root .. verify-fast`
- **离线全量验证（含隔离探针、可复现构建、基准与 Go E2E）**：`go -C .dev-tools run ./cmd/run-actions --root .. verify-all-local`（或由 `verify-all` 经 `ci-route` 路由至云端 CI 并在结束后自动归档当次运行日志）
- **同步云端日志档案（复盘慢点与故障）**：`go -C .dev-tools run ./cmd/ci-logs --root ..`（或动作 `ci-logs-sync`），增量拉取最近 100 次云端测试与发版完整日志及耗时索引（多分支空间落外层 `runtime/ci-logs/`，单仓落 `.ci-logs/`，自带局部忽略绝不入库）
- **本机 `eucli-inst` 桌面与 CDP 实机验收**：`go -C .dev-tools run ./cmd/run-actions --root .. verify-e2e`

## 导航

### 一、协议规范（`protocol/`，规范最高权威）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [体系协议总纲](protocol/overview.md) | 产品定位、双形态登记、术语与只读职责边界总览（规范最高权威） | 理解设计原则、查证边界或修改实现前 |
| [执行者](protocol/actors.md) | 独立服务端 `eucli-rdd`、`eucli-rd` CLI、桌面端内置托管模式、登记制与格式迁移 | 改动服务端/客户端职责、内置托管或持久化迁移前 |
| [开发空间](protocol/dev-space.md) | 零配置 `xxx-dev-space` 布局识别与普通本地 Git 仓库双形态登记规范 | 理解目录探测、工作树识别与搬移重登记时 |
| [Git 操作](protocol/git-operations.md) | 明确 RepoDesk 全链路严格只读：纯 Go `.git` 元数据读取与 `eucli-rdd-gitview` 只读视图 | 排查或改动 Git 元数据读取与只读视图边界时 |

### 二、核心实现与桌面控制台

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [eucli-repodesk 架构](eucli-repodesk/docs/architecture.md) | Go 服务端/CLI/控制台后台的分层、模块、基础设施、OpenAPI v5 约定与测试体系 | 开发或排查 `eucli-rdd` / `eucli-rd` / `eucli-rdd-gitview` 时 |
| [eucli-repodesk-desktop 桌面控制台](eucli-repodesk-desktop/README.md) | `fast-window` 桌面端结构、随包内置服务器与外部服务器切换、Git 视图与打包命令 | 开发、构建或调试桌面控制台时 |
| [控制台启动配置 (`eucli-repodesk-desktop/launch/`)](eucli-repodesk-desktop/launch/README.md) | 同机多开控制台时的实例名、数据目录与前端开发端口隔离配置 | 本机多分支同时启动多份控制台时 |

### 三、纯 Go 测试与治理底座（对齐 `eucli-test-base`，版本见 [`eucli-templates.json`](eucli-templates.json)，[总览](.dev-tools/README.md)）

| 模块 / 验证原子 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [共享支撑底座 (`common/`)](.dev-tools/common/README.md) | 零依赖公共支撑：自隔离会话、进程树回收、哨兵目录、零污染守卫、造数引擎、CI 路由与日志滚动归档原语 | 扩展新验证原子或排查隔离机制时 |
| [跨平台动作执行器 (`run-actions`)](.dev-tools/cmd/run-actions/README.md) | 读取 `eucli-run.json` 顺序或有界并行编排薄封装动作，防循环依赖并透传退出码 | 维护组合验证入口或排查动作调度时 |
| [云端 CI 路由器 (`ci-route`)](.dev-tools/cmd/ci-route/README.md) | 将 `verify-all` / `verify-instances` 默认路由到 GitHub Actions 云端 CI（跑完自动归档日志）并保留 `*-local` 兜底 | 调整云端验证路由或排查未推送拦截时 |
| [云端日志滚动档案 (`ci-logs`)](.dev-tools/cmd/ci-logs/README.md) | 增量拉取最近 100 次云端测试与发版完整日志、作业耗时与汇总索引，自适应单仓/多分支空间落点并自带局部忽略 | 定期复盘云端耗时瓶颈、偶发抖动与历史失败根因时 |
| [底座测试数据生成器 (`cmd/eucli-testdata`)](.dev-tools/cmd/eucli-testdata/README.md) | **推荐日常开发与排障使用**：纯 Go 通用测试数据即代码引擎（`list`/`generate`/`clean`）与外部目录注入守卫 | 运行底座造数自检或扩展纯 Go 造数主题时 |
| [静态文档体检 (`verify-doc-check`)](.dev-tools/cmd/verify-doc-check/README.md) | 封装 `edm` 执行严格一跳文档门禁及两跳/死链隔离负向反证 | 排查文档死链、命名、一跳深度或依赖锚点时 |
| [静态密钥扫描 (`verify-secret-scan`)](.dev-tools/cmd/verify-secret-scan/README.md) | 封装 `gitleaks` 执行 `dir`/`staged`/`git` 三态脱敏扫描与陷阱反证 | 排查或调整密钥扫描规则时 |
| [Go 静态代码检查 (`verify-static-lint`)](.dev-tools/cmd/verify-static-lint/README.md) | 统一对 `.dev-tools`、`eucli-repodesk` 与 `.dev-tools/release/eucli-rdd` 执行 `gofmt`/`go build`/`go vet`/`golangci-lint` | 排查 Go 编译、类型与 Lint 规则门禁时 |
| [单一事实源基线 (`verify-ssot`)](.dev-tools/cmd/verify-ssot/README.md) | 通用基线 + 模板提示：校验现存根清单版本一致性并输出五类单一事实源按仓核查方向 | 核对版本清单一致性或扩展跨边界 SSOT 校验时 |
| [多栈 Lint 配置基线 (`verify-lint-baseline`)](.dev-tools/cmd/verify-lint-baseline/README.md) | 通用基线 + 模板提示：递归校验 Rust/TS/Python 严格 Lint 配置基线（`LINT-09/10/11`） | 排查 Rust Clippy 或 TypeScript/ESLint 基线规则时 |
| [硬编码超时反模式基线 (`verify-timeout-baseline`)](.dev-tools/cmd/verify-timeout-baseline/README.md) | 通用基线 + 模板提示：全仓扫描非测试 Go 与 JS/TS 硬编码超时字面量（`AP-01`） | 排查超时常量化与活性管理基线时 |
| [云端构建缓存门禁 (`verify-build-cache`)](.dev-tools/cmd/verify-build-cache/README.md) | 已定型摘牌：核查 CI/发版 Go 预装范围、Cargo 共享与分档缓存、`build-override` 优化及脚本防脱靶（`CACHE-01~04`） | 调整 CI/发版工作流或构建脚本缓存策略时 |
| [测试体系元自检 (`verify-test-system`)](.dev-tools/cmd/verify-test-system/README.md) | 校验导入隔离、单文件行数上限（`SIZE-01`）、配置基线、`CI-01/02`、模板印记与文档洁净度 | 排查测试与治理体系元规范红灯时 |
| [隔离与进程树自检 (`verify-isolation`)](.dev-tools/cmd/verify-isolation/README.md) | 以独立探针二进制验收并发隔离、锁/端口冲突拒绝、孙进程清零与零污染 | 校验多实例隔离与进程回收契约时 |
| [底座测试数据基线与验收 (`cmd/verify-testdata`)](.dev-tools/cmd/verify-testdata/README.md) | 通用基线 + 模板提示：校验纯 Go 造数目录（`--static` 接入 `verify-static-readonly`）与全生命周期确定性指纹、防重追加及目标目录守卫 | 校验底座造数契约并提醒接入业务造数主题时 |
| [可复现构建验收 (`verify-repro-build`)](.dev-tools/cmd/verify-repro-build/README.md) | 双独立目录与独立缓存核验 `eucli-rd` CLI 逐字节 SHA-256 可复现构建 | 校验构建可复现性与零污染时 |
| [性能基准验收 (`verify-benchmark`)](.dev-tools/cmd/verify-benchmark/README.md) | 预热多轮中位数/P95 性能门禁与基线退化拦截原子 | 运行或配置性能基准回归门禁时 |

### 四、按仓定制占位入口（运行即提示补全方向）

| 占位入口 | 对应场景 | 处理方式 |
| --- | --- | --- |
| [数据迁移与恢复 (`verify-data-migration`)](.dev-tools/cmd/verify-data-migration/README.md) | `server.toml` v1→v3 跨版升级、备份回滚与坏备份故障恢复端到端验证 | 按本仓落位实测后摘牌 |
| [子进程安全与进程树 (`verify-subprocess-safety`)](.dev-tools/cmd/verify-subprocess-safety/README.md) | `eucli-rdd-gitview` 与桌面侧车的输出限流、防洪与整树终止验证 | 按本仓落位实测后摘牌 |
| [安全策略判定 (`verify-security-policy`)](.dev-tools/cmd/verify-security-policy/README.md) | `fileview`/`gitview`/外部链接守卫统一路径穿越与保守拒绝对抗矩阵 | 按本仓落位实测后摘牌 |
| [路径与文件名函数化归口 (`verify-path-centralization`)](.dev-tools/cmd/verify-path-centralization/README.md) | 配置/数据/画像/启动文件名收敛至单一路径入口函数（去硬拼接） | 按本仓落位门禁后摘牌 |
| [视觉色号与间距设计令牌化 (`verify-visual-tokens`)](.dev-tools/cmd/verify-visual-tokens/README.md) | `eucli-repodesk-desktop` 样式与组件拦截裸色号/固定间距字面量 | 按本仓落位门禁后摘牌 |

### 五、仓库专属开发工具与实机验收插件

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [CLI 打包与版本工具 (`release/eucli-rdd`)](.dev-tools/release/eucli-rdd/README.md) | `eucli-rd` CLI 的正式构建校验与体系仓库版本号管理 | 构建 CLI 或调整发布版本时 |
| [业务测试数据生成器 (`eucli-testdata`)](.dev-tools/eucli-testdata/README.md) | 基底服务数据、固定 Git 场景、双形态登记、批量多工作树与故障样本生成 | 构造标准化业务测试/演示数据集时 |
| [应用级与实机验证插槽 (`general-verification-tools`)](.dev-tools/general-verification-tools/README.md) | 零依赖 Node ESM 应用静态检查插槽、多栈属性聚合与 `eucli-inst` 实机验收目录 | 维护或扩展应用级验证插件时 |
| [Node 验证共享支撑库 (`general-verification-tools/lib`)](.dev-tools/general-verification-tools/lib/README.md) | 实机验证原子共用的进程托管、原生 CDP、CLI/HTTP 客户端与零污染守卫模块 | 扩展或调试 Node 实机验证原子时 |
| [`verify-app-lint`](.dev-tools/general-verification-tools/verify-app-lint/README.md) | 串行执行 Rust（`gitview` + `console-tauri`）与前端 TypeScript/ESLint/OpenAPI 静态检查 | 排查 clippy / fmt / typecheck / eslint / API 漂移时 |
| [`verify-property-tests`](.dev-tools/general-verification-tools/verify-property-tests/README.md) | Go 属性/模糊测试、Rust `proptest` 与 Console `fast-check` 聚合验证原子 | 运行或排查多栈属性测试时 |
| [`verify-inst-server`](.dev-tools/general-verification-tools/verify-inst-server/README.md) | `eucli-inst` 租约内的隔离 `eucli-rdd` + `eucli-rdd-gitview` + `eucli-rd` 实机原子 | 运行或排查服务端/CLI/GitView 实机闭环时 |
| [`verify-testdata`](.dev-tools/general-verification-tools/verify-testdata/README.md) | 租约内装载 `showcase` / `faults` 数据集的业务测试数据端到端验证原子 | 验证业务测试数据生成器契约与故障拒收时 |
| [`verify-console-light`](.dev-tools/general-verification-tools/verify-console-light/README.md) | 隔离服务端 + 真实 Go 侧车 + Vite 的无头浏览器 CDP 界面直连验证原子 | 运行或排查控制台轻量实机验证时 |
| [`verify-console-property`](.dev-tools/general-verification-tools/verify-console-property/README.md) | 复用隔离控制台栈的固定种子随机状态机交互探索验证原子 | 运行或排查控制台状态机探索时 |
| [`verify-console-desktop-silent`](.dev-tools/general-verification-tools/verify-console-desktop-silent/README.md) | 零可见窗口启动真实桌面装配包并验证内置服务器开箱直连的完整桌面验证原子 | 运行或排查桌面装配包静默实机验证时 |

## 仓库组成

- `protocol/`：体系协议原文（语义源码；实现与协议不一致时以协议为准）。
- `eucli-repodesk/`：Go 模块，产出独立 HTTP 服务端 `eucli-rdd`、命令行客户端 `eucli-rd` 与桌面端本地桥接进程 `eucli-repodesk-backend`。
- `eucli-rdd-gitview/`：Rust 只读 Git 视图子进程（基于 `gitoxide`），随 `eucli-rdd` 同目录运行。
- `eucli-repodesk-desktop/`：Tauri v2 + React 桌面客户端，构建与发布时把 `eucli-rdd` 与 `eucli-rdd-gitview` 一并随包内置，启动即自动托管直连，同时保留切换外部独立 `eucli-rdd` 服务的能力。
- `.dev-tools/`：独立纯 Go 测试与治理底座（对齐 `eucli-test-base`，版本见 [`eucli-templates.json`](eucli-templates.json)）、CLI 打包与版本工具（`release/eucli-rdd/`）、业务测试数据生成器（`eucli-testdata/`）及应用级/实机验证插槽（`general-verification-tools/`）。

## 发布（Release）

两个正式发布通道均通过本仓 GitHub Actions 手动触发：

- **桌面控制台（含随包内置 `eucli-rdd` 与 `eucli-rdd-gitview`）**：[`.github/workflows/release-desktop.yml`](.github/workflows/release-desktop.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`，`app_dir: eucli-repodesk-desktop`）：

  ```bash
  gh workflow run release-desktop.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-desktop.yml                   # 正式发布
  ```

- **命令行客户端（`eucli-rd`）**：[`.github/workflows/release-cli.yml`](.github/workflows/release-cli.yml)（调用 `eucli-projects/eucli-cli-release-workflows/.github/workflows/release-cli.yml@main`）：

  ```bash
  gh workflow run release-cli.yml -f dry_run=true       # 预演（不上传、不写远端索引）
  gh workflow run release-cli.yml                       # 正式发布
  ```

> 注：独立 FastWindow 服务应用发布通道（原根 `fw-app.json` 与 `release-app.yml`）已退役；`eucli-rdd` 在代码层面保持独立可部署的 HTTP 服务端形态，分发上随 `eucli-repodesk-desktop` 桌面包一起交付。

<!-- edm-dep: release.json @ 42097765b067 -->
<!-- edm-dep: eucli-run.json @ dfa139263fa0 -->
<!-- edm-dep: eucli-repodesk/go.mod @ 88ba655512fd -->
<!-- edm-dep: eucli-rdd-gitview/Cargo.toml @ 88ba655512fd -->
<!-- edm-dep: eucli-repodesk-desktop/package.json @ 42097765b067 -->
<!-- edm-dep: eucli-cli.json @ 88ba655512fd -->
