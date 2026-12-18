# Deployment examples · 部署示例

Choose one starting point. For production, use the files from the
[same release](https://github.com/q1ngyang/rustdesk-api-kessoku/releases) as your image.
请按部署场景选择一套配置。生产环境请使用与镜像版本一致的发布文件。

| Scenario · 场景 | Guide · 入口 |
| --- | --- |
| New server · 新服务器安装 | [Guided setup](guided/README.md) · [安装向导](guided/README.zh-CN.md) |
| Existing HBBS and HBBR · 只部署 API | [Compose](../docker-compose.yaml) · [Environment](compose.env.example) · [配置模板](config.docker-builtin.yaml) |
| Separate Kessoku and Starry containers · 分容器部署 | [Combined stack](combined/README.md) · [联合部署](combined/README.zh-CN.md) |
| Managed relay · 受管中继 | [Pair a relay · 配对中继](managed-relay/README.zh-CN.md) |
| Standalone relay · 独立中继 | [Static relay](relay/README.md) · [独立部署](relay/README.zh-CN.md) |
| Reverse proxy · 反向代理 | [Nginx](nginx/) · [Caddy](Caddyfile.example) |

## Local development · 本地开发

[dev/](dev/) builds the API and both web apps from source. Replace the sample
server addresses and public key in [compose.yaml](dev/compose.yaml) before
running [up.sh](dev/up.sh) from a development checkout.

本地开发环境从源码构建 API 和两个前端。先替换服务器地址和公钥，再从仓库根目录运行以下命令。
开发环境挂载仓库中的 `conf/` 和 `data/rustdesk/api/`，请使用独立的开发数据。

```sh
docker compose -f examples/dev/compose.yaml config --quiet
./examples/dev/up.sh
```

To stop the development stack, run `docker compose -f examples/dev/compose.yaml down`.
