# Kessoku v3.1.0

Use the [single-host wizard](../../../examples/guided/README.md) to download a consistent backup and restore to an empty directory on the same hostname. For an unmodified combined SQLite deployment, stop the source and run setup export first. The standalone procedure below applies to other layouts. The minimum supported official desktop version is 1.5.5.

Stop writes and back up the 3.0.7 database, config, data and keys together. Verify 313 on a copy before migrating to 327 for native_audit_receipts, managed fleet tables and dual-endpoint routing. Review 314–321 and preview installs separately. Never downgrade in place. For rollback stop writes, preserve 327, restore the matching 313 backup and binary, and reconcile later writes separately.

## Standalone procedure

Stop old writers and copy the full working directory, database, certificates, public key, TOTP key and configuration. Copy SQLite including WAL after shutdown or use a consistent external database backup. Restore in isolation. Check administrator access, bindings, audit and peer counts. Keep the original components and access policy.

```sh
./kessoku-api version --json
./kessoku-api config validate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
./kessoku-api database migrate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
```

Expect empty on a blank database, upgrade_required on 313 and current on 327. A repeat returns migrated=false. Experimental schemas 314–321 return invalid. Schemas above 327 return newer_than_binary. Both cases exit with code 5. Missing configuration exits 3 and connection failure exits 4. Use one migration process. Upgrade HBBR, then HBBS with Agent, then Kessoku. Reverse that order for restoration. Keep v3.0.7 away from 327.

For v3.0.8 or Starry 1.3.1 previews inventory provenance, schema, configuration extensions and bindings first. Automatic import is unsupported. Restore the original 2FA key from a matching backup if encrypted records survive. Only after backup and ownership verification use the local maintenance CLI to reset an individual account. Resetting cannot decrypt lost data.

For the internal reference only, migrate 322 on a copy. Do not reuse partial development snapshots of 327. Isolate the managed pool before restoring old backups and reconcile revocations before reconnecting any node.

Upgrading the internal 324 build to 325 adds team announcement text and display mode. Existing sites inherit the personal notice. Stop writes before restoring both the 324 snapshot and its matching binary.

Schema 326 adds per-center Fleet GEO v2 policy, previous policy, draft and acknowledgement fields to 325. Existing centers stay on v1 until an operator switches them. Back up both sides at the same point in time. Before returning to old writers, isolate relay admission and reconcile current revocations.


Schema 327 adds access decisions, account snapshots for new connections and a sync preference to 326. Existing inventory is retained. Earlier sessions remain in admin audits only to avoid assigning records to a later owner. Access control requires Starry peer_access=1.
