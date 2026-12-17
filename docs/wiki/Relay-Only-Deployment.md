# Standalone relay

For managed relays use examples/managed-relay with Kessoku 3.1.0 and a pairing-capable Starry 1.4.0. Generate the code and template from Node management. The static setup below is an internal compatibility reference.

For managed relays use [pairing](https://github.com/q1ngyang/rustdesk-api-kessoku/tree/v3.1.0/examples/managed-relay). This guide describes a standalone static relay using Starry 1.4.0.

For managed relays use [pairing](https://github.com/q1ngyang/rustdesk-api-kessoku/tree/v3.1.0/examples/managed-relay). This guide describes a standalone static relay using Starry 1.4.0.
2. Pair native TCP 21117 with WSS /ws/relay on 21119 of this same HBBR. Restrict /ws/telemetry in nginx.conf.example to the center source address. Place the protected telemetry file in the directory mounted at /root and set RELAY_TELEMETRY_SECRET_FILE to its container path. Provision the same file privately on the center. Run `docker compose config --quiet` and `docker compose up -d`.
3. On an advanced standalone center add the relay to v4 relay_servers and websocket_signal.relay_health.endpoints with the same native address, wss://relay-1.example.com/ws/telemetry and the local telemetry_secret_file. Add relay-wss-urls for WebClient. Validate, plan, apply and read back. Stage changes on a separate copy if starting from the read-only combined setup.
4. In Server Control check native, WSS, Mixed and admission by center. Expand for history, gaps, rejections and restarts. With quality disabled a legacy /ws/relay check can establish reachability only. Confirm simulated choices with real connections. Set RELAY_DRAINING_FILE before maintenance and verify new sessions move while established ones still work. Remove the marker and wait for fresh readings before retesting.
