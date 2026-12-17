# Watchtower 受控更新

仅用于外部工具管理镜像的 Linux Docker Compose 节点。需要具备运维上报能力的 Starry、Kessoku 3.1.0、Python 3、Docker Compose 以及本机 Watchtower 可执行文件。按节点逐台执行。使用 Kessoku 切换工作进程的节点请保留 `compose.worker.yaml` 或向导生成的同等配置，跳过以下步骤。

1. **选择维护方式。** 在配对时允许“暂停和恢复接入”，不要勾选“升级工作进程”。保留原项目名称、`data` 和配对后已清空的 `pair.code` 文件。先停止覆盖此节点的其他计划，包括未限制范围的 Watchtower。运行此脚本的主机需能操作本机 Docker。不要向 hbbr、中心或 Kessoku 挂载 Docker 套接字。
2. **确认能排空。** 检查所有相关路由有其他可接入的中继，尤其是严格地区规则与 WSS。已有节点在改配置前先暂停接入，等待会话归零且最后一段流量已入账。安装覆盖文件可能触发重建。只在维护窗口处理一台，禁止同时手动恢复、改路由或重新配对。
3. **配置更新范围。** 使用向导生成的 `env.example` 补齐 `.env`。`STARRY_NODE_ID` 是后台该节点的完整 UUID。`STARRY_EXTERNAL_ALLOW` 要与已有本地授权相同，如 `drain,logs`，不得含 `upgrade`。首次安装时确保镜像已经在本地，现有部署先核对原始镜像 ID。`STARRY_IMAGE` 应为自己管理的、已验证的镜像标签。保留项目原有容器运行参数和挂载。不要把已有数据目录换成空目录。

```sh
docker compose -f compose.yaml -f compose.watchtower.yaml config --quiet
docker compose -f compose.yaml -f compose.watchtower.yaml up --pull never --no-deps -d hbbr
```

4. **提供只读查询。** 准备一个本机可执行文件 `./read-status`，只接收一个节点 UUID，只向标准输出写一份当前状态 JSON。下例用于 Kessoku 同机二进制，按实际服务工作目录、配置和二进制路径调整。分机部署通过已有的受限运维通道在 Kessoku 端执行同一条固定查询。无可用只读通道时请手工排空与维护，切勿把数据库、中心私钥或管理员密码复制到中继。

```sh
#!/bin/sh
set -eu
cd /app
exec ./kessoku-api -c ./conf/config.yaml fleet image-status --node "$1" --json
```

5. **执行一次维护。** 在后台暂停接入并等会话自然结束。在节点目录执行下列命令，版本号替换为已核对的目标工作进程完整版本。脚本将再次等待一个新的零会话心跳，核对本地配对标识、备用容量和同步状态，保留旧镜像，限定节点标签、作用域和容器名，只运行一次 Watchtower。CLI 的备用容量依据心跳、路由和同步记录，维护前还需查看中心实际接入状态。

```sh
chmod 700 ./read-status
python3 guarded-update.py --status ./read-status --watchtower /usr/local/bin/watchtower --expect 1.1.16-patch-v1.4.1
```

| 结果 | 下一步 |
| --- | --- |
| 退出码 0 | 查看输出是未变化还是已替换。核对心跳、目标版本、配对和流量。人工恢复接入后等中心允许分配，再做真实连接测试，成功后才处理下一台。 |
| 退出码 2 | 已按旧镜像 ID 重建并确认旧进程版本。`compose.rollback.yaml` 固定本地镜像并停用 Watchtower。继续使用以下三文件命令。先查失败原因，再决定何时恢复接入。 |
| 其他非零 | 保持排空。检查镜像、日志、配对、查询通道和容器状态。身份变化、排空被解除、查询中断、Docker 不可用或恢复无法确认时，脚本会停止。不要循环重试。 |

```sh
docker compose -f compose.yaml -f compose.watchtower.yaml -f compose.rollback.yaml up --pull never --no-deps -d hbbr
```

普通 `docker compose up` 不会自动加载上述两个覆盖文件。回退后保留 `compose.rollback.yaml` 和 `kessoku-local/relay-rollback` 本地标签。等替换标签已修复、旧镜像仍在、本机状态与后台一致后，重新排空，归档回退文件，再按第 3 步显式启用更新。脚本不会自动恢复接入，也不替代异机备份或数据库回退。切换镜像无法让运行中的 TCP 会话迁移到新容器。

## Controlled image updates

Use only for external-image Linux Compose relays paired with drain permission and without worker upgrades. Stop overlapping schedulers, including any unscoped Watchtower. Keep the original project name, identity volume and empty pairing file. Verify route coverage, pause admission and let active sessions finish before applying the overlay or replacing a container.

Set `STARRY_NODE_ID` to the full UUID and `STARRY_EXTERNAL_ALLOW` to the existing local permissions. Prepare the exact local status reader shown above on the Kessoku host. Use an existing restricted management channel for remote hosts. Keep Docker access on the deployment host. Run the two-file Compose command with the original image available locally, then the one-shot Python command with the expected full worker version.

Exit 0 means unchanged or confirmed replacement. Exit 2 means the prior image was restored and pinned. Keep using all three files in the recovery command. Any other nonzero exit needs inspection. Check pairing, version, traffic and fresh reports before resuming manually. Verify center admission and test a live connection before moving on. Never run an unattended second scheduler against the same container.
