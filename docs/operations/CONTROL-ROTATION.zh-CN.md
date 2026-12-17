# 更新中心 Agent 与 API 的内部证书

适用于 Linux 上由 `combined-init` 创建的本机联合部署，包括使用同一 `live/` 目录布局、实例和身份约束的二进制服务。公网 HTTPS 证书仍由站点反代管理。独立部署若使用自建 PKI、其他端口、域名规则或文件布局，请按原签发方式更新。

## 一次设置

在宿主机使用维护账号操作。保留整套持久目录的带权限备份。将 [维护脚本](../../examples/combined/maintain-control.sh) 放在 Compose 文件和 `.env` 所在目录，使用与启动时相同的项目和镜像设置。脚本只使用本机控制通道，容器无需访问 Docker socket。

```sh
cd examples/combined
./maintain-control.sh status
./maintain-control.sh renew
```

`status` 只读，输出 CA 的 PEM 文件 SHA-256、整组最早到期时间（UTC）、是否过期、是否需要换发和是否等待重启。`renew` 默认在剩余 90 天以内换发，过期后也能恢复。无变化且无待办时不会重启。仅运行 `docker compose up` 不会安装定时任务。建议在面板定时任务或宿主机维护账号的 crontab 安排每周检查，在可短暂停用 API 的时段运行，保留失败通知。例如部署目录为 `/opt/starrydesk` 时，可设置如下。

```cron
15 4 * * 0 /opt/starrydesk/maintain-control.sh renew
```

预期正常运行时每十年左右发生一次换发。如需提前演练，执行 `./maintain-control.sh rotate` 强制更新。换发过程中仅重启 Agent 和 Kessoku API，管理、登录等 API 短暂中断，HBBS、HBBR 不重启。重启后脚本核对 API 就绪、使用新的客户端证书访问 Agent 的 `/health/ready`、比对 CA 摘要后清除重启标记。随后在后台确认中心实例、密钥指纹、节点和会话与更新前一致。

## 二进制服务

将与 API 同版的 `combined-init` 和脚本装在宿主机，维护账号须能读写此部署并重启两个服务。标准联合布局的 API 和 Agent UID 分别为 65534 和 65532，需以拥有相应权限的账号维护。以下环境可放在定时任务调用的宿主机脚本中。

```sh
export STARRYDESK_MODE=binary
export STARRYDESK_HOME=/srv/starrydesk
export STARRYDESK_INIT=/usr/local/bin/combined-init
export STARRYDESK_AGENT_UNIT=starry-control-agent.service
export STARRYDESK_API_UNIT=kessoku-api.service
/opt/starrydesk/maintain-control.sh renew
```

二进制模式通过 systemd 检查两项服务、重启并验证本机 Agent。非 systemd 部署可执行 `combined-init control-status` 和 `combined-init control-renew`。如果输出 `restart_required` 为真，使用原来的进程管理器重启 Agent 和 API，核对 API 正常后执行下列命令。所有命令沿用相同的 `STARRYDESK_HOME`。

```sh
ca=$("$STARRYDESK_INIT" control-probe) &&
  STARRYDESK_RELOADED_CA="$ca" "$STARRYDESK_INIT" control-ack
```

## 更新范围与恢复

- 保留 Ed25519 和双向 TLS。每次新建有效期十年的本地 CA、Agent 服务证书和 API 客户端证书，CA 私钥仅用于本次签发。保留 `agent.internal` 和原 API 的 SPIFFE 身份。HBBS 身份、实例 ID、JWT 密钥、配置、数据库及遥测凭据均保持原状。
- 更新前核对部署清单及密钥、身份、证书链。仅替换 `live/{agent,api}/{ca.pem,tls.pem,tls.key}` 及相应清单摘要。保留一份 `live/.control-previous.json` 供回退，中途通过 `live/.control-change.json` 记录变更。这两份文件含私钥，权限 0600，备份同样需要保护。不要将持久根整体挂给 API 或 Agent。
- 维护意外中断后运行 `./maintain-control.sh renew`，可继续未完成的更新或重试重启。若两项服务原本未运行，脚本保留重启标记并返回失败。确认磁盘上的证书已更新后，按原方式启动，再执行一次 `renew` 完成检查。对已停止的服务，脚本不会自行启动。
- 新凭据无法使用时检查时间、目录权限、挂载和 Agent 日志。旧组仍有效时用 `./maintain-control.sh rollback` 回退到上一次换发前的整组凭据。回退后若旧组临期，下一次定时检查会再次换发，应先排除失败原因。不能回退到过期证书。若部署文件漂移、事务缺失或密钥损坏，停止写入并按备份恢复整组，禁止跳过清单校验或直接删除事务文件。
- Docker 的每个服务按每块 20 MiB、总共 5 块滚动保存标准输出。二进制 API 的文件日志默认每块 20 MiB、最多保留 5 个备份，写入或轮转时清除过期备份，默认保留期 14 天。可调整 `logger.max-size-mb`、`max-backups`、`max-age-days` 以及 `compress`。若进程管理器另存标准输出，另设保留上限。
