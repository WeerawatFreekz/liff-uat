#!/usr/bin/env bash
# Copies the content (shops, places, branches, coupons and their unused codes,
# campaigns, the Homepage, "near me", search words, app texts) from one
# platform to another, so a developer's machine shows what UAT shows.
#
# No customer data: users, claims, admins, sessions, LINE channels, billing,
# stats and logs stay where they are. Names of who changed something
# (boost_by, added_by ...) are left empty. The file still holds the shops'
# redeem codes: keep it private and delete it when done.
#
# On UAT (reads only):
#     cd /opt/platform && scripts/content-sync.sh export
#     -> content-YYYY-MM-DD_HHMM.tar.gz, readable by you only
#
# On a developer's machine (repository root, the stack running):
#     scripts/content-sync.sh import content-....tar.gz
#
# import DELETES this machine's shops, coupons, claims and Homepage and puts
# the file's in their place. It refuses unless .env says APP_ENV=development
# and AUTH_DEV_BYPASS=true (never so on UAT or Production), and the two
# databases are at the same migration.
set -euo pipefail

cd "$(dirname "$0")/.."

# In the order they are loaded (a table after those it points to).
TABLES=(workspaces areas places link_names branches campaigns campaign_branches coupon_codes
        home_banners home_banner_items home_shelves home_shelf_items
        series_info near_campaign near_hidden
        search_synonyms search_brands app_texts link_domains)
# Who changed something: not copied.
BLANK="'added_by','boost_by','updated_by','created_by'"

envval() { grep -E "^$1=" .env | tail -1 | cut -d= -f2- | tr -d '\r'; }
PGUSER="$(envval POSTGRES_USER)"
PGDB="$(envval POSTGRES_DB)"
: "${PGUSER:?POSTGRES_USER missing in .env}" "${PGDB:?POSTGRES_DB missing in .env}"
psql() { docker compose exec -T postgres psql -U "$PGUSER" -d "$PGDB" -v ON_ERROR_STOP=1 -qtAX "$@"; }
version() { psql -c "SELECT max(version) FROM schema_migrations" < /dev/null; }

TMP=""
trap '[ -z "$TMP" ] || rm -rf "$TMP"' EXIT

export_content() {
	umask 077
	local dir out
	TMP="$(mktemp -d)"
	dir="$TMP"
	out="content-$(date +%F_%H%M).tar.gz"
	version > "$dir/version"
	for t in "${TABLES[@]}"; do
		# Every column in table order, the "who" ones empty.
		local cols
		cols="$(psql -c "SELECT string_agg(CASE WHEN column_name IN ($BLANK) THEN '''''::text' ELSE quote_ident(column_name) END, ', ' ORDER BY ordinal_position)
			FROM information_schema.columns WHERE table_schema = 'public' AND table_name = '$t'")"
		local where=""
		if [ "$t" = coupon_codes ]; then
			cols="${cols/claim_id/NULL::uuid}"
			where="WHERE claim_id IS NULL" # codes not given to anyone
		fi
		psql -c "\\copy (SELECT $cols FROM $t $where) TO STDOUT WITH (FORMAT csv)" > "$dir/$t.csv"
		printf '%-20s %8s rows\n' "$t" "$(psql -c "SELECT count(*) FROM $t $where" < /dev/null)"
	done
	tar -czf "$out" -C "$dir" .
	echo "content saved: $out (schema $(cat "$dir/version")). Copy it to your machine privately, then delete it here."
}

import_content() {
	local file="${1:?give the content-....tar.gz file}"
	[ -f "$file" ] || { echo "no such file: $file" >&2; exit 1; }
	if [ "$(envval APP_ENV)" != development ] || [ "$(envval AUTH_DEV_BYPASS)" != true ]; then
		echo "refused: import is for a developer's machine only (.env needs APP_ENV=development and AUTH_DEV_BYPASS=true)" >&2
		exit 1
	fi
	local dir
	TMP="$(mktemp -d)"
	dir="$TMP"
	tar --force-local -xzf "$file" -C "$dir"
	local theirs ours
	theirs="$(cat "$dir/version")"
	ours="$(version)"
	if [ "$theirs" != "$ours" ]; then
		echo "refused: the file is at migration $theirs, this database at $ours. Bring both to the same code first." >&2
		exit 1
	fi
	echo "This deletes this machine's shops, coupons, claims, Homepage and search words, and loads $file."
	read -rp 'Type LOCAL to go on: ' answer
	[ "$answer" = LOCAL ] || { echo "nothing changed"; exit 1; }

	# One transaction: all of it, or nothing.
	{
		echo "BEGIN;"
		echo "DELETE FROM workspaces;" # campaigns, branches, codes, claims, members go with them
		local t
		for t in link_names places areas home_banners home_shelves series_info near_campaign near_hidden search_synonyms search_brands app_texts link_domains; do
			echo "DELETE FROM $t;"
		done
		for t in "${TABLES[@]}"; do
			echo "COPY $t FROM STDIN WITH (FORMAT csv);"
			cat "$dir/$t.csv"
			echo '\.'
		done
		echo "SELECT setval(pg_get_serial_sequence('coupon_codes', 'id'), coalesce(max(id), 0) + 1, false) FROM coupon_codes;"
		echo "COMMIT;"
	} | psql > /dev/null
	for t in "${TABLES[@]}"; do
		printf '%-20s %8s rows\n' "$t" "$(psql -c "SELECT count(*) FROM $t" < /dev/null)"
	done
	echo "done. Restart the api (docker compose restart api) so search and the Homepage read the new content."
}

case "${1:-}" in
export) export_content ;;
import) import_content "${2:-}" ;;
*) echo "usage: $0 export | import FILE" >&2; exit 2 ;;
esac
