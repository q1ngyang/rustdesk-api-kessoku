# Install Kessoku and Starry with two domains

For managed Fleet GEO v2, see the [deployment steps in Chinese](../../docs/releases/v3.1.0/Fleet-GEO-operations.zh-CN.md). Use matching images, grant fleet sync on the Agent and include the optional [Compose overlay](compose.fleet.yaml).

For separate containers use Linux amd64, Docker Compose v2, SQLite and an external HTTPS/WSS proxy. New installations can use the [guided setup](https://github.com/q1ngyang/rustdesk-api-kessoku/tree/v3.1.0/examples/guided).

This template uses Kessoku 3.1.0 and Starry 1.4.0. For managed relays enable `fleet_sync_enabled` on the Agent and set `KESSOKU_FLEET_INSTANCE=local` in `.env` before recreating the API. Preserve the data directory. Static configuration writes can stay disabled.

## Prepare the proxy

Point two distinct lowercase DNS names at the host and obtain valid certificates. Use nginx.conf.example or Caddyfile.example in examples/combined, replacing domains and certificate paths before validation. For a panel, create two HTTPS sites, preserve Host and paths and enable WebSocket upgrades. An HTTP bootstrap example is included.

| Example | Loopback port | Purpose |
| --- | --- | --- |
| api.example.com | 21114 | API and /dash/ |
| desk.example.com/ws/id | 21118 | HBBS signalling |
| desk.example.com/ws/relay | 21119 | Same HBBR as 21117 |
| desk.example.com/ws/telemetry | 21119 | Allow only the HBBS source IP, loopback by default |

Expose TCP 443 and 21115–21117 and UDP 21116 to clients. Keep 21118–21122 private. HBBS must reach its own HTTPS endpoint through the ID hostname. Use local DNS for loopback as needed. The services share the host network. A panel in a separate container needs access to the host proxy backends.

## Start once

From the repository root, set the domains in .env. Use an empty persistent root outside synced folders. STARRYDESK_HOME defaults to ./deployment and accepts an absolute path.
```sh
cd examples/combined
cp .env.example .env
# Edit STARRYDESK_API_DOMAIN and STARRYDESK_HBBS_DOMAIN in .env
docker compose config --quiet
docker compose up -d
docker compose ps -a
```

Expect prepare, identity, bind-key, validate, migrate and installed to exit 0. For first login, save a new password to an owner-only temporary file using a password manager and set PRIVATE_FILE to its path. Remove the host file after use. Repeating the command resets the password.
```sh
docker compose exec -T kessoku-api sh -ec '
  umask 077
  trap "unlink /app/runtime/initial" EXIT
  cat > /app/runtime/initial
  ./kessoku-api reset-admin-pwd --config /local/config.yaml --password-file /app/runtime/initial
' < "$PRIVATE_FILE"
```

Sign in as admin at `https://api.example.com/dash/`. In Server Control check Local, generation and fingerprint, then copy the client settings. Use desk.example.com for ID and relay and https://api.example.com for the API. Check DNS, certificates, telemetry access and WS routes if WSS is pending. Retry after the next sample. Verify video and input on two clients. HTTP 101 confirms only the handshake.

## Ownership, extensions and recovery

Under live, prepare creates configuration and credentials in config, api, agent, shared, relay and state. The Starry identity utility initializes hbbs. Bind-key exports only the public key to api. HBBS writes hbbs, Agent 65532 writes state and API 65534 writes data including SQLite, media and the TOTP key. Runtime is ephemeral. Management defaults to read-only. Repeated starts reuse the files. Preserve interrupted installs, correct the cause and retry. On drift or missing files save edits and restore a matching backup. Plan changes to domains, write access, external databases or extra relays on a separate advanced deployment copy. Keep the manifest intact.

- To enable WebClient set STARRYDESK_WEB_DOMAIN to client.example.com before first start. Add a separate HTTPS site on 21122 using nginx-web.conf.example. The initializer adds the origin and local relay mapping. Add a matching WSS URL for each extra native relay. Desktop WSS works with two domains.
- Follow the [managed relay setup](../managed-relay/README.zh-CN.md) for paired nodes. Native-only nodes can use an IP address. WSS can use external Nginx or optional Caddy.
- For a static compatibility test, use Starry examples/relay at the same revision. Share only the public key. In standalone v4 configuration add relay_servers and relay_health.endpoints and corresponding telemetry files. Check native, WSS, drain and actual assignments. Legacy probes lack admission data. Existing sessions stay on their assigned relay.
- Stop writes and run `docker compose stop`. Save the entire persistent root, .env, templates and image IDs plus consistent external database backups. Restore with permissions intact to an empty root on an isolated host. Check fingerprints, instance, generation, users, peers and login. Standalone installations keep the root docker-compose.yaml and their own configuration. Back up first and test the migration to schema 325 on an isolated copy. Stop writes, preserve the new database and restore the entire old set before rollback.

## Internal certificate renewal

Run `./maintain-control.sh status` to check the local Agent and API certificate set. Schedule `./maintain-control.sh renew` weekly on the host. Within 90 days of expiry this rotates the CA and both certificates, briefly restarting the Agent and API only. Use `rotate` for a manual rehearsal and `rollback` to restore the previous unexpired set. See the [operations guide in Chinese](../../docs/operations/CONTROL-ROTATION.zh-CN.md). Keep public HTTPS renewal at your proxy. Container logs are limited to five 20 MiB files per service.
