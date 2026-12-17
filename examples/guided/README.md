# Guided installation on Linux

[中文操作手册](README.zh-CN.md) · [Migration](../../docs/releases/v3.1.0/MIGRATION-v3.1.0.md)

The guided single-host profile pairs Kessoku 3.1.0 with Starry 1.4.0 and SQLite. Extract `guided-setup-v3.1.0.tar.gz` from the release and enter the `guided` directory. Keep your existing Nginx or use Caddy on the same host network.

## Where to open setup

| Stage | URL | What to do |
| --- | --- | --- |
| Fresh installation | `http://SERVER-IP:21114/` | Generate and apply the proxy configuration, then check HTTPS. |
| HTTPS ready or returning to setup | `https://YOUR-DOMAIN/_setup/` | Verify the domain. Generate a fresh code on the server, then create the administrator or import a backup into an empty site. |
| Normal use | `https://YOUR-DOMAIN/dash/` | Sign in. Reopen `/_setup/` for maintenance and backups. |

Start the guided profile below. The standalone API command does not start this wizard. For Docker run `docker compose exec kessoku ./kessoku-api setup code` from the Compose directory. For binaries run `./kessoku-api setup code` from a second terminal in the same directory as the service, with the same user and home path. The code is shown in the terminal. After verification the HTTP port closes. Keep the volume and use the HTTPS setup URL. If 21114 is private, run `ssh -N -L 31114:127.0.0.1:21114 USER@SERVER-IP` on your workstation and open `http://127.0.0.1:31114/` for the first step.

## Start the guided profile

```sh
cp -n .env.example .env
docker compose up -d --build
docker compose ps
```

The local image runs unprivileged and stores the site in a named volume at `/app/deployment`. No access to the Docker socket is required. For a binary installation place `kessoku-api`, `resources/`, `hbbs`, `hbbr`, `rustdesk-utils` and `starry-control-agent` together and start `./kessoku-api setup`. To manage it with [systemd](kessoku.service), create the kessoku account, grant it write access to `/opt/kessoku/deployment` and install the unit. A custom `--home` must be used consistently across commands.

1. Open `http://SERVER-IP:21114` from an administrative network. Generate the proxy configuration, apply it on the host and check HTTPS. Use a public hostname and route TLS to `127.0.0.1:21124` with the correct Host, scheme and client IP. Route `/ws/id` to 21118 and `/ws/relay` to 21119. Restrict `/ws/telemetry` on 21119 to the host, and resolve the relay hostname to loopback on the center. Expose TCP 443 and 21115–21117 plus UDP 21116, and TCP 80 if needed by your proxy. Keep 21118–21126 private.
2. Verify the hostname in your browser. Run `docker compose exec kessoku ./kessoku-api setup code` or `./kessoku-api setup code`. A code works once within 15 minutes. Verifying it over HTTPS closes the public installation listener. Use `https://YOUR-DOMAIN/_setup/` to return later.
3. Create an administrator, or restore a trusted portable backup to an empty site on the same hostname. Choose all components, a separate relay or an existing server. Supply a separate HTTPS host pointing to 21122 for the optional browser client. The site can use local authorized MMDB files, or the default GitHub source shown during installation. Verify the center, logs and client connections. Additional relays can be paired from the dashboard.
4. Schedule downtime to download a backup before upgrading. Local relayed sessions disconnect while services pause. Protect ZIP archives offline with encryption. They include identities and keys. Back up remote relay directories and proxy configuration separately. The upload limit is 2 GiB compressed and 8 GiB expanded. Stop the source before cutting over. Test the new instance before retiring the old one.
5. Update both image references, fetch the approved images and rebuild with `docker compose up -d --build`. Keep the data volume. For binary installations replace the binaries and resources while stopped. A changed executable triggers a pre-migration backup. The latest three automatic archives are retained. Roll back by restoring a matching pre-upgrade backup in a clean directory with the original software.

For a stopped, unmodified [combined SQLite deployment](../combined/README.md) run `./kessoku-api setup export --home /path/to/deployment --output /private/site.zip` with read access to all files. Keep the original ID and Web hostnames and their proxy routes. Other deployments require the standalone migration procedure.

If the proxy fails, stop the service and run `./kessoku-api setup --rescue` or `docker compose run --rm --no-deps kessoku ./kessoku-api setup --rescue`. Forward `ssh -L 21114:127.0.0.1:21114 user@host` and open `http://127.0.0.1:21114/dash/`. Resume normal startup after repair.


## Open the web client

After enabling the built-in client, sign in to the HTTPS workspace as a member or administrator. Choose **Web client** in your personal workspace, or select **Connect** next to a recent device on the overview. Allow the popup and enter the remote device password. **Open web client separately** takes you to the independent sign-in page. Launch controls are hidden when the service is disabled.

An IP address, rescue HTTP endpoint or different hostname cannot issue a browser connection grant. Copy the device ID and sign back in at the configured HTTPS workspace. Check DNS, certificates, the forwarded Host and WebSocket upgrades. Set `web-client.api-origin` to the workspace origin and `web-client.public-origin` to the separate client origin. Include non-default ports and omit paths and trailing slashes. Proxy the client site to loopback port 21122.

For WebSocket on stock RustDesk 1.5.5, use the ID server hostname that serves `/ws/id`, the HTTPS API origin and the server public key. Leave Relay Server empty for managed routing. Relay hostnames must serve `/ws/relay`. Entering a numeric IP can select plain WebSocket and a different path. The web client uses WSS relay. Test WebRTC between desktop clients.

## Location data and device access

Choose download in the services step to edit the three HTTPS file URLs for Country, City and ASN. The defaults point to [P3TERX/GeoLite.mmdb](https://github.com/P3TERX/GeoLite.mmdb/). Check licensing and connectivity from the center. Starry downloads at startup and updates weekly. You can restore the defaults, upload local files or skip this step. Check file readiness on the final screen. Kessoku’s own IP location settings are separate.

Set the ID server, public key and API server in RustDesk. A registered client that reports to this API appears in the managed device list even when signed out. Signing in is required for personal history. Administrators can filter by sign-in state, add devices to address books and manage access within their scope. Super administrators can open connection and file audits from the device and review access changes in the operations log.

Device access control is optional and independent of configuration writes. Enable it in the wizard for a local center. For an existing guided site, stop the service, back it up, set `peer_access` to `true` in `deployment/live/site.json` and restart. On standalone centers set the top-level `peer_access_enabled: true` in each compatible Starry 1.4.0 Agent configuration and restart the Agent. Check pending centers and retry. Wait for the client to register again after unblocking.

A block prevents registration and new connections **to** the device. Existing sessions may continue. Independent outgoing calls from stock clients can lack a verifiable source and may still succeed. Use network access controls when bidirectional isolation is required.

## Reverse proxy and local relay monitoring

Select one of the eight installer languages in the header. Switching languages preserves the form. Use the Continue button after the HTTPS check to carry the selection through verification and into the workspace.

If you used an earlier development build, regenerate the Nginx or control panel snippet. Each WebSocket location, including `/ws/id`, needs `proxy_set_header X-Forwarded-Proto https;`. Setting it only on `location /` can leave desktop sessions working over relay while skipping WebRTC. Reload the validated configuration, then reconnect both clients.

The center contacts the local relay at the admin hostname through the loopback-only `/ws/telemetry` endpoint. For a binary installation add `127.0.0.1 desk.example.com` to the center’s `/etc/hosts`. Docker containers have their own hosts file. Merge this block into `compose.override.yaml` alongside `compose.yaml`. Substitute your hostname and run `docker compose up -d` before installation or during a maintenance window. Leave public DNS pointing at the public IP.

```yaml
services:
  kessoku:
    extra_hosts:
      - "desk.example.com=127.0.0.1"
```

Keep the data volumes, proxy sites, certificates and host mappings of external relays separately. Verify native and WSS status on each restored relay. If only native is available, check the relay domain’s `/ws/relay` route and wait for the next health check. These external files are outside the center backup.


## Check a managed device

An official client can register with the center and report its information without signing into an account. In the managed device list open the device menu and check its access state. Compatible centers report whether it can receive connections over WebSocket or the native transport. After lifting a block, wait for the client to register again and refresh. A missing response is shown separately. In compatibility mode a block stops registration and incoming calls. Official clients may still initiate file transfers or remote control. Existing connections may continue.

The personal workspace shows incoming and outgoing desktop sessions attributable to the signed-in account. The optional recent connections address book lists up to 50 distinct outgoing targets and omits the current client. Turning off sync hides the shared view after refresh and preserves the account history.
