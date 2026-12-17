# 升级与恢复

[English](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Upgrade-and-Rollback)

Kessoku **3.1.0** · Starry **1.4.0** · 官方 RustDesk 桌面端最低 **1.5.5**。新服务器请用[安装向导](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.zh-CN.md)，已有站点先读[升级与回退](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.zh-CN.md)。

1. 从 3.0.7 升级时，暂停 Watchtower 等自动更新，停止写入。完整保存数据库、站点目录、配置、密钥、证书、中心身份和每个中继的数据目录。先在副本上验证恢复。
2. 先升级到 Starry 1.1.16-patch-v1.4.0，再部署 Kessoku 3.1.0。数据库从 313 迁移到 327，检查管理员登录、公钥、配对、路由同步、远控和文件审计。其他版本及预览快照请单独核对数据库版本。
3. 回退时停写并保留 327 现场，在空目录恢复升级前的整组备份和旧程序。只换回旧镜像会导致版本不匹配。单独核对备份之后的新增数据。

[单机备份、换机与救援](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.zh-CN.md) · [迁移命令及验证](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.zh-CN.md)
