# 数据备份、恢复和换机

本页适用于 Kessoku 3.1.0 与 Starry 1.4.0 的测试部署。第一次操作建议在隔离主机完整演练一次。产品尚未对外发布。

## 先找到需要保留的目录

| 部署方式 | 保存内容 | 位置 |
| --- | --- | --- |
| 联合 Docker Compose | 部署清单与 live 下全部数据 | STARRYDESK_HOME，默认在 Compose 目录的 deployment |
| 独立 Kessoku Compose | 数据、外部密钥、配置 | KESSOKU_DATA_DIR、KESSOKU_SECRETS_DIR、KESSOKU_CONFIG_FILE，默认分别为 ./data/kessoku、./secrets 和 ./config.yaml |
| 独立中继 | 该节点自己的身份、用量与配置 | 下载包中的 ./data、Compose 文件、运行参数、反代配置和持久卷 |
| 二进制与 systemd | 实际数据目录、配置及对应的密钥目录 | 按服务的启动参数和工作目录定位。采用联合初始化时仍按 STARRYDESK_HOME 保存 |

每台主机还要保留启动文件、模板、.env、镜像摘要或程序版本、服务单元及自定义挂载。外部数据库、对象存储、外部证书和反代需要独立备份。不要往工单粘贴展开后的 Compose 配置。配对码只用于首次接入或重新配对，不能用作恢复节点身份的备份。

联合目录中，live/data 包含 SQLite、媒体和应用密钥。live/api 与 live/agent 包含管理连接配置和证书。live/config、live/state、live/shared、live/hbbs、live/relay 保存服务配置、状态和通信身份。保留整个根目录能避免漏掉清单和隐藏文件。不要把同一份中继身份复制到多台运行中的主机。

## 做一份可恢复的备份

1. 确认磁盘余量、加密备份盘、备份目标权限和维护时间。记录当前中心标识、节点清单、用户和设备数量、镜像摘要及数据库版本。停服务会影响连接，先通知使用者。
2. 暂停所有写入者。进入实际部署目录运行 `docker compose stop`。Caddy 部署加上对应的 profile。二进制部署使用原有服务管理器停机。SQLite 在停写后与同目录 WAL 一起保存。MySQL 等外库须按数据库工具完成同一时间点的备份。
3. 将整个持久目录与上述启动资料复制到新的加密备份位置。保留隐藏文件、数字属主、权限和软链接。验证备份可读，并在副本上做一致性检查。只有哈希相同无法证明数据库能工作。
4. 在原部署目录用 `docker compose up -d` 或原服务管理器恢复原服务。记录恢复时间，检查管理员登录、设备、头像、双因素、实例与所有中继。

下面是对联合部署复制持久根的示例。使用有权读取全部数据的维护账号。备份父目录需已存在，位于加密介质，且在原目录之外。此示例只完成第 3 步中持久根的部分，另外保存启动资料和外库。

```sh
set -eu
umask 077
root="${STARRYDESK_HOME:-./deployment}"
test -d "$root/live/data"
: "${BACKUP_PARENT:?请先指定加密备份盘目录}"
test -d "$BACKUP_PARENT"
dest="$BACKUP_PARENT/starrydesk-$(date +%Y%m%d-%H%M%S)"
mkdir -m 700 "$dest"
tar -C "$root" -cpf "$dest/deployment.tar" .
(cd "$dest" && sha256sum deployment.tar > SHA256SUMS && sha256sum -c SHA256SUMS)
```

## 在新主机导入和迁移

1. 准备与备份一致的程序版本、操作系统权限、主机时间和网络入口。先隔离新主机，不向真实用户分发地址。禁止两个环境共用一个可写数据库或同一份在线身份。
2. 在副本上核对校验和。将归档解包到全新空目录，保留属主和权限。将 STARRYDESK_HOME 指向该目录。还原匹配的启动资料，外库恢复到独立实例。先使用原版本，不要在空数据目录执行初始化。
3. 执行 `docker compose config --quiet` 并启动隔离副本。核对中心公钥、管理证书、数据版本、管理员登录、头像、双因素、设备、中继在线状态、规则及账期流量。实际接入前需测试至少一次新会话。
4. 换机时停止旧环境写入，补齐最后增量后再切换反代与域名。更新后台的对外地址。中继保持原持久目录，若身份已撤销，须由管理员重新配对。
5. 失败时停止新环境，保留现场。恢复同一时间点的程序、数据、配置和密钥，再回切入口。切换后的写入须单独对账。切勿将新库直接交给旧程序。

本轮演练覆盖 SQLite 324 副本升级至 325 和重复迁移。版本升级的适用范围与命令见[数据库迁移](../releases/v3.1.0/MIGRATION-v3.1.0.zh-CN.md)。内部证书的定时检查、换发和回退见[证书维护](CONTROL-ROTATION.zh-CN.md)。独立中继部署见[安装说明](../../examples/managed-relay/README.zh-CN.md)。
