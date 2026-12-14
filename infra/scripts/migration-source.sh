#!/bin/sh
# psql runs this on the client. No server filesystem or shell privileges are needed.
set -eu
export LC_ALL=C
dir=${MIGRATION_SOURCE_DIR:-/migrations/versions}
[ -d "$dir" ] && [ -r "$dir" ] || exit 1
for file in "$dir"/* "$dir"/.[!.]* "$dir"/..?*; do
    [ -e "$file" ] || [ -L "$file" ] || continue
    name=${file##*/}
    case "$name" in
        [0-9][0-9][0-9][0-9]_[a-z]*.sql) ;;
        *) echo 'Unexpected migration filename' >&2; exit 1 ;;
    esac
    case "${name%.sql}" in
        *[!a-z0-9_]*) echo 'Invalid migration filename' >&2; exit 1 ;;
    esac
    [ -f "$file" ] && [ ! -L "$file" ] && [ -s "$file" ] || {
        echo 'Expected a regular nonempty migration file' >&2; exit 1
    }
    # Single read. Preserve final newlines, tabs and backslashes through text COPY.
    payload=$(base64 -w 0 < "$file")
    printf '%s\t%s\n' "${name%%_*}" "$payload"
done
# A truncated stream, even after the final real row, must not be accepted.
printf '0\tcomplete\n'
