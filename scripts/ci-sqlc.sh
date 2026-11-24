#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-sqlc.XXXXXX")
trap 'rm -rf "$work"' EXIT
cp -R backend/db "$work/db"
cp backend/sqlc.yaml "$work/sqlc.yaml"
# Override the existing tool's /src mount, keeping generation away from the checkout.
docker compose --project-name animal-sos-ci-tools --file infra/compose.dev.yaml   run --rm --no-deps --user "$(id -u):$(id -g)" --volume "$work:/src" sqlc generate
diff -ru backend/internal/generated/sqlc "$work/internal/generated/sqlc"
echo "sqlc bindings match the current schema and queries"
