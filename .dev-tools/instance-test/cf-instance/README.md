# cf-instance（实例启停与正式回归测试）

本工具实现 `eucli-code-factory` 仓库适配器契约（`contract = 3`）中的 `start`、`health`、`stop` 与 `test` 命令。

## 调用方式

由 `eucli-cfd` 按 `.dev-tools/adapter.toml` 以工作树根目录为工作目录自动调用：

```text
node .dev-tools/instance-test/cf-instance/start.mjs
node .dev-tools/instance-test/cf-instance/health.mjs
node .dev-tools/instance-test/cf-instance/stop.mjs
node .dev-tools/instance-test/cf-instance/run.mjs
```

## 输入（环境变量）

- `EUCLI_CF_WORKTREE`：当前工作树根
- `EUCLI_CF_BUILD_DIR`：正式构建产物目录
- `EUCLI_CF_DATA_ROOT`：实例数据目录（隔离的 `eucli-cfd` 数据目录落于其 `cfd-data/`）
- `EUCLI_CF_TOOLS_DIR`：工具输出目录
- `EUCLI_CF_DEPS_STORE`：共享区依赖仓库根
- `EUCLI_CF_PORT_BASE`：实例监听端口

## 职责与输出

- `start.mjs`：初始化（若未初始化）并以后台独立进程启动 `EUCLI_CF_BUILD_DIR` 中的 `eucli-cfd`，监听 `127.0.0.1:$EUCLI_CF_PORT_BASE`，将 PID 记录在 `$EUCLI_CF_DATA_ROOT/eucli-cfd.pid`。
- `health.mjs`：读取 `$EUCLI_CF_DATA_ROOT/cfd-data/service-profile.json`，使用正式构建出的 `eucli-cf` 执行 `ping` 检查实例就绪状态。
- `stop.mjs`：结束后台 `eucli-cfd` 进程并等待端口释放，重复调用幂等返回 `ok`。
- `run.mjs`：校验正式构建产物及运行中隔离实例连通性，并依次执行 Go `vet`、Go 全量测试（含端到端）、发布工具测试与控制台前端测试。
- 标准输出仅输出一个契约 JSON 对象；全部日志写至标准错误。
