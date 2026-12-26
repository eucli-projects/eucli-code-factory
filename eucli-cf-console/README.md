> 上级：[返回总入口](../README.md)

# eucli-cf-console（eucli-code-factory-console）

`eucli-code-factory` 的 `fast-window` 桌面客户端：专注于**多分支开发空间与本地 Git 仓库登记，以及全分支只读 Git 视图**。

开箱即用：桌面安装包随包内置独立的 `eucli-cfd` 服务端与 `eucli-cfd-gitview` 只读引擎，启动即自动托管并直连，无需手工配置地址与 Key；同时保留「连接设置」页，随时可切换到外部或远程独立部署的 `eucli-cfd` 服务器。

## 结构

| 位置 | 说明 |
|---|---|
| `src/` | 界面（React + Vite） |
| `src-tauri/` | Tauri v2 应用壳：窗口、单实例、托盘、统一关停、数据目录、启动配置、后台小进程生命周期 |
| `../eucli-code-factory/cmd/eucli-cf-console` | 本地 Go 桥接进程（由 `scripts/build-backend.mjs` 编入） |
| `../eucli-code-factory/cmd/eucli-cfd` | 随包内置的独立 HTTP 服务器（架构完全解耦，由 `scripts/build-backend.mjs` 编入） |
| `../eucli-cfd-gitview/` | 随包内置的 Rust 只读 Git 视图引擎（由 `scripts/build-backend.mjs` 编入） |

四个可执行文件（`eucli-code-factory-console.exe`、`eucli-code-factory-console-backend.exe`、`eucli-cfd.exe`、`eucli-cfd-gitview.exe`）与清单/图标一起装配进 `dist-app/v5-windows[-dev]/package/` 并打包发布。

## 界面结构

| 位置 | 职责 |
|---|---|
| `src/api/` | 接口数据形状：`schema.gen.ts` 由 `pnpm gen:api` 生成；`types.ts` 起短名；`console.ts` 与 `methods.ts` 定义本地桥接方法表 |
| `src/backend/` | 与本地桥接进程的通信：`directClient.ts` 管本机 websocket 与恢复，`BackendProvider.tsx` 管连接生命周期，`errors.ts` 归类错误 |
| `src/shell/` | 壳命令只在这里调用（`shell.ts`），`useWindowActive.ts` 判断窗口是否在前台 |
| `src/hooks/` | `usePolling.ts` 做轮询间隔常量，`useGitData.ts` 做长轮询取版本号与按版本号刷新 |
| `src/ui/` | 通用基础组件 |
| `src/app/` | 外框：路由 `route.ts`、`App.tsx`、`Sidebar.tsx`、`Topbar.tsx`、`ConnectionPill.tsx` |
| `src/pages/` | 总览 `OverviewPage.tsx`（含登记弹窗 `dialogs/RegisterSpaceDialog.tsx`）、仓库详情 `SpacePage.tsx`（`space/BranchesTab.tsx` 分支与工作树表、`space/GitTab.tsx` 只读 Git 视图与 `space/FilesTab.tsx` + `space/files/` 只读目录树和文件预览）、连接设置 `ConnectionPage.tsx`（内置服务器 / 外部服务器切换与数据目录管理） |
| `src/format.ts` | 纯函数：时间、短提交号、目录名与登记形态标签 |
| `src/styles/` | `tokens.css`、`base.css`、`components.css`、`pages.css`、`git.css`、`files.css` |

## 只读 Git 视图

仓库详情页的「Git 视图」页签（`src/pages/space/GitTab.tsx`）统一支持全部目标：

- **已检出工作树**（主工作树与关联工作树）：可切换查看「未提交改动」（已暂存 / 未暂存 / 未跟踪）与「提交历史」，选中任意文件由 `@pierre/diffs` 渲染 diff。
- **未检出本地分支**：自动展示「提交历史」与任意历史提交的文件 diff，不要求先切出工作树。
- 二进制文件与超过 2 MiB 的文件仅展示元信息说明，不传全文。全部操作严格只读。

## 连接模式与配置

连接配置保存在应用数据目录的 `connection.toml`（权限 `0600`），界面永远只展示打码后的 Key（前 4 位加 8 个 `*`）：

- **内置服务器（默认）**：首次启动无 `connection.toml` 且同目录存在随包 `eucli-cfd` 时自动启用；内置服务器数据落在 `<数据目录>/server/`，应用退出或切换到外部模式时自动回收整棵进程树。
- **外部服务器**：在「连接设置」页填入独立 `eucli-cfd` 的地址与 Key 即可切换（同时兼容旧版无 `mode` 字段的 `connection.toml`）。

## 常用命令

| 命令 | 作用 |
|---|---|
| `pnpm install` | 安装依赖 |
| `pnpm build:backend` | 编译并同步三个内置侧车二进制（控制台桥接、`eucli-cfd`、`eucli-cfd-gitview`） |
| `pnpm build:ui` | 编译内置二进制、构建前端并复制资源 |
| `pnpm build:app` | 完整生成本地 release 桌面容器 `dist-app/v5-windows/` |
| `pnpm build:app:dev` | 完整生成本地 dev 桌面容器 `dist-app/v5-windows-dev/` |
| `pnpm build:app:package` | Release 编译并打出基础成品 ZIP（落在被忽略的 `.tmp/dist-v5-apps/`） |
| `pnpm tauri:dev` | 按启动配置对齐前端端口后启动开发窗口 |
| `pnpm test` | 运行应用内单元测试与治理契约测试（含 `check:api`） |
| `pnpm test:property` | 运行 `fast-check` 属性测试（固定种子 `20261212`） |
| `pnpm gen:api` / `pnpm check:api` | 从 `../eucli-code-factory/api/openapi.yaml` 生成或校验接口类型 |

## 启动配置（多实例）

本机需要同时运行多份开发控制台时，可复制 `launch/launch.example.json` 为 `launch/launch.local.json`（已被 git 忽略）自定义 `instance` 与 `devServerPort`，详见 [launch/README.md](launch/README.md)。

## 发布

正式发布通过仓库工作流 [`.github/workflows/release-console.yml`](../.github/workflows/release-console.yml) 完成：

```bash
gh workflow run release-console.yml -f dry_run=true   # 预演
gh workflow run release-console.yml                   # 正式发布
```
