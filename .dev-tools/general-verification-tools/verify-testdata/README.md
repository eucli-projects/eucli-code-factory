> 上级：[返回通用验证工具索引](../README.md)

# verify-testdata：测试数据生成器端到端验证

在真实 `eucli-inst` 租约内生成并装载 [eucli-testdata](../../eucli-testdata/README.md) 数据集，验证生成器契约、双形态登记的 CLI 数据一致性、控制台展示与故障样本拒收，最后核验端口关闭、本次租约释放与源码仓零污染。

## 验证内容

| 步骤 | 覆盖 |
| --- | --- |
| 1/4 生成器契约自检 | `list` 清单稳定；`minimal` 基底合法；同种子 `stress` 两次生成一致；`--append` 批次递增且分支名不重复；`--reset` 清掉旧数据；陌生目录与非法参数/路径全部退出码 2 |
| 2/4 showcase CLI 一致性 | 用真实 `eucli-rd` 读回零配置 `dev-space` 与普通 Git 仓库，核对全部已检出工作树与未检出本地分支 |
| 3/4 控制台目检 | 总览双形态卡片、文件与 Git 双页签、分支自绘下拉与 Git 脏改动 diff/提交历史、连接设置只显示打码 Key；0 console error / 0 pageerror / 0 error 级日志 |
| 4/4 故障样本负向验证 | 丢失 `.git` 目录与损坏 `.git/HEAD` 的样本由真实 `eucli-rdd` / `eucli-rd` 明确拒收；健康对照开发空间不受影响；故障样本 SHA256 逐文件复核零篡改 |

## 用法

```text
node .dev-tools/general-verification-tools/verify-testdata/run.mjs [--skip-build]
node --test ".dev-tools/general-verification-tools/verify-testdata/**/*.test.mjs"
```
