#!/usr/bin/env bash
# Наповнює сервіс демонстраційними даними: кімнати і бронювання на завтра (час - Київ, UTC+2).
#   ./seed.sh [base-url]
set -euo pipefail
BASE="${1:-http://127.0.0.1:8080}"
post() { curl -fsS -o /dev/null -X POST -H 'Content-Type: application/json' --data "$2" "$BASE$1"; }
day=$(date -u -d tomorrow +%Y-%m-%d)
t() { date -u -d "$day $1 +0200" +%Y-%m-%dT%H:%M:%SZ; }

post /api/rooms '{"name":"Конференц-зал «Говерла»","floor":5,"capacity":24}'
post /api/rooms '{"name":"Переговорна «Синевир»","floor":3,"capacity":8}'
post /api/rooms '{"name":"Переговорна «Світязь»","floor":3,"capacity":6}'
post /api/rooms '{"name":"Кабінет для дзвінків 2.1","floor":2,"capacity":2}'

book() { post /api/bookings "{\"room_id\":$1,\"title\":\"$2\",\"organizer\":\"$3\",\"start\":\"$(t "$4")\",\"end\":\"$(t "$5")\"}"; }
book 1 "Загальні збори відділу" "Олена Коваль" 09:00 10:00
book 2 "Планування спринту" "Мирослав Швець" 10:00 11:30
book 3 "Співбесіда: Go-розробник" "Ірина Бондар" 11:00 12:00
book 2 "Огляд архітектури" "Андрій Мельник" 13:00 14:00
book 4 "Дзвінок з клієнтом" "Тарас Гнатюк" 14:30 15:00
book 1 "Демо для замовника" "Мирослав Швець" 16:00 17:30
echo "seeded: 4 rooms, 6 bookings for $day"
