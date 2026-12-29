#!/bin/sh
set -eu

# Accept the same simple target names as the isolated restore tool.
case "${PGDATABASE:-}" in
    ''|postgres|template0|template1|[!a-z]*|*[!a-z0-9_]*)
        printf '%s\n' 'Expected a simple application database name.' >&2
        exit 1
        ;;
esac
if [ "${#PGDATABASE}" -gt 63 ]; then
    printf '%s\n' 'Database name is too long.' >&2
    exit 1
fi

# These values go only into the client process environment, never into arguments.
PGPASSWORD="$(cat /run/secrets/postgres-admin-password)"
RUNTIME_DB_PASSWORD="$(cat /run/secrets/database-runtime-password)"
if [ -z "$PGPASSWORD" ]; then
    printf '%s\n' 'PostgreSQL administrator password file is empty.' >&2
    exit 1
fi
case "$RUNTIME_DB_PASSWORD" in
    *[!0-9a-f]*|'')
        printf '%s\n' 'Database runtime password must be 32 bytes encoded as lowercase hex.' >&2
        exit 1
        ;;
esac
if [ "${#RUNTIME_DB_PASSWORD}" -ne 64 ]; then
    printf '%s\n' 'Database runtime password must be 32 bytes encoded as lowercase hex.' >&2
    exit 1
fi
export PGPASSWORD RUNTIME_DB_PASSWORD
exec psql -X -w -v ON_ERROR_STOP=1 -v VERBOSITY=terse --single-transaction \
    -f /deployment-migrate/role.sql -f /migrations/run.sql -f /deployment-migrate/grants.sql
