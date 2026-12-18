# 文档目录

[English](README.md) | **简体中文**

部署和日常使用请优先阅读
[在线 Wiki](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Home)。
本目录按用途收纳使用指南、运维手册、发布历史、安全设计和开发参考资料。

配套 Starry 1.4.0，官方 RustDesk 桌面客户端最低支持 1.5.5。

## 项目结构

| 用途 | 位置 |
| --- | --- |
| 程序入口与命令行 | [cmd/](../cmd/) |
| 内部共用模块（数据库、认证、Starry 协议等） | [internal/](../internal/) |
| 请求处理、业务逻辑、数据模型 | [backend/http/](../backend/http/) · [backend/service/](../backend/service/) · [backend/model/](../backend/model/) |
| 管理后台与浏览器客户端 | [frontend/admin-web/](../frontend/admin-web/) · [frontend/web-client/](../frontend/web-client/) |
| 运行配置模板与 Go 配置代码 | [conf/](../conf/) · [backend/config/](../backend/config/) |
| 部署方案与本地开发环境 | [部署示例](../examples/README.md) · [开发用 Compose](../examples/dev/compose.yaml) |
| 源码构建与打包 | [Linux](../scripts/build/build.sh) · [Windows](../scripts/build/build.bat) · [Debian](../scripts/build/build-deb.sh) · [systemd 服务](../debian/systemd/kessoku-api.service) |
| 数据库升级与历史迁移 | [迁移指南](releases/MIGRATION.md) · [按数据库版本查找](releases/migrations/) |
| 发布状态与版本记录 | [发布状态](releases/RELEASE_STATUS) · [更新记录](releases/CHANGELOG.zh-CN.md) |

在仓库根目录运行 `go test ./...` 检查后端和打包规则。安装 `swag v1.16.6` 后，运行 `go generate ./backend` 更新 API 文档。两个前端各有独立锁文件，在对应目录运行 `npm ci` 和 `npm test`。

## 快速入口

- [新服务器安装向导](../examples/guided/README.zh-CN.md)
- [升级与回退](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Upgrade-and-Rollback)
- [已有 HBBS/HBBR，单独部署 Kessoku](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started)
- [从零部署 Kessoku + Starry](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Complete-Deployment)
- [增加纯中继 HBBR 节点](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Relay-Only-Deployment)
- [Nginx 与防火墙](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Reverse-Proxy-and-Firewall)
- [容器镜像说明](deployment/CONTAINER.zh-CN.md)
- [浏览器客户端配置与限制](deployment/WEB-CLIENT.zh-CN.md)
- [本地 S6 与救援 CLI](operations/LOCAL-MAINTENANCE-CLI.zh-CN.md)
- [Presence Lease v2 运维与告警](operations/PRESENCE-LEASE-V2.zh-CN.md)
- [Adaptive Relay Quality 管理与兼容性](wiki/ZH-CN-Starry-Control.md#adaptive-relay-quality)
- [版本说明与下载](https://github.com/q1ngyang/rustdesk-api-kessoku/releases)

## 分类收纳

| 目录 | 内容 |
| --- | --- |
| [wiki/](wiki/) | GitHub Wiki 的中英文源文件 |
| [deployment/](deployment/) | 容器部署和浏览器客户端参考 |
| [operations/](operations/) | 运维、恢复和故障回退手册 |
| [security/](security/) | 安全模型与信任边界 |
| [releases/](releases/) | 发布流程、检查清单和迁移历史 |
| [development/](development/) | 界面设计、协议细节、来源记录和文档维护说明 |
| [api/](api/) 与 [admin/](admin/) | 自动生成的 API 文档；路径与 Go 导入有关，不随手工文档一起移动 |

可运行的部署模板继续保留在 [examples/](../examples/)。组件 README、许可证与构建依赖的
来源说明随组件保存。根目录 README 只作为项目入口，其余专题文档统一放入本目录。

移动文档或发布 Wiki 前，请阅读[文档维护说明](development/DOCUMENTATION.md)。
