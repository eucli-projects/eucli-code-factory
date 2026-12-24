> 上级：[返回 .dev-tools 索引](../../README.md)

# release/eucli-cfd

服务器 `eucli-cfd` 的发布工具：正式构建并打成基础压缩包，管理版本号。版本唯一来源是体系仓库根的 `release.json`。

两个命令共用 `internal/release`（定位体系仓库根、读写与校验 `release.json`），零第三方依赖。

## 命令

### pack

```text
go -C .dev-tools/release/eucli-cfd run ./cmd/pack [-repo <体系仓库根>] [-out <落点>]
```

1. 读取 `release.json` 的版本（三段正式版本，不带前导零）。
2. 在 `eucli-code-factory\` 下正式构建服务器：`go build -trimpath -ldflags "-s -w -X main.version=<版本>"`，产物写入系统临时目录。
3. 运行产物的 `version` 子命令，输出与 `release.json` 不一致时失败（防止版本注入失效）。
4. 在 `eucli-cfd-gitview\` 下用 `cargo build --release --locked` 构建只读 Git 视图子进程，产物同样写入系统临时目录。
5. 把 `eucli-cfd.exe` 与 `eucli-cfd-gitview.exe` 一起打成基础压缩包 `eucli-code-factory-<版本>-windows.zip`，默认落在 `<体系仓库根>\.dev-workspace\release\`。

- 输入：`release.json`、`eucli-code-factory\` 与 `eucli-cfd-gitview\` 源码。
- 输出：标准输出一个 JSON 对象 `{ "zipPath", "zipName", "sha256", "version" }`；构建日志写标准错误。
- 基础包只含程序本体；清单与图标由云端发布流程（`eucli-projects/fast-window-release-workflows`）商店化时写入。
- 两个程序必须在同一目录：服务器启动后按自身所在目录定位 Git 视图子进程。

### version

```text
go -C .dev-tools/release/eucli-cfd run ./cmd/version [-repo <体系仓库根>] [-bump patch|minor|major]
```

- 不带 `-bump`：输出当前版本 `{ "version" }`。
- 带 `-bump`：递增后写回 `release.json`，输出 `{ "version", "previous" }`。

两个命令不传 `-repo` 时，从当前目录向上查找 `release.json` 定位体系仓库根。

## eucli-run 与发布流程接入

仓库根目录的 `eucli-run.json` 把这两个命令注册为动作（`package`、`version-check` 等），`package` 直接调用本工具的 `pack`。在仓库根目录调用：

```text
eucli-run run eucli-code-factory package           构建并输出原始 ZIP（默认落在被忽略的 .dev-workspace/release/）
```

正式发布默认走仓库云端工作流（底层分别调用 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`）：
- 服务端应用（`eucli-cfd`）：`.github/workflows/release-app.yml`（`gh workflow run release-app.yml -f dry_run=true` / `gh workflow run release-app.yml`），自动完成商店化、离线校验、发布至本仓 Releases 并更新 `eucli-projects/fast-window-plugins-download`。
- 命令行客户端（`eucli-cf`）：`.github/workflows/release-cli.yml`（`gh workflow run release-cli.yml -f dry_run=true` / `gh workflow run release-cli.yml`），自动发布至本仓 Releases 并更新 `eucli-projects/eucli-cli-release`。
- 可选本地发布：显式要求本地执行时分别复用对应领域发布仓 CLI 并通过 `--core <release-workflows>` 指向通用内核（`node <fast-window-release-workflows>/bin/fw-release.mjs app ...` / `node <eucli-cli-release-workflows>/bin/cli-release.mjs ...`）。

## 测试

```text
go -C .dev-tools/release/eucli-cfd test ./...
```

打包测试用一个最小的替身服务器验证构建、版本核对与基础包内容，不依赖 `eucli-code-factory\` 的真实代码。
