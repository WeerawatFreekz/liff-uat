#!/usr/bin/env bash
# Proves the latest backup can be restored: loads it into a throwaway
# database inside the running postgres container, compares row counts with
# the live database, then drops the copy. The live database is not touched.
#
#   sudo /opt/platform/scripts/db-restore-test.sh [dump-file]
set -euo pipefail

cd "$(dirname "$0")/.."
BACKUP_DIR="${BACKUP_DIR:-/var/backups/platform}"
dump="${1:-$(ls -1t "$BACKUP_DIR"/platform-*.dump 2>/dev/null | head -1)}"
[ -n "$dump" ] && [ -f "$dump" ] || { echo "no dump found in $BACKUP_DIR" >&2; exit 1; }

envval() { grep -E "^$1=" .env | tail -1 | cut -d= -f2- | tr -d '\r'; }
PGUSER="$(envval POSTGRES_USER)"
PGDB="$(envval POSTGRES_DB)"
TEST_DB="restore_test_$(date +%s)"

psql() { docker compose exec -T postgres psql -U "$PGUSER" -v ON_ERROR_STOP=1 -qtAX "$@"; }
cleanup() { psql -d postgres -c "DROP DATABASE IF EXISTS $TEST_DB" > /dev/null || true; }
trap cleanup EXIT

echo "restoring $dump into $TEST_DB ..."
psql -d postgres -c "CREATE DATABASE $TEST_DB" > /dev/null
docker compose exec -T postgres pg_restore -U "$PGUSER" -d "$TEST_DB" --no-owner --exit-on-error < "$dump"

count() { psql -d "$1" -c "SELECT count(*) FROM $2"; }
status=0
printf '%-12s %10s %10s\n' table backup live
for t in users workspaces campaigns claims; do
  b="$(count "$TEST_DB" "$t" 2>/dev/null || echo missing)"
  l="$(count "$PGDB" "$t" 2>/dev/null || echo missing)"
  printf '%-12s %10s %10s\n' "$t" "$b" "$l"
  [ "$b" = missing ] && status=1
done

# Live data may have grown since the dump; only a missing table is a failure.
if [ "$status" -ne 0 ]; then echo "RESTORE TEST FAILED" >&2; exit "$status"; fi
echo "RESTORE TEST PASSED"

# For the console's status page. The job itself is done: failing here only warns.
docker compose exec -T postgres psql -U "$PGUSER" -d "$PGDB" -qX -v ON_ERROR_STOP=1 -v detail="$(basename "$dump")" <<'SQL' ||
INSERT INTO system_jobs (name, ok_at, detail) VALUES ('restore_test', now(), :'detail')
ON CONFLICT (name) DO UPDATE SET ok_at = excluded.ok_at, detail = excluded.detail;
SQL
  echo "could not record it for the status page" >&2
