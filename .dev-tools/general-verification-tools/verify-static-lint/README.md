> 上级：[返回通用验证工具索引](../README.md)

# verify-static-lint：统一静态检查原子

串行执行仓库四个组件的全部静态检查，逐项打印 `PASS`/`FAIL`，任一项失败立即中断。配置与规则基线分别是根目录 [.golangci.yml](../../../.golangci.yml)（Go）与两个 crate 的 `clippy.toml`（Rust）。

## 覆盖项

| 项 | 实际执行 | 工作目录 |
| --- | --- | --- |
| `golangci-lint:core` | `golangci-lint run --config <仓库根>/.golangci.yml ./...` | `eucli-code-factory/` |
| `golangci-lint:release-tools` | 同上 | `.dev-tools/release/eucli-cfd/` |
| `clippy:gitview` | `cargo clippy --manifest-path eucli-cfd-gitview/Cargo.toml --locked --all-targets -- -D warnings` | 仓库根 |
| `fmt:gitview` | `cargo fmt --manifest-path eucli-cfd-gitview/Cargo.toml --check` | 仓库根 |
| `clippy:console-tauri` | `cargo clippy --manifest-path eucli-cf-console/src-tauri/Cargo.toml --all-targets -- -D warnings` | 仓库根 |
| `console:check-api` | `node scripts/check-api-types.mjs`（OpenAPI 零漂移） | `eucli-cf-console/` |
| `console:typecheck` | `node node_modules/typescript/lib/tsc.js --noEmit` | `eucli-cf-console/` |
| `console:eslint` | `node node_modules/eslint/bin/eslint.js .` | `eucli-cf-console/` |

`console:*` 三项与 `eucli-cf-console/package.json` 的 `check:api`、`typecheck`、`lint` 脚本等价，直接调用 Node 入口以免依赖不同平台的 shell 引号行为。

## 用法

```text
node .dev-tools/general-verification-tools/verify-static-lint/run.mjs
node .dev-tools/general-verification-tools/verify-static-lint/run.mjs --only console:eslint
node .dev-tools/general-verification-tools/verify-static-lint/run.mjs --only golangci-lint:core --only clippy:gitview
```

- `--only <项>` 可重复，只运行指定项，便于单模块快速重跑。
- `--help` 列出全部项名。
- 退出码：`0` 全项通过；首个失败项的非零退出码；参数错误为 `2`。

## 前置条件与平台处理

- 需要 `golangci-lint` v2（可用 `GOLANGCI_LINT_BIN` 覆盖）、`cargo`/`rustfmt`/`clippy`（可用 `CARGO_BIN` 覆盖）以及 Node。
- `console:*` 需要先安装 `eucli-cf-console` 的依赖（`pnpm --dir eucli-cf-console install`）。
- Tauri 在编译期要求前端产物 `eucli-cf-console/dist/` 与后台二进制 `eucli-cf-console/src-tauri/binaries/` 就位。缺失时本工具会先显式打印 `PREP` 并执行 `scripts/build-backend.mjs` 与 `vite build`，再运行 Clippy；这是编译期依赖，不是跳过检查。
- Tauri 的 `build.rs`（`tauri-build`）会重写已跟踪的 `src-tauri/gen/schemas/*.json`。本工具在检查前快照这些文件、结束后按快照恢复并打印 `RESTORE tauri-schemas`，保证静态检查不改变工作区。
- Windows 上工作树路径过长会让 Cargo 链接报 `LNK1104`。本工具按仓库根路径取短哈希，把 `CARGO_TARGET_DIR` 指到系统临时目录（已设置时尊重环境变量），不写死任何本机路径。
