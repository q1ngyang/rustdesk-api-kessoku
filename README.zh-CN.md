# RustDesk API Kessoku

[English](README.md) | **简体中文**

Kessoku 是非官方 RustDesk 账户与管理服务，提供客户端登录接口、用户与设备管理、个人和
公共地址簿、审计、分级管理员权限、内置管理后台，以及可选的浏览器远程控制页面。

Kessoku 不包含 HBBS/HBBR。它可以搭配官方 RustDesk Server；推荐搭配同一开发者维护的
[`q1ngyang/rustdesk-server-starry`](https://github.com/q1ngyang/rustdesk-server-starry)，
获得安全 TCP、WSS、按地理位置选择中继服务器、连接令牌认证和可选管理代理。

[快速开始](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started) · [最新稳定版](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest) · [全部版本与更新说明](https://github.com/q1ngyang/rustdesk-api-kessoku/releases) · [项目结构](docs/README.zh-CN.md#项目结构) · [部署示例](examples/README.md)

## 功能

- 一次性配对码添加中继，可按两端的城市、运营商和线路质量选路。查看各节点账期流量及运行状态。
- 个人工作区提供远控历史和网页客户端入口。支持查看网络内未登录设备，兼容模式下的设备封禁有局限。

- **账户与权限**　支持密码登录、TOTP 双重认证、LDAP、GitHub、Google 和 OpenID Connect。可按用户、用户组和设备限定管理员的管理范围。
- **设备与地址簿**　自动发现已登录的客户端，同步更新各地址簿中的设备资料，支持个人地址簿、公共地址簿和分组共享。
- **审计与维护**　可查询登录、连接、文件传输和管理操作记录，通过本地命令行校验配置、迁移数据库或恢复管理员权限。
- **管理后台**　支持明暗主题、多语言、品牌定制、公告和 GeoIP 查询。
- **浏览器远控**　通过 WSS 中继连接，支持 VP9 画面、鼠标、基本键盘输入和协助聊天。

浏览器客户端目前不支持点对点、被控端、文件传输、剪贴板、音频、终端、多显示器切换、
输入法组合输入或 VP9 以外的视频编码。桌面 RustDesk 客户端不受这些限制。

## 新服务器安装

准备 Linux amd64、Docker Compose v2、域名和 Nginx 或 Caddy。打开[稳定版下载页](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest)，下载 `guided-setup-版本号.tar.gz` 和 `SHA256SUMS` 到空目录。确认只有一个向导压缩包，执行以下命令。

```sh
sha256sum --ignore-missing -c SHA256SUMS && tar -xzf guided-setup-*.tar.gz
cd guided
cp -n .env.example .env
docker compose up -d --build
docker compose ps
```

1. 在可信网络访问 `http://服务器IP:21114/`。按向导配置反向代理，验证域名并切换到 HTTPS。
2. 在 `https://你的域名/_setup/` 按提示输入服务器终端运行 `docker compose exec kessoku ./kessoku-api setup code` 生成的验证码。
3. 创建管理员或向空站点恢复备份，按需启用中心、中继和设备管理。进入 `/dash/` 获取客户端配置。网页远控需要独立 HTTPS 域名。

[安装、备份与救援](examples/guided/README.zh-CN.md) · [升级与回退](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Upgrade-and-Rollback)。保留 `/app/deployment` 对应的数据卷。已有服务请先停写并备份，禁止直接覆盖原部署。

## 分组件安装

| 场景 | 教程 |
| --- | --- |
| 已有官方/第三方 HBBS/HBBR，只部署 Kessoku | [手把手快速开始](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started) |
| 从空白服务器部署 API + HBBS + HBBR | [Kessoku + Starry 完整教程](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Complete-Deployment) |
| 为现有中心增加独立 HBBR | [纯中继节点教程](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Relay-Only-Deployment) |
| 查询 Compose、目录和更新命令 | [Docker 部署参考](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Docker-Deployment) |

仅安装 API 和管理后台时，从[同一个稳定版](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest)
下载 `docker-compose.yaml`、`compose.env.example`、`config.docker-builtin.yaml` 和
`SHA256SUMS`，放入新目录并校验文件。

```sh
cp compose.env.example .env
cp config.docker-builtin.yaml config.yaml
```

按[快速开始](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started)替换域名、公钥和路径，
创建签名密钥和初始管理员密码，设置目录权限并配置 HTTPS。在 `config.yaml` 中填写
`relay-wss-urls`，然后检查配置并启动服务。

```sh
docker compose --env-file .env -f docker-compose.yaml config --quiet
docker compose --env-file .env -f docker-compose.yaml up -d
```

生产环境请固定镜像摘要。升级前先阅读目标版本的发布说明，备份数据库、数据目录、密钥和配置。
首次接入 Starry 时，连接认证使用 `off` 或 `audit` 模式，管理代理保持只读，先验证客户端连接和回退流程。

## 推荐网络结构

```text
https://api.example.com       -> Nginx -> 127.0.0.1:21114
https://client.example.com    -> Nginx -> 127.0.0.1:21122
wss://rustdesk.example.com/ws/id    -> Nginx -> HBBS 21118
wss://rustdesk.example.com/ws/relay -> Nginx -> HBBR 21119

RustDesk 原生端口：21115/TCP、21116/TCP+UDP、21117/TCP
私有端口：21120（Starry 管理代理）、21121（Kessoku 内部认证）
```

API 和浏览器客户端必须使用两个不同的 HTTPS 域名。`21114`、`21118`～`21122` 不对公网
开放；详细规则见[反向代理与防火墙](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Reverse-Proxy-and-Firewall)。

## 配置与持久化

推荐的 SQLite 部署至少保存：

- `/app/data` 对应的宿主机目录，其中包含 `rustdeskapi.db`；
- `/run/secrets` 对应目录，其中包含 Kessoku 访问令牌 Ed25519 私钥；
- `config.yaml`、`.env` 和 Compose 文件；
- Nginx 配置和 TLS 证书；
- 联合部署时 Starry `/root` 数据目录中的 `id_ed25519`、`db_v2.sqlite3` 和 MMDB。

Kessoku 容器使用 UID/GID `65534:65534`。数据和密钥目录必须属于该用户且建议为 `0700`，
私钥文件为 `0600`。不要使用 root/特权容器或 `chmod 777`。

## 文档

完整分类见[文档目录](docs/README.zh-CN.md)：部署、运维、安全、发布历史与开发参考统一
收纳在 `docs/`，下方使用指南链接直接打开在线 Wiki。

| 主题 | 文档 |
| --- | --- |
| 中文首页与功能概览 | [Wiki 首页](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Home) |
| 单独部署 Kessoku | [快速开始](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started) |
| Kessoku + Starry | [完整部署](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Complete-Deployment) |
| 独立 HBBR | [纯中继节点](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Relay-Only-Deployment) |
| Docker 镜像 | [下载稳定版镜像使用说明](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest/download/CONTAINER.zh-CN.md) |
| Docker 参考 | [Docker 部署](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Docker-Deployment) |
| Nginx 和端口 | [反向代理与防火墙](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Reverse-Proxy-and-Firewall) |
| 所有 YAML 参数 | [配置参数参考](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Configuration-Reference) |
| 桌面与浏览器客户端 | [客户端使用方法](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Web-Client) |
| Starry 连接令牌 | [连接认证](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Connection-Authentication) |
| Starry 管理代理 | [Starry 管理](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Starry-Control) |
| 安全、运维和故障 | [安全配置](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Security-Finding-Closure) · [日常运维](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Operations-and-Verification) · [排障](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Troubleshooting) |
| 本地 S6/维护 CLI | [本地维护 CLI](docs/operations/LOCAL-MAINTENANCE-CLI.zh-CN.md) |
| 多 Profile 在线租约 | [Presence Lease v2 运维说明](docs/operations/PRESENCE-LEASE-V2.zh-CN.md) |
| 升级 | [升级与回退](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Upgrade-and-Rollback) |
| English | [English documentation](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Home) |

## 许可证

Kessoku 使用 MIT 许可证，与 RustDesk 官方项目没有隶属关系。项目延续
`lejianwen/rustdesk-api` 贡献者的工作；管理前端来源记录见
[`ADMIN-WEB-PROVENANCE.md`](docs/development/ADMIN-WEB-PROVENANCE.md)。
