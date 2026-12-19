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
VMSTAT=$(mktemp)
DC=(docker compose -p "$P" --env-file "$ENVF" -f compose.yaml -f compose.behind-nginx.yaml)

[ -f .env ] || { echo "run from the platform folder (needs .env)"; exit 1; }
if docker compose ls -q | grep -qx "$P"; then
  echo "a '$P' stack is already running: docker compose -p $P down -v"; exit 1
fi

cleanup() {
  echo "== cleaning up"
  [ -n "${SAMPLER:-}" ] && kill "$SAMPLER" "$VMPID" 2>/dev/null || true
  "${DC[@]}" down -v --rmi local --remove-orphans >/dev/null 2>&1 || true
  rm -f "$ENVF" "$STATS" "$VMSTAT"
  [ -n "${BIN:-}" ] && rm -rf "$BIN" || true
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

# Build the test program first, so compiling is not counted as load.
echo "== building the load test program"
BIN=$(mktemp -d)
docker run --rm -v "$PWD/apps/api":/src:ro -v "$BIN":/out -w /src \
  -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false -e GOCACHE=/tmp/gocache -e GOMODCACHE=/tmp/gomod \
  golang:1.26.12-alpine go build -o /out/loadtest ./cmd/loadtest

# CPU / RAM of each container and of the whole machine, sampled while the test runs.
( while true; do docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}}' | grep "^$P-" ; done ) > "$STATS" 2>/dev/null &
SAMPLER=$!
vmstat 1 > "$VMSTAT" 2>/dev/null &
VMPID=$!

echo "== load test: $USERS people, $SEATS seats, $CONNS at once"
RC=0
# docker-proxy forwards 127.0.0.1:$PORT into Caddy; its CPU is not in docker stats.
proxy_cpu() { { ps -C docker-proxy -o times=,args= 2>/dev/null || true; } | awk -v p="-host-port $PORT( |$)" '$0 ~ p { s += $1 } END { print s+0 }'; }
PROXY0=$(proxy_cpu)
T0=$(date +%s)
docker run --rm --name "$P-client" --network host -v "$BIN":/out:ro alpine:3 /out/loadtest \
  -base "http://loadtest-api.localhost:$PORT" -admin "$TOKEN" \
  -users "$USERS" -capacity "$SEATS" -conns "$CONNS" -k=false || RC=$?

kill "$SAMPLER" "$VMPID" 2>/dev/null || true
SAMPLER=
PROXY1=$(proxy_cpu)
echo "== peak CPU / RAM per container during the test (100% = 1 core)"
awk '{ gsub("%","",$2); m=$3+0; if ($3 ~ /GiB/) m*=1024; else if ($3 ~ /KiB/) m/=1024; else if ($3 !~ /MiB/) m/=1048576
       if ($2+0 > cpu[$1]) cpu[$1]=$2+0; if (m > mem[$1]) mem[$1]=m; lim[$1]=$5 }
     END { for (n in cpu) printf "  %-22s %6.1f%%  %7.0f MiB / %s\n", n, cpu[n], mem[n], lim[n] }' "$STATS" | sort
awk 'NR>2 && $15 ~ /^[0-9]+$/ { if (min == "" || $15 < min) min=$15 } END { if (min != "") printf "  whole machine: lowest idle CPU %s%% (0%% = every core busy, the test itself included)\n", min }' "$VMSTAT"
awk -v a="$PROXY0" -v b="$PROXY1" -v t="$(( $(date +%s) - T0 ))" 'BEGIN { if (t > 0) printf "  docker-proxy (port %s): %.0f CPU-seconds over %ss = %.0f%% on average\n", '"$PORT"', b-a, t, 100*(b-a)/t }'
echo "  (loadtest-client is the test itself: it shares this machine)"

echo "== container restarts / out-of-memory kills"
for c in $("${DC[@]}" ps -aq); do
  docker inspect -f '{{.Name}} restarts={{.RestartCount}} oom={{.State.OOMKilled}} exit={{.State.ExitCode}}' "$c"
done | sed 's#^/##' | grep -v 'restarts=0 oom=false exit=0' || echo "  none"

echo "== most common warnings / errors in the api and caddy logs"
"${DC[@]}" logs --no-log-prefix api caddy 2>&1 | grep -iE '"level":"(warn|error)"|panic'   | grep -vE 'SMS not sent|TEST MODE|skipped because it requires TLS|only on the HTTP port|input is not formatted' \
  | grep -oE '"(msg|err|error)":"[^"]{0,140}' | sort | uniq -c | sort -rn | head -15 || true
exit "$RC"
