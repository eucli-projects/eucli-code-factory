> 上级：[返回通用验证工具索引](../README.md)

# lib：Node 实机验证原子共享支撑库

本目录沉淀 `general-verification-tools` 下各应用级验证原子共用的零依赖 Node ESM 基础模块，供同级实机与验收原子统一复用，避免重复实现进程托管、CDP 操控与工作区零污染校验。

## 模块清单一览

| 模块 | 职责 |
| --- | --- |
| `atom.mjs` | `eucli-inst run` 托管调用、端口关闭核验、租约释放与源码工作区零污染收尾 |
| `binaries.mjs` | 按需构建并定位全部 Go/Rust 产物与桌面装配包，提供 Tauri schema 快照与恢复 |
| `cdp.mjs` | 原生 CDP：无头 Chromium/Edge 启停、页面附着、控制台/异常日志采集与 DOM 助手 |
| `cf-client.mjs` | 真实 `eucli-cf` CLI 薄封装与带鉴权头/版本头的 HTTP 调用器 |
| `cfd-stack.mjs` | 隔离 `eucli-cfd` 栈共用启动：复制二进制、setup、常驻 serve 与 `/v1/ping` 探活 |
| `console-stack.mjs` | 控制台轻量直连栈共用启动：连接配置、真实 Go 侧车与 Vite 浏览器直连适配层 |
| `process-probe.mjs` | 端口开关探测、进程树枚举与终止、Win32 顶层可见窗口枚举 |
| `runtime.mjs` | 仓库根断言、`git status` 快照、环境变量清洗、子进程执行、租约状态核验与证据落盘 |
