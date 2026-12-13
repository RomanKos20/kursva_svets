#!/usr/bin/env bash
# Вимірює доступність сервісу: GET <url> кожні 100 мс протягом <секунд>,
# рахує невдалі запити і найдовший безперервний простій. Результат - у <файл>.csv і stdout.
#   ./measure.sh <url> <секунд> <файл>
set -uo pipefail
URL="$1"; DURATION="$2"; OUT="$3"
end=$(( $(date +%s) + DURATION ))
total=0; failed=0; gap_start=0; max_gap=0
echo "time_ms,ok" > "$OUT.csv"
while (( $(date +%s) < end )); do
  now=$(date +%s%3N)
  if curl -fs -o /dev/null --max-time 2 "$URL"; then
    ok=1
    if (( gap_start > 0 )); then gap=$(( now - gap_start )); (( gap > max_gap )) && max_gap=$gap; gap_start=0; fi
  else
    ok=0; failed=$((failed+1)); (( gap_start == 0 )) && gap_start=$now
  fi
  total=$((total+1))
  echo "$now,$ok" >> "$OUT.csv"
  sleep 0.1
done
(( gap_start > 0 )) && max_gap=$(( $(date +%s%3N) - gap_start ))
echo "requests=$total failed=$failed longest_outage_ms=$max_gap" | tee "$OUT.txt"
