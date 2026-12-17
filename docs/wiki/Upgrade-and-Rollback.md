# Upgrade and rollback

[简体中文](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Upgrade-and-Rollback)

Kessoku **3.1.0** · Starry **1.4.0** · official RustDesk desktop **1.5.5** or newer. Start with [guided installation](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.md) or review [upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.md).

1. When upgrading from 3.0.7 pause automatic updates, including Watchtower, and stop writes. Back up the database, site, configuration, keys, certificates, server identity and each relay directory. Verify recovery on a separate copy first.
2. Upgrade Starry to 1.1.16-patch-v1.4.0 first, then deploy Kessoku 3.1.0. Schema 313 advances to 327. Check administrator login, public keys, pairing, policy sync, remote control and file audits. Review all other schemas and previews separately.
3. For rollback, stop writes and preserve the 327 state. Restore the original programs and matching complete backup in an empty directory. Changing only the image leaves the wrong schema. Reconcile newer writes separately.

[Backups, migration and rescue](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.md) · [Migration commands and checks](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.md)
