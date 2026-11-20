一个仓库如果提供docker部署，仓库的设施遵守与项目的实际部署遵守如下规范：

**仓库设施**

1. 源码仓库只放 `Dockerfile`、`docker-compose.yml`、`config.json.example`。
2. compose 里路径一律用 `${VAR:-默认值}` 插值，不写绝对路径。
3. 机器差异写进 `.env`，`.env` 进 `.gitignore`。
4. 结构性差异写进 `compose.override.yml`，与基础文件同目录即自动合并，同样忽略。
5. 只提交 `.example` 模板；真实 `.env`、override、`config.json` 一律不入库。

**实际部署**

1. 配置、数据、二进制放在源码之外的独立部署目录（默认目录名字是源码仓库名字后缀加上 -deploy，除非有其他指定）。
2. 运行数据根目录用绝对路径指向该部署目录。
3. 启动只有一条命令：`docker compose up -d`，容器读写外部挂载目录。

