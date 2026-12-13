# roombook - система бронювання переговорних кімнат

Інформаційна система на Go: REST API і веб-інтерфейс для бронювання переговорних кімнат
з контролем перетину бронювань на рівні PostgreSQL. Розгортання - Docker і Docker Compose,
конвеєр CI/CD - GitHub Actions, моніторинг - Prometheus і Grafana.

## Склад

| Компонент | Засіб |
|---|---|
| Мова | Go 1.23 (stdlib `net/http`, `log/slog`) |
| База даних | PostgreSQL 16 (драйвер pgx v5) |
| Метрики | prometheus/client_golang |
| Контейнеризація | Docker (багатоетапне збирання, образ distroless), Docker Compose |
| CI/CD | GitHub Actions, GitHub Container Registry |
| Моніторинг | Prometheus 3.5 (правила алертів), Grafana 11.5 (дашборд як код) |

```
cmd/roombook/            точка входу
internal/booking/        модель, правила, сховища (пам'ять, PostgreSQL), міграція
internal/httpapi/        REST API, метрики, веб-інтерфейс
deploy/                  compose.yaml, Prometheus, Grafana, deploy.sh, smoke.sh, ...
.github/workflows/       конвеєр CI/CD
```

## Швидкий запуск (будь-який комп'ютер з Docker)

```bash
git clone https://github.com/RomanKos20/kursva_svets.git
cd kursva_svets/deploy
./deploy.sh latest        # завантажує образ з ghcr.io і піднімає весь стек
./seed.sh                 # демонстраційні кімнати та бронювання на завтра
```

| Сервіс | Адреса |
|---|---|
| Веб-інтерфейс і API | http://localhost:8080 |
| Prometheus (алерти) | http://localhost:9090/alerts |
| Grafana (дашборд «Roombook: стан сервісу») | http://localhost:3000 |

Якщо образ у GHCR приватний: `docker login ghcr.io` з токеном, що має право `read:packages`,
або зібрати образ локально:

```bash
docker build -t ghcr.io/romankos20/kursva_svets:local .
cd deploy && PULL=0 ./deploy.sh local
```

Зупинка: `docker compose -f deploy/compose.yaml down` (дані залишаються у томі `pgdata`;
`down -v` видаляє і їх).

## REST API

| Метод | Шлях | Опис |
|---|---|---|
| GET | `/healthz`, `/readyz`, `/version`, `/metrics` | службові (readyz перевіряє БД) |
| GET, POST | `/api/rooms` | перелік / створення кімнати (409 - назва зайнята) |
| GET, DELETE | `/api/rooms/{id}` | кімната / видалення разом з бронюваннями |
| GET | `/api/bookings?date=YYYY-MM-DD&room=ID` | розклад на добу |
| POST | `/api/bookings` | бронювання (409 - перетин, 422 - порушення правил) |
| DELETE | `/api/bookings/{id}` | скасування |

## Конвеєр CI/CD (GitHub Actions)

`lint` (gofmt, go vet, staticcheck, hadolint, shellcheck, promtool, compose config) ->
`test` (модульні та інтеграційні тести з PostgreSQL, звіт JUnit, покриття) ->
`build` (Docker-образ, публікація в GHCR) -> `scan` (Trivy) ->
`staging` (розгортання Docker Compose, smoke-тест, перевірка в Prometheus, вимірювання
доступності, перевірка відкату, тест алерту, знімки Grafana) -> `release` (для тегів `vX.Y.Z`) ->
`production` (self-hosted runner, ручне підтвердження).

### Підключення production (self-hosted runner)

1. Settings -> Actions -> Runners -> New self-hosted runner (Linux), мітки `docker`.
2. Settings -> Environments -> `production` -> Required reviewers (ручне підтвердження).
3. Settings -> Secrets and variables -> Actions -> Variables: `PRODUCTION_RUNNER = true`.
4. Actions -> CI/CD -> Run workflow (або тег `vX.Y.Z`).

## Експлуатація

* поточна версія - `deploy/.deployed_tag`, історія - `deploy/.deploy_history`;
* відкат: `cd deploy && ./deploy.sh --rollback`;
* перевірка: `./smoke.sh http://localhost:8080`, `./prom_check.sh`;
* журнали: `docker compose -f deploy/compose.yaml logs -f app`.

## Локальна розробка

```bash
go test ./...                                   # модульні тести
DATABASE_URL=postgres://... go test -tags integration ./internal/booking/
go run ./cmd/roombook                           # без DATABASE_URL - сховище в пам'яті
```

## Пояснювальна записка

Курсова робота «Розгортання інформаційної системи створеної засобами Golang з використанням інструменту Docker» (Швець Мирослав, РІ-41): [docs/Kursova_RIS_Shvets_Myroslav.docx](docs/Kursova_RIS_Shvets_Myroslav.docx) ([PDF](docs/Kursova_RIS_Shvets_Myroslav.pdf)).
