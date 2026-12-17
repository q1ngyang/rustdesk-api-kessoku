# 受管中继双端路由 · 安装、试选和回退

适用于 Kessoku 3.1.0 和 Starry 1.4.0。使用[单机安装向导](../../../examples/guided/README.zh-CN.md)时，可直接从第 2 节开始。

## 1. 先启动中心

1. 核对双方版本与 `SHA256SUMS`。已有系统请先暂停自动更新并备份。
2. 按[双域名部署](../../../examples/combined/README.zh-CN.md)复制整份 `examples/combined` 到新目录。使用独立域名、数据根和端口。已有部署先备份，禁止对同一持久目录启动第二个写入者。首次启动前将 `agent.yaml` 中注释的顶层 `fleet_sync_enabled: true` 启用一次。现有实例通过运维部署更新实际 Agent 配置并重载。修改模板不会覆盖已经初始化的运行配置。仍可保留 `write_enabled: false`。
3. 在 `.env` 启用 `KESSOKU_FLEET_INSTANCE=local`，核对中心的控制权限与地理数据库。
4. HBBS 的 `/root` 必须可持久写。保留 `/root/fleet-v1.json` 文件名，含 v2 当前修订、授权身份和撤销信息。按中心配置在 `/root/mmdb` 提供获准使用的 Country、City、ASN 库，可用只读挂载。库不可用时先看“地区路由”中显示的实际字段与状态。后台 IP 归属地库不能替代 HBBS 的库。

```sh
docker compose -f compose.yaml -f compose.fleet.yaml pull
docker compose -f compose.yaml -f compose.fleet.yaml config --quiet
docker compose -f compose.yaml -f compose.fleet.yaml up -d --pull never
docker compose -f compose.yaml -f compose.fleet.yaml ps -a
```

使用原部署说明生成管理员密码并核对安装步骤。中心使用 21115/TCP、21116/TCP+UDP、21118/TCP，中继默认 21117/TCP、21119/TCP，Kessoku 21114 由 HTTPS 入口反代，Agent mTLS 21120 只供内部通信。外部 HTTPS/WSS 证书仍由反代维护。内部身份、信任链及其更新按双域名部署说明处理。二进制部署使用同组 Linux amd64 包及现有配置，先验证命令行版本与数据库状态，按[迁移说明](MIGRATION-v3.1.0.zh-CN.md)更新到 327。程序包不含生产数据库、授权文件或站点私钥。

## 2. 配对后再切换

1. 使用超级管理员打开“服务运维 → 中继节点”，为每台中继生成独立配对码，按[独立 HBBR 部署](../../../examples/managed-relay/README.zh-CN.md)下载 Compose 或配置二进制。节点只需运行 HBBR。纯原生节点可用 IP。需要 WSS 时，每台节点配一条可解析、证书有效的地址，原生端口和 `/ws/relay` 都要到同一台节点。保留该节点自己的数据目录。一次性配对码不写入镜像或日志。
2. 核对逐项检查、心跳、中心修订和准入。首次激活、恢复接入或中心重启后，可能还需下一次签名心跳和路径检查。预览提示“尚未开放新连接”时，先等准入更新再试。单看操作成功或节点在线无法确定新会话的落点。
3. 打开“地区路由”。旧中心会保留国家规则，未授权或缺少地理库会给出提示。只有支持 v2 的中心才提供双端编辑入口。打开编辑器、保存草稿和试选都不会切换协议。旧规则可复制成双向国家规则。对照列出的原默认组，手工核对未匹配和各组耗尽时的动作。v2 的自动选择可能使用旧默认组以外的节点。
4. 先填“节点所在地与网络”。地点未知可留空。输入 `AS` 加数字并按回车，或直接输入正整数。每个 ASN 只能属于一个运营商组。城市可以用名称、地区代码或 GeoNames 数字 ID 查找。可在浏览器本地载入城市 TXT，文件上限 32 MiB，城市目录不上传。选择时核对国家、行政区和数字 ID。
5. 想减少规则时，选择“优先本地”作为未命中动作，再加少数例外。双端同城且同国时优先本市，之后看两端所在国、两端所在洲和其他地区。同层考虑运营商匹配与服务健康。跨国且双方都有合格数据时，更好的第三地线路可以胜出。没有固定优先的国家。观察范围和阈值以[运维说明](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/Fleet-GEO-operations.zh-CN.md)和对应 Starry 构建为准。
6. 例如，上海电信用户控制上海电信设备时，先把运营商实际覆盖的 ASN 加到一组。两端都选中国、上海和该组，勾选“同城”和“同一运营商组”，首组放上海电信节点，备用组放上海其他节点。两端分别设置，单向规则不会自动反转。同一字段多值任选，不同字段同时满足。命中排除项或无法核对排除条件时跳过本规则。永久禁止某中继参与所有受管分配时使用“全局禁用中继”。独立静态池另管。
7. 打开“选路预览”，用端点 IP 或假设条件试算草稿，交换两端再试。选择真实的两种传输。浏览器远控限静态 WSS 白名单。确认候选、代次、剔除原因、样本时间和来源后，验证并检查差异，再应用。首次切换后 v1 写入会被拒绝。“近期分配”显示短期脱敏记录，分配、备用和实际转发分别核对。数据来自 HBBS 内存，默认取 20 条，保留至多 15 分钟，重启可清空。

## 3. 接口和故障处理

管理前缀为 `/api/admin/server-control/v1/instances/{id}/fleet`。需要超级管理员会话，`{id}` 是配置中的实例名。Kessoku 负责用部署配置对应中心 UUID 并组装成员，浏览器不能指定上游地址、身份密钥或伪造线路测量。

| 相对路径 | 输入及用途 |
| --- | --- |
| GET 根路径 | 读取 `revision,synced_revision,last_sync,sync_error,v2_confirmed,nodes,routing,previous_routing,routing_draft,route_warnings` |
| GET `/geo/v2/capabilities` | 核对实际版本、当前修订、可查字段、库状态与传输 |
| POST `/geo/v2/draft`、`validate`、`apply` | 同一 JSON `{revision,policy,sites}`，`sites` 按活跃成员 UUID 索引。保存草稿允许未完成组，发布前在两端校验。应用后以读回修订和确认状态为准 |
| POST `/geo/v2/import?revision=N` | 原始 JSON `{policy,sites}`，保留字节检查重复键，验证后返回待编辑内容。导入不应用。导出的策略文件不含配对码和身份凭据 |
| POST `/geo/v2/simulate` | `{revision,controller,target,browser}`，预览草稿时增加 `draft:{policy,sites}`。每端带 `transport`，另选 `ip` 或 `facts`。只读。输入中的当前静态配置代次由 Kessoku 获取 |
| GET `/geo/v2/decisions?limit=20` | 可选 `decision_id` 精确回查。最大 100 条。用分配编号、修订和三个快照区分真实变化与同输入偏差 |

失败时按 HTTP 状态、问题码、字段路径和请求编号定位。413 缩小配置，422 修改指定项，409 先刷新并核对或合并最新状态，429 等待后重试读取。应用超时先核对 `routing`、两种修订和 `sync_error`，后台会用同一版重试。不要盲目重复提交，也不要用旧版覆盖。旧中心 404 时只能使用未切换实例的 v1 功能。

回退策略时载入上一版，核对当前可用节点，试选并作为新修订提交。撤销会清理当前、上一版和草稿引用。空组须补齐或移除，重配后手动重新分配。回退程序前先隔离同步和受管新连接，等待原租约过期，按同一时点恢复匹配的数据库、配置、Agent、HBBS 身份及状态、节点资料和证书。用最新撤销记录逐台核对，再挑战验证。缺少撤销记录时保持隔离。旧数据库副本不能作为当前授权的依据。

日志跟随原部署的轮转配置。组合示例每个容器最多 5 个 20 MB 文件。同步和草稿事件保留在运维记录中，按原保留策略清理。管理页面不存储输入的两端 IP，运维人员应避免把 IP、私钥和配对码放入自定义名称。
