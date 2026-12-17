# Kessoku v3.0.9

Stop writes and back up the 3.0.7 database, config, data and keys together. Verify 313 on a copy before migrating to 322 for native_audit_receipts. Review 314–321 and preview installs separately. Never downgrade in place. For rollback stop writes, preserve 322, restore the matching 313 backup and binary, and reconcile later writes separately.

## Standalone procedure

Stop old writers and copy the full working directory, database, certificates, public key, TOTP key and configuration. Copy SQLite including WAL after shutdown or use a consistent external database backup. Restore in isolation. Check administrator access, bindings, audit and peer counts. Keep the original components and access policy.

```sh
./kessoku-api version --json
./kessoku-api config validate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
./kessoku-api database migrate --config conf/config.yaml --json
./kessoku-api database status --config conf/config.yaml --json
```

Expect empty on a blank database, upgrade_required on 313 and current on 322. A repeat returns migrated=false. Experimental 314–321 and newer 323 exit 5. Missing configuration exits 3 and connection failure exits 4. Use one migration process. Upgrade HBBR, then HBBS with Agent, then Kessoku. Reverse that order for restoration. Keep v3.0.7 away from 322.

For v3.0.8 or Starry 1.3.1 previews inventory provenance, schema, configuration extensions and bindings first. Automatic import is unsupported. Restore the original 2FA key from a matching backup if encrypted records survive. Only after backup and ownership verification use the local maintenance CLI to reset an individual account. Resetting cannot decrypt lost data.
