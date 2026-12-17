# 两个域名部署 Kessoku 和 Starry

使用受管双端路由时，请先按[配套部署与切换步骤](../../docs/releases/v3.1.0/Fleet-GEO-operations.zh-CN.md)选择同组镜像、启用 Agent 授权并加载可选的 [Compose 叠加文件](compose.fleet.yaml)。

Linux amd64 分组件部署需要 Docker Compose v2、SQLite 和外部 HTTPS/WSS 反代。首次安装建议使用[单机向导](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.zh-CN.md)。

模板使用正式版 Kessoku 3.1.0 和 Starry 1.4.0。受管中继需先为 Agent 开启 `fleet_sync_enabled`，再在 `.env` 设置 `KESSOKU_FLEET_INSTANCE=local` 后重建 API 容器。保留持久化目录，静态配置写入可以保持关闭。

## 先准备入口

选两个不同的小写域名，DNS 指向本机，准备有效证书。在同机面板建两个 HTTPS 站点，保留 Host，开启 WebSocket，不改写路径。也可替换 `examples/combined` 中 `nginx.conf.example` 或 `Caddyfile.example` 的域名和证书路径，验证后加载。首领证书可用 `nginx-bootstrap.conf.example`。

| 示例 | 转发到本机 | 用途 |
| --- | --- | --- |
| api.example.com | 21114 | API 和 /dash/ |
| desk.example.com/ws/id | 21118 | HBBS 信令 |
| desk.example.com/ws/relay | 21119 | 与 21117 同一台 HBBR |
| desk.example.com/ws/telemetry | 21119 | 仅允许 HBBS 实际出口地址，示例只允许回环 |

向客户端开放 443 TCP、21115–21117 TCP 和 21116 UDP。21118–21122 保持私有。主机网络下 API 与 Agent 共用回环，防火墙限制直接访问后端。中心需要能通过 ID 域名访问自己的 TLS 站点，可用内部 DNS 解析至回环。面板在容器内时请使用同宿主网络或独立私网，容器自身回环通常不通宿主。

## 首次启动

从仓库根目录执行，替换示例域名。可在启动前设绝对路径 `STARRYDESK_HOME`，默认 `./deployment`。只用空目录，避开同步目录和旧版本数据。
```sh
cd examples/combined
cp .env.example .env
# Edit STARRYDESK_API_DOMAIN and STARRYDESK_HBBS_DOMAIN in .env
docker compose config --quiet
docker compose up -d
docker compose ps -a
```

prepare、identity、bind-key、validate、migrate、installed 预期退出 0。就绪检查验证监听和必要文件。首次在主机使用密码管理器将新管理员密码写入仅本人可读的临时文件，变量 PRIVATE_FILE 指向该文件。运行下列命令，再按本地保密流程移除临时文件。重复执行会重置密码。
```sh
docker compose exec -T kessoku-api sh -ec '
  umask 077
  trap "unlink /app/runtime/initial" EXIT
  cat > /app/runtime/initial
  ./kessoku-api reset-admin-pwd --config /local/config.yaml --password-file /app/runtime/initial
' < "$PRIVATE_FILE"
```

打开 `https://api.example.com/dash/`，用 admin 登录。进入服务器控制，核对 Local、代次、公钥指纹，复制客户端配置。原生 ID 和中继使用 desk.example.com，API 使用 https://api.example.com。若等待 WSS，查证书、DNS、遥测访问范围和两条 WS 路径，等下一轮探测后重试。用两台客户端核对首帧和输入，HTTP 101 只能说明升级握手成功。

## 谁维护文件

持久根的 live 下，prepare 首次生成 config、api、agent、shared、relay、state 中的配置、证书、实例标识和令牌。identity 用 Starry 工具初始化 hbbs，bind-key 仅向 api 复制公钥并绑定配置。HBBS 写 hbbs，Agent 65532 写 state，API 65534 写 data（含库、媒体、TOTP 密钥），runtime 为临时目录。默认只读管理。运行中不要手改清单或重生成身份。重复 up 读回原值。初始化中断先保留现场，纠正输入后重试。若已有配置漂移或丢失文件，保留人工修改并恢复匹配快照。切换域名、开启写管理、外部数据库和多中继请另建进阶部署副本，在受控停机窗口切换，不能改清单绕过校验。

## 扩展和恢复

- 可选浏览器模式在首次启动前另设 `STARRYDESK_WEB_DOMAIN=client.example.com`。增加独立 HTTPS 站点转发到 21122，参见 nginx-web.conf.example。初始化器加入允许来源和本地中继映射。每台远端中继须另有匹配的原生地址和 WSS URL。两域名模式仍支持桌面 WSS。
- 新的受管节点按[配对式独立 HBBR](../managed-relay/README.zh-CN.md)部署。纯原生节点可使用 IP，WSS 支持外置 Nginx 或可选 Caddy。
- 静态对照组的第二台 Relay 按 Starry 同版本 examples/relay 部署。使用独立 v4 配置将节点加入 relay_servers 与 relay_health.endpoints，分别使用对应遥测文件。仅分发公钥，逐节点验证原生、WSS、排空及实际落点。旧式探测无准入数据，已有会话不会自动迁移。
- 停止写入，执行 `docker compose stop`，保存整个持久根、.env、模板和镜像身份，外库另做一致性备份。用保留权限的副本恢复至空目录，指定新根，在隔离主机或释放端口后启动，检查指纹、实例、代次、用户、设备和登录。禁止新旧程序共写。独立部署继续用根目录 docker-compose.yaml 和匹配配置，先备份后迁移。目标库版本为 325，先在隔离副本中完成迁移和核对，回退必须停写、保全新库并恢复旧整组。

## 内部证书维护

部署后用 `./maintain-control.sh status` 核对 Agent 和 Kessoku 的内部证书。建议在宿主机设置每周定时任务运行 `./maintain-control.sh renew`，有效期剩余 90 天以内会更新 CA 与两端证书，并短暂重启 Agent 和 API。详见[换发、验证及回退](../../docs/operations/CONTROL-ROTATION.zh-CN.md)。公网 HTTPS 证书继续由原反代维护。容器标准输出每个服务最多 5 个 20 MiB 日志分块。

[数据备份、恢复和换机](../../docs/operations/DATA-RECOVERY.zh-CN.md) · [地区路由与跨网选路](../../docs/releases/v3.1.0/GEO-routing-v2.zh-CN.md)
