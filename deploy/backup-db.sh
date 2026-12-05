#!/usr/bin/env bash
# Nightly logical backup of the CSE Monitor database (Docker Compose deployment).
#
# Writes a compressed pg_dump (custom format) per run and keeps the newest
# KEEP_DAILY daily dumps plus KEEP_WEEKLY Sunday copies. The last run's status
# is written to $BACKUP_DIR/last-run.json so a failed run never looks good.
#
# Usage (cron, as root):
#   45 1 * * * root /opt/cse-monitor/deploy/backup-db.sh >>/var/log/cse-monitor-backup.log 2>&1
#
# Restore into an empty database (TimescaleDB needs restore mode):
#   docker exec -i cse-monitor-postgres psql -U cse -d cse_monitor -c 'select timescaledb_pre_restore()'
#   docker exec -i cse-monitor-postgres pg_restore -U cse -d cse_monitor --no-owner < dump
#   docker exec -i cse-monitor-postgres psql -U cse -d cse_monitor -c 'select timescaledb_post_restore()'
set -euo pipefail
umask 077

BACKUP_DIR=${BACKUP_DIR:-/var/backups/cse-monitor}
CONTAINER=${PG_CONTAINER:-cse-monitor-postgres}
DB_USER=${POSTGRES_USER:-cse}
DB_NAME=${POSTGRES_DB:-cse_monitor}
KEEP_DAILY=${KEEP_DAILY:-14}
KEEP_WEEKLY=${KEEP_WEEKLY:-8}

stamp=$(date -u +%Y%m%dT%H%M%SZ)
dow=$(date -u +%u)
install -d -m 0700 "$BACKUP_DIR"
trap 'rc=$?; [[ $rc == 0 ]] || printf "{\"at\":\"%s\",\"ok\":false,\"exit\":%d}\n" "$stamp" "$rc" > "$BACKUP_DIR/last-run.json"' EXIT

prune() { find "$BACKUP_DIR" -maxdepth 1 -type f -name "$1" -printf "%T@ %p\n" | sort -rn | tail -n +"$(($2 + 1))" | cut -d" " -f2- | xargs -r rm -f; }

out="$BACKUP_DIR/$DB_NAME-$stamp.dump"
docker exec "$CONTAINER" pg_dump -U "$DB_USER" -d "$DB_NAME" -Fc > "$out.tmp"
mv "$out.tmp" "$out"
if [[ $dow == 7 ]]; then cp "$out" "$BACKUP_DIR/weekly-$DB_NAME-$stamp.dump"; fi
prune "$DB_NAME-*.dump" "$KEEP_DAILY"
prune "weekly-$DB_NAME-*.dump" "$KEEP_WEEKLY"

size=$(stat -c %s "$out")
printf '{"at":"%s","ok":true,"file":"%s","bytes":%d}\n' "$stamp" "$(basename "$out")" "$size" > "$BACKUP_DIR/last-run.json"
