> 上级：[返回通用验证工具索引](../README.md)

# verify-console-light：控制台轻量界面直连档

在 `eucli-inst` 租约内同时拉起隔离 `eucli-rdd`、真实 `eucli-repodesk-desktop` Go 侧车与 Vite（受控浏览器直连适配层），用无头 Chromium/Edge 经原生 CDP 走完总览（双形态卡片）、分支与工作树表、只读 Git 视图与连接设置。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/4 无头浏览器与总览页 | 控制台外壳挂载；总览页展示「开发空间」与「Git 仓库」两张登记卡片 |
| 2/4 空间详情与分支表 | 空间详情仅含「分支与工作树」与「Git 视图」两个页签；列表同时展示已检出工作树与「仅分支」条目 |
| 3/4 只读 Git 视图 | 已检出工作树的未提交改动与 diff、提交历史展开与文件详情；切到未检出本地分支自动展示提交历史 |
| 4/4 连接设置与最终诊断 | 仅展示打码 Key、不出现明文；侧车/Vite/GitView 进程来自租约；0 console error / 0 pageerror / 0 error 级日志 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-light/run.mjs [--skip-build]
```
