#!/usr/bin/env python3
"""Fail closed when release identity drifts across source or workflows."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

from check_docs import ROOT, current_release_tag


def validate_migration(tag, before, after, previous, errors):
    release_dir = ROOT / "docs/releases" / tag
    version = tag.removeprefix("v")
    migration = release_dir / "migration.yaml"
    if not migration.is_file():
        errors.append(f"missing release metadata: docs/releases/{tag}/migration.yaml")
    else:
        body = migration.read_text(encoding="utf-8")
        required_metadata = (
            "schema: 1\n",
            "component: kessoku\n",
            f"version: {version}\n",
            f"  from: [{before}]\n",
            f"  to: {after}\n",
            f"  - {previous}\n",
            f"  to: {previous}\n",
            "  mode: restore-only\n",
            '  starry: ">=1.1.16-patch-v1.2.2"\n',
            "  starry_peer_registry_capability: 1\n",
            '  starry: ">=1.1.16-patch-v1.3.0"\n',
            "  starry_peer_registry_capability: 2\n",
        )
        for required in required_metadata:
            if required not in body:
                errors.append(
                    f"docs/releases/{tag}/migration.yaml is missing {required.strip()!r}"
                )
        capabilities = {
            line.removeprefix("  - ")
            for line in body.splitlines()
            if line.startswith("  - ")
        }
        expected_capabilities = {
            "version-json",
            "config-validate",
            "database-status",
            "database-migrate",
            "recover-admin",
            "reset-two-factor",
            "presence-lease-v2",
        }
        if not expected_capabilities.issubset(capabilities):
            errors.append(
                f"docs/releases/{tag}/migration.yaml capabilities are incomplete"
            )


def main() -> int:
    errors: list[str] = []
    try:
        tag = current_release_tag()
    except ValueError as error:
        print(f"release identity error: {error}", file=sys.stderr)
        return 1

    version = tag.removeprefix("v")
    exact_files = {
        ROOT / "resources/version": f"{tag}\n",
    }
    for path, expected in exact_files.items():
        if path.read_text(encoding="utf-8") != expected:
            errors.append(f"{path.relative_to(ROOT)} must equal {expected.strip()}")

    package = json.loads((ROOT / "frontend/admin-web/package.json").read_text(encoding="utf-8"))
    package_lock = json.loads(
        (ROOT / "frontend/admin-web/package-lock.json").read_text(encoding="utf-8")
    )
    for label, actual in (
        ("frontend/admin-web/package.json", package.get("version")),
        ("frontend/admin-web/package-lock.json", package_lock.get("version")),
        (
            "frontend/admin-web/package-lock.json root package",
            package_lock.get("packages", {}).get("", {}).get("version"),
        ),
    ):
        if actual != version:
            errors.append(f"{label} version is {actual!r}, expected {version!r}")

    required_mentions = (
        ROOT / "docker-compose.yaml",
        ROOT / "examples/compose.env.example",
        ROOT / "examples/combined/compose.yaml",
        ROOT / ".github/PROJECT-METADATA.md",
        ROOT / ".github/PROJECT-METADATA.zh-CN.md",
    )
    for path in required_mentions:
        if tag not in path.read_text(encoding="utf-8"):
            errors.append(f"{path.relative_to(ROOT)} does not name {tag}")

    validate_migration("v3.0.7", 312, 313, "3.0.6", errors)
    if tag != "v3.1.0":
        errors.append("expected maintenance candidate v3.1.0")
    validate_migration(tag, 313, 327, "3.0.7", errors)
    for name in ("package.json", "package-lock.json"):
        data = json.loads((ROOT / "frontend/web-client" / name).read_text())
        if data["version"] != version or ("lock" in name and data["packages"][""]["version"] != version):
            errors.append(f"frontend/web-client/{name} must name {version}")
    info = (ROOT / "internal/buildinfo/info.go").read_text()
    if not re.search(r'Version\s*=\s*"3\.1\.0"', info) or "uint(327)" not in info:
        errors.append("buildinfo must identify 3.1.0 and database 327")
    release_dir = ROOT / "docs/releases" / tag
    for name in (
        f"RELEASE-NOTES-{tag}.md",
        f"RELEASE-NOTES-{tag}.zh-CN.md",
        f"MIGRATION-{tag}.md",
        f"MIGRATION-{tag}.zh-CN.md",
    ):
        if not (release_dir / name).is_file():
            errors.append(f"missing release document: docs/releases/{tag}/{name}")

    for path in (
        ROOT / "docs/releases/CHANGELOG.md",
        ROOT / "docs/releases/CHANGELOG.zh-CN.md",
        ROOT / "docs/operations/LOCAL-MAINTENANCE-CLI.md",
        ROOT / "docs/operations/LOCAL-MAINTENANCE-CLI.zh-CN.md",
    ):
        if not path.is_file():
            errors.append(f"missing release support document: {path.relative_to(ROOT)}")

    first_changelog_line = (ROOT / "debian/changelog").read_text(
        encoding="utf-8"
    ).splitlines()[0]
    if not first_changelog_line.startswith(f"rustdesk-api-kessoku ({version}-1) "):
        errors.append(f"debian/changelog does not begin with {version}-1")

    for relative in (".github/workflows/build.yml", ".github/workflows/release.yml"):
        workflow = (ROOT / relative).read_text(encoding="utf-8")
        if re.search(r'test "\$release_tag" = v\d+\.\d+\.\d+', workflow):
            errors.append(f"{relative} hard-codes a release tag")
        if re.search(r"docs/releases/v\d+\.\d+\.\d+/RELEASE-NOTES-v", workflow):
            errors.append(f"{relative} hard-codes a release-document directory")

    if errors:
        for error in errors:
            print(f"release identity error: {error}", file=sys.stderr)
        return 1
    print(f"release identity OK: {tag}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
