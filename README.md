# eucli-code-factory

`eucli-code-factory`（简称 **CF**）是多分支并行开发基础设施体系仓库，包含协议规范、面向人与 AI 的指南、Go 核心实现（服务端 `eucli-cfd`、CLI `eucli-cf`、控制台后台 `eucli-cf-console`）、只读 Git 视图子进程（`eucli-cfd-gitview`）以及 `fast-window` 桌面控制台（`eucli-cf-console`）。

**职责边界**
- 负责：开发空间治理、多分支工作树生命周期、实例身份与全局唯一端口分配、仓库适配器改写、PR 看板、管理区任务目录编号与归档、只读 Git 视图与内嵌指南。
- 不负责：分支内的编译、测试、代码审查与 Git 合并策略（由各仓库与使用者自行决定）。

## 导航

### 协议规范（`protocol/`，规范最高权威）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [体系协议总纲](protocol/总纲.md) | 体系定位、术语与职责边界总览（规范最高权威） | 理解设计原则、查证边界或修改实现前 |
| [执行者](protocol/执行者.md) | `eucli-cfd` 与 `eucli-cf` 的分工、数据、登记制、并发与格式迁移 | 改动服务端/客户端职责或持久化格式前 |
| [开发空间](protocol/开发空间.md) | 开发空间目录结构、配置、搬移与创建规范 | 初始化、登记或搬移开发空间时 |
| [分支与合并](protocol/分支与合并.md) | 分支命名、开分支、退役与 PR 看板账本协议 | 修改分支生命周期或 PR 看板逻辑前 |
| [Git 操作](protocol/Git操作.md) | 明确 CF 执行哪些 Git 操作，其余由使用者自由处理 | 排查或改动 Git 交互与只读视图边界时 |
| [实例](protocol/实例.md) | 实例身份推导、全局唯一端口分配与端口刷新机制 | 调试多分支隔离或端口分配策略时 |
| [适配器契约](protocol/适配器契约.md) | 开分支时的文件改写规则（契约 4：`render` 与 `replace`） | 编写、校验或演进适配器协议时 |

### 操作指南与内嵌镜像（`guides/` & `internal/guide/docs/`）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [体系心智与原理解析](guides/体系心智与原理解析.md) | 用大白话讲清 CF 是什么、管什么、不管什么（指南源码） | 首次接触 CF 或厘清职责边界时 |
| [AI 使用指南](guides/AI使用指南.md) | 开发空间内开分支、提 PR、退役分支的日常 `eucli-cf` 用法（指南源码） | 在 CF 开发空间中开展日常研发时 |
| [仓库接入与适配器维护指南](guides/仓库接入与适配器维护指南.md) | 编写与维护 `.dev-tools/adapter.toml`（契约 4）的操作指南（指南源码） | 接入新仓库或改动分支文件改写规则时 |
| [内嵌镜像：`mindset.md`](eucli-code-factory/internal/guide/docs/mindset.md) | `go generate` 同步的内嵌心智指南镜像（供 `eucli-cfd` 提供只读读取） | 核对内嵌指南与 `guides/` 零漂移时 |
| [内嵌镜像：`usage.md`](eucli-code-factory/internal/guide/docs/usage.md) | `go generate` 同步的内嵌日常用法指南镜像 | 核对内嵌指南与 `guides/` 零漂移时 |
| [内嵌镜像：`adapter.md`](eucli-code-factory/internal/guide/docs/adapter.md) | `go generate` 同步的内嵌适配器维护指南镜像 | 核对内嵌指南与 `guides/` 零漂移时 |

### 核心实现与桌面控制台

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [eucli-code-factory 架构](eucli-code-factory/docs/架构.md) | Go 服务端/CLI/控制台后台的分层、模块、基础设施、API 约定与测试体系 | 开发或排查 `eucli-cfd` / `eucli-cf` / `eucli-cfd-gitview` 时 |
| [eucli-cf-console 桌面控制台](eucli-cf-console/README.md) | `fast-window` 客户端结构、Git 视图、构建命令与中央登记说明 | 开发、构建或调试桌面控制台时 |
| [控制台启动配置 (`eucli-cf-console/launch/`)](eucli-cf-console/launch/README.md) | 同机多开控制台时的实例名、数据目录与前端开发端口隔离配置 | 本机多分支同时启动多份控制台时 |

### 开发工具与验证原子（`.dev-tools/`）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [开发工具总览 (`.dev-tools/`)](.dev-tools/README.md) | 适配器清单、发版工具、测试数据生成器与 `eucli-run.json` 动作编排入口 | 修改 `.dev-tools/` 或理解本地验证编排时 |
| [eucli-cfd 发布打包工具](.dev-tools/release/eucli-cfd/README.md) | 服务器与 Git 视图子进程的正式构建、基础包打包与版本号管理 | 构建发布包或调整发布版本时 |
| [统一测试数据生成器 (`eucli-testdata`)](.dev-tools/eucli-testdata/README.md) | 基底服务数据、固定 Git 场景、真实服务端状态、批量随机与故障样本生成 | 构造标准化测试/演示数据集时 |
| [通用验证工具与编排器 (`general-verification-tools`)](.dev-tools/general-verification-tools/README.md) | 零依赖 Node ESM 验证原子目录、共享 `lib/` 基础库、隔离原则与 `run-eucli-actions.mjs` | 运行 `verify-fast` / `verify-static` / `verify-unit` / `verify-all` 或新增验证原子时 |
| [`verify-static-lint`](.dev-tools/general-verification-tools/verify-static-lint/README.md) | 串行执行 Go、Rust 与前端 TypeScript 静态检查的验证原子 | 排查 lint / clippy / typecheck / API 漂移时 |
| [`verify-secret-scan`](.dev-tools/general-verification-tools/verify-secret-scan/README.md) | 以 gitleaks 扫描 `dir` / `staged` / `git` 三种范围密钥泄漏的验证原子 | 排查或调整密钥扫描规则时 |
| [`verify-property-tests`](.dev-tools/general-verification-tools/verify-property-tests/README.md) | Go 属性/模糊测试、Rust `proptest` 与 Console `fast-check` 聚合验证原子 | 运行或排查多栈属性测试时 |
| [`verify-inst-server`](.dev-tools/general-verification-tools/verify-inst-server/README.md) | `eucli-inst` 租约内的隔离 `eucli-cfd` + `eucli-cfd-gitview` + `eucli-cf` 实机原子 | 运行或排查服务端/CLI/GitView 实机闭环时 |
| [`verify-testdata`](.dev-tools/general-verification-tools/verify-testdata/README.md) | 租约内装载 `showcase` / `faults` 数据集的测试数据端到端验证原子 | 验证测试数据生成器契约与故障拒收时 |
| [`verify-console-light`](.dev-tools/general-verification-tools/verify-console-light/README.md) | 隔离服务端 + 真实 Go 侧车 + Vite 的无头浏览器 CDP 界面直连验证原子 | 运行或排查控制台轻量实机验证时 |
| [`verify-console-property`](.dev-tools/general-verification-tools/verify-console-property/README.md) | 复用隔离控制台栈的固定种子随机状态机交互探索验证原子 | 运行或排查控制台状态机探索时 |
| [`verify-console-desktop-silent`](.dev-tools/general-verification-tools/verify-console-desktop-silent/README.md) | 零可见窗口启动真实桌面装配包并附着 WebView2 CDP 的完整桌面验证原子 | 运行或排查桌面装配包静默实机验证时 |

## 仓库组成

- `protocol/`：体系协议原文（语义源码；实现与协议不一致时以协议为准）。
- `guides/`：面向人与 AI 的操作指南源码（经 `go generate` 同步到 `eucli-code-factory/internal/guide/docs/` 供 `eucli-cfd` 内嵌）。
- `eucli-code-factory/`：Go 模块，产出 `eucli-cfd`、`eucli-cf` 与 `eucli-cf-console` 后台进程。
- `eucli-cfd-gitview/`：Rust 只读 Git 视图子进程，随 `eucli-cfd` 同目录运行与打包。
- `eucli-cf-console/`：Tauri v2 + React 桌面控制台。
- `.dev-tools/release/eucli-cfd/`：服务端打包与版本管理工具（版本单一来源为根目录 `release.json`）。
- `.dev-tools/eucli-testdata/`：统一测试数据生成器（基底服务数据、固定 Git 场景、真实服务端状态、固定种子批量数据与冻结故障样本）。
- `.dev-tools/general-verification-tools/`：零依赖 Node ESM 验证工具（统一静态检查、静态密钥扫描、多栈属性/模糊测试聚合、`eucli-inst` 租约内的全栈隔离实机验证、固定种子状态机探索与测试数据端到端验证、`eucli-run.json` 动作编排）。

## 发布（Release）

三个发布通道均默认通过本仓 GitHub Actions 手动触发，底层分别调用 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`：

- **服务端应用（`eucli-cfd`）**：[`.github/workflows/release-app.yml`](.github/workflows/release-app.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`，`app_dir: '.'`），发布至本仓 GitHub Releases 并自动更新 `eucli-projects/fast-window-plugins-download`：

  ```bash
  gh workflow run release-app.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-app.yml                   # 正式发布
  ```

- **命令行客户端（`eucli-cf`）**：[`.github/workflows/release-cli.yml`](.github/workflows/release-cli.yml)（调用 `eucli-projects/eucli-cli-release-workflows/.github/workflows/release-cli.yml@main`），发布至本仓 GitHub Releases 并自动更新 `eucli-projects/eucli-cli-release`：

  ```bash
  gh workflow run release-cli.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-cli.yml                   # 正式发布
  ```

- **桌面控制台（`eucli-cf-console`）**：[`.github/workflows/release-console.yml`](.github/workflows/release-console.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`，`app_dir: eucli-cf-console`），发布至本仓 GitHub Releases 并自动更新 `eucli-projects/fast-window-plugins-download`：

  ```bash
  gh workflow run release-console.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-console.yml                   # 正式发布
  ```

- **可选本地发布**：显式要求本地执行时分别复用对应领域发布仓 CLI 并通过 `--core <release-workflows>` 指向通用内核（`node <fast-window-release-workflows>/bin/fw-release.mjs app ...` / `node <eucli-cli-release-workflows>/bin/cli-release.mjs ...`）。

<!-- edm-dep: release.json @ eafa29806a72 -->
<!-- edm-dep: eucli-run.json @ efd9c50d3212 -->
<!-- edm-dep: fw-app.json @ b6606e84b837 -->
<!-- edm-dep: eucli-code-factory/go.mod @ 5a7a2dab6410 -->
<!-- edm-dep: eucli-cfd-gitview/Cargo.toml @ 303f047f2038 -->
<!-- edm-dep: eucli-cf-console/package.json @ 4c54fa2785ce -->
<!-- edm-dep: eucli-cli.json @ eafa29806a72 -->
