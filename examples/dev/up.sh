#!/bin/sh
set -eu

# Resolve the same Compose file and bind mounts from any working directory.
CDPATH= cd -- "$(dirname -- "$0")/../.."
docker compose -f examples/dev/compose.yaml up -d --build
echo 'docker compose -f examples/dev/compose.yaml logs -f'
echo 'docker compose -f examples/dev/compose.yaml down'
