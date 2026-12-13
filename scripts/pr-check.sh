#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
export GIT_NO_REPLACE_OBJECTS=1
if [[ -n ${TMPDIR:-} && $TMPDIR != /* ]]; then
  export TMPDIR="$PWD/$TMPDIR"
fi

base_ref=${PR_BASE:-refs/remotes/origin/main}
if [[ -z ${PR_BASE:-} ]] && ! git show-ref --verify --quiet "$base_ref"; then
  base_ref=refs/heads/main
fi

check_commit() (
  local commit=$1 scope=mobile base merge_base
  echo "Checking commit $commit"
  # Keep the path in the subshell so EXIT can still read it after Bash unwinds locals.
  snapshot=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-pr.XXXXXX")
  trap 'rm -rf -- "$snapshot"' EXIT
  trap 'exit 1' HUP INT TERM

  # Resolve attributes and materialize files from a private index, including
  # tracked paths that an archive could omit via export-ignore.
  mkdir "$snapshot/source"
  export GIT_INDEX_FILE="$snapshot/index" GIT_WORK_TREE="$snapshot/source"
  git -c core.splitIndex=false read-tree "$commit"
  git checkout-index --all

  if base=$(git rev-parse --verify --quiet --end-of-options "$base_ref^{commit}") &&
     merge_base=$(git merge-base "$base" "$commit"); then
    git diff --check "$merge_base" "$commit" --
    if git diff --quiet --no-renames "$merge_base" "$commit" -- \
        mobile/ scripts/with-mobile-env.sh scripts/ci-mobile.sh; then
      scope=server
    else
      # Only status 1 means changes. Other errors must stop the push.
      [[ $? == 1 ]] || exit 1
    fi
  else
    echo "No common base with $base_ref. Including mobile checks." >&2
    git diff-tree --root --check -r -m "$commit" --
  fi

  # Do not point tools in the snapshot back at the developer's checkout.
  while read -r variable; do
    unset "$variable"
  done < <(git rev-parse --local-env-vars)
  cd "$snapshot/source"
  ./scripts/pr-check-suite.sh "$scope" </dev/null
)

if (( $# == 0 )); then
  head=$(git rev-parse --verify 'HEAD^{commit}')
  check_commit "$head"
elif [[ $# == 1 && $1 == --pre-push ]]; then
  seen=" "
  while read -r _ oid destination _; do
    [[ $destination == refs/heads/* && ! $oid =~ ^0+$ ]] || continue
    [[ $oid =~ ^[0-9a-f]+$ ]] || exit 1
    [[ $seen != *" $oid "* ]] || continue
    seen+="$oid "
    check_commit "$oid" </dev/null
  done
else
  echo 'Usage: scripts/pr-check.sh [--pre-push]' >&2
  exit 2
fi
