> 上级：[返回总入口](../../README.md)

# eucli-repodesk 架构

## 一、定位

本文说明 `eucli-repodesk` 的代码如何组织。规则本身由体系仓库的 `protocol/` 规定，本文只说明代码结构；两者不一致时，以协议为准。

产出三个程序：

| 程序 | 入口 | 命令与角色 |
|---|---|---|
| `eucli-rdd`（独立 HTTP 服务器） | `cmd/eucli-rdd` | `setup`、`serve`（支持 `--listen` 回环覆盖与 `--watch-stdin` 父进程退出感知）、`reset-key`、`version` |
| `eucli-rd`（命令行客户端） | `cmd/eucli-rd` | `client`、`ping`、`space`、`status`、`git`、`version`，详见 `eucli-rd help` |
| `eucli-repodesk-backend`（桌面端本地桥接进程） | `cmd/eucli-repodesk-backend` | 无子命令；由桌面壳启动，读 `FW_APP_SESSION_TOKEN`、`FW_APP_DATA_DIR`，负责托管内置 `eucli-rdd` 或转发到外部 `eucli-rdd` |

## 二、分层

| 层 | 位置 | 职责 | 可以依赖 |
|---|---|---|---|
| 领域层 | `internal/<模块>/domain` | 业务概念与纯计算规则，不做任何 I/O | 其他模块的领域层 |
| 应用层 | `internal/<模块>/app` | 用例编排；定义用例所需外部能力的接口 | 领域层、其他模块的应用层 |
| 基础设施层 | `internal/infra/<包>` | 与外部技术交互，实现应用层定义的接口 | 应用层、领域层 |

规则（由 `eucli-repodesk/.golangci.yml` 的 `depguard` 规则自动守卫）：

1. **接口由使用方定义**：应用层按需定义接口，基础设施层实现；不建公共接口包或 `util`/`common` 包。
2. **领域层纯净（`domain-purity`）**：不引用 `internal/infra/*`，不执行进程/网络/文件 I/O。
3. **`gitview` 隔离（`gitview-isolation`）**：`internal/gitview` 不直接依赖 `internal/space`。
4. **`fileview` 隔离（`fileview-isolation`）**：`internal/fileview` 不直接依赖 `internal/space` 或 `internal/gitview`。
5. **桌面桥接与服务端解耦（`console-decoupled`）**：`internal/console` 禁止 import `internal/space`、`internal/gitview`、`internal/fileview`、`internal/infra/httpapi`，只通过 `internal/infra/rddclient` 与独立 `eucli-rdd` 通信。
6. **只在 `cmd/` 中组装**，包之间不得循环依赖。

## 三、目录

```text
eucli-repodesk/
├── go.mod
├── docs/                       代码设计文档
├── api/
│   ├── openapi.yaml            OpenAPI 3.0 接口唯一定义（版本 5）
│   └── oapi-codegen.yaml       Go 代码生成配置
├── cmd/
│   ├── eucli-rdd/              独立服务器入口（main.go、init.go）
│   ├── eucli-rd/               命令行客户端入口
│   └── eucli-repodesk-backend/ 桌面端本地桥接进程入口
└── internal/
    ├── api/                    由 openapi.yaml 生成的 Go 契约代码
    ├── space/                  双形态仓库/开发空间登记与只读目标推导（domain、app）
    ├── gitview/                只读 Git 视图用例与变更监听（domain、app）
    ├── fileview/               只读目录树与文件内容预览用例（domain、app）
    ├── infra/                  基础设施层（git、gitsidecar、fsview、proclife、httpapi、store、rddclient、fswatch、serviceprofile、datadir、tomlfile）
    ├── cli/                    命令行客户端
    ├── console/                桌面端桥接（内置 eucli-rdd 托管、外部模式切换、本机 websocket）
    ├── testdata/               独立测试数据集构造器（仅用于开发与验证）
    └── e2e/                    端到端测试
```

只读 Git 视图引擎在体系仓库根的 `eucli-rdd-gitview/`（独立 Rust crate），与 `eucli-rdd.exe` 同目录部署；桌面端壳与前端在 `eucli-repodesk-desktop/`，构建打包时将 `eucli-repodesk-backend` 桥接进程、`eucli-rdd` 与 `eucli-rdd-gitview` 一并随包内置。

## 四、业务模块

| 模块 | 领域层 | 应用层 | 对应协议 |
|---|---|---|---|
| `space` | 登记形态（`dev-space` / `repo`）、稳定 ID、目标模型（`BranchTarget`）、确定性 `BuildTargets`（主工作树优先、关联工作树与未检出本地分支有序归并、分离头指针去重、缺失工作树问题收集） | 登记（零 `.eucli-dev-space`、同路径幂等）、取消登记（不删磁盘）、列表（附最佳努力形态探测）、打开、状态、目标列表与按目录解析 | 开发空间、执行者 |
| `gitview` | 只读目标（含 `CheckedOut`、`Detached`、可选 `Worktree`）、提交、文件改动与两侧内容、路径与分页校验 | `Targets`、`Log`、`Commit`（带提交不可变缓存）、`Status`（仅已检出工作树）、`File`/`Files`（提交侧全目标可用，工作区侧仅已检出工作树）、`Changes`（监听 `.git` 并区分工作树/纯分支指纹） | Git 操作 |
| `fileview` | 视图范围（`space`/`target`）、数据源（`disk`/`git`）、条目与预览类型、严格相对路径校验、默认忽略目录规则与确定性排序折叠 | `ListTree`、`ReadFile`（按 `scope` 与 `checkedOut` 自动路由至磁盘实时读取或未检出分支 Git 快照，统一执行忽略折叠与越界拒收） | Git 操作、总纲 |

## 五、基础设施层

| 包 | 职责 |
|---|---|
| `proclife` | 跨平台子进程生命周期绑定（Windows 使用 `CREATE_NO_WINDOW \| CREATE_SUSPENDED` + `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 无竞态挂入作业对象后恢复线程），供 `gitsidecar` 与桌面内置 `eucli-rdd` 托管共用 |
| `git` | 纯 Go 只读 `.git` 元数据读取器（不调用外部 `git` CLI）：`InspectLayout`（识别 `dev-space` 与 `repo`）、`Head`、`InspectWorktrees`、`LocalBranches`（松散引用 + `packed-refs`） |
| `gitsidecar` | 管理常驻 Rust 子进程 `eucli-rdd-gitview`（stdin/stdout 逐行 JSON-RPC，并发请求、异常自动重启、随宿主退出自动回收），同时为 `gitview` 与 `fileview` 提供只读 Git 视图/快照读取器 |
| `fsview` | 严格只读磁盘目录列举与文件读取器：逐段防符号链接逃逸、`Lstat` 拦截 >2 MiB 文件、二进制探测与 UTF-8 安全解码 |
| `fswatch` | 递归监听公共 `.git` 目录变化（Windows 上基于 `ReadDirectoryChangesW` 重叠 I/O） |
| `store` | 读写 `server.toml`（当前 `format = 3`）与 `spaces.json`；启动时自动将 v1/v2 数据备份到 `backups/` 并逐级迁移至 v3（保留全部已登记项，剥离旧端口/反馈等过时字段与文件） |
| `serviceprofile` | 读写服务器数据目录根下的 `service-profile.json`（端口与 Key 唯一事实源） |
| `datadir` | 解析默认服务器数据目录（跟随可执行文件所在目录的 `data/`） |
| `httpapi` | 实现 OpenAPI v5 `StrictServerInterface`，校验 Bearer Key 与 `X-Eucli-Api-Version`，仅允许回环监听地址 |
| `rddclient` | `eucli-rd` 与 `eucli-repodesk-desktop` 共用的类型化 HTTP 客户端 |
| `tomlfile` | 严格 TOML 解析与宽松单字段读取（用于旧格式迁移判定） |

## 六、接口约定（OpenAPI v5）

- 唯一契约：`api/openapi.yaml`；Go 代码由 `go generate ./internal/api` 生成，前端类型由 `pnpm --dir eucli-repodesk-desktop gen:api` 生成。
- 当前 `APIVersion = "5"`（定义于 `internal/api/api.go`）。

| 方法与路径 | 用途 |
|---|---|
| `GET /v1/ping` | 检查连接、Key 与接口版本（返回 `{ version, apiVersion }`） |
| `GET /v1/spaces`、`POST /v1/spaces/register`、`PUT /v1/spaces/order`、`PUT`/`DELETE /v1/spaces/{id}/icon`、`DELETE /v1/spaces/{id}` | 列出（含根目录修改时间与图标）、登记、自定义重排、自定义 SVG 图标管理、取消登记仓库/开发空间 |
| `POST /v1/spaces/resolve` | 按当前本地路径定位登记项与目标分支 |
| `GET /v1/spaces/{id}/status` | 查询形态、主分支、全部目标（工作树与本地分支）与问题列表 |
| `GET /v1/spaces/{id}/gitview/targets`、`.../log`、`.../commits/{commit}`、`.../status`、`.../file`、`.../changes`、`POST .../files` | 只读 Git 视图 |
| `GET /v1/spaces/{id}/files/tree`、`GET /v1/spaces/{id}/files/content` | 只读目录树列举与文件内容预览（覆盖空间根目录、已检出工作树磁盘实时与未检出本地分支 Git 快照） |

## 七、测试

| 层 | 测试方式 |
|---|---|
| 领域层 | 单元测试 + 固定种子 `TestProperty*` + `FuzzSpaceID` / `FuzzGitViewCommit` / `FuzzFileViewPath` |
| 应用层 | 基于接口替身的快速单元测试 |
| 基础设施层 | 真实文件系统与 `.git` 集成测试、v1/v2 → v3 迁移与备份测试、`proclife` 进程树清理测试 |
| 客户端与桥接层 | CLI 解析/格式化单测 + `FuzzCLIParse`/`FuzzMaskKey`；内置 `eucli-rdd` 启动/切换/回退与旧版 `connection.toml` 兼容测试 |
| 端到端（`internal/e2e`） | 编译全部真实 Go 与 Rust 产物，覆盖：双形态零配置登记与取消登记、旧版服务端数据迁移、完整只读 GitView（含未检出分支与越界拒绝）、桌面桥接内置自启与外部切换 |
