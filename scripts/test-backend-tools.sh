#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-hooks.XXXXXX")
trap 'rm -rf "$work"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE
mkdir -p "$work/repo/scripts" "$work/repo/infra"
mkdir "$work/repo/backend" "$work/repo/docs"
cp docs/backend-operation-map.md "$work/repo/docs/"
cp -R backend/{cmd,internal,db,Dockerfile,.dockerignore,.golangci.yaml,.sqlfluff,go.mod,go.sum,sqlc.yaml} "$work/repo/backend/"
cp -R .githooks Makefile commitlint.config.mjs "$work/repo/"
cp scripts/{install-hooks,backend-mocks}.sh "$work/repo/scripts/"
cp infra/{compose.dev.yaml,ci-tools.env} "$work/repo/infra/"
cd "$work/repo"
export COMPOSE_PROJECT_NAME=animal-sos-hook-tests
git init -q
git config --local user.name 'Test Fixture'
git config --local user.email 'fixture@example.invalid'

reject() {
  local pattern=$1
  shift
  if "$@" >"$work/failure" 2>&1; then
    echo "Unexpected success: $*" >&2
    exit 1
  fi
  if ! grep -Fq "$pattern" "$work/failure"; then
    tail -20 "$work/failure" >&2
    exit 1
  fi
  echo "Rejected: $pattern"
}

git config --local core.hooksPath custom
reject 'existing core.hooksPath' make hooks-install
git config --local --unset core.hooksPath
printf '#!/bin/sh\nexit 0\n' >.git/hooks/pre-push
chmod +x .git/hooks/pre-push
reject 'executable hook already exists' make hooks-install
chmod -x .git/hooks/pre-push
make hooks-install
test "$(git config --local core.hooksPath)" = .githooks
printf 'invalid subject\n' >"$work/message"
reject 'type-empty' .githooks/commit-msg "$work/message"
printf 'test: validate local developer checks\n' >"$work/message"
.githooks/commit-msg "$work/message"

git add .
probe=backend/internal/architecture/probe_test.go
printf 'package    architecture\n' > "$probe"
git add "$probe"
printf 'package architecture\n' > "$probe"
reject 'Go files require formatting' git commit -qm 'test: reject unformatted staged input'
git add "$probe"
printf 'package    architecture\n' > "$probe"
git commit -qm 'test: accept the formatted staged version'
test "$(git show "HEAD:$probe")" = "package architecture"
test "$(cat "$probe")" = 'package    architecture'
git restore "$probe"

mock=$(find backend/internal -name 'mock_*_test.go' -type f -print -quit)
printf '\n// drift\n' >> "$mock"
reject 'drift' make mocks-check
git restore "$mock"
printf 'CREATE TABL broken (id int);\n' > backend/db/migrations/9999_bad.sql
reject 'PRS' make sql-lint
rm backend/db/migrations/9999_bad.sql
printf '%s\n' '-- name: EraseAll :exec' 'DELETE FROM public.service_regions;' > backend/db/queries/bad.sql
reject 'bounded-delete' docker compose --file infra/compose.dev.yaml run --rm --no-deps -T sqlc vet
echo 'Local hook and tool checks passed'
