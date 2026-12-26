> 上级：[返回通用验证工具索引](../README.md)

# verify-inst-server：服务端 + CLI + GitView 实机原子

在真实的 `eucli-inst` 租约内启动隔离 `eucli-cfd`（同一目录配 `eucli-cfd-gitview`），走完鉴权、双形态零配置登记（`dev-space` 与普通本地 Git 仓库）、只读 CLI 与 GitView 查询、越权拒绝、取消登记与进程树收尾。

## 隔离方式

- 清单：[launch/eucli-inst-server.toml](../../../launch/eucli-inst-server.toml)，申请命名端口 `api`，`[protect] git_clean = true`。
- 托管进程：[server-harness.mjs](server-harness.mjs) 的 `supervise` 模式复制产物到租约 `bin/`、执行 `eucli-cfd setup`、常驻 `eucli-cfd serve`。
- 被测命令：`eucli-inst run -- ... server-harness.mjs verify`。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/5 冷启动画像与鉴权门禁 | 服务画像落盘端口与 Key；缺 Key / 错 Key 返回 401 且不泄露明文；错接口版本返回 400；重复 `setup` 被拒绝 |
| 2/5 双形态登记 | 登记零配置 `dev-space`（确认不创建 `.eucli-dev-space`）与普通 Git 仓库；重复登记幂等；`space list`、`status`、`ping`（API v5） |
| 3/5 只读 CLI Git 查询 | `git targets`、`git log`、`git commit`、`git file`（覆盖已检出工作树与未检出本地分支） |
| 4/5 GitView HTTP 与越权拒绝 | 脏工作区 `status` 与文件 diff；未检出分支查 `status` 拒绝；越界路径、未登记目标与错误 Key 拒绝；确认 `eucli-cfd-gitview` 来自租约副本 |
| 5/5 取消登记与进程树收尾 | `space unregister` 不删磁盘目录；结束进程树后端口关闭、租约 `bin/` 无残留进程 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-inst-server/run.mjs [--skip-build]
```
