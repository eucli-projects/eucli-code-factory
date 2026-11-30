# cf-adapter（依赖准备与正式打包）

本工具实现 `eucli-code-factory` 仓库适配器契约（`contract = 3`）中的 `deps`、`build` 与正式打包编排。

## 调用方式

由 `eucli-cfd` 按 `.dev-tools/adapter.toml` 以工作树根目录为工作目录自动调用：

```text
node .dev-tools/build/cf-adapter/deps.mjs
node .dev-tools/build/cf-adapter/build.mjs
```

正式打包由 `eucli-run` 的动作清单（仓库根 `eucli-run.json`、`eucli-cf-console/eucli-run.json`）触发：

```text
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-server    # 服务端 eucli-code-factory
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-console   # 客户端 eucli-code-factory-console
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-cleanup [<分支>]
```

## 输入（环境变量）

- `EUCLI_CF_WORKTREE`：当前工作树根
- `EUCLI_CF_BUILD_DIR`：正式构建产物目录（`runtime/<分支>/build`）
- `EUCLI_CF_DEPS_DIR`：分支依赖目录（`runtime/<分支>/deps`）
- `EUCLI_CF_DEPS_STORE`：共享区依赖仓库根（`shared/deps`）

## 职责与输出

- `deps.mjs`：使用 `EUCLI_CF_DEPS_STORE/gomod` 缓存下载 Go 模块，使用 `EUCLI_CF_DEPS_STORE/pnpm` 共享仓库通过 `--frozen-lockfile` 链接安装 `eucli-cf-console/node_modules`。
- `build.mjs`：正式构建 `eucli-cfd`、`eucli-cf`、`eucli-cf-console` 三个可执行文件以及 `eucli-cf-console` 前端产物（`console-dist/`），全部写入 `EUCLI_CF_BUILD_DIR`，不污染工作树。
- 两者标准输出仅输出一个契约 JSON 对象；全部命令日志写至标准错误。

## 正式打包（`package.mjs` + `run-ephemeral.mjs`）

`run-ephemeral.mjs` 负责临时分支生命周期与打包编排：

1. `package-server` / `package-console`：在仓库根执行 `eucli-cf branch new 000-ephemeral/pkg-<base36ts>-<pid>` 并 `eucli-cf wait` 至终态；随后在该临时分支内执行
   `eucli-cf exec --branch <分支> -- node .dev-tools/build/cf-adapter/package.mjs <server|console>`。
   - 打包失败：立即 `eucli-cf branch retire <分支>` + `eucli-cf wait` 退役，返回非零退出码；
   - 打包成功：**暂不退役**，在打包结果的 JSON 上追加 `branch` 字段，向 stdout 输出单行紧凑 JSON，等上层 `fw-release-protocol` 结束后由 `package-cleanup` 统一退役。
2. `package-cleanup [<分支>]`：传入分支（自动跳过可能出现的 `--` 分隔符）时退役该分支；未传时执行 `eucli-cf status`，扫描并退役全部 `000-ephemeral/pkg-*` 临时分支。

脚本可能从仓库根或 `eucli-cf-console/` 子目录被调用，因此基于 `import.meta.url` 定位仓库根，并始终在仓库根执行 `eucli-cf`（由它自动识别当前开发空间）。Windows 上通过 `cmd.exe /d /s /c` 调用 `eucli-cf` 的 `.cmd` 垫片，避免 `ENOENT`。

`package.mjs` 由 `eucli-cf exec` 在临时分支工作树内执行，所有过程日志写 stderr，**仅在成功结束时向 stdout 输出一行紧凑 JSON**：

- 子模式 `server`：
  - 目录布局全在 `EUCLI_CF_BUILD_DIR` 下：`release-out/`、`release-go-cache/`、`release-tmp/`；
  - 注入隔离环境变量 `GOCACHE=<buildDir>/release-go-cache`、`GOMODCACHE=<depsStore>/gomod`、`TEMP=<buildDir>/release-tmp`、`TMP=<buildDir>/release-tmp`，确保 `os.MkdirTemp` 绝不写 C 盘；
  - 调用 `go -C .dev-tools/release/eucli-cfd run ./cmd/pack -repo <worktree> -out <releaseOutDir>`，解析 `{ zipPath, zipName, sha256, version }`，补充 `appId: "eucli-code-factory"` 与 `sizeBytes`。
- 子模式 `console`：
  - 目录布局全在 `EUCLI_CF_BUILD_DIR` 下：`release-cargo-target/`、`release-go-cache/`、`release-stage/package/`、`release-out/`、`release-tmp/`；
  - 使用真实 Release 构建（`fw-app.build.json` 的 `release.build`：`pnpm tauri build --no-bundle`），注入 `CARGO_TARGET_DIR`、`CARGO_HOME=<depsStore>/cargo`、`GOCACHE`、`GOMODCACHE`、`TEMP`、`TMP`；
  - 按 `profiles.release.files` 从 `release-cargo-target/`（`src-tauri/target/` 之下）或工作树解析产物，装配到 `release-stage/package/`，写入带 `version` 的运行期 `fw-app.json`（与 `v5-app-packaging.mjs` 逻辑一致），调用 `validateV5AppWindowsExecutableMetadata` 校验入口 exe，再用 `scripts/lib/v5-app-zip.mjs` 的 `packZipDirectory` 打出 `<appId>-<version>-windows.zip`；
  - 输出 `{ appId, version, zipName, zipPath, sha256, sizeBytes, stageDir }`。
- 两个子模式收尾一致：删除 `release-stage/` 与 `release-tmp/`，仅保留 `release-out/<zipName>`；清理工作树中构建产生的 `dist/`、`dist-app/`、`.tmp/`、`src-tauri/target/`、`src-tauri/binaries/` 等中间产物，还原被工具意外改写行尾的已跟踪文件，保留 `node_modules`，并核对工作树与打包前完全一致。

## 测试

```text
eucli-run run eucli-code-factory test           # 服务端与工具单元测试
eucli-run run eucli-code-factory tools-test     # 发布工具单元测试
eucli-run run eucli-code-factory-console test   # 控制台脚本测试
```
