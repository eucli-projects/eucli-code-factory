> 上级：[返回 .dev-tools 索引](../README.md)

# general-verification-tools：通用验证工具

跨组件的验证工具集合。全部为**零依赖 Node ESM**，只使用 Node 标准库；每个工具职责单一，既能单独运行，也能由根 `eucli-run.json` 的动作自由叠层。

| 工具 | 职责 | 详细说明 |
| --- | --- | --- |
| [verify-static-lint/run.mjs](verify-static-lint/run.mjs) | 串行执行 Go、Rust 与前端 TypeScript 的全部静态检查项 | [verify-static-lint/README.md](verify-static-lint/README.md) |
| [verify-secret-scan/run.mjs](verify-secret-scan/run.mjs) | 以 gitleaks 扫描 `dir`、`staged`、`git` 三种范围的密钥泄漏 | [verify-secret-scan/README.md](verify-secret-scan/README.md) |
| [run-eucli-actions.mjs](run-eucli-actions.mjs) | 读取根 `eucli-run.json`，按给定顺序串行执行动作 | 本文件「动作编排器」一节 |

## 动作编排器

`run-eucli-actions.mjs` 只做编排，不内置任何检查逻辑：

- 从仓库根 `eucli-run.json` 读取动作；动作可以是命令字符串，也可以是带 `command` 与 `artifact` 的对象。
- 按命令行给出的顺序串行执行，经 shell 运行，保留命令里的 glob 引号（交给 `node --test` 等工具自行展开）。
- 任一动作失败立即中断，并透传该动作的非零退出码。
- `--list` 列出全部动作与命令；`--manifest <路径>` 可改用其他清单。

```text
node .dev-tools/general-verification-tools/run-eucli-actions.mjs atom-version-check
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-static verify-unit
```

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 全部动作通过 |
| 非零 | 首个失败动作的退出码；参数或清单错误为 `2` |
