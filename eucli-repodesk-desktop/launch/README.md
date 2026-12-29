> 上级：[返回控制台说明](../README.md)

# launch：启动配置

让同一个控制台在一台机器上同时跑多份，互不干扰；多分支各开一个实例时，端口、单实例锁与数据目录都不会撞。

## 文件

- `launch.example.json`：示例，进 git。
- `launch.local.json`：真正生效的那份，**不进 git**。需要多实例并行开发时复制示例并按需修改。

## 配置项

| 项 | 作用 | 不写时 |
|---|---|---|
| `instance` | 实例名，追加到程序标识后，单实例锁按它区分 | 用默认标识 |
| `dataDir` | 实例根目录（绝对路径），其下放 `data`（应用数据与内置服务器数据）与 `webview2`（内嵌浏览器内核数据） | 程序本体旁边 |
| `devServerPort` | 开发时前端开发服务器的端口 | 1443 |
| `builtinServerPort` | 多实例开发或隔离测试时临时覆写内置 `eucli-rdd` 的监听端口 | 按 `service-profile.json` 固定端口（默认 9371） |

四项都可省略；整个文件不存在时，控制台按默认方式启动。

## 生效路径

- `pnpm run build:resources`（开发启动与开发构建都会执行）把 `launch.local.json` 复制到开发程序本体旁边；本地没有这份文件时，同时清掉本体旁边残留的旧副本，避免误用别的分支的值。
- 控制台启动时只读本体旁边的这一份，与从哪里启动无关。
- `pnpm run dev`（vite 配置）与 tauri 的 `devUrl` 都按 `devServerPort` 对齐前端开发服务器端口。
- 正式发版包从不包含这份文件。

## 为什么端口要放这里

控制台的后台小进程（本地 WebSocket 桥接）按 `127.0.0.1:0` 自动分配端口，互不冲突；会冲突的是前端开发服务器端口（`devServerPort`，由 vite 与 tauri 共用）与内置 `eucli-rdd` 固定监听端口（默认 `9371`，供本机 `eucli-rd` 命令行直连）——多分支并行启动第二个控制台时，在 `launch.local.json` 里显式指定 `devServerPort` 与 `builtinServerPort` 即可互不撞端口。
