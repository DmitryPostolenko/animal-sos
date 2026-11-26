#!/bin/bash
# shellcheck source=infra/backup/common.sh
source /usr/local/lib/animal-sos-backup.sh
[[ $# == 1 ]] || fail 'Usage: prune-backup SNAPSHOT_ID'
archive=$(archive_path "$1")
# Serialize pruners across stat and unlink so a re-used ID cannot lose a fresh archive.
exec 9</archives
flock -x 9 || fail 'Cannot lock archive store for retention.'
[[ -f $archive && ! -L $archive ]] || fail 'Expected a regular published archive.'
published=$(stat -c %Y "$archive")
now=$(date +%s)
(( now - published >= 35 * 86400 )) || fail 'Archive is inside the 35-day retention window.'
rm -- "$archive"
sync -f /archives
printf 'backup_pruned_epoch=%s\n' "$now"
