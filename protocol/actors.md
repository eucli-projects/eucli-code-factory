> 上级：[返回协议总纲](overview.md)

# 执行者

## 一、定位

协议由三个独立协作的程序共同实现：

| 程序 | 角色 |
|---|---|
| `eucli-rdd` | 独立 HTTP 服务器。管理本机登记列表，驱动同目录的 `eucli-rdd-gitview` 提供只读 Git 视图；既可独立部署，也可随桌面客户端内置托管 |
| `eucli-rd` | 命令行客户端。面向人与脚本，负责仓库登记/列出/取消登记、状态与只读 Git 查询 |
| `eucli-repodesk`（源码目录 `eucli-repodesk-desktop`） | 桌面客户端（Tauri v2 + Go 本地桥接进程 `eucli-repodesk-backend`）。随包内置 `eucli-rdd` 与 `eucli-rdd-gitview`，启动即自动托管并直连，同时允许切换到外部/远程独立 `eucli-rdd` |

## 二、服务器 `eucli-rdd`

### 2.1 运行方式

- **独立部署模式**：通过 `eucli-rdd setup --data <目录> --listen 127.0.0.1:<端口>` 初始化配置与服务画像（`service-profile.json`），再通过 `eucli-rdd serve --data <目录>` 运行；监听本机回环地址，所有业务接口必须携带 Bearer Key 与接口版本头。需要更换 Key 时使用 `eucli-rdd reset-key`。
- **桌面端内置托管模式**：桌面端本地桥接进程在首次需要时自动对 `<应用数据目录>/server` 执行初始化，并以 `eucli-rdd serve --data <目录> --watch-stdin` 拉起随包内置的 `eucli-rdd`，默认直接按 `service-profile.json` 中的固定端口（初值 `9371`）监听，供桌面端与本机 `eucli-rd` 命令行直接共用；仅在多实例开发或隔离验证显式传入 `EUCLI_REPODESK_BUILTIN_LISTEN`（或 `launch.local.json` 的 `builtinServerPort`）时才临时覆写 `--listen`。服务器先绑定端口，再向标准输出写出一行 JSON 就绪帧（含实际监听地址与版本）；当标准输入关闭或父进程退出（Windows Job Object 兜底）时自动回收整棵进程树（含 `eucli-rdd-gitview`）。
- 服务器运行与只读元数据解析均**不依赖本机安装 `git` 命令行**。

### 2.2 数据

服务器自身数据全部存放在 `--data` 指定的数据目录中（默认跟随 `eucli-rdd` 程序所在目录下的 `data/`）：

| 文件 | 内容 |
|---|---|
| `service-profile.json` | 监听端口与 64 位十六进制访问 Key |
| `server.toml` | 服务器配置与数据格式版本号（当前为 `format = 3`） |
| `spaces.json` | 已登记的本地开发空间与 Git 仓库清单（每项含 `id`、规范化 `root` 路径与可选自定义 `iconSvg`） |
| `backups/` | 格式升级前自动留存的只读备份快照 |

RepoDesk 不向任何已登记的目标开发空间或 Git 仓库写入配置文件。

### 2.3 登记制

- `eucli-rd space register <路径>`（或桌面端「登记仓库」）：识别 `<路径>` 为 `dev-space` 或 `repo` 并写入 `spaces.json`。相同规范路径重复登记幂等返回原 ID；绝不修改磁盘目录，也不创建 `.eucli-dev-space/`。
- `eucli-rd space list`：列出全部已登记条目，附带实时探测的形态（`dev-space` / `repo`）与根目录修改时间（`modifiedAt`）。
- `PUT /v1/spaces/order`（桌面端拖拽排序）：按指定 ID 顺序重排并持久化 `spaces.json`，拒绝重复或未登记 ID，并保留并发新增的既有条目。
- `eucli-rd space icon set|get|clear`（`PUT`/`DELETE /v1/spaces/{id}/icon`）：为已登记仓库/开发空间设置、查看或清除自定义 SVG 图标（支持 `--svg` / `--file` / `--stdin`，服务端严格校验 XML 结构与安全边界并补齐标准命名空间）。
- `eucli-rd space unregister [--space <ID>]`：仅从 `spaces.json` 移除登记记录，不删除磁盘上的任何目录与文件。
- 已登记路径在磁盘上被移走或不再合法时，查询接口明确返回错误，不自动猜测或纠正。

### 2.4 目录定位

客户端可将当前工作目录发给服务器，服务器在已登记目录（含关联工作树目录）中匹配对应的登记项与当前分支目标；在已登记目录之外执行命令时，使用 `--space <ID>` 显式指定。

### 2.5 数据格式与迁移

- `server.toml` 以 `format` 字段记录格式版本；缺少该键视为版本 1。
- 启动时若检测到旧版本（`format < 3`），先将现有数据文件完整备份至 `backups/v<旧>-to-v<新>/`，再按 `1 → 2 → 3` 逐级迁移并写回版本号；每一级均可安全重跑。
- 数据格式高于程序支持版本时立即拒绝启动并提示升级 `eucli-rdd`。

| 版本 | 迁移内容 |
|---|---|
| 1 → 2 | 清理早期 `server.toml` 中的 `max-builds`、`round-delay` 字段 |
| 2 → 3 | `server.toml` 移除已废弃的 `[ports]` 段并写入 `format = 3`；标准化 `spaces.json` 仅保留每项的 `{id, root}`（保留所有既有登记项）；清理过时的 `ports.json` 与 `feedback.json` |

## 三、客户端 `eucli-rd`

- 本地配置（默认落在用户配置目录 `eucli-repodesk/client.toml`）：
  - `eucli-rd client set server <地址>` / `eucli-rd client set key <Key>` / `eucli-rd client show`（Key 打码）
- 连接与登记：
  - `eucli-rd ping`
  - `eucli-rd space list` / `eucli-rd space register <路径>` / `eucli-rd space unregister [--space <ID>]`
  - `eucli-rd space icon set [--space <ID>] (--svg <SVG> | --file <文件> | --stdin)` / `get` / `clear`
  - `eucli-rd status [--space <ID>]`
- 只读 Git 查询：
  - `eucli-rd git targets [--space <ID>]`
  - `eucli-rd git log [--target <分支>] [--skip N] [--limit N] [--space <ID>]`
  - `eucli-rd git commit <提交号> [--space <ID>]`
  - `eucli-rd git status [--target <分支>] [--space <ID>]`
  - `eucli-rd git file --side commit|staged|unstaged --path <相对路径> [--old-path <来源路径>] [--target <分支>] [--commit <提交号>] [--space <ID>]`
- 全部命令输出 JSON。退出码：`0` 成功；`1` 失败。

## 四、桌面客户端 `eucli-repodesk`

- 代码与 `eucli-rdd` 保持解耦：桌面端本地 Go 桥接进程只通过标准 HTTP + OpenAPI 契约与 `eucli-rdd` 通信，不直接引用服务端内部业务包。
- 商店更新与目录边界：沿用原 FastWindow 商店稳定应用 ID（`eucli-code-factory-console`）原地发布 `eucli-repodesk` 新版本，商店更新仅替换 `package/`，完整保留应用自身 `data/`；应用严格只读写自身数据目录，绝不跨目录探测或访问其他应用目录。
- 连接模式支持两种形态并持久化在应用数据目录的 `connection.toml` 中：
  - `mode = "builtin"`（无配置文件且同目录存在随包 `eucli-rdd` 时的默认模式）：自动启动并直连随包内置服务器，无需手工填写地址与 Key。
  - `mode = "external"`（兼容旧版不含 `mode` 但有 `server`+`key` 的 `connection.toml`）：连接用户指定的外部/远程独立 `eucli-rdd` 服务；切到外部模式时自动停止内置服务器。
- 界面永远只收到打码后的 Key（前 4 位加 8 个 `*`），绝不向前端暴露明文 Key。

## 五、接口约定

- `eucli-repodesk/api/openapi.yaml` 是唯一接口契约（当前 `APIVersion = "5"`）。
- 每个请求通过 `X-Eucli-Api-Version` 携带接口版本，不一致时服务端直接拒绝。
