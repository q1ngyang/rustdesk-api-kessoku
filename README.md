# RustDesk API Kessoku

**English** | [简体中文](README.zh-CN.md)

Kessoku adds account management, device inventory, shared address books and
audit logs to a self-hosted RustDesk deployment. It includes a web admin console
and an optional browser client for remote assistance.

Use your existing RustDesk HBBS and HBBR servers, or pair Kessoku with
[`rustdesk-server-starry`](https://github.com/q1ngyang/rustdesk-server-starry)
for connection authentication, Relay monitoring and configuration management.

[Getting started](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Getting-Started) · [Latest stable release](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest) · [All releases and changes](https://github.com/q1ngyang/rustdesk-api-kessoku/releases) · [Repository layout](docs/README.md#repository-layout) · [Deployment examples](examples/README.md)

## Features

- Pair managed relays with one-time codes. Route by both endpoints, city, network and measured quality. Track per-node billing cycles.
- Open the web client and review sessions from your workspace. Discover devices without account sign-in. Blocking in compatibility mode has limits.

- **Accounts and permissions.** Use passwords, TOTP, LDAP, GitHub, Google or
  OpenID Connect. Limit administrators to specific users, groups and devices.
- **Devices and address books.** Discover signed-in clients automatically,
  sync device details across address books and share selected devices by group.
- **Auditing and maintenance.** Review sign-ins, connections, file transfers
  and admin actions. Use the local CLI to check configuration, migrate the
  database or recover administrator access.
- **Admin console.** Configure branding, switch languages and themes, publish
  announcements and look up IP locations with GeoIP.
- **Browser access.** Connect through a WSS Relay with VP9 video, mouse,
  basic keyboard input and chat. Direct connections, file transfers, clipboard
  sharing and audio require a native client.

## Components

| Component | Responsibility |
| --- | --- |
| Kessoku API | Login, users, address books, devices, token lifecycle, administration, and audit. |
| Embedded `frontend/admin-web/` | Manage users, devices, permissions, branding and announcements. |
| Embedded `frontend/web-client/` | Remote assistance through a dedicated HTTPS origin. |
| Starry HBBS | Connection authentication, Relay allocation, and signalling. |
| Starry Control Agent | Optional mTLS/scoped-JWT API for Relay visibility and safe configuration transactions. |
| Official HBBR | Relay traffic between remote clients. |

The guided profile combines the two images. Separate deployments are also supported. Kessoku communicates with configured Starry
instances through the Control API. The admin console has no shell or Docker
socket access.

## Install on a new server

Prepare Linux amd64, Docker Compose v2, a domain and Nginx or Caddy. Download the `guided-setup-<version>.tar.gz` archive and `SHA256SUMS` from the [stable release](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest) into an empty directory. With a single guided archive present, run the following commands.

```sh
sha256sum --ignore-missing -c SHA256SUMS && tar -xzf guided-setup-*.tar.gz
cd guided
cp -n .env.example .env
docker compose up -d --build
docker compose ps
```

1. Open `http://SERVER-IP:21114/` on a trusted network. Use the wizard to configure your reverse proxy and verify HTTPS.
2. Open `https://YOUR-DOMAIN/_setup/`. When prompted, run `docker compose exec kessoku ./kessoku-api setup code` on the host and enter the code in the browser.
3. Create an administrator or restore a backup into an empty site. Select the center, relays and device controls you need. Open `/dash/` for client settings. The web client requires a separate HTTPS origin.

[Installation, backups and rescue](examples/guided/README.md) · [Upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Upgrade-and-Rollback). Retain the `/app/deployment` volume. Stop writes and back up existing systems before upgrading.

## Standalone API deployment

Use Docker Compose on Linux amd64. In a new directory, download
`docker-compose.yaml`, `compose.env.example`, `config.docker-builtin.yaml` and
`SHA256SUMS` from the [same stable release](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest).
Verify the downloads before using them.

```sh
cp compose.env.example .env
cp config.docker-builtin.yaml config.yaml
```

Follow the [setup guide](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Getting-Started)
to replace the placeholders, create the signing key and bootstrap password,
and set directory permissions. Keep the API and browser client on separate
HTTPS origins. Configure `relay-wss-urls` in `config.yaml`.

```sh
docker compose --env-file .env -f docker-compose.yaml config --quiet
docker compose --env-file .env -f docker-compose.yaml up -d
```

Pin the image digest in production. Before upgrading, read the target release
notes and back up the database, data directory, keys and configuration.
Start Starry authentication in `off` or `audit` mode and keep the Control Agent
read-only until you have tested client connections and rollback.

## Documentation

Browse the [categorized documentation index](docs/README.md) for deployment,
operations, security, release history, and developer references.

| Topic | Document |
| --- | --- |
| First deployment | [Getting started](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Getting-Started) |
| Kessoku + Starry full stack | [Complete deployment](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Complete-Deployment) |
| Remote HBBR-only node | [Relay-only deployment](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Relay-Only-Deployment) |
| GHCR package users | [Container image guide (download)](https://github.com/q1ngyang/rustdesk-api-kessoku/releases/latest/download/CONTAINER.md) |
| Recommended Compose deployment | [Docker deployment](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Docker-Deployment) |
| Nginx and firewall rules | [Reverse proxy and firewall](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Reverse-Proxy-and-Firewall) |
| Configuration | [Configuration reference](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Configuration-Reference) |
| JWT/JWKS/introspection rollout | [Connection authentication](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Connection-Authentication) |
| Starry integration | [Starry control](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Starry-Control) |
| Browser client deployment and exclusions | [Web Client](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Web-Client) |
| Deployment hardening | [Security configuration](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Security-Finding-Closure) |
| Backups and routine checks | [Operations and verification](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Operations-and-Verification) |
| Local S6/maintenance CLI | [Local maintenance CLI](docs/operations/LOCAL-MAINTENANCE-CLI.md) |
| Multi-profile presence leases | [Presence Lease v2 operations](docs/operations/PRESENCE-LEASE-V2.md) |
| Upgrade and rollback | [Upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Upgrade-and-Rollback) |
| Failure diagnosis | [Troubleshooting](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Troubleshooting) |
| 中文文档 | [中文文档主页](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Home) |

The reviewed Wiki source is stored in [`docs/wiki/`](docs/wiki/). Publishing
those pages to GitHub Wiki is a separate release-owner action.

## For maintainers

See the [release process](docs/releases/RELEASE-PROCESS.md) and
[checklist](docs/releases/RELEASE-CHECKLIST.md) for publication requirements.
Local development checks are not permission to publish. Tagging, pushing,
GHCR publication, GitHub Release creation, and Wiki publication require
separate explicit approval.

## Licence and acknowledgement

Kessoku is MIT licensed and is not affiliated with RustDesk. It continues the
work of the upstream `lejianwen/rustdesk-api` contributors. The embedded admin
frontend retains its own reviewed MIT provenance in
[`ADMIN-WEB-PROVENANCE.md`](docs/development/ADMIN-WEB-PROVENANCE.md). The repository-owned Web
Client is MIT licensed; dependency licences are recorded in its release SBOM.
