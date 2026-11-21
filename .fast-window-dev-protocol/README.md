# fast-window 接入点

把服务器 `eucli-cfd` 以服务类应用（service-app）接入 fast-window 商店。本目录只放 fast-window 开发协议要求的文件；打包与版本工具在开发工具区 `.dev-tools\release\eucli-cfd\`。

| 文件 | 作用 |
|---|---|
| `fast-window-dev-tool.mjs` | 应用工具，与 fast-window 中央模板内容一致，不在这里修改 |
| `fast-window-dev-protocol.json` | 动作字典 |
| `fw-app.json` | 应用清单：身份、程序、图标、服务声明 |
| `assets\icon.svg` | 商店图标 |
| `dist\` | 商店包产出区（不进 Git） |

## 动作

在 fast-window 仓库根执行 `node .fast-window-dev-protocol/fast-window-dev-tool.mjs eucli-code-factory <动作>`：

| 动作 | 作用 |
|---|---|
| `build` / `vet` / `test` | 对 `eucli-code-factory\` 执行 `go build` / `go vet` / `go test` |
| `tools-test` | 发布工具自测 |
| `package` | 正式构建并产出商店包到 `dist\`；第三参数 `release` 时由中央发布 |
| `version-check` / `version-patch` / `version-minor` / `version-major` | 查看或递增 `release.json` 中的版本 |

## 安装后直接用

从商店装完即可在宿主中启动，**不需要手动初始化**：数据目录尚不存在时，首次启动会自动生成服务画像与服务器配置，并把 Key 在日志中显示一次。

服务器数据固定放在安装目录的 `data\` 下（跟随程序所在目录，与宿主的工作目录无关）；商店覆盖升级不清理其他内容，`data\` 不受影响。清单启动参数为 `serve`，数据目录不需要也不应该写进参数。

日志出现「版本 …，监听 …」即就绪。Key 可以随时在宿主的「连接信息」面板查看或修改；需要更换时也可以执行 `eucli-cfd.exe reset-key` 再重启服务。

## 连接信息

监听端口与 Key 写在数据目录根下的 `data\service-profile.json`，与 fast-window 宿主的约定同一位置与结构，宿主的「连接信息」面板据此查看与编辑。服务器每次启动都以这份画像为准，半途改动需要重启才生效。`data\server.toml` 只放同时构建上限与凑批时间。
