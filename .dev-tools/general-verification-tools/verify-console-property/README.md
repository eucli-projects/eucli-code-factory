> 上级：[返回通用验证工具索引](../README.md)

# verify-console-property：控制台固定种子状态机探索

复用 `verify-console-light` 的隔离控制台栈，在 `eucli-inst` 租约内用无头 Chromium/Edge 经原生 CDP 执行固定种子的确定性随机状态机交互，持续校验页面健康、零明文 Key 泄露与零前端错误。

## 隔离方式

- 清单：[launch/eucli-inst-console.toml](../../../launch/eucli-inst-console.toml)，与轻量直连档完全相同：租约申请 `api`（隔离 `eucli-cfd`）与 `web`（Vite）两个命名端口，`[protect] git_clean = true`。
- 托管进程：清单内的 `stack` 进程复用 [verify-console-light/harness.mjs](../verify-console-light/harness.mjs) 的 `supervise` 模式，铺好隔离 `eucli-cfd`、真实 Go 侧车、演示空间/分支/PR/反馈与 Vite。
- 被测命令：`eucli-inst run -- ... verify-console-property/harness.mjs verify --seed <n> --steps <n>`；浏览器进程由验证进程自己收尾。
- 租约结束时 Job Object 终止整个托管栈；外层仍核验端口关闭、本次租约释放、租约进程退净与源码工作区零污染。同机其他会话的并发租约不属于本次验证，只提示不触碰。

## 状态机与覆盖

每一步都先用 [mulberry32](harness.mjs) 按固定种子产生一个 `[0, 1)` 随机数，再从当前页面可执行的动作里确定性选择：

1. 有未覆盖动作时优先覆盖；
2. 目标在别的页面时确定性导航过去；
3. 覆盖齐了之后在所有可执行动作里纯随机游走。

动作池覆盖：

| 区域 | 交互 |
| --- | --- |
| 总览 | 开发空间卡片进入详情 |
| 开发空间 | 分支 / PR / Git / 任务四个标签页 |
| 分支 | 开合「开分支」弹窗 |
| PR | 状态筛选（全部）与描述展开/收起 |
| Git | 切换目标分支、未提交改动 / 提交历史、展开提交、查看文件改动 |
| 体系反馈 | 状态筛选、类型筛选、开合处理弹窗 |
| 指南 | 切换指南条目并确认正文有实际内容 |
| 连接设置 | 确认打码 Key 展示 |

每一步都会断言：

- 主容器 `.cc-shell` 存在且 `.cc-content` 非空白；
- 页面文本与全部输入框都不含隔离 `eucli-cfd` 的明文 Key；
- 全程 0 console error、0 uncaught pageerror、0 error 级日志；
- 30 步结束后 23 项覆盖目标全部命中。

## 用法

```text
node .dev-tools/general-verification-tools/verify-console-property/run.mjs
node .dev-tools/general-verification-tools/verify-console-property/run.mjs --seed 20261212 --steps 30
node .dev-tools/general-verification-tools/verify-console-property/run.mjs --skip-build
```

- 退出码：`0` 全部通过；非零为失败原因。
- 证据：`<eucli-inst 证据目录>/<租约>/console-property-report.json`，包含种子、步数、耗时、覆盖清单、动作轨迹与错误统计。
- 报告只记录开发空间 ID、分支与 PR 编号，不记录服务器 Key。

## 前置条件

- 本机 `eucli-inst` 服务端可达且客户端已连接。
- 已安装 `eucli-cf-console` 依赖（`pnpm --dir eucli-cf-console install`）。
- 本机安装 Edge 或 Chrome；可用 `EUCLI_CF_BROWSER` 指定浏览器可执行文件。
- 首次运行会编译 Go、Rust 产物；`--skip-build` 仅复用已有产物。
