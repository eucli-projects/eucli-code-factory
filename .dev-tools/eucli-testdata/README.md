> 上级：[返回 .dev-tools 索引](../README.md)

# eucli-testdata：统一测试数据生成器

面向 `eucli-cfd`、`eucli-cf` 与 `eucli-cf-console` 的规范化测试数据入口。全部数据由真实契约写盘：服务画像来自 `eucli-cfd setup`，上游 Git 仓库与脏改动来自 `eucli-cf-testdata`，空间/任务/分支/PR/反馈来自隔离 `eucli-cfd` + `eucli-cf`。

- 零第三方依赖 Node ESM：`cli.mjs` + [lib/](lib/)。
- 完整保留既有 `eucli-code-factory/cmd/eucli-cf-testdata` 的 `build`（7 场景）、`dirty`、`verify`，本工具在其上编排，不另造 Git 场景。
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
   - `server/`：真实 `eucli-cfd setup` 生成的服务画像（随机 Key）与配置骨架；
   - `upstream/basic/basic`：最小合法上游 Git 仓库（`basic` 场景）；
   - `console/connection.toml`：直接挂控制台用的连接配置。
2. **主题原子**：
   - `gitview` / `adapter` / `conflict` / `manyfiles` / `huge`：复用 `eucli-cf-testdata build` 的固定场景；
   - `server-state`：真实 `eucli-cfd` + `eucli-cf` 建开发空间、4 个任务、4 条契约 4 分支、`open`/`merged`/`closed` 三种 PR 与三条不同状态的体系反馈；
   - `dirty-worktree`：在 `server-state` 留出的分支工作树上复用 `eucli-cf-testdata dirty`，并再用 `verify` 只读核对；
   - `bulk-random`：固定种子批量生成任务、分支、提交、文件与反馈，`--count` 控制规模；同种子、同批次、同规模完全一致；
   - `corrupt-adapter`：冻结的非法适配器样本（`contract = 2`、未知键 `[commands]`）；
   - `corrupt-space`：冻结的损坏空间样本（损坏的 `eucli-dev-space.toml`、损坏的 `prs.json`）与健康对照空间。
3. **预设组合**：

| 预设 | 内容 |
| --- | --- |
| `minimal` | 仅基底 |
| `showcase` | 基底 + `gitview` + `adapter` + `server-state` + `dirty-worktree` |
| `stress` | 基底 + `bulk-random`（需要超大提交时再叠加 `--topic huge`） |
| `faults` | 仅 `corrupt-adapter` + `corrupt-space`，不含基底 |

依赖关系：`dirty-worktree → server-state → adapter`。单独调用 `--topic dirty-worktree` 会自动补齐前两项。

## 输出目录

```text
<out>/
  .eucli-testdata.json          生成器标记与完整摘要
  server/                       基底服务数据（service-profile.json 承载端口与 Key）
  console/connection.toml       控制台直连配置
  upstream/<主题>/<主题>/        固定上游 Git 仓库
  spaces/<仓库>-dev-space/      server-state / bulk-random 的真实开发空间
  faults/
    corrupt-adapter/<变体>/     非法适配器上游仓库
    corrupt-space/              损坏空间样本（server/ + spaces/ + manifest.json）
    samples.json                故障样本 SHA256 清单（不含 .git）
```

摘要里的路径一律相对输出目录、用 `/` 分隔，数据集可整体搬移；`server/spaces.json` 等真实服务端数据仍是本机绝对路径，按原样使用即可。

## 路径防线

`--out` 会被规范到真实路径后逐项检查，以下情况一律以退出码 `2` 拒绝：

- 空路径、文件系统根目录；
- 源码仓库内部、源码仓库根本身、包含源码仓库根的目录；
- 用户主目录本身、包含用户主目录的目录；
- 系统目录（Windows 的 `SystemRoot` / `Program Files` / `ProgramData` 等；POSIX 的 `/etc`、`/usr` 等）；
- 经只读进程探测发现的本机 `eucli-cfd` 数据目录（及其内部/祖先）；
- 已存在的普通文件、符号链接或目录联接。

`--append` 与 `--reset` 互斥；两者都要求目录内存在本生成器写入的 `.eucli-testdata.json`，陌生目录与损坏标记一律拒绝。`--reset` 只在确认归属后递归清理并重建。

## 追加密义

- 普通主题已生成过时跳过并记入摘要的 `skipped`；
- `bulk-random` 每次追加都递增批次（`batch` 从 1 开始），任务编号由服务端顺延，分支名不重复；
- 未显式给 `--seed` / `--count` 时沿用数据集记录的口径。

## 确定性

`bulk-random` 使用自带的 mulberry32 伪随机数发生器，同一种子、批次与规模生成同一份任务名、分支主题、提交说明与文件内容。空间 ID、提交号、PR/反馈编号与时间戳是真实服务端运行的自然产物，不参与确定性承诺；摘要同时记录 `planDigest` 与 `contentDigest` 供验证方比对。

## 环境

- 产物查找：优先使用 `EUCLI_TESTDATA_BIN_DIR`（目录内需含 `eucli-cfd`、`eucli-cf`、`eucli-cf-testdata` 与同目录的 `eucli-cfd-gitview`）；未设置时按源码新鲜度构建到系统临时目录。
- `EUCLI_TESTDATA_SKIP_BUILD=1` 只校验已有产物。
- 生成过程剥离外部 `EUCLI_CF_*` 环境变量，只用随机空闲端口与自己的数据目录，绝不触碰宿主机常驻 `eucli-cfd`。

## 测试

```text
node --test ".dev-tools/eucli-testdata/tests/**/*.test.mjs"
```

覆盖：`list` 清单、四个预设、同种子确定性、`--append` 防重与批次递增、`--reset`、陌生目录防线、全部非法路径与非法参数拒收。端到端实机验证见 [verify-testdata](../general-verification-tools/verify-testdata/README.md)。
