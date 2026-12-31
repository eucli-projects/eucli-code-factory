> 归属：[开发工具总索引](../../README.md)

# `verify-build-cache`：云端构建缓存配置与同仓互通门禁

静态核查本仓云端 CI 与双发布工作流的缓存与编译提速红线（已定型摘牌，纳入 `verify-static-readonly`）：
- `CACHE-01`：`ci.yml`、`release-desktop.yml`、`release-cli.yml` 的 `actions/setup-go` 必须使用向上兼容范围（`go-version: '^1.x'`）命中云端预装 Go 工具链；
- `CACHE-02`：CI 集成作业与桌面发版工作流共享 `shared-key: rust-gitview-release` 复用 `eucli-rdd-gitview` release 编译缓存，桌面壳独立使用 `shared-key: rust-tauri-release` 避免与日常 `clippy` debug 缓存键撞车；
- `CACHE-03`：桌面壳 `src-tauri/Cargo.toml` 须声明 `[profile.release.build-override]` 优化档位，避免编译期内嵌前端资源 Brotli 压缩退化为未优化单核慢速执行；
- `CACHE-04`：`build-backend.mjs`、`lib/binaries.mjs`、`verify-app-lint/run.mjs` 与 `e2e_test.go` 在短路径（云端 CI）下须直接复用 crate 原生 `target/` 目录，仅在 Windows 超长深工作树路径时分流短临时目录防 `LNK1104`。
