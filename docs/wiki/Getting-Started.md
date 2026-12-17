# Getting started

**English** | [简体中文](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/ZH-CN-Getting-Started)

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

[Installation, backups and rescue](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/examples/guided/README.md) · [Upgrade and rollback](https://github.com/q1ngyang/rustdesk-api-kessoku/blob/v3.1.0/docs/releases/v3.1.0/MIGRATION-v3.1.0.md). Retain the `/app/deployment` volume. Stop writes and back up existing systems before upgrading.

## Install the standalone API and admin console

This guide deploys Kessoku for an existing HBBS/HBBR installation. If no
HBBS/HBBR exists yet, use the
[complete Kessoku + Starry tutorial](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Complete-Deployment). It intentionally
keeps strict connection enforcement and Starry configuration writes disabled
until their separate acceptance steps are complete.

## Prerequisites

- Linux amd64 with a supported Docker Engine and Compose plugin;
- a running RustDesk ID Server and Relay Server;
- the public `id_ed25519.pub` value from that server;
- public HTTPS names for the Kessoku API and its separate browser-client site;
- certificate-valid `/ws/id` and `/ws/relay` endpoints when the built-in
  browser client is enabled; and
- a database backup when upgrading an existing API deployment.

## Prepare and validate

```sh
cp examples/compose.env.example .env
cp examples/config.docker-builtin.yaml config.yaml
sudo install -d -m 0700 -o 65534 -g 65534 data/kessoku secrets
sudo openssl genpkey -algorithm ED25519 \
  -out secrets/kessoku-access-ed25519.pem
openssl rand -base64 24 | sudo tee secrets/bootstrap-admin-password >/dev/null
sudo chown 65534:65534 secrets/*
sudo chmod 0600 secrets/*
vi .env config.yaml

docker compose --env-file .env -f docker-compose.yaml config
docker compose --env-file .env -f docker-compose.yaml config --quiet
```

Review the resolved image, bind address, public API URL, ID/Relay addresses,
public server key, and persistent paths. Do not continue with placeholder
values.

## Start the API

```sh
docker compose --env-file .env -f docker-compose.yaml pull
docker compose --env-file .env -f docker-compose.yaml up -d
docker compose --env-file .env -f docker-compose.yaml ps
docker compose --env-file .env -f docker-compose.yaml logs --tail 100 kessoku-api
docker compose --env-file .env -f docker-compose.yaml exec kessoku-api \
  ./kessoku-api reset-admin-pwd \
  --password-file /run/secrets/bootstrap-admin-password
```

Kessoku does not log a reusable initial credential. Move the value in the
bootstrap file directly to an approved password manager, open
`https://your-api.example/dash/`, sign in, rotate the password, and delete the
host secret file. Configure one supported RustDesk client with the same API
Server, ID Server, and server public key, then verify login, address-book
access, logout, and login again.

## Enable optional integrations

1. Verify and back up database version 312 together with the TOTP key and media directory.
2. Configure Ed25519 access-token keys and enable Kessoku authentication.
3. Start the internal JWKS/introspection listener on private mTLS.
4. Deploy the matching Starry release with authentication `off`, then `audit`.
5. Start the Control Agent read-only.
6. Complete supported-client and rollback acceptance before `enforce` or writes.

See [Connection Authentication](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Connection-Authentication),
[Starry Control](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Starry-Control), and
[Operations and Verification](https://github.com/q1ngyang/rustdesk-api-kessoku/wiki/Operations-and-Verification).
