#!/usr/bin/env bash
# Розгортання або оновлення сервісу бронювання в Docker Compose.
#   ./deploy.sh <тег образу>   - розгорнути версію (наприклад, sha-1a2b3c4 або 1.0.0)
#   ./deploy.sh --rollback     - повернути попередню успішно розгорнуту версію
# Змінні: APP_IMAGE (типово ghcr.io/romankos20/kursva_svets), PULL=0 - не завантажувати образ.
# Нова версія вважається розгорнутою, лише коли контейнер пройшов HEALTHCHECK; інакше
# сценарій автоматично повертає попередню версію і завершується з кодом 1.
set -euo pipefail
cd "$(dirname "$0")"

CURRENT_FILE=.deployed_tag
HISTORY_FILE=.deploy_history
prev=$(cat "$CURRENT_FILE" 2>/dev/null || true)
target="${1:?usage: deploy.sh <tag> | --rollback}"

if [[ "$target" == "--rollback" ]]; then
  target=$(grep -vx "$prev" "$HISTORY_FILE" 2>/dev/null | tail -n 1 || true)
  [[ -n "$target" ]] || { echo "!! no previous version to roll back to"; exit 1; }
  echo "==> rollback: $prev -> $target"
fi

export APP_TAG="$target"
image="${APP_IMAGE:-ghcr.io/romankos20/kursva_svets}:$target"

if [[ "${PULL:-1}" == "1" ]]; then
  echo "==> pulling $image"
  docker compose pull app
fi

echo "==> infrastructure (db, prometheus, grafana)"
docker compose up -d --wait db prometheus grafana

echo "==> updating app: ${prev:-<none>} -> $target"
t0=$(date +%s%N)
if docker compose up -d --no-deps --wait --wait-timeout 60 app; then
  t1=$(date +%s%N)
  echo "$target" > "$CURRENT_FILE"
  echo "$target" >> "$HISTORY_FILE"
  echo "==> healthy after $(( (t1 - t0) / 1000000 )) ms"
  curl -fsS "http://127.0.0.1:${APP_PORT:-8080}/version"; echo
  exit 0
fi

echo "!! version $target did not become healthy"
docker compose ps app || true
docker compose logs --tail 20 app || true
if [[ -n "$prev" && "$prev" != "$target" ]]; then
  echo "==> automatic rollback to $prev"
  APP_TAG="$prev" docker compose up -d --no-deps --wait --wait-timeout 60 app
  echo "==> $prev is serving again:"
  curl -fsS "http://127.0.0.1:${APP_PORT:-8080}/version"; echo
fi
exit 1
