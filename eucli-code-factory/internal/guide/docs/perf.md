# 多分支效率与构建提速指南

> **何时阅读**：接入新仓库或维护 `.dev-tools\` 适配器时**必读**（与 `eucli-cf guide adapter` 组成配套两件套，从第一天就把并行开发效率配到位）；已接入仓库若发现开分支、构建或 `verify` 耗时过长，同样查阅本文定位优化。

多分支并行开发的初衷是**提升研发吞吐量**。如果每个分支都要重复下载依赖、重复冷编译、每次改一行文案都要陪跑几分钟重型测试，并行开发就会被拖成串行干等。

本文聚焦 **`.dev-tools\` 胶水层与测试提速**，提炼跨语言通用的效率原则——绝大多数优化**不需要改动业务产品源码**。

---

## 一、先测量，再优化（拒绝盲猜瓶颈）

`eucli-cfd` 会自动把 `verify` 各步骤的标准错误输出落盘到分支运行区 `runtime\<分支>\tools\verify\`（`deps.log`、`build.log`、`start.log`、`health.log`、`seed.log`、`test.log`）。

发现变慢时，先看各日志文件的时间戳，把耗时拆成四段再对症下药：

1. **`deps` 慢**：多半是没接共享依赖仓，或在分支目录里做了整份拷贝；
2. **`build` 慢**：多半是没复用共享编译缓存，每开一个新工作树都从零冷编译；
3. **`start` / `health` / `seed` 慢**：多半是启动探活间隔过长，或基线脚本重复做重初始化；
4. **`test` 慢**：多半是把耗时数分钟的重型黑盒端到端测试塞进了每次高频 `verify`。

---

## 二、依赖共享缓存（让开分支与 `deps` 秒级完成）

核心原则：**包本体只存一份、跨分支共享；分支工作环境各自隔离、只做链接**（正式条款见 `protocol\依赖.md`）。

1. **下载仓放共享区**：在 `.dev-tools\` 的 `deps` 脚本中，通过工具链的环境变量或命令行参数，把包下载缓存指向 `EUCLI_CF_DEPS_STORE\<生态名>`。多分支共用同一份包仓，同一版本只下载一次。
2. **分支视图只做链接、不复制本体**：把当前分支的虚拟环境或依赖链接目录落在 `EUCLI_CF_DEPS_DIR`；如果工具链强制要求依赖目录位于源码树内（例如部分前端或脚本工具链），将其写入 `.gitignore` 并在 `.dev-tools\adapter.toml` 的 `[[exceptions]]` 中登记，且仍须从 `EUCLI_CF_DEPS_STORE` 硬链接/软链接，禁止整份拷贝。
3. **严格按锁文件离线/冻结安装**：锁文件必须提交进 Git，各分支按各自锁文件解析版本，确保共享包仓里多版本并存、互不污染。

---

## 三、编译缓存共享与成品隔离（消除每分支冷编译）

核心原则：**区分「可共享的中间编译缓存」与「分支独占的构建成品」**。

1. **允许共享的内容**：基于文件内容哈希寻址（content-addressed）的编译缓存、编译器级共享缓存或缓存代理。这类缓存天然按输入源码与编译参数区分条目，多分支共享不会互相串味，能把新工作树的构建从几十秒甚至数分钟压到几秒。
2. **必须按分支隔离的内容**：
   - **正式构建成品**（可执行文件、静态资源 bundle 等）：一律输出到 `EUCLI_CF_BUILD_DIR`，随分支退役一并清理；
   - **开发期快速构建中间目录**（如带锁文件的构建 `target` 目录）：通过 `adapter.toml` 的 `[quick-build.env]` 重定向到 `EUCLI_CF_QUICK_BUILD_DIR`，防止多分支并发编译互相争锁或覆盖成品。
3. **工作树卫生纪律**：无论正式构建还是开发期手动试跑，都不应把 `dist/`、`build/`、`target/` 等构建产物留在源码工作树内；若工具链默认写进工作树，必须在胶水脚本中显式传 `--outDir` / `-o` 指向运行区，或在脚本结束前清理，避免触发 `verify` 的「未登记例外」拦截。

---

## 四、`verify` 门禁轻重分层（高频自测快、全量兜底稳）

`eucli-cf verify` 是每个并行分支提交 PR 前都要走的高频门禁。门禁如果动辄三五分钟，并行开发体验就会断崖下跌。

建议把测试清晰分成**两层**：

| 层级 | 放到哪里 | 应该包含什么 | 目标耗时 |
|---|---|---|---|
| **轻量快速门禁** | `.dev-tools\` 的 `test` 命令（每次 `eucli-cf verify` 自动执行） | 正式构建产物完整性检查、启动实例后的基础冒烟请求（确认能打着火、主接口可通）、静态检查与类型校验、全量单元测试与轻量集成测试 | **秒级 ～ 1 分钟内** |
| **重型全量验证** | 仓库内独立显式命令（不挂进每次 `verify`） | 耗时数分钟、需反复拉起大量真实外部进程、大规模磁盘读写或长链路故障演习的重型黑盒 E2E 测试 | 按需（数分钟） |

**两条执行纪律**：
1. **分层是调优频次，不是降低质量**：日常小改动（改样式、改文档、加单个组件或接口）交 PR 时走快速的 `verify` 即可；凡改动核心底盘、接口契约、跨模块主链路，或在阶段合流、正式发版前，必须显式跑一遍重型全量验证兜底。
2. **优先利用测试框架自带的短跑标记与缓存**：例如在 `test` 胶水命令中显式启用短测模式或分组标签，让重型用例只在显式全量测试时触发；不要用删减断言的方式换速度。

---

## 五、常见生态映射示例（附表）

> 正文原则适用于所有编程语言与构建体系。下表仅为常见生态的参考落法，Java/Gradle、.NET、Flutter、C++ 等其余生态按上述同一原则类推即可。

| 生态 | 共享依赖仓（`EUCLI_CF_DEPS_STORE`） | 分支环境与隔离 | 编译缓存共享 / 快速构建 | `verify` 门禁分层示例 |
|---|---|---|---|---|
| **Go** | `GOMODCACHE=${EUCLI_CF_DEPS_STORE}/gomod` | `go build -o ${EUCLI_CF_BUILD_DIR}/...` | 复用内容寻址的 `GOCACHE`（多分支自动共享） | `verify` 跑 `go vet ./...` + `go test -short ./...`；重型 E2E 用 `testing.Short()` 跳过并在关键节点全量运行 |
| **Node / pnpm** | `pnpm install --frozen-lockfile --store-dir ${EUCLI_CF_DEPS_STORE}/pnpm` | `--config.virtual-store-dir=${EUCLI_CF_DEPS_DIR}/p`；`node_modules` 按需登记 `[[exceptions]]` | 构建显式指定 `--outDir ${EUCLI_CF_BUILD_DIR}/...`，避免在工作树留 `dist/` | `verify` 跑 `tsc --noEmit` + 单元测试；浏览器级 Playwright/Cypress E2E 拆为独立命令 |
| **Rust** | `CARGO_HOME=${EUCLI_CF_DEPS_STORE}/cargo`（共享 crate 缓存与索引） | `[quick-build.env]` 设置 `CARGO_TARGET_DIR=${EUCLI_CF_QUICK_BUILD_DIR}/cargo-target` | 可按需接入 `sccache` 共享跨分支编译缓存，成品复制到 `EUCLI_CF_BUILD_DIR` | `verify` 跑 `cargo check` + `cargo test --lib`；长耗时集成/打包测试单独触发 |
| **Python / uv** | `UV_CACHE_DIR=${EUCLI_CF_DEPS_STORE}/uv` | `UV_PROJECT_ENVIRONMENT=${EUCLI_CF_DEPS_DIR}/venv`（硬链接安装） | `**/__pycache__` 登记 `[[exceptions]]` 或设置 `PYTHONDONTWRITEBYTECODE=1` | `verify` 跑类型检查 + `pytest -m "not slow"`；`@pytest.mark.slow` 重型测试按需显式运行 |
