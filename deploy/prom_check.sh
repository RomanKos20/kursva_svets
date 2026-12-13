#!/usr/bin/env bash
# Перевірка розгортання за даними Prometheus: після свіжого опитування up == 1,
# база даних доступна (roombook_db_up == 1), алерт RoombookDown не активний,
# а метрика roombook_build_info показує очікуваний коміт.
#   ./prom_check.sh [очікуваний коміт]
set -euo pipefail
PROM="${PROM_URL:-http://127.0.0.1:9090}"
EXPECTED="${1:-}"
since=$(date +%s)
q() { curl -fsS --get "$PROM/api/v1/query" --data-urlencode "query=$1"; }

for _ in $(seq 1 30); do
  res=$(q 'up{job="roombook"}')
  ts=$(jq -r '.data.result[0].value[0] // 0' <<<"$res")
  up=$(jq -r '.data.result[0].value[1] // "0"' <<<"$res")
  if (( ${ts%.*} > since )) && [[ "$up" == "1" ]]; then
    db=$(q 'roombook_db_up' | jq -r '.data.result[0].value[1] // "0"')
    commit=$(q 'roombook_build_info' | jq -r '.data.result[0].metric.commit // ""')
    firing=$(curl -fsS "$PROM/api/v1/alerts" | jq '[.data.alerts[] | select(.labels.alertname=="RoombookDown" and .state=="firing")] | length')
    echo "  up=1 db_up=$db commit=$commit firing(RoombookDown)=$firing"
    # Алерт знімається лише на наступному обчисленні правил після успішного опитування,
    # тому активний RoombookDown одразу після відновлення - не помилка, а привід зачекати.
    if [[ "$db" != "1" || "$firing" != "0" ]]; then sleep 2; continue; fi
    if [[ -n "$EXPECTED" && "$commit" != "$EXPECTED" ]]; then echo "  [FAIL] commit $commit != $EXPECTED"; exit 1; fi
    echo "  [PASS] Prometheus confirms the deployment"
    exit 0
  fi
  sleep 2
done
echo "  [FAIL] roombook is not UP (or RoombookDown is still firing) in Prometheus"
exit 1
