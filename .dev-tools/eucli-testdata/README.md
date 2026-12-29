> 上级：[返回 .dev-tools 索引](../README.md)

# eucli-testdata：统一测试数据生成器

面向 `eucli-rdd`、`eucli-rd` 与 `eucli-repodesk-desktop` 的规范化测试数据入口。全部数据由真实契约写盘：服务画像来自 `eucli-rdd setup`，上游 Git 仓库与脏改动来自 `eucli-rd-testdata`，双形态登记（零配置 `dev-space` 与普通本地 Git 仓库）来自隔离 `eucli-rdd` + `eucli-rd`。

- 零第三方依赖 Node ESM：`cli.mjs` + [lib/](lib/)。
- 复用 `eucli-repodesk/cmd/eucli-rd-testdata` 的 `build`、`dirty`、`verify`，不另造 Git 场景。
- 每次生成都在系统临时目录构建/复用真实产物，数据集本身按目录交付。

## 用法

```text
node .dev-tools/eucli-testdata/cli.mjs list [--json]
node .dev-tools/eucli-testdata/cli.mjs generate --out <目录> [选项]
node .dev-tools/eucli-testdata/cli.mjs --help
```

`generate` 选项：

| 选项 | 说明 |
| --- | --- |
| `--out <目录>` | 输出目录（必填） |
| `--preset <预设>` | `minimal`（默认）、`showcase`、`stress`、`faults` |
| `--topic <主题>` | 可重复；与预设取并集，依赖自动补齐 |
| `--seed <整数>` | `bulk-random` 种子，默认 `20261212` |
| `--count <整数>` | 每批条数，默认 `6`，范围 `1-100` |
| `--append` | 在既有标记目录上防重追加 |
| `--reset` | 校验本生成器标记后清空并重建 |
| `--json` | 输出机器可读 JSON |

退出码：`0` 成功；`1` 生成失败；`2` 参数或路径不合法。

## 三层结构

1. **必备基底**（`minimal` / `showcase` / `stress` 自动铺设）：
   - `server/`：真实 `eucli-rdd setup` 生成的服务画像（随机 Key）与 `server.toml`；
   - `upstream/basic/basic`：最小合法上游 Git 仓库（`basic` 场景）；
   - `console/connection.toml`：直接挂控制台用的外部连接配置。
2. **主题原子**：
   - `gitview` / `conflict` / `manyfiles` / `huge`：复用 `eucli-rd-testdata build` 的固定场景；
   - `server-state`：构造零配置 `dev-space`（含关联工作树与未检出本地分支，不创建 `.eucli-dev-space/`）与普通本地 Git 仓库，并经隔离 `eucli-rdd` + `eucli-rd` 完成登记；
   - `dirty-worktree`：在 `server-state` 留出的分支工作树上复用 `eucli-rd-testdata dirty`，并再用 `verify` 只读核对；
   - `bulk-random`：固定种子批量生成多工作树、多提交与多文件并登记到隔离服务器，`--count` 控制规模；同种子、同批次、同规模完全一致；
   - `corrupt-space`：冻结的损坏登记样本（丢失 `.git` 的目录、损坏 `.git/HEAD` 的仓库）与健康对照开发空间。
3. **预设组合**：

| 预设 | 内容 |
| --- | --- |
| `minimal` | 仅基底 |
| `showcase` | 基底 + `gitview` + `server-state` + `dirty-worktree` |
| `stress` | 基底 + `bulk-random`（需要超大提交时再叠加 `--topic huge`） |
| `faults` | 仅 `corrupt-space`，不含基底 |

依赖关系：`dirty-worktree → server-state → gitview`。单独调用 `--topic dirty-worktree` 会自动补齐前两项。

## 输出目录

```text
<out>/
  .eucli-testdata.json          生成器标记与完整摘要（schema v2）
  server/                       基底服务数据（service-profile.json 承载端口与 Key）
  console/connection.toml       控制台直连外部服务器配置
  upstream/<主题>/<主题>/        固定上游 Git 仓库
  spaces/                       server-state / bulk-random 的零配置开发空间与普通仓库
  faults/
    corrupt-space/              损坏登记样本（server/ + spaces/ + manifest.json）
    samples.json                故障样本 SHA256 清单（不含 .git）
```

## 路径防线与确定性

- `--out` 规范到真实路径后拒绝空路径、文件系统根目录、源码仓库内/根/祖先、用户主目录及祖先、系统目录、本机运行中 `eucli-rdd` 数据目录、已存在的普通文件与符号链接，一律退出码 `2`。
- `--append` 与 `--reset` 互斥，均要求目录内存在本生成器写入的 `.eucli-testdata.json`。
- `bulk-random` 使用固定种子 `mulberry32`，同一种子、批次与规模生成完全一致的分支、提交说明与文件内容，并记录 `planDigest` 与 `contentDigest`。

## 测试

```text
node --test ".dev-tools/eucli-testdata/tests/**/*.test.mjs"
```

端到端实机验证见 [verify-testdata](../general-verification-tools/verify-testdata/README.md)。
