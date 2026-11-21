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

## 安装后的初始化

宿主启动服务时，工作目录是安装目录（程序所在目录），清单启动参数为 `serve --data data`，服务器数据放在安装目录的 `data\` 下；商店覆盖升级不清理其他内容，`data\` 不受影响。

首次使用前，在安装目录执行一次初始化（Key 只在这一次显示）：

```text
eucli-cfd.exe setup --data data
```

之后在宿主中启动服务。日志出现「版本 …，监听 …」即就绪。Key 遗失时执行 `eucli-cfd.exe reset-key --data data` 重新生成，并重启服务。

## 连接信息

监听端口与 Key 写在数据目录根下的 `data\service-profile.json`，与 fast-window 宿主的约定同一位置与结构，宿主的「连接信息」面板据此查看与编辑。服务器每次启动都以这份画像为准，半途改动需要重启才生效。`data\server.toml` 只放同时构建上限与凑批时间。
