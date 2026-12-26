# eucli-code-factory

`eucli-code-factory`（简称 **CF**）是多分支仓库登记与只读 Git 视图工具集，包含协议规范、Go 核心实现（独立服务端 `eucli-cfd`、CLI `eucli-cf`、控制台后台 `eucli-cf-console`）、只读 Git 视图引擎（`eucli-cfd-gitview`）以及随包内置服务端的 `fast-window` 桌面客户端（`eucli-cf-console`）。

**职责边界**
- 负责：以零配置方式识别并登记多分支 `xxx-dev-space` 目录布局与任意普通本地 Git 仓库；只读展示全部工作树与本地分支、提交历史、未提交工作区改动（已暂存 / 未暂存 / 未跟踪）与文件 diff；支持桌面端内置服务器开箱直连与外部独立 `eucli-cfd` 服务切换。
- 不负责：分支创建或退役、工作树变更、文件模板改写、端口分配、PR 看板、任务管理、体系反馈或任何写入 Git 对象的操作。

## 导航

### 协议规范（`protocol/`，规范最高权威）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [体系协议总纲](protocol/总纲.md) | 产品定位、双形态登记、术语与只读职责边界总览（规范最高权威） | 理解设计原则、查证边界或修改实现前 |
| [执行者](protocol/执行者.md) | 独立服务端 `eucli-cfd`、`eucli-cf` CLI、桌面端内置托管模式、登记制与格式迁移 | 改动服务端/客户端职责、内置托管或持久化迁移前 |
| [开发空间](protocol/开发空间.md) | 零配置 `xxx-dev-space` 布局识别与普通本地 Git 仓库双形态登记规范 | 理解目录探测、工作树识别与搬移重登记时 |
| [Git 操作](protocol/Git操作.md) | 明确 CF 全链路严格只读：纯 Go `.git` 元数据读取与 `eucli-cfd-gitview` 只读视图 | 排查或改动 Git 元数据读取与只读视图边界时 |

### 核心实现与桌面控制台

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [eucli-code-factory 架构](eucli-code-factory/docs/架构.md) | Go 服务端/CLI/控制台后台的分层、模块、基础设施、OpenAPI v5 约定与测试体系 | 开发或排查 `eucli-cfd` / `eucli-cf` / `eucli-cfd-gitview` 时 |
| [eucli-cf-console 桌面控制台](eucli-cf-console/README.md) | `fast-window` 桌面端结构、随包内置服务器与外部服务器切换、Git 视图与打包命令 | 开发、构建或调试桌面控制台时 |
| [控制台启动配置 (`eucli-cf-console/launch/`)](eucli-cf-console/launch/README.md) | 同机多开控制台时的实例名、数据目录与前端开发端口隔离配置 | 本机多分支同时启动多份控制台时 |

### 开发工具与验证原子（`.dev-tools/`）

| 文档 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| [开发工具总览 (`.dev-tools/`)](.dev-tools/README.md) | 发版工具、测试数据生成器与 `eucli-run.json` 动作编排入口 | 修改 `.dev-tools/` 或理解本地验证编排时 |
| [CLI 打包与版本工具 (`release/eucli-cfd`)](.dev-tools/release/eucli-cfd/README.md) | `eucli-cf` CLI 的正式构建校验与体系仓库版本号管理 | 构建 CLI 或调整发布版本时 |
| [统一测试数据生成器 (`eucli-testdata`)](.dev-tools/eucli-testdata/README.md) | 基底服务数据、固定 Git 场景、双形态登记、批量多工作树与故障样本生成 | 构造标准化测试/演示数据集时 |
| [通用验证工具与编排器 (`general-verification-tools`)](.dev-tools/general-verification-tools/README.md) | 零依赖 Node ESM 验证原子目录、共享 `lib/` 基础库、隔离原则与 `run-eucli-actions.mjs` | 运行 `verify-fast` / `verify-static` / `verify-unit` / `verify-all` 或新增验证原子时 |
| [`verify-static-lint`](.dev-tools/general-verification-tools/verify-static-lint/README.md) | 串行执行 Go、Rust 与前端 TypeScript 静态检查的验证原子 | 排查 lint / clippy / typecheck / API 漂移时 |
| [`verify-secret-scan`](.dev-tools/general-verification-tools/verify-secret-scan/README.md) | 以 gitleaks 扫描 `dir` / `staged` / `git` 三种范围密钥泄漏的验证原子 | 排查或调整密钥扫描规则时 |
| [`verify-property-tests`](.dev-tools/general-verification-tools/verify-property-tests/README.md) | Go 属性/模糊测试、Rust `proptest` 与 Console `fast-check` 聚合验证原子 | 运行或排查多栈属性测试时 |
| [`verify-inst-server`](.dev-tools/general-verification-tools/verify-inst-server/README.md) | `eucli-inst` 租约内的隔离 `eucli-cfd` + `eucli-cfd-gitview` + `eucli-cf` 实机原子 | 运行或排查服务端/CLI/GitView 实机闭环时 |
| [`verify-testdata`](.dev-tools/general-verification-tools/verify-testdata/README.md) | 租约内装载 `showcase` / `faults` 数据集的测试数据端到端验证原子 | 验证测试数据生成器契约与故障拒收时 |
| [`verify-console-light`](.dev-tools/general-verification-tools/verify-console-light/README.md) | 隔离服务端 + 真实 Go 侧车 + Vite 的无头浏览器 CDP 界面直连验证原子 | 运行或排查控制台轻量实机验证时 |
| [`verify-console-property`](.dev-tools/general-verification-tools/verify-console-property/README.md) | 复用隔离控制台栈的固定种子随机状态机交互探索验证原子 | 运行或排查控制台状态机探索时 |
| [`verify-console-desktop-silent`](.dev-tools/general-verification-tools/verify-console-desktop-silent/README.md) | 零可见窗口启动真实桌面装配包并验证内置服务器开箱直连的完整桌面验证原子 | 运行或排查桌面装配包静默实机验证时 |

## 仓库组成

- `protocol/`：体系协议原文（语义源码；实现与协议不一致时以协议为准）。
- `eucli-code-factory/`：Go 模块，产出独立 HTTP 服务端 `eucli-cfd`、命令行客户端 `eucli-cf` 与桌面端本地桥接进程 `eucli-cf-console`。
- `eucli-cfd-gitview/`：Rust 只读 Git 视图子进程（基于 `gitoxide`），随 `eucli-cfd` 同目录运行。
- `eucli-cf-console/`：Tauri v2 + React 桌面客户端，构建与发布时把 `eucli-cfd` 与 `eucli-cfd-gitview` 一并随包内置，启动即自动托管直连，同时保留切换外部独立 `eucli-cfd` 服务的能力。
- `.dev-tools/release/eucli-cfd/`：CLI 打包与版本管理工具（版本单一来源为根目录 `release.json`）。
- `.dev-tools/eucli-testdata/`：统一测试数据生成器。
- `.dev-tools/general-verification-tools/`：零依赖 Node ESM 验证工具与动作编排器。

## 发布（Release）

两个正式发布通道均通过本仓 GitHub Actions 手动触发：

- **桌面控制台（含随包内置 `eucli-cfd` 与 `eucli-cfd-gitview`）**：[`.github/workflows/release-console.yml`](.github/workflows/release-console.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`，`app_dir: eucli-cf-console`）：

  ```bash
  gh workflow run release-console.yml -f dry_run=true   # 预演（不上传、不写远端索引）
  gh workflow run release-console.yml                   # 正式发布
  ```

- **命令行客户端（`eucli-cf`）**：[`.github/workflows/release-cli.yml`](.github/workflows/release-cli.yml)（调用 `eucli-projects/eucli-cli-release-workflows/.github/workflows/release-cli.yml@main`）：

  ```bash
  gh workflow run release-cli.yml -f dry_run=true       # 预演（不上传、不写远端索引）
  gh workflow run release-cli.yml                       # 正式发布
  ```

> 注：独立 FastWindow 服务应用发布通道（原根 `fw-app.json` 与 `release-app.yml`）已退役；`eucli-cfd` 在代码层面保持独立可部署的 HTTP 服务端形态，分发上随 `eucli-cf-console` 桌面包一起交付。

<!-- edm-dep: release.json @ eafa29806a72 -->
<!-- edm-dep: eucli-run.json @ a9db55f03524 -->
<!-- edm-dep: eucli-code-factory/go.mod @ 5a7a2dab6410 -->
<!-- edm-dep: eucli-cfd-gitview/Cargo.toml @ 303f047f2038 -->
<!-- edm-dep: eucli-cf-console/package.json @ a9db55f03524 -->
<!-- edm-dep: eucli-cli.json @ a9db55f03524 -->
