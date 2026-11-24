#!/bin/sh
set -eu
psql -X -v ON_ERROR_STOP=1 --single-transaction -f /migrations/run.sql
# Every migration file must have been applied, including future additions.
for file in /migrations/versions/[0-9]*_*.sql; do
  base=${file##*/}
  number=${base%%_*}
  number=$(printf '%s' "$number" | sed 's/^0*//')
  printf '%s\n' "${number:-0}"
done | sort -n > /tmp/expected
psql -X -At -v ON_ERROR_STOP=1 -c 'SELECT version FROM public.schema_migrations ORDER BY version' > /tmp/actual
diff -u /tmp/expected /tmp/actual
psql -X -v ON_ERROR_STOP=1 -c 'SELECT public.PostGIS_Lib_Version()' >/dev/null
# Replay must preserve both the schema and the recorded application timestamps.
pg_dump --schema-only --no-owner --no-privileges > /tmp/raw-before
sed '/^\\restrict /d; /^\\unrestrict /d' /tmp/raw-before > /tmp/schema-before
psql -X -At -v ON_ERROR_STOP=1 -c 'TABLE public.schema_migrations ORDER BY version' > /tmp/ledger-before
psql -X -v ON_ERROR_STOP=1 --single-transaction -f /migrations/run.sql
pg_dump --schema-only --no-owner --no-privileges > /tmp/raw-after
sed '/^\\restrict /d; /^\\unrestrict /d' /tmp/raw-after > /tmp/schema-after
psql -X -At -v ON_ERROR_STOP=1 -c 'TABLE public.schema_migrations ORDER BY version' > /tmp/ledger-after
diff -u /tmp/schema-before /tmp/schema-after
diff -u /tmp/ledger-before /tmp/ledger-after
# Exercise atomic failure with the real entrypoint against a separate empty DB.
cp -R /migrations /tmp/failing-migrations
last=$(find /tmp/failing-migrations/versions -name '[0-9]*_*.sql' | sort | tail -n 1)
printf '\nSELECT animal_sos_expected_migration_failure();\n' >> "$last"
createdb migration_failure_check
if PGDATABASE=migration_failure_check psql -X -v ON_ERROR_STOP=1 --single-transaction   -f /tmp/failing-migrations/run.sql >/tmp/expected-failure.log 2>&1; then
  echo 'Migration failure did not stop execution' >&2
  exit 1
fi
remaining=$(PGDATABASE=migration_failure_check psql -X -At -v ON_ERROR_STOP=1   -c "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")
[ "$remaining" = 0 ] || { echo 'Failed migration left partial schema' >&2; exit 1; }
dropdb migration_failure_check
echo 'Migrations: complete version coverage, replay and atomic rollback passed'
