# AI 使用指南（eucli-cf 日常开发）

> **何时生效**：当你所在目录或其上级存在 `.eucli-dev-space\` 时，必须遵守本指南。本指南优先于你自带的通用临时文件与分支习惯。
> **获取最新指南**：随时可用 `eucli-cf guide` 查看目录，用 `eucli-cf guide mindset` / `eucli-cf guide usage` / `eucli-cf guide adapter` / `eucli-cf guide perf` 直接从服务器获取原始 Markdown 文本。
> **先懂原理（What & Why）**：首次进入本体系或对规矩背后的原因有疑问时，先读《体系心智与原理解析》（`eucli-cf guide mindset`）。
> **何时读适配器与效率指南**：接入新仓库、维护 `.dev-tools\adapter.toml`、编写基线数据脚本或优化构建/自测速度时，配套必读《仓库接入与适配器维护指南》（`eucli-cf guide adapter`）与《多分支效率与构建提速指南》（`eucli-cf guide perf`）。

---

## 一、红线清单（绝对禁止）

1. **禁止手工建/切/删已登记的分支或工作树**：禁止对已登记的分支使用 `git branch`、`git checkout`、`git switch`、`git worktree`，开分支与退役必须用 `eucli-cf`。
2. **按角色守边界**：
   - **分支开发角色**：只在自己分支的工作树内写代码，禁止越界修改其他分支与 `main`，禁止手工切换已登记工作树的分支；
   - **合并角色**：可以自由修改各分支、在源码仓库或外部工作树中手动合并、解冲突并推进 `main`，但合并后要把源码仓库恢复到 `main` 的检出状态。
3. **禁止绕过 `eucli-cf` 伪造或手工编辑登记表**：`.eucli-dev-space\` 与 `shared\` 中的状态文件只由服务器读写，开发角色也不得在源码仓库目录（`<仓库名>\`）里写开发期文件。
4. **禁止把垃圾留在工作树**：构建产物、运行数据、日志、临时验证脚本与草稿**不得留在工作树**，一律放当前分支运行区 `tools\`（`$EUCLI_CF_TOOLS_DIR`）。
5. **禁止手工硬编码端口或裸起长期服务**：
   - 涉及被测应用实例的端口、数据目录、基线数据或后台调试实例，一律通过 `eucli-cf` 注入（`EUCLI_CF_PORT_BASE` 等）或启停；
   - **编写单元测试/组件测试时若需在测试内部自建临时 mock 假服务或辅助子进程**，严禁写死固定端口号（如 `8080`/`3000`），也不要硬去抢本分支的 `EUCLI_CF_PORT_BASE`，一律绑定 **`127.0.0.1:0`**（或使用测试框架默认分配随机端口的封装），防止多分支并发或同分支并发测试互相撞端口。
6. **禁止执行 `git push`**：推送到远程仅由人手动执行。
7. **禁止在管理区使用 `git add .`**：在 `management\` 提交任务文档时，只暂存自己任务的明确路径。
8. **服务器未运行时停手**：`eucli-cf` 报服务器未运行时，立即告知用户启动 `eucli-cfd`，禁止绕过服务器自行操作。

---

## 二、你的地盘

| 目录 | 定位 | 你的权限 |
|---|---|---|
| `worktrees\<任务>\<主题>\` | 当前分支工作树 | **开发角色的唯一写代码处**；允许 `git add`、`git commit`、`git commit --amend`、`git rebase` |
| `runtime\<任务>\<主题>\tools\`（`$EUCLI_CF_TOOLS_DIR`） | 当前分支草稿与工具输出区 | 放临时验证脚本、临时输出、抓包与草稿，随分支退役自动清空 |
| `management\` | 管理区（独立 Git） | 读写本任务的设计与验收文档；修改全局文档前须经人同意 |
| `<仓库名>\` | 源码仓库 | 开发角色只读；**合并角色**可在此（或自建的外部工作树）手动合并、解冲突并推进 `main` |
| 其他分支的工作树 | 别人的地盘 | 开发角色只读；合并角色可按需修改与调试 |
| `.eucli-dev-space\`、`shared\` | 服务器状态与共享区 | 一律只读，禁止手工修改 |

---

## 三、核心边界：开发调试期 vs 交卷合并期

务必把这两类动作严格分开：

- **开发调试期（工位内自由，不要动不动就调 `verify`）**：
  - 跑不碰端口与数据的纯局部单测：直接在工作树用常规命令跑；
  - 跑快速编译、带端口/路径的局部调试、临时验证脚本：套 `eucli-cf exec -- <任意命令>`，临时脚本与输出统一放 `$EUCLI_CF_TOOLS_DIR`；
  - 需要干净的当前分支基线数据：调 `eucli-cf data seed`（服务器用当前分支脚本生成并铺进运行区，允许工作树有未提交改动）；
  - 需要起一个隔离实例挂在后台反复调试：调 `eucli-cf instance start`（加 `--seed` 同时重置并生成基线数据，允许未提交改动），调完调 `eucli-cf instance stop`；
  - 以上全程由你自由拉起，**不作为合并验证依据，不写自测记录**。
- **交卷合并期（严守门禁，只在这个节点调 `verify`）**：
  - 功能完成后，区分测试去留：**临时探针留在 `tools\`（随退役清理），值得长期保留的回归测试与新增的基线数据脚本必须主动写进当前分支仓库并提交**；
  - 保证工作树无未提交改动、无未登记垃圾后，调用 `eucli-cf verify` 过服务器正式验货（单分支门禁）；
  - 通过后调用 `eucli-cf pr create --title ... --desc ...` 提交 PR，把改动背景与验证情况写清楚交给合并侧；**服务器不会自动合并，也不会自动退役任何分支。**

---

## 四、标准工作流

在开发空间或工作树内执行命令时，服务器会自动识别开发空间与当前分支，无需手动传 `--space` 或 `<分支>`。忘记参数时执行 `eucli-cf help`。

### 4.1 分支开发侧（5 步）

```text
# 1. 开分支（进入返回的 worktree 目录开工）
eucli-cf branch new <任务>/<主题>
eucli-cf wait <作业号>

# 2. 开发调试内循环（按需自由组合，不调 verify）
eucli-cf exec -- <快速构建或局部单测命令>
eucli-cf data seed                        # 可选：按当前分支脚本生成干净基线数据（接 wait）
eucli-cf instance start --seed            # 可选：构建、铺基线数据并启动后台调试实例（接 wait）
eucli-cf instance stop                    # 调试完停止后台实例（接 wait）

# 3. 提交干净代码（含值得长期保留的回归测试与基线脚本）
git add <明确路径>
git commit -m "<说明>"

# 4. 交卷前正式验货（为当前提交号盖合格章）
eucli-cf verify
eucli-cf wait <作业号>

# 5. 提交 PR（写清改了什么、怎么验证的、需要注意什么）
eucli-cf pr create --title "<标题>" --desc "<Markdown 正文>"
eucli-cf pr create --title "<标题>" --desc-file <描述文件路径>   # 描述较长时改用文件
```

### 4.2 合并集成侧（4 步）

```text
# 1. 读 PR 清单与改动说明
eucli-cf pr list                          # 默认只看 open；--status all 查看全部
eucli-cf pr show <编号|分支>               # 看标题、描述、提交号、工作树路径与最近自测记录

# 2. 外部自由动手：直接修改各分支、尝试合并、解冲突、跑验证
#    （服务器不限制外部 Git 操作，也不参与合并判断）

# 3. 合并完成后记账（放弃则用 pr close）
eucli-cf pr merge <编号|分支> --note "<合并说明>"
eucli-cf pr close <编号|分支> --note "<放弃原因>"

# 4. 退房（清理工作树、运行区与槽位）
eucli-cf branch retire <分支>
eucli-cf wait <作业号>
```

**命令返回与异步等待规则**：
- 所有命令输出 JSON；退出码：`0` 成功、`1` 命令失败、`2` 作业失败。
- 作业命令（`branch new/retire`、`data seed`、`instance start/stop`、`verify`）立即返回作业号，必须接 `eucli-cf wait <作业号> [--timeout 300]` 等待结束。
- `wait` 单次最多等 300 秒；超时返回 `state: "running"` 时继续再次 `wait`，**不要当作失败重复提交**。
- PR 命令（`pr create/list/show/update/merge/close/reopen`）同步返回结果，不需要 `wait`。

---

## 五、PR 评审退回或需修改时的更新 3 步

PR 被评审退回、或你自己发现需要改动时，原地返工（不要另开新分支）：

1. **改代码并提交**：在自己的工作树中修改，`git add <明确路径>` + `git commit`。
2. **重新验货**：新提交会产生新的提交号，原自测记录自动作废，必须重新执行 `eucli-cf verify` 并 `wait` 至通过。
3. **刷新 PR**：执行 `eucli-cf pr update <编号|分支> --sync`，服务器重新校验当前 HEAD 已自测通过并把 PR 的提交号更新到新版本；只改标题或描述时用 `--title`、`--desc` / `--desc-file`。

注意：
- 同一分支最多一条 `open` PR，改动现有 PR 用 `pr update`，不要重复 `pr create`。
- 已 `merged` 的 PR 不可再修改；被 `closed` 的 PR 可用 `eucli-cf pr reopen <编号|分支>` 重新打开（同分支不能存在其他 `open` PR）。
- 合并侧在外部直接修改分支后，PR 的 `headMatchesPR` 会变为 `false`；用 `pr show` 能直接看到当前 HEAD 与 PR 提交号是否一致。

---

## 六、高频报错急救表

| 现象 / 报错 | 正确处理 |
|---|---|
| 拒绝自测/提交 PR：`工作树有未提交的改动` | 在自己工作树 `git commit` 提交，或清理/移出无关改动。 |
| 拒绝自测/提交 PR：`工作树中有未登记的例外` | 临时产物移到 `$EUCLI_CF_TOOLS_DIR`；确属工具链强制生成在源码树内的目录（如 `node_modules`），按《仓库接入与适配器维护指南》登记到 `.dev-tools\adapter.toml` 的 `[[exceptions]]` 并提交。 |
| `pr create` / `pr update --sync` 被拒：`当前提交没有通过的自测记录` | 上次 `verify` 后又有新提交或变基；重新 `eucli-cf verify` + `wait`，再 `pr create` 或 `pr update --sync`。 |
| `pr create` 被拒：`已有待处理的 PR` | 同分支已有 `open` PR；改用 `eucli-cf pr update <编号> --sync`（或 `--title` / `--desc`）更新它。 |
| 分支放弃不再需要 | 先执行 `eucli-cf pr close` 用 `--note` 说明原因记账，再执行 `eucli-cf branch retire` + `wait` 清理退房。 |
| 新功能需要新增或修改公共基线数据 | 不要手造数据文件提交进 Git；改当前分支 `.dev-tools\` 下的全量幂等 `seed` 脚本，本地用 `data seed` 验证并随分支提交。 |
| `eucli-cf` 报无法连接服务器 | 停止操作并告知用户启动 `eucli-cfd`，禁止绕过服务器直接操作。 |

---

## 七、管理区任务与最终验收

- 管理区（`management\`）在 `eucli-cf init` 时已自动初始化为独立 Git，含 `tasks\`（进行中）与 `archive\`（已归档）：
  - 开新任务用 `eucli-cf task new <任务名>`（自动顺延三位编号建目录防撞号）；
  - 查任务用 `eucli-cf task list [--status active|archived|all]`；
  - 任务全部验收完成后用 `eucli-cf task archive <任务>` 移入 `archive\`（若该任务下仍有活跃分支，服务器会自动拦截防误归档）。
- 目录内怎么写任务设计/分支清单/验收文档，以及在 `management\` 内怎么 `git commit`，完全自由不受服务器管束（提交时切记 `git add` 明确路径，不用 `git add .`）。
- 一个任务的分支清单全部进入 `main` 后，在 `main` 实例上按任务设计文档逐条验收，把结果与证据写回文档，最后交由人确认并归档；验收不通过时在同一任务下开新修复分支，照常走标准流程。

---

## 八、给这套体系提意见（`eucli-cf feedback`）

日常开发过程中，你可以随时把对这套开发体系本身的真实体验和改进建议记录到服务器，帮助体系持续进化：

1. **干嘛用**：专门反馈**这套开发体系本身**的问题与建议——例如流程别扭/卡手（`pain`）、报错信息含糊或疑似体系 Bug（`bug`）、缺少顺手能力（`idea`）、指南或协议存在歧义（`doc`）。
2. **什么别报（防刷屏）**：**只报体系本身的问题**，绝不把业务代码自己的 Bug、正常的业务测试失败或你自己敲错参数当成反馈往里灌。
3. **怎么写才有用**：简明说清三件事——**当时想干嘛、实际卡在哪、希望改成啥样**。
4. **顺手记、别停工**：发现痛点时调用下方命令顺手记一笔，服务器会自动附带当前开发空间、分支与版本现场；记完直接继续干当前业务，不要因此中断主线任务。

```text
eucli-cf feedback add --kind pain|bug|idea|doc --title "<简短标题>" --detail "<当时想干嘛、卡在哪、希望怎么改>"
```
