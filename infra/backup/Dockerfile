FROM postgis/postgis:18-3.6-alpine@sha256:c53a483fc274072dfa02cd491efa79f3c8ae0a10774a0ece6c9c53b6a632cdef
RUN apk add --no-cache age=1.3.2-r1
COPY --chmod=0444 infra/backup/common.sh /usr/local/lib/animal-sos-backup.sh
COPY --chmod=0555 infra/scripts/backup/backup.sh /usr/local/bin/backup
COPY --chmod=0555 infra/scripts/backup/prune-backup.sh /usr/local/bin/prune-backup
COPY --chmod=0555 infra/scripts/restore/restore.sh /usr/local/bin/restore
COPY --chmod=0444 infra/scripts/migrate/grants.sql infra/scripts/restore/*.sql /usr/local/lib/animal-sos-restore/
ENTRYPOINT []
CMD ["backup"]
