#!/usr/bin/env bash
# Nightly Postgres backup for the platform stack.
#
#   sudo /opt/platform/scripts/db-backup.sh
#
# Writes BACKUP_DIR/platform-YYYY-MM-DD_HHMM.dump (pg_dump custom format,
# already compressed), readable by root only, and deletes dumps older than
# KEEP_DAYS. Dumps contain personal data (phone numbers are encrypted with
# DATA_KEY, names are not): copy them off the server only to private storage.
set -euo pipefail

cd "$(dirname "$0")/.."
BACKUP_DIR="${BACKUP_DIR:-/var/backups/platform}"
KEEP_DAYS="${KEEP_DAYS:-14}"

envval() { grep -E "^$1=" .env | tail -1 | cut -d= -f2- | tr -d '\r'; }
PGUSER="$(envval POSTGRES_USER)"
PGDB="$(envval POSTGRES_DB)"
: "${PGUSER:?POSTGRES_USER missing in .env}" "${PGDB:?POSTGRES_DB missing in .env}"

umask 077
mkdir -p "$BACKUP_DIR"
out="$BACKUP_DIR/platform-$(date +%F_%H%M).dump"
tmp="$out.partial"

docker compose exec -T postgres pg_dump -U "$PGUSER" -d "$PGDB" -Fc > "$tmp"
# A dump that pg_restore cannot list is not a backup.
docker compose exec -T postgres pg_restore --list < "$tmp" > /dev/null
mv "$tmp" "$out"

find "$BACKUP_DIR" -name 'platform-*.dump' -mtime +"$KEEP_DAYS" -delete
echo "backup ok: $out ($(du -h "$out" | cut -f1))"

# For the console's status page. The job itself is done: failing here only warns.
docker compose exec -T postgres psql -U "$PGUSER" -d "$PGDB" -qX -v ON_ERROR_STOP=1 -v detail="$(du -h "$out" | cut -f1)" <<'SQL' ||
INSERT INTO system_jobs (name, ok_at, detail) VALUES ('backup', now(), :'detail')
ON CONFLICT (name) DO UPDATE SET ok_at = excluded.ok_at, detail = excluded.detail;
SQL
  echo "could not record it for the status page" >&2
