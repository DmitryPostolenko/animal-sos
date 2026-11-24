#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/ci-tools.env
work=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-scan.XXXXXX")
trap 'rm -rf "$work"' EXIT
# Scan the current worktree, including new unignored files, without local secrets,
# build caches, node_modules, native binaries or unrelated ignored worktrees.
git ls-files --cached --others --exclude-standard --deduplicate -z |
  while IFS= read -r -d '' path; do
    if [[ -f "$path" || -L "$path" ]]; then
      printf '%s\0' "$path"
    fi
  done > "$work/files"
mkdir "$work/source"
tar -c --null -T "$work/files" -f "$work/source.tar"
tar -xf "$work/source.tar" -C "$work/source"
case "${1:-}" in
  secrets)
    docker run --rm --network none --read-only \
      --volume "$work/source:/src:ro" "$GITLEAKS_IMAGE" \
      dir /src --no-banner --redact=100 --exit-code=1
    ;;
  dependencies)
    # HIGH/CRITICAL findings fail the gate. Scanner/network failures are nonzero
    # too. Advisory databases remain current, not pinned to the tool image.
    docker run --rm --read-only --tmpfs /tmp:rw,size=1g \
      --volume "$work/source:/src:ro" --volume animal-sos-trivy-cache:/cache \
      "$TRIVY_IMAGE" fs --cache-dir /cache --scanners vuln --include-dev-deps \
      --exit-code 1 --severity HIGH,CRITICAL --timeout 10m /src
    ;;
  *) echo "Usage: $0 secrets | dependencies" >&2; exit 2 ;;
esac
