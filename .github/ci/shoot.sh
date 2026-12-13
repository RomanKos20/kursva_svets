#!/usr/bin/env bash
# Запускає screens.js у контейнері Playwright (мережа хоста, каталог shots монтується в /shots).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p shots
docker run --rm --network host -v "$PWD/shots:/shots" -v "$here:/ci:ro" -w /tmp \
  mcr.microsoft.com/playwright:v1.49.1-noble \
  bash -c "npm init -y >/dev/null && npm i --silent playwright@1.49.1 && cp /ci/screens.js . && node screens.js '$1'"
