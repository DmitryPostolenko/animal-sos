#!/bin/bash
# Sourced by the backup image's commands. Never include libpq/age diagnostics or data in logs.
set -euo pipefail
umask 077
export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

archive_path() {
    [[ $1 =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$ ]] || fail 'Invalid snapshot ID.'
    mountpoint -q /archives || fail 'Mount the independent archive store at /archives.'
    printf '/archives/%s.dump.age\n' "$1"
}

require_database_connection() {
    [[ -n ${PGHOST:-} && -n ${PGUSER:-} && -n ${PGDATABASE:-} ]] ||
        fail 'Set PGHOST, PGUSER and PGDATABASE for the intended database.'
    # Keep libpq from prompting if the mounted credentials are unavailable.
    export PGCONNECT_TIMEOUT="${PGCONNECT_TIMEOUT:-10}"
}
