> 上级：[返回通用验证工具索引](../README.md)

# verify-secret-scan：静态密钥扫描

以 [gitleaks](https://github.com/gitleaks/gitleaks) 扫描仓库的密钥泄漏，支持三种范围；统一强制 `--redact` 与 `--no-banner`，报告只输出规则与位置，不输出凭据原文。

## 三种模式

| 模式 | 扫描范围 | 对应命令 |
| --- | --- | --- |
| `dir` | 当前工作区文件 | `gitleaks dir` |
| `staged` | 已暂存的改动 | `gitleaks git --staged` |
| `git` | 全部 Git 历史 | `gitleaks git` |

不指定模式时依次执行 `dir`、`staged`、`git`，三项全部 PASS 才算通过。

```text
node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs
node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs dir
node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs staged --source <仓库路径>
```

- `--source <路径>` 指定扫描目标，默认仓库根目录。
- `--help` 输出用法。
- 退出码：`0` 全部模式 0 leaks；`1` 发现泄漏或扫描失败；参数错误为 `2`。
- 需要 `gitleaks` 在 `PATH` 中；可用 `GITLEAKS_BIN` 指定可执行文件路径。

## 配置与白名单

根目录 [.gitleaks.toml](../../../.gitleaks.toml) 显式继承 gitleaks 默认规则（`[extend] useDefault = true`）。白名单保持最小化，只包含：

- 构建与依赖目录：`node_modules/`、`target/`、`dist/`、`dist-app/`、`.tmp/`；
- 锁文件与校验文件：`pnpm-lock.yaml`、`Cargo.lock`、`go.sum`；
- 已人工审计的合成测试串 `^abcdef123456$`（只出现在 `eucli-code-factory/internal/console/connection_test.go`）。

**不整目录放行测试目录**：测试里的真实凭据同样会被扫描命中。

## 测试

单元测试会创建隔离的临时目录与临时 Git 仓库，写入运行时拼接的陷阱凭据，真实调用 gitleaks 验证 `dir`、`staged`、`git` 三种模式都能命中，并断言 `--redact` 后输出不含凭据原文：

```text
node --test ".dev-tools/general-verification-tools/verify-secret-scan/**/*.test.mjs"
```
