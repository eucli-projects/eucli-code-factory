> 上级：[返回通用验证工具索引](../README.md)

# verify-inst-server：服务端 + CLI + GitView 实机原子

在真实的 `eucli-inst` 租约内启动隔离 `eucli-cfd`（同一目录配 `eucli-cfd-gitview`），走完鉴权、CLI 工作流、PR/任务/反馈/指南与只读 Git 视图，最后核验进程树、端口与工作区全部归零。宿主机常驻的 `eucli-cfd`（默认 `127.0.0.1:9371`）与用户默认配置目录全程不被访问。

## 隔离方式

- 清单：[launch/eucli-inst-server.toml](../../../launch/eucli-inst-server.toml)，申请命名端口 `api`，`[protect] git_clean = true`。
- 托管进程：清单内的 `stack` 进程运行 [server-harness.mjs](server-harness.mjs) 的 `supervise` 模式，负责把构建产物复制到租约 `bin/`、执行 `eucli-cfd setup`、常驻 `eucli-cfd serve`，就绪后打印 `STACK_READY`。
- 被测命令：`eucli-inst run -- ... server-harness.mjs verify`，只读取租约注入的端口、目录与服务画像。
- 收尾：验证进程先结束 `eucli-cfd` 进程树并核验端口关闭；租约结束时 `eucli-inst` 的 Job Object 再兜底终止整个托管栈。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/6 冷启动画像与鉴权门禁 | 服务画像落盘端口与 Key；缺 Key / 错 Key `/v1/spaces` 返回 401 且不泄露明文；错误接口版本返回 400；重复 `setup` 被拒绝且不改写画像 |
| 2/6 测试数据、开发空间与任务 | `eucli-cf-testdata build -scenario adapter` 造隔离上游仓库；`ping`、`init`、`status`、`task new/list` |
| 3/6 分支、端口刷新与适配器改写 | `branch new` 的实例身份、工作树、端口与契约 4 渲染；占住端口后 `ports refresh` 换端口并重写文件 |
| 4/6 PR、反馈与指南闭环 | `pr create/update --sync/merge`、`feedback add/list/resolve`、`guide usage`（JSON 与原始 Markdown） |
| 5/6 GitView 实机与越权拒绝 | `targets`、`log`、`status`、提交详情、文件两侧内容；越界路径与未登记目标被拒绝；错误 Key 401；GitView 子进程来自租约副本 |
| 6/6 退役、归档与进程树收尾 | `branch retire` 释放端口并删工作树；`task archive`；`eucli-cfd` 与 `eucli-cfd-gitview` 退净、端口关闭、租约 bin 无残留进程 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-inst-server/run.mjs
node .dev-tools/general-verification-tools/verify-inst-server/run.mjs --skip-build
```

- `--skip-build` 跳过按需构建，直接使用已有产物；缺失时立即报错。
- 退出码：`0` 全部通过；非零为失败原因。
- 证据：`<eucli-inst 数据目录>/evidence/eucli-code-factory-inst-server/<租约>/verify-inst-server.evidence.json`。

## 前置条件

- 本机 `eucli-inst` 服务端可达（默认 `127.0.0.1:9375`），且客户端已完成连接配置。
- Go、Cargo、git 与 Node 可用；首次运行会编译四个 Go 程序与 Rust GitView 子进程。
- Windows 深工作树下 Cargo 目标目录按仓库根哈希重定向到系统临时目录，避免 `LNK1104`。
- 本机全局 `core.autocrlf=true` 时，验证会在开发空间仓库内关闭换行转换，避免测试数据把整棵工作树误判为已修改；不改动任何全局 Git 配置。
