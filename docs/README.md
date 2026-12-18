# Documentation index

**English** | [简体中文](README.zh-CN.md)

Start with the [online Wiki](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Home)
for deployment and daily use. This directory also keeps release history,
operations procedures, security design, and developer references organized by
purpose.

Use Starry 1.4.0 and the official RustDesk desktop client 1.5.5 or later.

## Repository layout

| Task | Location |
| --- | --- |
| Start the server or work on the CLI | [cmd/](../cmd/) |
| Shared database, authentication and Starry protocol code | [internal/](../internal/) |
| Trace a request through handlers, services and models | [backend/http/](../backend/http/) · [backend/service/](../backend/service/) · [backend/model/](../backend/model/) |
| Work on the admin console or browser client | [frontend/admin-web/](../frontend/admin-web/) · [frontend/web-client/](../frontend/web-client/) |
| Edit runtime templates or Go configuration code | [conf/](../conf/) · [backend/config/](../backend/config/) |
| Deploy or run locally | [Deployment examples](../examples/README.md) · [Development Compose](../examples/dev/compose.yaml) |
| Build and package | [Linux](../scripts/build/build.sh) · [Windows](../scripts/build/build.bat) · [Debian](../scripts/build/build-deb.sh) · [systemd unit](../debian/systemd/kessoku-api.service) |
| Find database migrations | [Migration guide](releases/MIGRATION.md) · [Historical schemas](releases/migrations/) |
| Review release metadata | [Release status](releases/RELEASE_STATUS) · [Changelog](releases/CHANGELOG.md) |

From the repository root, run `go test ./...` to check the backend and packaging rules. With `swag v1.16.6` installed, run `go generate ./backend` to refresh the API docs. Each frontend has its own lockfile. Run `npm ci` and `npm test` in its directory.

## Deployment guides

- [Guided installation](../examples/guided/README.md)
- [Upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Upgrade-and-Rollback)
- [Kessoku with existing HBBS/HBBR](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Getting-Started)
- [Complete Kessoku + Starry stack](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Complete-Deployment)
- [Relay-only HBBR node](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Relay-Only-Deployment)
- [Nginx and firewall](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Reverse-Proxy-and-Firewall)
- [Container guide](deployment/CONTAINER.md)
- [Browser-client configuration and limitations](deployment/WEB-CLIENT.md)
- [Local S6 and recovery CLI](operations/LOCAL-MAINTENANCE-CLI.md)
- [Presence Lease v2 operations and alerts](operations/PRESENCE-LEASE-V2.md)
- [Adaptive Relay Quality control and compatibility](wiki/Starry-Control.md#adaptive-relay-quality)
- [Release notes and downloads](https://github.com/q1ngyang/rustdesk-api-kessoku/releases)

## Directory map

| Directory | Contents |
| --- | --- |
| [wiki/](wiki/) | Bilingual source pages published to GitHub Wiki |
| [deployment/](deployment/) | Container and browser-client deployment references |
| [operations/](operations/) | Operator and rollback runbooks |
| [security/](security/) | Security model and trust boundaries |
| [releases/](releases/) | Release procedure, checklist, and migration history |
| [development/](development/) | UI design, protocol details, provenance, and documentation maintenance |
| [api/](api/) and [admin/](admin/) | Generated API documentation; keep these paths stable for Go imports |

Runnable deployment templates remain in [examples/](../examples/). Component
READMEs and licence/provenance notices stay with their source code. Root READMEs
remain project entry points; other guides belong under this directory.

See [documentation maintenance](development/DOCUMENTATION.md) before moving
pages or publishing the Wiki.
