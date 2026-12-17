# Kessoku 3.1.0

[简体中文](RELEASE-NOTES-v3.1.0.zh-CN.md) · [Guided installation](../../../examples/guided/README.md) · [Upgrade and recovery](MIGRATION-v3.1.0.md)

**Before upgrading from 3.0.7, pause automatic updates such as Watchtower, stop writes and take a complete backup.** Database schema 313 advances to 327. Switching back to the old image alone cannot undo the migration. To roll back, restore the original programs and matching backup into a clean directory. Check the schema separately for 3.0.8 previews or development snapshots.

The server packages target Linux amd64. Use Starry **1.1.16-patch-v1.4.0** and official RustDesk desktop **1.5.5** or later. Earlier clients are unsupported. Kessoku 3.0.9 and Starry 1.3.3 were internal builds. No intermediate installation is required.

## New installations

Start with [Docker Compose](../../../examples/guided/README.md). For a binary deployment, place the four matching Starry programs alongside Kessoku and run `./kessoku-api setup`. Running the API alone does not start setup.

1. Open `http://SERVER-IP:21114/` from a trusted management network. Configure Nginx, a hosting panel or Caddy. Close public access to the setup port once HTTPS works.
2. Continue at `https://YOUR-DOMAIN/_setup/`. Run `docker compose exec kessoku ./kessoku-api setup code` for Compose or `./kessoku-api setup code` for binaries. Create an administrator or import a setup backup into an empty site.
3. Configure the ID server and relays. Choose the supplied location database links, edit the URLs, upload files or defer this step. The optional web client needs a separate HTTPS hostname. Sign in at `https://YOUR-DOMAIN/dash/`.

## Highlights

- **Personal workspace.** View outgoing and incoming sessions. A read-only recent address book syncs up to 50 outgoing devices to clients using the same account by default. Turning sync off preserves audit records and saved devices. Signing in later does not claim anonymous history.
- **Web client.** Connect from the overview, recent devices, address books or the dedicated page. Launch grants require the configured HTTPS workspace. Browsers use approved static WSS relays. Desktop clients support WebRTC and managed geographic routing.
- **Devices and audit.** Authorized administrators can discover registered devices that have no signed-in user, check admission, review remote control and file reports, and manage devices and address books. An unexpected exit can leave an audit without a closing receipt. Verify file integrity on the receiving device.
- **Relay operations.** Pair independent relays with one-time codes. Review quality, traffic and versions. Each node has its own billing day and time zone, with a calendar month by default. The overview uses a rolling 30-day total.
- **Routing.** Set controller, target or bidirectional matches by region, city, provider and ASN, including exclusions. Empty policies gain automatic selection when a compatible center acknowledges active managed relays. Existing rules, exclusions and drafts are preserved.
- **Administration.** The unified workspace supports eight languages. Improvements cover sign-in and registration challenges, platform settings, center configuration and internal certificate rotation. Relay management and configuration writes have separate permissions.

## Desktop connections

The single-host wizard enables WebRTC signaling on its local HBBS. When upgrading a standalone deployment, test WSS relay traffic first, then set `STARRY_WEBRTC_SIGNAL=true` on HBBS only and restart HBBS. Enable WebSocket and WebRTC on both desktops and leave their manual relay fields empty. To restore the previous policy, remove the variable and restart HBBS.

## Upgrade and limitations

1. Back up databases, configuration, encryption keys, server identities, Agent certificates and every independent relay directory. Use the [offline export procedure](../../../examples/guided/README.md) for older combined installations. Back up external databases, proxies and independent nodes separately.
2. Update the matching Starry components first, then follow the [migration guide](MIGRATION-v3.1.0.md) for Kessoku. Confirm administrator access, public keys, relay pairing and policy synchronization. Test desktop control and file transfer before resuming automation. Drain relays before replacing them. Controlled updates need a working alternative path and a known rollback version.
3. **Blocking has limits.** In compatibility mode, the center prevents recognized blocked devices from registering again or receiving new calls. Stock clients may still initiate remote control or file transfers. Existing sessions may continue. Restored devices must register again.
4. Linux and Windows 1.5.5 were tested on a LAN. Windows used a local WSS bridge. macOS checks covered installer files only. Public NAT and international routing depend on the actual networks, available nodes and measurements. Recovery to direct transport was verified on new calls. Seamless migration of live sessions is unverified.
