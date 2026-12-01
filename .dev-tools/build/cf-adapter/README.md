# cf-adapter（正式打包）

本目录是本仓库自己的正式打包工具。与 CF（`eucli-code-factory`）的关系只有一点：打包时借用 CF 开一个干净的临时分支，打完由 CF 退役。构建、依赖与产物位置全部由脚本自己负责。

## 调用方式

由 `eucli-run` 的动作清单（仓库根 `eucli-run.json`、`eucli-cf-console/eucli-run.json`）触发：

```text
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-server    # 服务端 eucli-code-factory
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-console   # 客户端 eucli-code-factory-console
node .dev-tools/build/cf-adapter/run-ephemeral.mjs package-cleanup [<分支>]
```

## 打包编排（`run-ephemeral.mjs`）

1. `package-server` / `package-console`：在仓库根执行 `eucli-cf branch new 000-ephemeral/pkg-<base36ts>-<pid>`，从返回结果取得临时工作树；随后在该工作树里直接运行 `node .dev-tools/build/cf-adapter/package.mjs <server|console>`。
   - 打包失败：立即 `eucli-cf branch retire <分支>` 退役，返回非零退出码；
   - 打包成功：**暂不退役**，在打包结果的 JSON 上追加 `branch` 字段，向 stdout 输出单行紧凑 JSON，等上层 `fw-release-protocol` 结束后由 `package-cleanup` 统一退役，成品随临时工作树一并清理。
2. `package-cleanup [<分支>]`：传入分支（自动跳过可能出现的 `--` 分隔符）时退役该分支；未传时执行 `eucli-cf status`，扫描并退役全部 `000-ephemeral/pkg-*` 临时分支。

脚本可能从仓库根或 `eucli-cf-console/` 子目录被调用，因此基于 `import.meta.url` 定位仓库根，并始终在仓库根执行 `eucli-cf`（由它自动识别当前开发空间）。Windows 上通过 `cmd.exe /d /s /c` 调用 `eucli-cf` 的 `.cmd` 垫片，避免 `ENOENT`。

## 正式打包（`package.mjs`）

打包对象是脚本所在的工作树，所有中间产物与成品写入工作树内的 `.release-build/`（必须被 `.gitignore` 忽略，脚本启动时检查）。所有过程日志写 stderr，**仅在成功结束时向 stdout 输出一行紧凑 JSON**：

- 子模式 `server`：
  - 目录布局：`.release-build/release-out/`、`release-go-cache/`、`release-tmp/`；
  - 注入 `GOCACHE=<buildDir>/release-go-cache`、`TEMP` / `TMP=<buildDir>/release-tmp`，确保临时文件不落到系统盘；Go 模块使用本机默认模块缓存；
  - 调用 `go -C .dev-tools/release/eucli-cfd run ./cmd/pack -repo <worktree> -out <releaseOutDir>`，解析 `{ zipPath, zipName, sha256, version }`，补充 `appId: "eucli-code-factory"` 与 `sizeBytes`。
- 子模式 `console`：
  - 先在 `eucli-cf-console/` 按锁文件执行 `pnpm install --frozen-lockfile`（pnpm 全局仓库以硬链接在各工作树间共享）；
  - 目录布局：`.release-build/release-cargo-target/`、`release-go-cache/`、`release-stage/package/`、`release-out/`、`release-tmp/`；
  - 使用真实 Release 构建（`fw-app.build.json` 的 `release.build`：`pnpm tauri build --no-bundle`），注入 `CARGO_TARGET_DIR`、`GOCACHE`、`TEMP`、`TMP`；
  - 按 `profiles.release.files` 从 `release-cargo-target/`（`src-tauri/target/` 之下）或工作树解析产物，装配到 `release-stage/package/`，写入带 `version` 的运行期 `fw-app.json`，调用 `validateV5AppWindowsExecutableMetadata` 校验入口 exe，再用 `scripts/lib/v5-app-zip.mjs` 的 `packZipDirectory` 打出 `<appId>-<version>-windows.zip`；
  - 输出 `{ appId, version, zipName, zipPath, sha256, sizeBytes, stageDir }`。
- 两个子模式收尾一致：删除缓存与中间目录，仅保留 `release-out/<zipName>`；清理工作树中构建产生的 `dist/`、`dist-app/`、`.tmp/`、`src-tauri/target/`、`src-tauri/binaries/` 等中间产物，还原被工具意外改写的已跟踪文件，保留 `node_modules`，并核对工作树与打包前完全一致。

## 测试

```text
eucli-run run eucli-code-factory test           # 服务端单元测试
eucli-run run eucli-code-factory tools-test     # 发布工具单元测试
eucli-run run eucli-code-factory-console test   # 控制台脚本测试
```
