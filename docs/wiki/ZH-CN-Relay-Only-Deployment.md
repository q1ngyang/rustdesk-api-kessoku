# 独立 Relay

Kessoku 3.1.0 的受管部署见仓库 `examples/managed-relay`。需要实现配对协议的 Starry 1.4.0，在服务器控制的节点管理页生成码和模板。下方为上一轮静态内测方案。

受管中继请使用[配对流程](https://github.com/q1ngyang/rustdesk-api-kessoku/tree/v3.1.0/examples/managed-relay)。本页介绍独立静态中继，配套 Starry 1.4.0。

受管中继请使用[配对流程](https://github.com/q1ngyang/rustdesk-api-kessoku/tree/v3.1.0/examples/managed-relay)。本页介绍独立静态中继，配套 Starry 1.4.0。
2. 提供原生 TCP 21117，与同机 WSS /ws/relay → 21119 一一对应。使用 nginx.conf.example，遥测路径只允许中心出口。若启用遥测，在挂到 /root 的目录下另存受保护的共享文件，RELAY_TELEMETRY_SECRET_FILE 指向容器内路径，中心在自己的私有路径配置相同文件。执行 `docker compose config --quiet` 和 `docker compose up -d`。
3. 进阶独立中心在 v4 relay_servers、websocket_signal.relay_health.endpoints 加入该节点。端点使用同一原生地址、wss://relay-1.example.com/ws/telemetry 和本机 telemetry_secret_file。浏览器模式补充 relay-wss-urls。按 Starry 配置接口校验、计划、应用并读回。默认联合只读安装应先在独立副本完成配置切换。
4. 在服务器控制按中心查看原生、WSS、Mixed 和准入，展开查看会话趋势、断点、拒绝和重启。质量策略关闭时旧式 /ws/relay 可用于普通路径探测，缺遥测时不推断准入。模拟仅作参考。排空使用 RELAY_DRAINING_FILE，核实新连接改落其他节点与既有会话仍能传输，再停机。移除标记后等新鲜观测并重新实连。
