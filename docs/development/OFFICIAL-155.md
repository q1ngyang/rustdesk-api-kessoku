# Kessoku stable-line compatibility with official clients

[简体中文](OFFICIAL-155.zh-CN.md) · 2026-12-13 · v3.0.7 `94a72df7` → `884f99e0` → `c80bb0a5` → `05f0a383`

## Two distinct browser disconnects

[Issue #18](https://github.com/q1ngyang/rustdesk-api-kessoku/issues/18) is reproducible. [PR #19](https://github.com/q1ngyang/rustdesk-api-kessoku/pull/19) merged into its original target master at `09177d93`. The target was at v3.0.8 and the web-client directory was identical on both tags. The stable branch picked only the PR commit `6e233dce`.

| Case | Observations |
| --- | --- |
| Authenticated empty plaintext | A receive fixture sent two sealed empty records then TestDelay using paired SecretChannel instances. v3.0.7 failed with `Unsupported application message field(s): none`. #19 advances the receive counter before ignoring empty plaintext. The next message succeeds. Missing ciphertext and unknown nonempty messages still fail. |
| 1.5.5 target with audio, clipboard and file transfer disabled | v3.0.7 and #19 alone both failed with `Expected LoginResponse`. The desktop can announce permissions before the login result. The maintenance code handles [permission notices](WEB-CLIENT-WIRE-SPEC.md) while still requiring successful login. Chrome decoded 1280×900 VP9 and remote clicks [entered 789](web-client-155/web-restricted.png). |
| Keyboard and pointer also disabled | Video remained available and the same actions [left the calculator at zero](web-client-155/web-view-only.png). Permission notices never start optional channels. |
| Default channel settings | Both v3.0.7 and #19 received video from 1.5.5 in short trials. All three variants received video from 1.4.9. The empty record failure was deterministic in the receive fixture only. The reporter's 1.4.4, 1.4.8 and 1.5.0 were not retested. |

Chrome for Testing 151 ran each RemoteClient through a dedicated component page with lab inputs, isolated Starry 1.3.0 and Linux X11 desktops. These checks cover WSS, remote desktop login, video and mouse actions. Account login, admin launch, packaged installation, cross-platform use and endurance remain open. Existing installations need rebuilt and deployed web assets.

## Stable backend changes

* For [official audit retries](https://github.com/rustdesk/rustdesk/blob/c8fcee54fa301850cbe22190e0c2dc38ba4f67bf/src/server/connection.rs#L1642-L1826), commit each connection or file report and its receipt together. A nonce-bearing request receives an empty 200 after commit. Repeating the same body for the same kind, device and nonce within five minutes has one effect. A changed body returns 409. Legacy requests retain the previous JSON response. Native unsigned 64-bit session IDs preserve their decimal digits.
* An empty provider list returns `common-oidc/[]`. Group lists accept current and page, preferring a nonzero page. Ordering is stable and names are resolved from the visible page's group IDs.
* Legacy presence defaults to 60 seconds. Set `rustdesk.legacy-online-timeout-seconds` to 0 or 60–360. A site with a deliberate 300-second idle interval can consider 345 seconds and account for slower offline detection. This setting never extends Presence V2 leases.
* Initialization stops if encrypted two-factor state exists without its original key. Restore the matching backup key.

## Database rollback

Development schema **322** adds `native_audit_receipts`. The stable branch rejects the separate experimental schemas 314–321. The inherited version string alone cannot identify the development build. No release version or channel has been selected.

1. Stop writes. Back up the database, configuration, volumes and matching keys together. Check a copy with the new binary's `database status -c config.yaml --json` and confirm schema 313.
2. Run `database migrate -c config.yaml --json` and check status. The SQLite exercise upgraded 313 to 322. Repeating migration returned `migrated=false`. Integrity and session ID 18446744073709551615 were preserved.
3. For rollback stop the new service and retain the current state separately. Restore 313 and the matching configuration and keys. v3.0.7 reported `newer_than_binary` and `safe_to_start=false` against 322. The restored backup returned current and passed integrity and record checks. Reconcile post-backup writes separately. Live MySQL, PostgreSQL and production recovery remain unverified.

Local checks passed for 20 Go packages, race checks in five packages, 67 browser-client tests, the production frontend build and Swag v1.16.6 regeneration. [CI after merge](https://github.com/q1ngyang/rustdesk-api-kessoku/actions/runs/49011345696) passed documentation, Go tests and race. The admin frontend dependency check and Go scan failed on master. That workflow did not evaluate these local maintenance commits.
