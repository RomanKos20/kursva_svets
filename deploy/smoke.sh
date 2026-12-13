#!/usr/bin/env bash
# Smoke-тест розгорнутого сервісу.
#   ./smoke.sh <base-url> [очікуваний коміт] [--read-only]
set -uo pipefail
BASE="${1:-http://127.0.0.1:8080}"
EXPECTED="${2:-}"
READONLY="${3:-}"
pass=0; fail=0

check() { # опис, очікуваний код, метод, шлях, [тіло]
  local name="$1" want="$2" method="$3" path="$4" body="${5:-}"
  local code
  code=$(curl -s -o /tmp/smoke_body -w '%{http_code}' -X "$method" -H 'Content-Type: application/json' \
         ${body:+--data "$body"} "$BASE$path")
  if [[ "$code" == "$want" ]]; then echo "  [PASS] $name -> $code"; pass=$((pass+1))
  else echo "  [FAIL] $name -> $code (want $want): $(head -c 200 /tmp/smoke_body)"; fail=$((fail+1)); fi
}

echo "Smoke test: $BASE"
check "GET /healthz" 200 GET /healthz
check "GET /readyz (database)" 200 GET /readyz
check "GET /metrics" 200 GET /metrics
check "GET / (web UI)" 200 GET /
version=$(curl -s "$BASE/version")
echo "  version: $version"
if [[ -n "$EXPECTED" ]]; then
  if grep -q "\"commit\":\"$EXPECTED\"" <<<"$version"; then echo "  [PASS] deployed commit == $EXPECTED"; pass=$((pass+1))
  else echo "  [FAIL] deployed commit != $EXPECTED"; fail=$((fail+1)); fi
fi

if [[ "$READONLY" != "--read-only" ]]; then
  name="Smoke $RANDOM"
  check "POST /api/rooms" 201 POST /api/rooms "{\"name\":\"$name\",\"floor\":1,\"capacity\":4}"
  room=$(grep -o '"id":[0-9]*' /tmp/smoke_body | head -1 | cut -d: -f2)
  start=$(date -u -d 'tomorrow 06:00' +%Y-%m-%dT%H:%M:%SZ)
  end=$(date -u -d 'tomorrow 07:00' +%Y-%m-%dT%H:%M:%SZ)
  check "POST /api/bookings" 201 POST /api/bookings "{\"room_id\":$room,\"title\":\"smoke\",\"organizer\":\"ci\",\"start\":\"$start\",\"end\":\"$end\"}"
  check "overlapping booking -> 409" 409 POST /api/bookings "{\"room_id\":$room,\"title\":\"dup\",\"organizer\":\"ci\",\"start\":\"$start\",\"end\":\"$end\"}"
  check "invalid booking -> 422" 422 POST /api/bookings "{\"room_id\":$room,\"title\":\"\",\"organizer\":\"ci\",\"start\":\"$end\",\"end\":\"$start\"}"
  check "DELETE room (cascade)" 204 DELETE "/api/rooms/$room"
fi

echo "Smoke test finished: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
