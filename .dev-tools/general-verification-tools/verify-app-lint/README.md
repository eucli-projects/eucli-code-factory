> 上级：[返回通用验证工具索引](../README.md)

# verify-app-lint：前端与 Rust 静态检查插槽原子

串行执行仓库 Rust 与前端 TypeScript/ESLint 静态检查项，逐项打印 `PASS`/`FAIL`，任一项失败立即中断。Go 静态门禁统一由 [verify-static-lint](../../cmd/verify-static-lint/README.md) 覆盖（自动扫描 `.dev-tools`、`eucli-repodesk` 与 `.dev-tools/release/eucli-rdd` 全部 Go 模块）。

## 覆盖项

| 项 | 实际执行 | 工作目录 |
| --- | --- | --- |
| `clippy:gitview` | `cargo clippy --manifest-path eucli-rdd-gitview/Cargo.toml --locked --all-targets -- -D warnings` | 仓库根 |
| `fmt:gitview` | `cargo fmt --manifest-path eucli-rdd-gitview/Cargo.toml --check` | 仓库根 |
| `clippy:console-tauri` | `cargo clippy --manifest-path eucli-repodesk-desktop/src-tauri/Cargo.toml --all-targets -- -D warnings` | 仓库根 |
| `console:check-api` | `node scripts/check-api-types.mjs`（OpenAPI 零漂移） | `eucli-repodesk-desktop/` |
| `console:typecheck` | `node node_modules/typescript/lib/tsc.js --noEmit` | `eucli-repodesk-desktop/` |
| `console:eslint` | `node node_modules/eslint/bin/eslint.js .` | `eucli-repodesk-desktop/` |

`console:*` 三项与 `eucli-repodesk-desktop/package.json` 的 `check:api`、`typecheck`、`lint` 脚本等价，直接调用 Node 入口以免依赖不同平台的 shell 引号行为。

## 用法

```text
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs --only console:eslint
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs --only clippy:gitview --only fmt:gitview
```

- `--only <项>` 可重复，只运行指定项，便于单模块快速重跑。
- `--help` 列出全部项名。
- 退出码：`0` 全项通过；首个失败项的非零退出码；参数错误为 `2`。

## 前置条件与零污染保护

- 需要 `cargo`/`rustfmt`/`clippy`（可用 `CARGO_BIN` 覆盖）以及 Node。
- `console:*` 需要先安装 `eucli-repodesk-desktop` 依赖（`pnpm --dir eucli-repodesk-desktop install --frozen-lockfile`）。
- Tauri 的编译期配置校验要求 `eucli-repodesk-desktop/dist/index.html` 与三份 `src-tauri/binaries/*` 侧车文件存在；缺失时本原子仅放置空占位文件，在 Clippy 结束后立即清除，保持工作区零污染。
- Tauri 的 `build.rs`（`tauri-build`）会重写已跟踪的 `src-tauri/gen/schemas/*.json`；本原子在检查前快照、结束后自动恢复并打印 `RESTORE tauri-schemas`。
- Windows 上工作树路径过长会让 Cargo 链接报 `LNK1104`；本原子按仓库根路径取短哈希，把 `CARGO_TARGET_DIR` 指到系统临时目录（已设置时尊重环境变量）。
