> 上级：[返回通用验证工具索引](../README.md)

# verify-console-property：控制台固定种子状态机探索

复用 `verify-console-light` 的隔离控制台栈，在 `eucli-inst` 租约内用无头 Chromium/Edge 经原生 CDP 执行固定种子的确定性随机状态机交互，持续校验页面健康、零明文 Key 泄露与零前端错误。

## 状态机与覆盖

动作池覆盖 13 项状态目标：

| 区域 | 交互 |
| --- | --- |
| 总览 | 进入总览页、开合「登记仓库」弹窗、点卡片进入详情 |
| 仓库详情 | 切换「分支与工作树」与「Git 视图」两个页签 |
| Git 视图 | 切换分支目标、切换「未提交改动」/「提交历史」、展开提交、查看文件 diff |
| 连接设置 | 进入连接设置页并确认打码 Key 展示 |

每一步均断言 `.cc-shell` 存在、`.cc-content` 非空、页面文本与输入框不含隔离 `eucli-cfd` 明文 Key，且全程 0 console error / 0 pageerror / 0 error 级日志。

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-property/run.mjs [--seed 20261212] [--steps 25] [--skip-build]
```
