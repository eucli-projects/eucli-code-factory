> 上级：[返回通用验证工具索引](../README.md)

# verify-property-tests：属性测试与模糊测试聚合

一条命令串行跑完全部固定种子的属性测试与短时模糊测试，并确认源码树没有留下 `testdata/fuzz/` 或 `proptest-regressions/` 语料：

| 阶段 | 内容 | 计数口径 |
| --- | --- | --- |
| Go 属性测试 | 十个核心包的 `TestProperty*`（固定种子 `20261212`） | `go test -v` 的 `--- PASS: TestProperty*` |
| Go 模糊测试 | 八个 `Fuzz*` 目标，每个 `-fuzztime=2s` | 每个目标最后一条 `execs:` 累加 |
| Rust 属性测试 | `eucli-cfd-gitview` 的 `proptest`（`--locked`，禁用失败持久化） | `cargo test -- property` 的通过数 |
| Console 属性测试 | `eucli-cf-console` 的 `fast-check`（种子 `20261212`） | `node --test` 的 `pass` 数 |

模糊测试全部使用随机临时语料，正常情况下不会写入源码树；即使中途崩溃也要把失败样例留在 `testdata/fuzz/`，本脚本会在所有阶段之后显式扫描并报错，确保污染不会被忽略或带进提交。

## 覆盖范围

- Go：`adapter/domain`、`branch/domain`、`port/domain`、`pr/domain`、`space/domain`、`task/domain`、`feedback/domain`、`gitview/domain`、`cli`、`console`。
- 模糊目标：`FuzzAdapterParse`、`FuzzBranchName`、`FuzzPortEnsure`、`FuzzPRStateTransition`、`FuzzTaskSlug`、`FuzzGitViewCommit`、`FuzzCLIParse`、`FuzzMaskKey`。
- Rust：JSON-RPC 请求反序列化、文本/二进制/大文件分类（含 NUL 与 2 MiB 阈值）、行计数单调性、相对路径越权拦截。
- Console：`format.ts`、`pages/branchRules.ts`、`app/route.ts`、`backend/errors.ts`。

## 用法

```text
node .dev-tools/general-verification-tools/verify-property-tests/run.mjs
```

- 退出码：`0` 全部通过；非零为失败原因。
- 末尾会打印一份 JSON 计数摘要（Go 属性用例数、fuzz 目标与执行次数、Rust/Console 属性用例数）。
- 前置条件：Go、Rust/Cargo、Node 与 `eucli-cf-console` 依赖（`pnpm --dir eucli-cf-console install`）就位。
