# AI 使用指南（eucli-cf 日常用法）

> 在开发空间（目录或其上级存在 `.eucli-dev-space\`）里需要开分支、提交 PR、退役分支时，按本指南使用 `eucli-cf`。
> 分支里的日常开发完全自由，CF 不介入。原理见《体系心智与原理解析》（`eucli-cf guide mindset`）。
> 获取最新指南：`eucli-cf guide` 查看目录，`eucli-cf guide <名称>` 获取原文。

## 一、只有几条约束

1. **开分支与退役用 `eucli-cf`**：不要对由 CF 开出的分支手工 `git worktree add/remove`、在它的工作树里切换到别的分支，也不要移动它的工作树——登记表会对不上，CF 修改登记表前会报错。
2. **不要手工编辑 `.eucli-dev-space\` 里的文件**：登记表与 PR 账本只由服务器写。
3. **服务器未运行时停手**：`eucli-cf` 报连不上服务器时，告知用户启动 `eucli-cfd`。

除此之外，分支里怎么编译、怎么运行、怎么测试、文件放在哪，CF 都不管，按仓库自己的约定来。

## 二、常用命令

在开发空间或工作树内执行时，服务器自动识别开发空间与当前分支，不必传 `--space` 或分支名。忘记参数时执行 `eucli-cf help`。

```bash
# 开分支：返回工作树路径、实例身份、端口与按适配器改写过的文件
eucli-cf branch new 012-sync-engine/storage

# 进入返回的工作树，照常开发、构建、启动（端口与实例身份已写好）

# 端口被别的程序占了、应用起不来：只刷新这一个分支（先停掉本分支自己的应用）
eucli-cf ports refresh

# 查看开发空间：分支、实例身份、端口、一致性问题
eucli-cf status

# 提交 PR：提交号取分支当前 HEAD，没有门槛
eucli-cf pr create --title "存储层重构" --desc-file desc.md

# 分支又有新提交：把 PR 的提交号同步为当前 HEAD
eucli-cf pr update --sync

# 退役：删除工作树与本地分支（未提交改动一并丢弃），释放端口
eucli-cf branch retire 012-sync-engine/storage
```

## 三、PR 看板

| 命令 | 作用 |
|---|---|
| `pr create --title <标题> (--desc <正文> \| --desc-file <路径>) [<分支>]` | 提交 PR；同一分支最多一条 `open` |
| `pr list [--status open\|merged\|closed\|all] [--branch <分支>]` | 列表，默认只看 `open` |
| `pr show [<编号\|分支>]` | 详情，含当前 HEAD 与 `headMatchesPR` |
| `pr update [<编号\|分支>] [--title] [--desc \| --desc-file] [--sync]` | 修改说明或同步提交号 |
| `pr merge <编号\|分支> [--note]` | 人工合并完成后记账 |
| `pr close <编号\|分支> [--note]` | 放弃 |
| `pr reopen <编号\|分支>` | 重新打开 `closed` 的 PR |

状态变化只改账本：CF 不执行任何 Git 合并，也不自动退役分支。

## 四、管理区任务

```bash
eucli-cf task new sync-engine          # 顺延编号建 management\tasks\<编号>-sync-engine\
eucli-cf task list                     # 列出进行中的任务及其未退役的分支
eucli-cf task archive 012-sync-engine  # 名下没有未退役分支时归档
```

任务目录里写什么、怎么提交，完全自由。

## 五、常见报错

| 报错 | 处理 |
|---|---|
| 连不上服务器 | 请用户启动 `eucli-cfd` |
| 适配器预检未通过（模板不存在、匹配不是恰好一处） | 按报错修仓库里的适配器或对应文件；修好前分支开不出来 |
| 适配器契约版本 3 已不再支持 | 按《仓库接入与适配器维护指南》改写成契约 4 |
| git 中已有分支 xxx，但登记表中没有它 | 这个名字被外部占用了，换一个分支名，或先处理掉那个分支 |
| 开发空间与登记表不一致 | 某个已登记分支的工作树被移走或切换了分支；恢复它，或用 `branch retire` 退役 |
| 端口范围内已没有可用端口 | 退役不用的分支，或请用户扩大 `server.toml` 的 `[ports]` 范围 |

## 六、给这套体系提意见

用着别扭、发现缺陷、有改进想法时，直接记下来：

```bash
eucli-cf feedback add --kind pain --title "简短标题" --detail "当时想做什么、卡在哪里、希望怎么改"
eucli-cf feedback list
```

`--kind` 可选 `pain`（用着难受）、`bug`（缺陷）、`idea`（改进建议）、`doc`（文档问题）。服务器会自动记下所在开发空间、分支与服务器版本。
