# cf-adapter（依赖准备与正式构建）

本工具实现 `eucli-code-factory` 仓库适配器契约（`contract = 3`）中的 `deps` 与 `build` 命令。

## 调用方式

由 `eucli-cfd` 按 `.dev-tools/adapter.toml` 以工作树根目录为工作目录自动调用：

```text
node .dev-tools/build/cf-adapter/deps.mjs
node .dev-tools/build/cf-adapter/build.mjs
```

## 输入（环境变量）

- `EUCLI_CF_WORKTREE`：当前工作树根
- `EUCLI_CF_BUILD_DIR`：正式构建产物目录（`runtime/<分支>/build`）
- `EUCLI_CF_DEPS_DIR`：分支依赖目录（`runtime/<分支>/deps`）
- `EUCLI_CF_DEPS_STORE`：共享区依赖仓库根（`shared/deps`）

## 职责与输出

- `deps.mjs`：使用 `EUCLI_CF_DEPS_STORE/gomod` 缓存下载 Go 模块，使用 `EUCLI_CF_DEPS_STORE/pnpm` 共享仓库通过 `--frozen-lockfile` 链接安装 `eucli-cf-console/node_modules`。
- `build.mjs`：正式构建 `eucli-cfd`、`eucli-cf`、`eucli-cf-console` 三个可执行文件以及 `eucli-cf-console` 前端产物（`console-dist/`），全部写入 `EUCLI_CF_BUILD_DIR`，不污染工作树。
- 标准输出仅输出一个契约 JSON 对象；全部命令日志写至标准错误。
