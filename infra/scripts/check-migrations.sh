#!/bin/sh
# Disposable check database and client-side fixtures only. Never edit mounted migration files.
set -eu
umask 077
export LC_ALL=C
work=$(mktemp -d)
fixture_db=
cleanup() {
  unset PGOPTIONS
  if [ -n "$fixture_db" ]; then dropdb "$fixture_db"; fi
  rm -rf "$work"
}
trap cleanup EXIT

sql() {
  psql -X -Atq -v ON_ERROR_STOP=1 -v VERBOSITY=terse -c "$1"
}

migrate() {
  MIGRATION_SOURCE_DIR="${1:-/migrations/versions}" psql -X -q -v ON_ERROR_STOP=1 \
    -v VERBOSITY=terse --single-transaction -f /migrations/run.sql >/dev/null
}

reject() {
  expected=$1
  shift
  if "$@" >"$work/rejected" 2>&1 || ! grep -Fq "$expected" "$work/rejected"; then
    echo "Expected rejection: $expected" >&2
    cat "$work/rejected" >&2
    exit 1
  fi
}

snapshot() {
  pg_dump --schema-only --no-owner --no-privileges >"$work/raw"
  sed '/^\\restrict /d; /^\\unrestrict /d' "$work/raw" >"$work/schema-$1"
  sql 'TABLE public.schema_migrations ORDER BY version' >"$work/ledger-$1"
}

# Independently hash every real file. Replay must preserve schema, hashes and timestamps.
migrate
sql 'SELECT public.PostGIS_Lib_Version()' >/dev/null
for file in /migrations/versions/*.sql; do
  last=${file##*/}
  version=$(printf '%s' "${last%%_*}" | sed 's/^0*//')
  digest=$(sha256sum "$file")
  printf '%s|%s|f\n' "$version" "${digest%% *}"
done >"$work/expected"
sql 'SELECT version, sha256, legacy_unverified FROM public.schema_migrations ORDER BY version' >"$work/actual"
diff -u "$work/expected" "$work/actual"
snapshot before
migrate

# Changed bytes must prevent even a valid next migration. Reject incomplete or ambiguous input.
versions="$work/versions"
cp -R /migrations/versions "$versions"
next=$(printf '%04d' "$((version + 1))")
printf 'CREATE TABLE public.must_not_apply (id int);\n' >"$versions/${next}_pending.sql"
printf '\n-- altered historical bytes\n' >>"$versions/$last"
reject "Applied migration $version SHA-256 mismatch" migrate "$versions"
mv "$versions/$last" "$work/altered"
reject 'version gap' migrate "$versions"
mv "$versions/${next}_pending.sql" "$work/pending"
reject "Missing applied migration $version" migrate "$versions"
cp "/migrations/versions/$last" "$versions/$last"
cp "$versions/$last" "$versions/${last%%_*}_duplicate.sql"
reject 'duplicate key' migrate "$versions"
mv "$versions/${last%%_*}_duplicate.sql" "$versions/zz-unexpected"
reject 'Unexpected migration filename' migrate "$versions"
mv "$versions/zz-unexpected" "$work/unexpected"
snapshot after
diff -u "$work/schema-before" "$work/schema-after"
diff -u "$work/ledger-before" "$work/ledger-after"

# A failure in the final real script must roll back the preceding versions and the ledger.
createdb "migration_check_${work##*.}"
fixture_db="migration_check_${work##*.}"
export PGDATABASE="$fixture_db"
printf '\nSELECT animal_sos_expected_migration_failure();\n' >>"$versions/$last"
reject 'animal_sos_expected_migration_failure' migrate "$versions"
empty_database() {
  [ "$(sql "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")" = 0 ]
}
empty_database

# A non-superuser can use the client-side source. Transaction control and psql commands cannot run.
export PGOPTIONS='-c role=pg_database_owner'
[ "$(sql 'SELECT current_user')" = pg_database_owner ]
tiny="$work/tiny"
mkdir "$tiny"
printf 'CREATE TABLE public.partial (id int); COMMIT;\n' >"$tiny/0001_original.sql"
reject 'transaction commands' migrate "$tiny"
empty_database
printf '%s\n' '\echo not-sql' >"$tiny/0001_original.sql"
reject 'syntax error' migrate "$tiny"
empty_database

# The original ledger has no historical digest. Do not replay, backfill or change its timestamp.
sql "CREATE TABLE public.schema_migrations (
       version integer PRIMARY KEY CHECK (version > 0),
       applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP);
     INSERT INTO public.schema_migrations VALUES (1, '2000-01-01 00:00:00Z')"
printf 'SELECT must_never_reapply();\n' >"$tiny/0001_original.sql"
printf 'CREATE TABLE public.new_data (id int);\r\nINSERT INTO public.new_data VALUES (7);' >"$tiny/0002_new.sql"
digest=$(sha256sum "$tiny/0002_new.sql")
for run in upgrade replay; do
  migrate "$tiny" 2>"$work/$run"
  grep -Fq 'legacy-unverified migrations: 1' "$work/$run"
  [ "$(sql "SELECT sha256 IS NULL AND legacy_unverified AND applied_at = '2000-01-01 00:00:00Z'
            FROM public.schema_migrations WHERE version = 1")" = t ]
  [ "$(sql 'SELECT sha256, legacy_unverified FROM public.schema_migrations WHERE version = 2')" = "${digest%% *}|f" ]
  [ "$(sql 'TABLE public.new_data')" = 7 ]
done
reject 'migration_digest_origin' sql 'UPDATE public.schema_migrations SET sha256 = NULL WHERE version = 2'
printf '\n' >>"$tiny/0002_new.sql"
reject 'Applied migration 2 SHA-256 mismatch' migrate "$tiny"
sql 'UPDATE public.schema_migrations SET version = 3 WHERE version = 2'
reject 'ledger has a version gap' migrate "$tiny"
sql 'UPDATE public.schema_migrations SET version = 2 WHERE version = 3;
     ALTER TABLE public.schema_migrations DROP CONSTRAINT migration_digest_origin'
reject 'Incomplete migration integrity metadata' migrate "$tiny"
sql 'ALTER TABLE public.schema_migrations DROP COLUMN sha256'
reject 'Incomplete migration integrity metadata' migrate "$tiny"
echo 'Migrations: exact digests, replay, drift and gap rejection, rollback, legacy adoption and metadata guards passed'
