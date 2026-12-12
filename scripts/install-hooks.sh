#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
if current=$(git config --get core.hooksPath); then
  if [[ "$current" == .githooks ]]; then exit 0; fi
  echo "An existing core.hooksPath is configured. Keep it or integrate the hooks manually." >&2
  exit 1
fi
hooks=$(git rev-parse --git-path hooks)
for hook in "$hooks"/*; do
  case "$hook" in *.sample) continue ;; esac
  if [[ -f "$hook" && -x "$hook" ]]; then
    echo "An executable hook already exists at $hook. Integrate manually." >&2
    exit 1
  fi
done
git config --local core.hooksPath .githooks
