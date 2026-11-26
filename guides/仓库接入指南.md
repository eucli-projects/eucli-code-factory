# 仓库接入指南（按需查阅）

> **何时阅读**：将新仓库（含第三方仓库）接入 `eucli-code-factory` 体系、修改 `.dev-tools\adapter.toml` 或编写基线数据脚本时**必读**。日常业务开发 AI 无需加载本文。
>
> **必读配套**：编写 `.dev-tools\` 适配器时，请务必一并阅读 **`eucli-cf guide perf`**（《多分支效率与构建提速指南》），把依赖与编译缓存共享、`verify` 轻重分层及两类端口边界一次配到位，避免接入后多分支并行开发变慢。

---

## 一、接入前 3 关自查

第三方仓库接入**不需要改动原有业务源码的目录结构**，只需过 3 关：

1. **目录与胶水层**：在仓库内增量新增 `.dev-tools\` 目录及 `.dev-tools\adapter.toml`（`contract = 3`），用任意语言编写薄胶水脚本包装本仓库现有的构建、启停、数据生成与正式回归测试命令。
2. **卫生与例外**：构建产物与运行数据必须写入注入的运行区目录；若工具链强制在源码树内生成忽略目录（如 `node_modules`、`**/__pycache__`），写入 `.gitignore` 并在 `adapter.toml` 的 `[[exceptions]]` 登记即可放行。
3. **多实例运行时隔离（唯一可能需小改产品代码之处）**：
   - 应用必须支持启动时通过参数、环境变量或临时配置覆盖**监听端口**、**数据根**与**实例身份后缀**（单实例锁随身份隔离），不得写死固定端口或全局数据目录。
   - 若注入的实例身份非法，应用必须直接报错退出，**不得回退到正式身份**，避免开发实例误写生产数据。
   - 若第三方软件原本已支持 `--port`、`--data-dir`、`--config` 等启动参数，通常无需改业务源码，直接在 `.dev-tools\` 的 `start` 脚本中把 `EUCLI_CF_*` 环境变量翻译为启动参数即可。

---

## 二、适配器清单模板（`.dev-tools\adapter.toml`）

清单必须全部使用相对路径，遵循最新契约 `contract = 3`（完整规范见 `protocol\适配器契约.md`）：

```toml
contract = 3

[app]
name = "my-app"                    # 正式身份名（字母/数字开头，可含 . _ -）
ports = 2                          # 每个实例需要的端口数；纯库/CLI 工具可填 0

[commands]                         # 7 条命令全部必填；以工作树根为工作目录
deps   = "uv run .dev-tools/build/deps.py"
build  = "uv run .dev-tools/build/build.py"
start  = "uv run .dev-tools/instance-test/start.py"
health = "uv run .dev-tools/instance-test/health.py"
stop   = "uv run .dev-tools/instance-test/stop.py"
seed   = "uv run .dev-tools/seed/apply.py"
test   = "uv run .dev-tools/instance-test/run.py"

[[exceptions]]                     # 按需登记工具链无法移出工作树的忽略路径
path = "node_modules"
reason = "工具链只能在源码树内生成依赖目录"

[quick-build.env]                  # 可选：eucli-cf exec 展开的工具链重定向变量
CARGO_TARGET_DIR = "${EUCLI_CF_QUICK_BUILD_DIR}"
```

**极简接入技巧（纯工具 / 无常驻服务 / 无基线数据）**：
- `[commands]` 的 7 个键必须写全，但确实不需要的动作（如纯库/CLI 无常驻服务、无基线数据）只需让对应命令退出码为 `0` 并输出 `{"status":"not-applicable"}` 即可。

---

## 三、命令输入与输出契约

### 输入（`eucli-cfd` 自动注入，命令禁止自行推算）

| 变量 | 含义 |
|---|---|
| `EUCLI_CF_CONTRACT` | 契约版本（`3`） |
| `EUCLI_CF_WORKTREE` | 当前工作树根 |
| `EUCLI_CF_RUNTIME` | 当前分支运行区根 |
| `EUCLI_CF_BUILD_DIR` | 正式构建输出目录（运行区 `build\`） |
| `EUCLI_CF_DATA_ROOT` | 实例数据根（运行区 `instance\`） |
| `EUCLI_CF_TOOLS_DIR` | 工具输出与临时草稿目录（运行区 `tools\`） |
| `EUCLI_CF_QUICK_BUILD_DIR` | 快速构建输出目录（运行区 `quick-build\`） |
| `EUCLI_CF_DEPS_DIR` | 分支依赖目录（运行区 `deps\`） |
| `EUCLI_CF_DEPS_STORE` | 共享区依赖仓库根（跨分支复用下载包） |
| `EUCLI_CF_INSTANCE_SUFFIX` | 实例身份后缀（如 `main`、`012-storage`） |
| `EUCLI_CF_PORT_BASE` | 分配端口段的起始端口 |
| `EUCLI_CF_PORT_COUNT` | 分配的端口数量 |

### 输出（严格遵守，否则判为契约违规）

- **标准输出（stdout）**：只能输出**一个** JSON 对象，禁止混入普通日志文字：
  - 成功（退出码 `0`）：`{"status":"ok"}` 或 `{"status":"ok","data":{...}}`（其中 `start` 建议返回 `{"pid":1234}`）
  - 失败（退出码非 `0`）：`{"status":"failed","reason":"清晰说明失败原因"}`
  - 不适用（退出码 `0`）：`{"status":"not-applicable"}`
- **标准错误（stderr）**：一切构建日志、测试输出与调试信息一律写到 stderr（服务器会自动落盘到运行区日志目录）。

---

## 四、各命令编写要点

1. **`deps`**：严格按仓库锁文件准备依赖，通过 `EUCLI_CF_DEPS_STORE` 共享缓存并链接到 `EUCLI_CF_DEPS_DIR`（禁止复制整份依赖本体，锁文件必须提交进 Git）。
2. **`build`**：执行正式构建，产物写入 `EUCLI_CF_BUILD_DIR`；严禁在工作树留下未登记产物。
3. **`start` / `health` / `stop`**：
   - `start` 直接运行 `EUCLI_CF_BUILD_DIR` 中的正式产物，注入 `EUCLI_CF_INSTANCE_SUFFIX`、`EUCLI_CF_PORT_BASE`、`EUCLI_CF_DATA_ROOT`，拉起后台进程后立即返回（PID 记在 `EUCLI_CF_DATA_ROOT` 或运行区）；
   - `health` 探测实例是否就绪，未就绪返回 `failed`，就绪返回 `ok`；
   - `stop` 可靠结束实例并等待端口释放，重复调用或进程已退出时幂等返回 `ok`。
4. **`seed`（基线数据生成脚本）**：
   - **全量且幂等**：每次从头到尾检查并校准全部基线数据（存在且正确跳过、缺失补齐、偏离修正），在空库或已有数据上重复执行结果一致；
   - **通过产品接口写入**：有运行中实例时通过产品对外 API 写入数据（应用启动时自行完成建表与结构初始化），不直接篡改底层存储文件，且产品源码区不得反向引用 `.dev-tools\`；
   - **分支专属数据不入基线**：边缘用例数据由对应测试脚本现场创建；数据结构升级迁移逻辑由仓库自身的迁移单元测试/回归测试覆盖。
5. **`test`（正式回归测试）**：
   - 只调用**值得长期保留的正式回归测试**（不要把一次性临时调试脚本挂进来），并按 **`eucli-cf guide perf`** 做好轻重分层：高频 `verify` 保持轻量快速（冒烟 + 静态检查 + 单元/轻量集成测试），重型耗时 E2E 拆为独立显式命令按需运行；
   - 访问被测应用实例必须通过 `EUCLI_CF_PORT_BASE`、`EUCLI_CF_DATA_ROOT`、`EUCLI_CF_INSTANCE_SUFFIX`，测试代码内部自建的 mock 端口一律用 `127.0.0.1:0`，严禁写死任何端口或绝对路径。

---

## 五、接入验收清单

把 `.dev-tools\` 提交到仓库后，按顺序跑通以下 6 步即完成接入：

1. `eucli-cf init <仓库路径>` → `wait`：成功创建开发空间并登记。
2. `eucli-cf branch new 001-onboard/smoke` → `wait`：成功建工作树、分配端口并完成 `deps`。
3. `eucli-cf data seed` → `wait`：验证基线脚本能干净生成数据（不适用时正常返回）。
4. `eucli-cf instance start` → `wait` → 手动访问端口确认就绪 → `eucli-cf instance stop` → `wait`。
5. 在分支做一处小提交后执行 `eucli-cf verify` → `wait`：确认正式构建、卫生安检、基线生成、正式回归测试全绿且工作树无残留。
6. `eucli-cf pr create --title "<标题>" --desc "<描述>"` → `eucli-cf pr list` → `eucli-cf pr show <编号|分支>` → `eucli-cf pr close <编号|分支>` → `eucli-cf branch retire <分支>`：确认 PR 能挂上看板、能查阅详情与描述，并能按需关闭与退役。
