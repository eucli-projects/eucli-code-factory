> 上级：[返回通用验证工具索引](../README.md)

# verify-property-tests：属性测试与模糊测试聚合

一条命令串行跑完全部固定种子的属性测试与短时模糊测试，并确认源码树没有留下 `testdata/fuzz/` 或 `proptest-regressions/` 语料：

| 阶段 | 内容 | 计数口径 |
| --- | --- | --- |
| Go 属性测试 | 四个核心包的 `TestProperty*`（固定种子 `20261212`） | `go test -v` 的 `--- PASS: TestProperty*` |
| Go 模糊测试 | 四个 `Fuzz*` 目标，每个 `-fuzztime=2s` | 每个目标最后一条 `execs:` 累加 |
| Rust 属性测试 | `eucli-rdd-gitview` 的 `proptest`（`--locked`，禁用失败持久化） | `cargo test -- property` 的通过数 |
| Console 属性测试 | `eucli-repodesk-desktop` 的 `fast-check`（种子 `20261212`） | `node --test` 的 `pass` 数 |

## 覆盖范围

- Go：`space/domain`、`gitview/domain`、`cli`、`console`。
- 模糊目标：`FuzzSpaceID`、`FuzzGitViewCommit`、`FuzzCLIParse`、`FuzzMaskKey`。
- Rust：JSON-RPC 请求反序列化、文本/二进制/大文件分类（含 NUL 与 2 MiB 阈值）、行计数单调性、相对路径越权拦截。
- Console：`format.ts`、`app/route.ts`、`backend/errors.ts`。

## 用法

```text
node .dev-tools/general-verification-tools/verify-property-tests/run.mjs
```
