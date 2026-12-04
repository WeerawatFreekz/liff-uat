#!/usr/bin/env bash
# Load test on the UAT machine, against a throwaway copy of the platform.
#
#   scripts/loadtest-uat.sh [users] [seats] [conns]      default: 2000 100 200
#
# The copy runs as Docker project "loadtest" next to the real one: its own
# database and Redis (fresh, empty), the same CPU / RAM sizes as .env, test
# shortcuts on (dev login, fixed OTP, console SMS, no Turnstile), and it is
# reachable only from this machine (127.0.0.1:8091). Nothing goes through
# LINE, no SMS is sent, and the real UAT data is not touched. Everything
# (containers, volumes, images, the temporary env file) is removed at the end.
#
# It shares the machine's CPU with the real UAT and Apices while it runs:
# pick a quiet time.
set -euo pipefail
cd "$(dirname "$0")/.."

USERS=${1:-2000}
SEATS=${2:-100}
CONNS=${3:-200}
P=loadtest
PORT=8091
ENVF=.env.loadtest
STATS=$(mktemp)
DC=(docker compose -p "$P" --env-file "$ENVF" -f compose.yaml -f compose.behind-nginx.yaml)

[ -f .env ] || { echo "run from the platform folder (needs .env)"; exit 1; }
if docker compose ls -q | grep -qx "$P"; then
  echo "a '$P' stack is already running: docker compose -p $P down -v"; exit 1
fi

cleanup() {
  echo "== cleaning up"
  [ -n "${SAMPLER:-}" ] && kill "$SAMPLER" 2>/dev/null || true
  "${DC[@]}" down -v --rmi local --remove-orphans >/dev/null 2>&1 || true
  rm -f "$ENVF" "$STATS"
}
trap cleanup EXIT

# Copy .env (sizes, LIFF id, ...) and replace everything secret or
# environment-specific with throwaway values.
OVERRIDE='APP_ENV|API_DOMAIN|ADMIN_DOMAIN|LIFF_DOMAIN|SESSION_SECRET|DATA_KEY|ADMIN_TOKEN|OTP_PROVIDER|OTP_FIXED_CODE|AUTH_DEV_BYPASS|TURNSTILE_SITE_KEY|TURNSTILE_SECRET_KEY|TURNSTILE_HOSTNAME|CADDY_HTTP_PORT|POSTGRES_PASSWORD|APP_DB_PASSWORD|REDIS_PASSWORD|COMPOSE_FILE'
TOKEN=$(openssl rand -hex 32)
umask 077
{
  grep -vE "^(${OVERRIDE})=" .env
  cat <<EOF
APP_ENV=development
API_DOMAIN=loadtest-api.localhost
ADMIN_DOMAIN=loadtest-admin.localhost
LIFF_DOMAIN=loadtest-liff.localhost
CADDY_HTTP_PORT=$PORT
SESSION_SECRET=$(openssl rand -base64 48 | tr -d '\n')
DATA_KEY=$(openssl rand -base64 32 | tr -d '\n')
ADMIN_TOKEN=$TOKEN
POSTGRES_PASSWORD=$(openssl rand -hex 16)
APP_DB_PASSWORD=$(openssl rand -hex 16)
REDIS_PASSWORD=$(openssl rand -hex 16)
OTP_PROVIDER=console
OTP_FIXED_CODE=123456
AUTH_DEV_BYPASS=true
TURNSTILE_SITE_KEY=
TURNSTILE_SECRET_KEY=
TURNSTILE_HOSTNAME=
EOF
} > "$ENVF"

echo "== starting the throwaway stack (first build takes a few minutes)"
if ! "${DC[@]}" up -d --build --quiet-pull >"$STATS" 2>&1; then tail -30 "$STATS"; exit 1; fi
for _ in $(seq 1 90); do
  if curl -fs -H "Host: loadtest-api.localhost" "http://127.0.0.1:$PORT/readyz" | grep -q '"db":"ok"'; then break; fi
  sleep 2
done
curl -fs -H "Host: loadtest-api.localhost" "http://127.0.0.1:$PORT/readyz" >/dev/null || { echo "API did not come up"; "${DC[@]}" logs --tail 30 api; exit 1; }
"${DC[@]}" ps --format "table {{.Name}}\t{{.Status}}" | grep -E "api|worker|redis|caddy|postgres"

# CPU of each container, sampled while the test runs.
( while true; do docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' | grep "^$P-" ; done ) > "$STATS" 2>/dev/null &
SAMPLER=$!

echo "== load test: $USERS people, $SEATS seats, $CONNS at once"
docker run --rm --network host -v "$PWD/apps/api":/src:ro -w /src \
  -e GOFLAGS=-buildvcs=false -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod \
  golang:1.26-alpine go run ./cmd/loadtest \
  -base "http://loadtest-api.localhost:$PORT" -admin "$TOKEN" \
  -users "$USERS" -capacity "$SEATS" -conns "$CONNS" -k=false

kill "$SAMPLER" 2>/dev/null || true
SAMPLER=
echo "== peak CPU per container during the test (100% = 1 core)"
awk '{ gsub("%","",$2); if ($2+0 > max[$1]) max[$1] = $2+0 } END { for (n in max) printf "  %-22s %6.1f%%\n", n, max[n] }' "$STATS" | sort
