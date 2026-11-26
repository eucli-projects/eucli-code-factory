# cf-seed（基线数据生成）

本工具实现 `eucli-code-factory` 仓库适配器契约（`contract = 3`）中的 `seed` 命令。

## 调用方式

```text
node .dev-tools/seed/cf-seed/apply.mjs
```

## 说明

`eucli-code-factory` 属于基础设施服务器/客户端，无需静态业务基线数据，按协议返回 `{"status":"not-applicable"}`（退出码 `0`）。
