#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-pr-test.XXXXXX")
trap 'rm -rf "$work"' EXIT
work=$(cd "$work" && pwd -P)
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset PR_BASE
while read -r name; do
  unset "$name"
done < <(git rev-parse --local-env-vars)

mkdir -p "$work/repo/scripts" "$work/repo/.githooks" "$work/repo/mobile"
cp .githooks/pre-push "$work/repo/.githooks/"
cp scripts/pr-check.sh "$work/repo/scripts/"
cd "$work/repo"
git init -q --initial-branch=feature --template=
git config user.name 'Test Fixture'
git config user.email 'fixture@example.invalid'
export PR_TEST_DIR="$work"
export TMPDIR="$work/temporary files"
mkdir "$TMPDIR"

assert_no_snapshot() {
  # Also catch early errors that occur before the stand-in suite records its path.
  if [[ -n $(find "$TMPDIR" -name 'animal-sos-pr.*' -print) ]]; then
    echo 'A snapshot survived the revision check' >&2
    exit 1
  fi
}

cat >scripts/pr-check-suite.sh <<'SUITE'
#!/usr/bin/env bash
set -euo pipefail
test "$#" = 1
test ! -e mobile/local.properties
test ! -e untracked
echo "$PWD" >>"$PR_TEST_DIR/snapshots"
printf '%s %s\n' "$1" "$(cat revision)" >>"$PR_TEST_DIR/calls"
test "$(cat revision)" != bad
SUITE
chmod +x scripts/pr-check-suite.sh

commit_revision() {
  echo "$1" >revision
  git add .
  git commit -qm "test: $1"
}

expect_calls() {
  printf '%s\n' "$@" | sort >"$work/expected"
  sort "$work/calls" | diff -u "$work/expected" -
  while read -r snapshot; do
    if [[ -e "$snapshot" ]]; then
      echo "Snapshot still exists: $snapshot" >&2
      exit 1
    fi
  done <"$work/snapshots"
  assert_no_snapshot
  : >"$work/calls"
  : >"$work/snapshots"
}

echo mobile/local.properties >.gitignore
echo original >mobile/source
commit_revision base
base=$(git rev-parse HEAD)
zero=${base//?/0}
commit_revision server
server=$(git rev-parse HEAD)
scripts/pr-check.sh
expect_calls 'mobile server'
git branch main "$base"
scripts/pr-check.sh
expect_calls 'server server'

echo changed >mobile/source
commit_revision mobile
mobile=$(git rev-parse HEAD)
commit_revision follow-up
tip=$(git rev-parse HEAD)
scripts/pr-check.sh
expect_calls 'mobile follow-up'
PR_BASE="$mobile" scripts/pr-check.sh
expect_calls 'server follow-up'

# Only the remote base changed mobile relative to the server commit.
git update-ref refs/remotes/origin/main "$mobile"
PR_BASE=missing scripts/pr-check.sh
expect_calls 'mobile follow-up'
commit_revision bad
bad=$(git rev-parse HEAD)
echo staged >revision
git add revision
echo fixed >revision
echo ignored >mobile/local.properties
echo local >untracked

.githooks/pre-push origin . <<REFS
(delete) $zero refs/heads/obsolete $bad
refs/tags/test $bad refs/tags/test $zero
refs/heads/server $server refs/heads/server $zero
refs/heads/alias $server refs/heads/alias $base
refs/heads/feature $tip refs/heads/feature $base
REFS
expect_calls 'server server' 'server follow-up'

if .githooks/pre-push origin . <<REFS
refs/heads/feature $bad refs/heads/feature $tip
refs/heads/server $server refs/heads/server $zero
REFS
then
  echo 'Accepted a broken commit with an uncommitted fix' >&2
  exit 1
fi
expect_calls 'server bad'
if .githooks/pre-push origin . 2>"$work/missing.log" <<REFS
refs/heads/missing ${base//?/f} refs/heads/missing $zero
REFS
then
  echo 'Accepted an unknown branch commit' >&2
  exit 1
fi
test ! -s "$work/calls"
assert_no_snapshot

# Verify Git actually blocks a push. Only the disposable local receiver is used.
git init -q --bare --template= "$work/receiver"
git config --local core.hooksPath .githooks
git push -q "$work/receiver" "$server:refs/heads/example"
expect_calls 'server server'
if git push -q "$work/receiver" HEAD:refs/heads/example 2>"$work/rejected.log"; then
  echo 'The bad commit reached the local receiver' >&2
  exit 1
fi
expect_calls 'server bad'
test "$(git --git-dir="$work/receiver" rev-parse refs/heads/example)" = "$server"
test "$(git show :revision)" = staged
test "$(cat revision)" = fixed
test "$(cat mobile/local.properties)" = ignored
test "$(cat untracked)" = local
echo 'Local PR snapshot checks passed'
