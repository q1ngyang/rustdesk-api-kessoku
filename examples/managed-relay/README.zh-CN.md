# 配对式独立 HBBR

适用于 Kessoku 3.1.0 和 Starry 1.4.0。每台服务器单独生成配对码。旧版 HBBR 需先升级才支持配对。

| 入口 | Relay 要准备的内容 | 对外 TCP 端口 |
| --- | --- | --- |
| 原生 IP 或主机名 | 只运行 hbbr | 21117 |
| 新 VPS 加 WSS | 额外启用 Caddy，域名解析到本机 | 21117、80、443 |
| 已有 HTTPS 站点加 WSS | 沿用 Nginx 或面板，增加一条转发 | 21117、站点 HTTPS 端口 |

三种方式都需要节点能访问中心 HTTPS API。管理走出站连接，无需开放遥测或管理端口。21119 仅供代理访问，二进制部署尤其要在主机或云防火墙限制外网访问。原生与 WSS 必须落到同一台 HBBR。

## Docker Compose

1. 先准备代理、镜像和网络，再生成 15 分钟有效的配对码。在独立 Linux 主机上复制本目录到专用位置，进入该目录。初装使用 Bash 执行以下命令，保留已存在的配置和数据。

   ```bash
   umask 077
   test -f .env || cp .env.example .env
   mkdir -p data
   ```

   编辑 `.env`，把 `STARRY_IMAGE` 改为已加载且与中心同组的 1.4.0 镜像，把 `KESSOKU_URL` 改为实际 API 来源，例如 `https://api.example.com`，不含 `/dash/`。保留 `data/` 的写权限和机密性，重建时挂回原目录。

2. **按需启用 WSS**。新 VPS 在 `.env` 另设 `RELAY_DOMAIN=relay.example.com`，启用下方 Caddy 选项，持久保存 `caddy_data` 和 `caddy_config`。已有 Nginx 时仅将 [转发段](nginx.conf.example) 放入对应 HTTPS 站点，验证并重载，不启用 Caddy。证书和续签由该站点管理。外部代理若与 HBBR 不在同一主机或网络命名空间，请用私网后端地址及访问限制替代回环映射。[Caddy 自动 HTTPS](https://caddyserver.com/docs/automatic-https) 和 [Nginx WebSocket 转发](https://nginx.org/en/docs/http/websocket.html) 有更多部署条件。

3. 在 Kessoku 服务器控制中新建节点，填入公网 IP 或域名及 21117 端口。按需勾选 WSS 并填写 `wss://relay.example.com/ws/relay`。只勾选这台机器实际具备的功能。只运行 hbbr 即可提供基本中继。勾选额外能力时优先使用安装向导按该节点生成的文件。手工安装请先读下方更新方式和权限说明。复制一次性配对码，在节点 Bash 终端输入。

   ```bash
   umask 077
   read -rsp '配对码 ' code && printf '%s\n' "$code" > pair.code
   unset code
   printf '\n'
   docker compose config --quiet
   docker compose up -d
   ```

   使用 Caddy 时将最后两行换为以下命令，后续维护也使用相同的 [Compose profile](https://docs.docker.com/compose/how-tos/profiles/)。

   ```bash
   docker compose --profile caddy config --quiet
   docker compose --profile caddy up -d
   ```

4. 通过 `docker compose logs --tail 80 hbbr` 和后台逐项核对本机能力、中心路径校验及实际授权状态。每个容器日志每块 20 MB，最多 5 块。配对成功且节点身份已持久化后执行 `: > pair.code`，保留空文件供下次重建时只读挂载。重建一次，确认恢复同一节点身份并完成真实中继会话。不要另行分发中心私钥。

## 独立二进制

在支持服务凭据和独立日志命名空间的 Linux systemd 环境，以管理员身份安装同组 HBBR 到 `/usr/local/bin/hbbr`。初装在本目录用 Bash 执行以下步骤。将 API 来源换成自己的部署，域名与代理要求同上。独立 Caddy 可复用 [Caddyfile](Caddyfile)，将域名占位符改为实际域名，并将 `hbbr:21119` 改为 `127.0.0.1:21119`。

```bash
umask 077
install -d -m 0700 /etc/starry-relay
printf '%s\n' 'KESSOKU_URL=https://api.example.com' > /etc/starry-relay/relay.env
read -rsp '配对码 ' code && printf '%s\n' "$code" > /etc/starry-relay/pair.code
unset code
printf '\n'
install -m 0644 starry-relay.service /etc/systemd/system/
install -m 0644 journald@starry-relay.conf /etc/systemd/
systemctl daemon-reload
systemctl enable --now starry-relay.service
journalctl --namespace=starry-relay -u starry-relay.service -n 80
```

服务将身份保存在 `/var/lib/starry-relay`，通过 [systemd 凭据](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html) 读入码文件。确认激活后清空 `/etc/starry-relay/pair.code` 并验证服务重启。独立日志命名空间按 20 MB 分块、最多 5 块、100 MB 和 7 天限制归档。正在写入的日志不立即清除，留出轮转空间。

## 如何选择更新方式

| 需要更新的对象 | 配对选择 | 部署方式 |
| --- | --- | --- |
| 由 Watchtower 等工具维护容器镜像 | 保留“远程升级”未选。需要提前停接新会话时，单独选择暂停接入 | 保持原镜像管理策略，持久挂载 `./data:/root` 和配对码文件 |
| 由 Kessoku 逐台切换 Linux hbbr 工作进程 | 同时启用暂停接入和远程升级 | 使用节点向导生成的 Compose，或以本目录的 `compose.yaml` 加 [compose.worker.yaml](compose.worker.yaml) 运行。镜像和监管进程另行维护 |

**本机权限。** 原生、WSS 和基础统计由协议协商。若手写 Compose，在 hbbr 的 environment 中将 `STARRY_FLEET_ALLOW` 填成实际勾选的可选能力，用英文逗号连接。可用项为 `limits`、`drain`、`logs`、`system`、`service`、`upgrade`。仅批准本机允许的能力，重配时核对原节点功能。未授权、系统指标不可读或缺少更新清单会导致对应自检失败。二进制安装请在服务的环境文件中设置相同变量。

**继续使用 Watchtower。** 新建或更新节点时不选远程升级，向导不会给容器加排除标签。若 Watchtower 启用了仅更新带标签容器的模式，仍需按站点规则单独纳管。固定摘要不会跟随可变标签更新。Watchtower 的逐台重启仅负责容器顺序，无法代替中心检查备用线路、等待远程会话结束和恢复验证。需要不中断在用会话时，请将该容器改成受控维护，避免无人值守直接重启。维护前先确认有替代节点，暂停接入并等会话数为零，更新后核对节点身份、工作进程版本、心跳及真实连接，再恢复接入。

**使用 Kessoku 逐台更新。** 先在每台机器准备好下列文件，之后再生成短期配对码。示例版本号与实际程序输出必须完全相同。`approved.json` 使用 JSON 对象，以完整版本号作为键，以核对过的 64 位小写 SHA-256 为值。示例中的占位符必须替换。按需加入旧版和目标版，保留当前使用的包及回退包。

```text
approved/
  approved.json
  hbbr-1.1.16-patch-v1.4.0
```

```json
{"1.1.16-patch-v1.4.0":"<verified-sha256>"}
```

程序必须适用于目标 Linux 架构并有执行权限。请用可信发布渠道的摘要比对本地文件。目录、清单、程序由 root 或服务用户持有，不可允许组和其他用户写入。官方联合测试镜像内进程以 root 运行时，在宿主机准备 root 所有的目录和文件。工作目录不能是禁止执行的挂载。Docker 使用 `STARRY_FLEET_RELEASES=/approved`，挂载必须只读。systemd 示例使用 `/opt/starry-relay/approved`，服务账户对各级目录需有遍历权限。直接运行二进制时使用当前目录的 approved 绝对路径。

使用下面命令前，确认已按上文放置数据目录、环境文件和配对码。仅适用于本目录手工示例，向导生成的升级版单文件已含相同配置，无需叠加。

```bash
docker compose -f compose.yaml -f compose.worker.yaml config --quiet
docker compose -f compose.yaml -f compose.worker.yaml up -d
```

新升级配置通过 `com.centurylinklabs.watchtower.enable=false` 将 hbbr 排除在 Watchtower 更新之外。已有容器不会因后台更新自动改变标签。迁移前先停掉重叠的计划，备份原目录，检查真正生效的容器标签和挂载。管理进程会记住本地选择，重建后可能继续加载此前批准的工作进程。不要直接移除监管权限、已选文件或身份目录。切换维护方式前先核对目标版本与实际工作进程，需要撤销已配对能力时按受控替换节点处理。

在“中继节点 → 滚动升级”选择目标及顺序。平台检查备用能力，逐台暂停接入、等会话结束、本地校验并启动、核对新进程和版本、恢复并复查。失败后核对最后一台的接入状态、原因码和实际版本。必要时切回已批准的旧版，确认心跳与真实连接后再恢复。全程不需要为 hbbr 挂载 Docker 套接字。参考 [Watchtower 容器筛选](https://containrrr.dev/watchtower/container-selection/) 和 [逐个重启参数](https://containrrr.dev/watchtower/arguments/#rolling-restart)。

## 受控镜像更新和失败回退

直接使用 Watchtower 定时更新时，当前连接会随容器停止而断开。即使扫描结果显示已更新，新服务也可能启动失败。若需要等待会话、保留上一镜像并在失败时自动重建，请先停止其他计划，使用[受控更新步骤](WATCHTOWER.md)。此方式需要部署主机运行一次性脚本，后台不会操作 Docker。回退后保持排空，核对实际版本和业务后手动放行。

选择 Kessoku 工作进程滚动升级时，请先更新中心 Agent，再更新节点。支持运维扩展的节点会先检查整批升级包并核对真正可接入的备用中继，排空后再检查一次。工作进程启动失败且旧版本恢复时，批次自动复核并恢复该节点接入，后续节点停止。若无法证明已恢复，请根据失败原因检查最后一台。旧版节点只有本地即时校验。两种方式的实际表现见[运维说明](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/Fleet-GEO-operations.zh-CN.md)。

## 排障和重配

- 原生未通过时核对外部地址和端口映射，WSS 未通过时核对站点域名、WebSocket 升级及路径。管理回连失败时检查 API 来源、证书信任、时钟和出站连通性。不要在排障材料中附配对码或私钥。
- 能力不匹配时按后台返回的失败项补齐组件或修正功能选择。过期、已消费或已撤销的配对码不能重试。删除后等待中心确认撤销并核实新连接不再落到此节点。现有会话如需排空应先完成排空。
- 重新加入时选择原节点的重新配对，持久目录保持不变。把新码写入原文件，重配这次启动设置 `STARRY_FLEET_REPAIR=1`。只接受相同中心、相同节点的新一代配对码。通过后清空码文件并移除该变量。保留原持久目录的备份，不用恢复旧配置绕过撤销。重配后首次计数只建立新基线，原累计和历史保留。
