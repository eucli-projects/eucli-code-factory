> 上级：[返回总入口](../README.md)

# eucli-cf-console（eucli-code-factory-console）

`eucli-cfd` 的 fast-window 桌面客户端：填好服务器地址与钥匙后，可视化观测并操作开发空间、分支（含实例身份与端口）、PR 看板、任务、Git 视图、体系反馈与指南。

## 结构

| 位置 | 说明 |
|---|---|
| `src/` | 界面（React + Vite） |
| `src-tauri/` | 应用壳：窗口、单实例、托盘、统一关停、数据目录、启动配置、后台小进程生命周期 |
| `../eucli-code-factory/cmd/eucli-cf-console` | 后台小进程，构建时由 `scripts/build-backend.mjs` 从工厂模块编入 |

后台小进程与本应用一起装配进 `dist-app/v5-windows[-dev]/package/`。

## 界面结构

| 位置 | 职责 |
|---|---|
| `src/api/` | 接口数据形状：`schema.gen.ts` 由 `pnpm gen:api` 生成；`types.ts` 起短名；`methods.ts` 是小进程的方法表 |
| `src/backend/` | 与小进程的连接：`directClient.ts` 管 websocket 与恢复，`BackendProvider.tsx` 管连接生命周期，`errors.ts` 归类错误 |
| `src/shell/` | 壳命令只在这里调用（`shell.ts`），`useWindowActive.ts` 判断窗口是否在前台 |
| `src/hooks/` | `usePolling.ts` 做轮询与间隔常量 `POLL`；`useGitData.ts` 做长轮询取版本号与按版本号重新取数据 |
| `src/ui/` | 通用组件：按钮、徽标、错误条、对话框、提示、表单字段、标签页、菜单等 |
| `src/app/` | 外框：路由 `route.ts`、`App.tsx`、`Sidebar.tsx`、`Topbar.tsx`、`ConnectionPill.tsx` |
| `src/pages/` | 页面：总览 `OverviewPage.tsx`、开发空间 `SpacePage.tsx`（分支 / PR / Git / 任务四个标签页，位于 `space/`）、体系反馈 `FeedbackPage.tsx`、指南 `GuidesPage.tsx`、连接设置 `ConnectionPage.tsx`；表单对话框在 `dialogs/` |
| `src/format.ts`、`src/pages/branchRules.ts` | 纯函数：时间、时长、提交号与各类标签文案的格式化；分支操作可用性的判断 |
| `src/styles/` | `tokens.css`（色彩与尺寸变量）、`base.css`（重置与外框）、`components.css`、`pages.css`、`git.css`（Git 视图） |

导入写法：相对导入写全扩展名（`./format.ts`），只导入类型时用 `import type`。

## Git 视图

开发空间的「Git」标签页（`src/pages/space/GitTab.tsx`）：左边选分支、看提交历史，右边看选中提交的改动或这个分支还没提交的改动。全部只读，没有提交、暂存、切换分支之类的操作。

- 数据全部来自服务器的 `/gitview/*` 接口。提交详情按提交号缓存；工作区与提交历史由 `useGitData.ts` 的长轮询驱动——没有变化时请求停在服务器上，有变化才重新获取，因此既不做无用的定时轮询，也不会延迟显示。
- diff 由 `@pierre/diffs` 渲染：服务器只给改动前后两份完整内容，前端自己计算并显示，未改动的行可展开。改动超过 400 行的文件默认收起，点标题行再展开。
- 二进制文件与超过 2 MiB 的文件只显示说明，不传内容、不计行数。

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
- 应用清单与动作清单：根目录 `fw-app.json`（身份与命令声明）+ `eucli-run.json`（只读检查与正式打包动作）+ 应用内 `scripts/`（装配、exe 同步、打包、版本）；`fw-app.json`（身份与命令声明）+ `fw-app.build.json`（构建规则）统一生成 `dist-app/v5-windows/` 本地 app 容器目录。
- 标准版本脚本：`apps:version:check`、`apps:bump`、`apps:bump:dry`，所有 App 版本目标一致后才允许升版。

## 常用命令

| 命令 | 作用 |
|---|---|
| `pnpm install` | 安装依赖 |
| `pnpm build:ui` | 编译后台小进程、构建前端、复制资源 |
| `pnpm build:app` | 完整生成本地 release app 容器 `dist-app/v5-windows/` |
| `pnpm build:app:dev` | 完整生成本地 dev app 容器 `dist-app/v5-windows-dev/` |
| `pnpm tauri:dev` | 开发启动应用：按启动配置对齐前端端口后再拉起 tauri |
| `pnpm test` | 运行应用内脚本测试（含 `check:api`） |
| `pnpm test:property` | 运行 `fast-check` 属性测试（固定种子 `20261212`） |
| `pnpm gen:api` | 由 `../eucli-code-factory/api/openapi.yaml` 生成界面用的接口类型 `src/api/schema.gen.ts` |
| `pnpm check:api` | 校验生成的接口类型与 `openapi.yaml` 无漂移 |

## 启动配置（多实例）

同一台机器上同时开多份控制台时，实例名、数据目录与前端开发端口都不该撞。这些值放在 `launch/`：

- `launch/launch.example.json`：模板，进 git，带 `{{instance}}` 与 `{{port.web}}` 占位。
- `launch/launch.local.json`：真正生效的那份，**被 git 忽略**，由 eucli-cfd 开分支时按适配器渲染。

读取链：`scripts/lib/launch-config.mjs` 是唯一读取入口，vite 配置取 `devServerPort`，`scripts/tauri-dev.mjs` 用它对齐 tauri 的 `devUrl`；`pnpm build:resources` 把这份文件复制到开发程序本体旁边，Rust 壳启动时只读本体旁边那一份。实例名会追加到程序标识后，单实例锁因此按实例区分。

细节见 [launch/README.md](launch/README.md)。

## 连接配置

服务器地址与 Key 存在应用数据目录的 `connection.toml`（权限 0600），由后台小进程读写。界面永远拿不到明文 Key，只显示打码值（前 4 位加 8 个 `*`）。

## 中央登记与打包

本应用以根目录 `fw-app.json`（身份与命令声明）与 `eucli-run.json`（动作清单）登记到 `eucli-run` 中央注册表：

| 命令 | 作用 |
|---|---|
| `eucli-run register eucli-code-factory-console <应用根目录>` | 把本应用登记到中央注册表 |
| `eucli-run list` | 列出全部应用的登记状态 |
| `eucli-run actions eucli-code-factory-console` | 查看应用声明的动作 |
| `eucli-run run eucli-code-factory-console version-check` | 校验五处版本文件一致 |
| `eucli-run run eucli-code-factory-console test` | 运行应用内测试 |
| `eucli-run run eucli-code-factory-console package` | 调用应用自带的 `pnpm run build:app:package` 做 Release 编译并打出原始 ZIP（输出在被忽略的 `.tmp/dist-v5-apps/`） |

正式发布默认通过仓库云端工作流 [`.github/workflows/release-console.yml`](../.github/workflows/release-console.yml)（调用 `eucli-projects/fast-window-release-workflows/.github/workflows/release-fw-app.yml@main`，`app_dir: eucli-cf-console`）完成商店化封装、离线校验、发布至本仓 Releases 并自动更新 `eucli-projects/fast-window-plugins-download`：

```bash
gh workflow run release-console.yml -f dry_run=true   # 预演（不上传、不写远端索引）
gh workflow run release-console.yml                   # 正式发布
```

如需显式在本地执行发布，可复用 `eucli-projects/fast-window-release-workflows`（`node <fast-window-release-workflows>/bin/fw-release.mjs app --core <release-workflows> ...`）；应用与子代理都不直接发布。
