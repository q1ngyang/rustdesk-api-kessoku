# Documentation index

Kessoku **3.1.0** · Starry **1.4.0** · official RustDesk desktop **1.5.5** or newer. Start with [guided installation](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.md) or review [upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.md).

**English** | [简体中文](README.zh-CN.md)

Start with the [online Wiki](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Home)
for deployment and daily use. This directory also keeps release history,
operations procedures, security design, and developer references organized by
purpose.

## Deployment guides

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
