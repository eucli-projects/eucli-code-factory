> 上级：[返回通用验证工具索引](../README.md)

# verify-console-light：控制台轻量界面直连档

在 `eucli-inst` 租约内同时拉起隔离 `eucli-rdd`、真实 `eucli-repodesk-desktop` Go 侧车与 Vite（受控浏览器直连适配层），用无头 Chromium/Edge 经原生 CDP 走完总览（多形态卡片与排序）、文件树/层级浏览与在线编辑、只读 Git 视图（中栏顶部控制区与自绘下拉）、全局/单仓偏好与连接设置。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/6 无头浏览器与总览页 | 控制台外壳挂载；总览页展示多形态登记卡片、列表视图与拖拽重排 |
| 2/6 空间详情与侧边栏 | 空间详情侧边栏仅含「文件」与「Git」两项，默认停在文件页签，全区零原生 `<select>` |
| 3/6 文件浏览与在线编辑 | 分组自绘视图下拉、目录树与层级下钻浏览、Ctrl+S 保存与外部修改冲突二选一、未检出分支只读快照 |
| 4/6 只读 Git 视图 | 子仓库/分支自绘下拉与改动/历史切换固定在中栏顶部；工作区未提交改动实时 diff、提交历史与未检出分支 |
| 5/6 偏好设置与自动折行 | 全局默认浏览偏好、单仓库独立记忆、打开本机文件夹与三种 Diff 布局 + 软折行切换 |
| 6/6 连接设置与最终诊断 | 仅展示打码 Key、不出现明文；侧车/Vite/GitView 进程来自租约；0 console error / 0 pageerror / 0 error 级日志 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-light/run.mjs [--skip-build]
```
