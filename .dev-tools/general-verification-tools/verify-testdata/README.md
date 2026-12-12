> 上级：[返回通用验证工具索引](../README.md)

# verify-testdata：测试数据生成器端到端验证

在真实 `eucli-inst` 租约内生成并装载 [eucli-testdata](../../eucli-testdata/README.md) 数据集，验证生成器契约、CLI 数据一致性、控制台完整展示与故障样本拒收，最后核验端口关闭、本次租约释放与源码仓零污染。

## 隔离方式

- 清单：[launch/eucli-inst-testdata.toml](../../../launch/eucli-inst-testdata.toml)，申请 `api`（showcase 隔离 `eucli-cfd`）、`web`（Vite）与 `faults`（故障负向验证）三个命名端口，`[protect] git_clean = true`。
- 托管进程：清单内的 `stack` 进程运行 [harness.mjs](harness.mjs) 的 `supervise` 模式：
  1. 把构建产物复制到租约 `bin/`；
  2. 用统一入口生成 `showcase` 与 `faults` 两套数据集；
  3. 把 showcase 服务画像的端口改成租约端口（Key 保持生成值），常驻隔离 `eucli-cfd`；
  4. 用租约数据目录启动真实控制台 Go 侧车与 Vite（浏览器直连适配层）。
- 被测命令：`eucli-inst run -- ... harness.mjs verify` 启动无头浏览器，并完成全部核对；浏览器与临时验证服务由验证进程自己收尾。
- 租约结束时 Job Object 终止整个托管栈；[run.mjs](run.mjs) 在 `verifyManagedFinish` 之后把收尾事实补进租约报告。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/4 生成器契约自检 | `list` 清单稳定；`minimal` 基底合法；同种子 `stress` 两次生成一致；`--append` 批次递增且分支名不重复；`--reset` 清掉旧数据；陌生目录拒绝 `reset`；空路径、源码树、普通文件、互斥参数、未知主题与越界计数全部退出码 2 |
| 2/4 showcase CLI 一致性 | 用真实 `eucli-cf` 读回空间、分支（含端口与工作树）、三种状态的 PR、任务与反馈，逐项与 `.eucli-testdata.json` 摘要比对 |
| 3/4 控制台目检 | 总览空间卡片、分支/PR 数量、三种 PR 状态筛选、Git 脏改动与提交历史、任务、三种状态的反馈、连接设置只显示打码 Key；0 console error / 0 pageerror / 0 error 级日志 |
| 4/4 故障样本负向验证 | 损坏空间配置与损坏 PR 账本由真实 `eucli-cfd` / `eucli-cf` 明确拒收（非 0 退出）；损坏适配器在连续拒收后仍能正常开分支（健康对照）；故障样本 SHA256 逐文件复核零篡改；showcase 正常空间不受影响 |

## 证据

- `testdata-report.json`：租约内完整步骤、计数、SHA256 结果、端口关闭、本次租约释放、租约进程退净与源码工作区前后一致。
- `verify-testdata.evidence.json`：`Reporter` 的统一证据。

路径：`<eucli-inst 数据目录>/evidence/eucli-code-factory-inst-testdata/<租约>/`。

## 用法

```text
node .dev-tools/general-verification-tools/verify-testdata/run.mjs
node .dev-tools/general-verification-tools/verify-testdata/run.mjs --skip-build
```

- 退出码：`0` 全部通过；非零为失败原因。
- 单元测试（零依赖、纯函数）：

```text
node --test ".dev-tools/general-verification-tools/verify-testdata/**/*.test.mjs"
```

## 前置条件

- 本机 `eucli-inst` 服务端可达且客户端已连接。
- 已安装 `eucli-cf-console` 依赖（`pnpm --dir eucli-cf-console install`）。
- 本机安装 Edge 或 Chrome；可用 `EUCLI_CF_BROWSER` 指定浏览器。
- 首次运行会编译 Go、Rust 产物；`--skip-build` 仅复用已有产物。
