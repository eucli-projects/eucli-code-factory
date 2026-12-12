> 上级：[返回总入口](../README.md)

# .dev-tools：开发工具与验证原子

本目录收纳仓库自身的开发工具，不参与 `eucli-cfd`、`eucli-cf` 与 `eucli-cf-console` 后台的运行时：开分支时生效的适配器清单、发版打包工具、统一测试数据生成器，以及跨组件的静态与实机验证工具。

## 内容

| 路径 | 用途 |
| --- | --- |
| [adapter.toml](adapter.toml) | 适配器契约 4 清单：开分支时改写哪些文件，注入哪些分支、实例与端口变量 |
| [eucli-testdata/README.md](eucli-testdata/README.md) | 统一测试数据生成器：基底服务数据 + 固定 Git 场景 + 真实服务端状态 + 批量随机 + 故障样本，支持 `list`/`generate`/`--append`/`--reset` |
| [release/eucli-cfd/README.md](release/eucli-cfd/README.md) | `eucli-cfd` 与 `eucli-cfd-gitview` 的正式构建、基础包打包与版本号管理 |
| [general-verification-tools/README.md](general-verification-tools/README.md) | 通用验证工具：静态检查、密钥扫描、属性/模糊测试聚合、`eucli-inst` 租约内的服务端/CLI/GitView、两档控制台与测试数据端到端验证，以及根 `eucli-run.json` 的薄串行动作编排 |

## 与 eucli-run.json 的关系

根目录 `eucli-run.json` 把这里的工具注册为原子动作：静态与测试面有 `atom-static-lint`、`atom-secret-scan`、`atom-api-drift`、各 `atom-test-*`、`atom-test-property` 与 `atom-test-testdata`；实机面有 `atom-inst-server`、`atom-console-light`、`atom-console-property`、`atom-inst-testdata`、`atom-console-desktop-silent`；测试数据面另有 `testdata-list`。`verify-static`、`verify-unit`、`verify-console-fast`、`verify-fast`、`verify-e2e` 与 `verify-all` 是基于这些原子的薄串行封装；其中 `verify-unit` 已包含 `atom-test-property` 与 `atom-test-testdata`。

日常在仓库根目录执行：

```text
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-fast
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-static verify-unit
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-console-fast
node .dev-tools/general-verification-tools/run-eucli-actions.mjs verify-all
```

实机原子需要本机 `eucli-inst` 服务端可达；它们只在租约内申请随机端口与隔离目录，绝不触碰宿主机常驻 `eucli-cfd`。动作编排器的行为与退出码约定见 [general-verification-tools/README.md](general-verification-tools/README.md)。
