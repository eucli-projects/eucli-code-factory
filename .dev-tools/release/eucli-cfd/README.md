> 上级：[返回 .dev-tools 索引](../../README.md)

# release/eucli-cfd

`eucli-cf` 命令行客户端的构建打包工具与体系仓库版本管理工具。版本唯一来源是体系仓库根的 `release.json`。

两个命令共用 `internal/release`（定位体系仓库根、读写与校验 `release.json`），零第三方依赖。

> 注：服务器 `eucli-cfd` 与只读 Git 视图子进程 `eucli-cfd-gitview` 现随桌面端 `eucli-cf-console` 一起打包发布（见 `.github/workflows/release-console.yml`），不再通过独立的 FastWindow 服务应用渠道发布。

## 命令

### pack-cli

```text
go -C .dev-tools/release/eucli-cfd run ./cmd/pack-cli [-repo <体系仓库根>] [-out <落点>]
```

1. 读取 `release.json` 的版本（三段正式版本，不带前导零）。
2. 在 `eucli-code-factory\` 下正式构建命令行客户端：`go build -trimpath -ldflags "-s -w -X main.version=<版本>"`，产出 `eucli-cf.exe`。
3. 运行产物的 `version` 子命令，输出与 `release.json` 不一致时失败（防止版本注入失效）。
4. 输出包含 `exePath`、`exeName`、`sha256`、`version` 的 JSON 供发布流程或调用方消费。

### version

```text
go -C .dev-tools/release/eucli-cfd run ./cmd/version [-repo <体系仓库根>] [-bump patch|minor|major]
```

- 不带 `-bump`：输出当前版本 `{ "version" }`。
- 带 `-bump`：递增后写回 `release.json`，输出 `{ "version", "previous" }`。

两个命令不传 `-repo` 时，从当前目录向上查找 `release.json` 定位体系仓库根。

## eucli-run 与发布流程接入

仓库根目录的 `eucli-run.json` 把这两个命令注册为动作（`package-cli`、`version-check`、`tools-test` 等）：

```text
eucli-run run eucli-code-factory package-cli       构建并校验 eucli-cf.exe
```

正式发布默认走仓库云端工作流：
- 桌面控制台（含内置 `eucli-cfd` + `eucli-cfd-gitview`）：`.github/workflows/release-console.yml`
- 命令行客户端（`eucli-cf`）：`.github/workflows/release-cli.yml`

## 测试

```text
go -C .dev-tools/release/eucli-cfd test ./...
```
