# Git 操作

## 一、分工原则

按地盘分工：

- 只影响自己地盘、内容需要作者判断的操作，由人或 AI 直接用 Git 执行。
- 影响共享状态的操作，通过 `eucli-cf` 交由 `eucli-cfd` 执行。

## 二、分工表

| 操作 | 执行者 | 方式 |
|---|---|---|
| 开分支（建分支与工作树） | `eucli-cfd` | `eucli-cf branch new` |
| 在自己的工作树中修改、暂存、提交 | 人或 AI | `git add`、`git commit` |
| 修改自己分支上的提交 | 人或 AI | `git commit --amend`、`git rebase -i` |
| 变基到最新 main、解决冲突 | 人或 AI | `git rebase <主分支>`，主分支的实际名称可通过 `eucli-cf status` 查询 |
| 开发期注入环境、生成基线数据、启停调试实例 | `eucli-cfd` / `eucli-cf` | `eucli-cf exec`、`data seed`、`instance start/stop` |
| 门禁自测、排队 | `eucli-cfd` | `eucli-cf verify`、`queue add` |
| 重置 integration、叠加分支、快进 main | `eucli-cfd` | 自动执行 |
| 退役（删除分支与工作树） | `eucli-cfd` | 自动执行，或通过 `eucli-cf branch retire` 触发 |
| 修改并提交任务文档 | 人或 AI | 在管理区直接使用 Git，见第五节 |
| 推送到远程 | 人 | 手动执行，见第六节 |

## 三、禁止的操作

人与 AI 不得直接执行以下操作：

| 操作 | 原因 |
|---|---|
| 在工作树中切换到其他分支 | 工作树与分支一一登记，切换后登记失效 |
| 自行创建或删除分支、工作树 | 绕过登记表 |
| 改动 main 或 integration（提交、合并、重置） | 由 `eucli-cfd` 负责 |
| 在源码仓库文件夹中修改代码 | 源码仓库只停在 main |
| 改动其他人或 AI 的分支与工作树 | 不属于自己的地盘 |

违规由 `eucli-cfd` 的检查发现并报错，见《执行者》。

## 四、AI 的授权范围

在开发空间内，AI 可以不经逐次批准执行第二节中归属“人或 AI”的操作，推送到远程除外。这些提交只落在 AI 自己的分支或任务文档上，进入 main 前还要经过自测与集成测试。

## 五、管理区

- AI 可以直接提交自己负责的任务的文档。
- 只暂存明确的路径（如 `git add task-management/012-sync-engine/`），不使用 `git add .`，避免提交其他人或 AI 正在修改的文件。
- 修改全局文档（如宪章）前须经人同意。
- 多个 AI 同时执行 Git 时，后执行的一方可能遇到 `index.lock` 报错，稍后重试即可。

## 六、远程

- 推送由人手动执行，AI 与 `eucli-cfd` 都不推送。
- 本地 main 是开发的事实源，推送与否不影响本地开发的推进。
- 远程有新提交需要进入本地 main 时，把它作为一个分支，照常自测并经合并队列进入，不直接拉取到 main。
