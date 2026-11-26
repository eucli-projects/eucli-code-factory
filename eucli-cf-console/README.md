# eucli-cf-console（eucli-code-factory-console）

`eucli-cfd` 的 fast-window 桌面客户端：填好服务器地址与钥匙后，可视化观测并操作开发空间、分支、PR 看板、任务、作业、体系反馈与指南。

## 结构

| 位置 | 说明 |
|---|---|
| `src/` | 界面（React + Vite） |
| `src-tauri/` | 应用壳：窗口、单实例、托盘、统一关停、数据目录、后台小进程生命周期 |
| `../eucli-code-factory/cmd/eucli-cf-console` | 后台小进程，构建时由 `scripts/build-backend.mjs` 从工厂模块编入 |

后台小进程与本应用一起装配进 `dist-app/v5-windows[-dev]/package/`。

## 界面结构

| 位置 | 职责 |
|---|---|
| `src/api/` | 接口数据形状：`schema.gen.ts` 由 `pnpm gen:api` 生成；`types.ts` 起短名；`methods.ts` 是小进程的方法表 |
| `src/backend/` | 与小进程的连接：`directClient.ts` 管 websocket 与恢复，`BackendProvider.tsx` 管连接生命周期，`errors.ts` 归类错误 |
| `src/shell/` | 壳命令只在这里调用（`shell.ts`），`useWindowActive.ts` 判断窗口是否在前台 |
| `src/hooks/` | `usePolling.ts` 做轮询与间隔常量 `POLL` |
| `src/jobs/` | 作业跟踪：纯逻辑 `jobState.ts` 与浮层 `JobTracker.tsx` |
| `src/ui/` | 通用组件：按钮、徽标、错误条、对话框、提示、表单字段、标签页、菜单等 |
| `src/app/` | 外框：路由 `route.ts`、`App.tsx`、`Sidebar.tsx`、`Topbar.tsx`、`ConnectionPill.tsx` |
| `src/pages/` | 页面：总览 `OverviewPage.tsx`、开发空间 `SpacePage.tsx`（分支 / PR / 任务三个标签页，位于 `space/`）、作业 `JobsPage.tsx`（详情在 `jobs/`）、体系反馈 `FeedbackPage.tsx`、指南 `GuidesPage.tsx`、连接设置 `ConnectionPage.tsx`；表单对话框在 `dialogs/` |
| `src/format.ts`、`src/pages/branchRules.ts` | 纯函数：时间、时长、提交号与各类标签文案的格式化；分支操作可用性的判断 |
| `src/styles/` | `tokens.css`（色彩与尺寸变量）、`base.css`（重置与外框）、`components.css`、`pages.css` |

导入写法：相对导入写全扩展名（`./format.ts`），只导入类型时用 `import type`。

## 继承自 fast-window Go 模范应用的机制

- 独立 Tauri v2 App 壳。
- Rust 壳本地拥有 `backend_lifecycle.rs`，用 `BackendProcessState` 管理后台子进程、endpoint、运行时错误和退出清理。
- FW control：`127.0.0.1:0`、随机 token、`fw-app-control-ready`、`POST /control`。
- App 单实例：`127.0.0.1:0`、随机 token、状态文件、响应身份校验。
- 单实例状态按 Tauri desktop identifier 隔离，dev/release 不串实例。
- FW 模式和 standalone 模式分离。
- standalone 托盘：显示窗口、退出。
- unified shutdown：上报窗口边界、停止后台小进程、清理单实例状态、退出主进程。
- 自绘顶部栏，空白区域手动 `startDragging()`。
- 数据目录指针与业务数据分离；用户自选数据目录优先，未配置时使用标准默认目录。
- 后台小进程启动前检查数据目录可写。
- `backend_endpoint` 必须先确保后台小进程正在运行，再返回 endpoint。
- 外部链接守卫：应用内不产生外部导航，外链交系统浏览器打开。
- 应用协议目录与自治构建链：`.fast-window-dev-protocol/`（协议字典、工具、清单）+ 应用内 `scripts/`（装配、exe 同步、打包、版本）。
- 标准单份声明：`fw-app.json`（身份与命令声明）+ `fw-app.build.json`（构建规则），统一生成 `dist-app/v5-windows/` 本地 app 容器目录。
- 标准版本脚本：`apps:version:check`、`apps:bump`、`apps:bump:dry`，所有 App 版本目标一致后才允许升版。

## 常用命令

| 命令 | 作用 |
|---|---|
| `pnpm install` | 安装依赖 |
| `pnpm build:ui` | 编译后台小进程、构建前端、复制资源 |
| `pnpm build:app` | 完整生成本地 release app 容器 `dist-app/v5-windows/` |
| `pnpm build:app:dev` | 完整生成本地 dev app 容器 `dist-app/v5-windows-dev/` |
| `pnpm test` | 运行应用内脚本测试（含 `check:api`） |
| `pnpm gen:api` | 由 `../eucli-code-factory/api/openapi.yaml` 生成界面用的接口类型 `src/api/schema.gen.ts` |
| `pnpm check:api` | 校验生成的接口类型与 `openapi.yaml` 无漂移 |

## 连接配置

服务器地址与 Key 存在应用数据目录的 `connection.toml`（权限 0600），由后台小进程读写。界面永远拿不到明文 Key，只显示打码值（前 4 位加 8 个 `*`）。

## 中央登记与打包

中央工具在 fast-window 仓库根 `E:\eucli-project\fast-window` 执行。

| 命令 | 作用 |
|---|---|
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory-console --register E:\eucli-project\eucli-dev-system\eucli-cf-console` | 把本应用登记到中央注册表（不手改 `app-registry.json`） |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs --list` | 列出全部应用的登记状态 |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs --check-templates` | 检查各应用与模板是否一致 |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory-console version-check` | 校验五处版本文件一致 |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory-console test` | 运行应用内测试 |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory-console package` | 产出商店包到 `.fast-window-dev-protocol/dist/`（只打包，不发布） |
| `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory-console --verify` | 离线校验成品包 |

正式发布由主人执行 `package release`；应用与子代理都不调用它。
