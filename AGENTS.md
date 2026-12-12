# AGENTS.md

Инструкции для AI-агентов и разработчиков, работающих в этом репозитории.

## Что это за проект

`github.com/Night565/backend_kit` — внутренняя Go-библиотека веб-студии: набор
независимо подключаемых модулей и общая инфраструктура для backend-части
клиентских сайтов.

- Один Go-модуль, один репозиторий. Модули — пакетные наборы внутри него.
- Архитектура: модульный монолит + Clean Architecture + прагматичный CQRS.
- Go 1.26+ (toolchain 1.26.12), PostgreSQL, `net/http` + `chi/v5`, `pgx/v5`, `goose`.
- Текущее состояние: готовы Core, модули Auth, Access, Media, Forms, Content,
  Catalog, Cart, Orders, SEO и Notifications, демо `examples/company-site`.
  Следующий этап — Payments. Публичный API модулей ещё не стабилизирован (`v0.x`).

Подробности: `README.md`, `core/docs/architecture/overview.md`,
`core/docs/module-guidelines.md`, ADR в `core/docs/decisions/`.

## Планка качества

Проект пишется как production-система, а не MVP. MVP — это объём задачи, а не
разрешение на временный код, отключённые проверки или «потом переделаем».
Корректность, безопасность, обработка ошибок, тесты, наблюдаемость и
совместимость входят в каждый коммит.

Полные правила: `core/docs/engineering-standards.md`. Они обязательны для людей и
AI-агентов наравне с этим файлом.

## Команды

```bash
make check                  # gofmt + go vet + go test + golangci-lint
make test                   # unit-тесты; integration пропускаются
make test-integration       # тесты с TEST_DATABASE_URL (нужен PostgreSQL)
make race                   # go test -race
make lint                   # golangci-lint (нужен `make tools`)
make vuln                   # govulncheck по вызываемому коду
make tools                  # установить golangci-lint и govulncheck
make build                  # сборка всех пакетов
make run                    # демо-приложение на :8080
make up / make down         # PostgreSQL через docker compose
make migrate-up/down/status/version
make media-cleanup          # очистка blob'ов и удалённых ассетов Media
make forms-cleanup          # очистка спама и удалённых заявок Forms
make content-cleanup        # обрезка старых ревизий и архивных записей Content
make catalog-cleanup        # очистка архивных товаров и категорий Catalog
make catalog-schema-check   # проверка товаров на соответствие схеме Catalog
make cart-cleanup           # очистка истёкших гостевых и пустых корзин Cart
make notifications-cleanup  # очистка терминальных доставок Notifications
make auth-cleanup           # очистка reset-токенов и истёкших сессий Auth
```

Integration-тесты пропускаются, если не задан `TEST_DATABASE_URL`. Для локального
прогона:

```bash
make up
make test-integration DATABASE_URL='postgres://studio:studio@localhost:5432/backend_kit?sslmode=disable'
```

Перед завершением любой задачи запускай `make check`. Если менялись запросы к БД
или миграции — дополнительно integration-тесты.

## Структура

```text
core/                # технические примитивы, без бизнес-логики
  errors/            # коды ошибок и HTTP-маппинг
  clock/             # Clock + Fake
  validation/        # validator/v10 -> field errors
  config/            # YAML + env, Secret
  logger/            # slog, redaction, request id
  database/          # pgxpool, DBTX, TxManager
  httpx/             # server, middleware, JSON-контракт, health
  events/            # синхронный in-process bus
  migrations/        # goose runner
  docs/              # архитектура, ADR, правила модулей
modules/
  auth/              # регистрация, вход, сессии, CSRF, роли
  access/            # permissions и роли
  media/             # изображения и варианты
  forms/             # формы и заявки
  content/           # страницы, статьи, публикация, ревизии
  catalog/           # товары, категории, варианты, цены
  cart/              # гостевые и пользовательские корзины
  seo/               # redirects, sitemap, robots
  notifications/     # email-шаблоны, правила, доставка
examples/company-site/  # демо: composition root, роутер, миграция, CLI
```

Зависимости направлены только внутрь: Delivery/Infrastructure → Application →
Domain. Compose root — в клиентском приложении, не в Core.

## Жёсткие правила

1. **Не импортировать `internal` другого модуля.** Публичный контракт модуля —
   только его корневой пакет (`modules/auth`).
2. **Не обращаться к чужим таблицам.** Модуль владеет своими таблицами и
   миграциями.
3. **Не вызывать HTTP соседнего модуля** внутри процесса — только Go-интерфейс
   или событие.
4. **Нет глобального состояния и service locator.** Все зависимости передаются
   через конструкторы из composition root.
5. **Core не содержит бизнес-логики** пользователей, товаров, заказов.
6. **Секреты не попадают в Git, YAML, логи и HTTP-ответы.** DSN читается из env
   через `config.SecretFromEnv`.
7. **Публичный API меньше реализации.** Экспортировать только нужное клиентам и
   соседним модулям.

## Стиль кода

- Код в проекте намеренно **без комментариев** (Go, SQL, YAML, Makefile).
  Пояснения и решения живут в `core/docs/` и ADR. Не добавляй комментарии без явной
  просьбы.
- Исключения, которые нельзя удалять: `//go:embed`, `//go:build`, `-- +goose Up`,
  `-- +goose Down`.
- Форматирование — только `gofmt`. Импорты группируются: stdlib, внешние,
  локальные.
- Ошибки — через `core/errors` и `httpx.WriteError`; не использовать
  `http.Error` и не отдавать клиенту cause, SQL или stack trace.
- Успешные ответы — `httpx.WriteJSON` с конвертом `{"data": ...}`.
- Логи — через `logger.FromContext(ctx)`; чувствительные ключи редактируются
  автоматически, но значения секретов всё равно не передавай.
- Не логировать query string, пароли, токены, cookie, DSN.

## Конфигурация

- Каждое приложение объявляет свою структуру и передаёт модулю только её часть.
- `core/config` парсит YAML строго (неизвестный ключ — ошибка) и применяет env
  по тегу `env`; обязательные поля — тег `validate:"required"`.
- Env-переопределения поддерживают скаляры и `time.Duration`, но не срезы и не
  вложенные структуры.
- Секреты: поле `config.Secret`, имя env-переменной хранится в YAML
  (`dsn_env: DATABASE_URL`).

## База данных и миграции

- Пул `pgxpool` создаётся один раз и передаётся модулям.
- `database.Config.StatementTimeout` задаёт `statement_timeout` для соединений
  пула; ноль оставляет серверное значение. Миграции используют отдельный handle
  и этот параметр не наследуют.
- `core/database/pgxmetrics` — опциональный Prometheus collector для пула;
  регистрируется в registry приложения, глобальный registry не используется.
- Репозитории принимают `database.DBTX`, чтобы работать и с пулом, и с `pgx.Tx`.
- Транзакция открывается в Application use case через `TxManager.InTx`, не в
  middleware.
- Все SQL-параметры — через placeholders; имена колонок и сортировки — только из
  белого списка.
- Миграции — SQL-first goose, embedded через `embed.FS`, запускаются отдельной
  командой. Не изменять уже применённые миграции, добавлять новую.
- Несколько источников объединяются через `migrations.NewMulti` +
  `migrations.Source`. Версии должны быть уникальны; дубликат — ошибка.
- Диапазоны версий: приложение 1–999, Auth 1000–1999, Access 2000–2999,
  Media 3000–3999, Forms 4000–4999, Content 5000–5999, SEO 6000–6999,
  Notifications 7000–7999, Catalog 8000–8999, Cart 9000–9999, Orders
  10000–10999, Payments 11000–11999. Новый модуль получает новый диапазон.
- Runner использует PostgreSQL advisory lock; при параллельном деплое второй job
  ждёт и затем видит уже применённые миграции. `LockTimeout` по умолчанию 5
  минут, при долгих миграциях его увеличивают.
- Out-of-order миграции разрешены: новый файл модуля может иметь версию ниже уже
  применённых миграций другого модуля. Диапазоны и уникальность версий при этом
  обязательны (ADR 0025).

## HTTP

Порядок middleware в приложении:
```text
RequestID -> RealIP -> Tracing -> Metrics -> AccessLog -> Recover -> Timeout
          -> MaxBodyBytes -> SecurityHeaders -> CORS -> router -> handler
```

- `RealIP` обязателен до rate limit, idempotency и access log, если приложение
  стоит за прокси. Доверенные сети задаются точными `netip.Prefix`, иначе
  `X-Forwarded-For` игнорируется.
- `Timeout` задаёт deadline контекста; handler должен уважать `ctx`. Если ответ
  ещё не начат, клиент получает 504 `request_timeout`.
- `MaxBodyBytes` ограничивает тело на входе; `DecodeJSON` отдаёт 413
  `payload_too_large`, неверный Content-Type — 415.
- `RateLimit` включается точечно (login, password reset, публичные формы) с
  ключом по client IP или пользователю. По умолчанию состояние локальное для
  процесса; для нескольких инстансов используй `core/httpx/ratelimitredis`
  (Redis token bucket, атомарный Lua, TTL). Ошибка Redis обрабатывается явно:
  `FailOpen: false` для login/security, `true` для общего API.
- Redis — опциональная инфраструктура только под общий rate limit; не добавляй
  его как обязательную зависимость приложения.
- `Idempotency` включается на изменяющих endpoint'ах (POST/PATCH/DELETE) с
  заголовком `Idempotency-Key`. Для нескольких инстансов используй
  `core/httpx/idempotencypg`; таблица `http_idempotency` создаётся миграцией
  приложения. `MemoryIdempotencyStore` — только для одного процесса и тестов.
  Помни: запись завершается после ответа handler, поэтому при падении процесса
  ключ остаётся `in_progress` до TTL, а не выполняется повторно.
- Очистка истёкших ключей — `DeleteExpired`/`PurgeExpired` в
  maintenance-команде (`make idempotency-cleanup`) или cron; скрытых фоновых
  goroutine в библиотеке нет.
- `CSRF` обязателен для cookie-based auth на unsafe-методах; webhooks и
  bearer-token API исключаются через `Skip`.
- Модуль возвращает `http.Handler`, приложение монтирует его с версией API:
  `router.Mount("/api/v1/auth", authModule.Handler())`.
- Неизвестный маршрут/метод — JSON-контракт (`httpx.NotFound`,
  `httpx.MethodNotAllowed`).
- Health: `/health/live` не трогает зависимости, `/health/ready` проверяет их с
  таймаутом и отдаёт 503 при сбое. `/health/ready` закрывается bearer-токеном,
  allowlist'ом или admin-listener'ом; публичным он быть не должен.
- CORS — точный список origins; wildcard с credentials запрещён.
- Пагинация — только через `httpx.ParsePage`/`httpx.WritePage`; `limit`
  ограничивается сверху, cursor непрозрачен и не интерпретируется в core.
- API-контракт демо — `examples/company-site/api/openapi.yaml`; спека
  встраивается и отдаётся по `/openapi.yaml`. При изменении маршрута, DTO,
  статуса или кода ошибки обновляй спеку: контрактный тест сверяет chi-маршруты
  со спекой и валидирует её через kin-openapi.
- Новые модули документируют свои endpoints отдельным OpenAPI-фрагментом или
  разделом в `core/docs/modules/`; не дублируй коды ошибок, используй enum из core.
- Коды ошибок — `core/docs/error-codes.md`; канонический список — `errors.Codes()`.
  При добавлении кода обнови таблицу, OpenAPI enum и тесты: расхождение ломает
  `make check`.
- Конкурентные изменения защищаются `ETag` + `If-Match`: GET выставляет ETag,
  изменяющий handler вызывает `httpx.CheckIfMatch` и возвращает 412 при
  несовпадении. Для кэширования GET используй `CheckIfNoneMatch` + `NotModified`.
  Проверка в handler'е не заменяет compare-and-swap в репозитории.
- Метрики — через `MetricsMiddleware` и `prommetrics`; route label не должен
  содержать сырой путь с идентификаторами (кардинальность).
- Метрики пула — через `pgxmetrics`; метрики лимитера и идемпотентности — через
  `ObserveRateLimit`/`ObserveIdempotency` с ограниченным набором outcome. Не
  добавляй в labels ключи, email, пути и другие значения высокой кардинальности.
- Tracing — только через `httpx.Tracing` с явным `Provider`. Без provider
  middleware полностью no-op; SDK, экспортёр и sampling настраивает приложение.
  Tracing ставится до AccessLog, чтобы `trace_id` попал в лог. Core не использует
  глобальный `otel.SetTracerProvider`.

## Тесты

- Unit: Domain/Application с фейковыми портами, без БД и сети.
- Integration: реальная PostgreSQL, gated по `TEST_DATABASE_URL`, всегда со
  `t.Skip`, если переменная не задана.
- HTTP: `httptest` для статусов, JSON-контракта и middleware.
- Для тестов используй `logger.Nop()` и `clock.NewFake`, чтобы не шуметь в выводе
  и не зависеть от времени.
- Новый код без тестов не принимается, если это поведение, а не тривиальный
  геттер.

## Работа с зависимостями

- Не добавляй новую библиотеку без необходимости; сначала stdlib.
- Go baseline — **1.26.0**, toolchain — **1.26.12**. Минимальный патч поднят из-за
  уязвимостей стандартной библиотеки (включая GO-2026-6859, исправленную только
  в Go 1.26.11); CI использует последний патч `1.26.x`.
  Поднимать `go`/`toolchain` без ADR нельзя.
- Основные версии: pgx v5.9.2, chi v5.2.2, x/text v0.45.0, x/time v0.12.0,
  x/image v0.49.0, redis/go-redis v9.14.0, prometheus/client_golang v1.23.2,
  OTel API v1.38.0, goose v3.26.0.
- `alicebob/miniredis` и `go.opentelemetry.io/otel/sdk` используются только в
  тестах; SDK и экспортёры не должны попадать в production-зависимости Core.
- После изменения зависимостей запускай `go mod tidy`, `make check` и
  `make vuln`. Не игнорируй находки govulncheck: обновляй зависимость или
  фиксируй недостижимость уязвимости осознанно.

## Добавление модуля

1. Создай `modules/<name>` с публичным пакетом (`module.go`, `config.go`,
   `api.go`) и `internal/{domain,application,adapters}`.
2. `New(Config)` валидирует зависимости; модуль не читает глобальный конфиг, не
   создаёт пул и не слушает порт.
3. Верни `Handler() http.Handler`, если модуль предоставляет HTTP API.
4. Добавь миграции с уникальными версиями и `embed`; версии модуля должны
   попадать в его закреплённый диапазон (см. ADR 0012).
5. Напиши unit-, integration- и HTTP-тесты.
6. Подключи модуль в `examples/company-site` и обнови документацию.
7. Прогони `make check` и integration-тесты.

Definition of Done модуля — раздел 10.3 технического задания.

## CI

- На каждый PR и push в `main` запускаются lint и test jobs; красный CI —
  блокер merge.
- lint: gofmt, go vet, golangci-lint, govulncheck. Находки govulncheck
  исправляются обновлением зависимости; игнорировать нельзя.
- test: сборка, `go test -race` с PostgreSQL, демо-миграции.
- Не отключай линтер или отдельное правило, чтобы «позеленить» PR; исправляй код
  или меняй конфигурацию отдельным осознанным изменением.
- После обновления зависимостей локально запускай `make check` и `make vuln`.

## Git

- Ветка под задачу, не работать напрямую в `main`.
- Коммиты в стиле Conventional Commits: `feat(core): ...`, `fix(auth): ...`,
  `docs: ...`, `style: ...`.
- Не коммитить секреты, локальные конфиги, бинарники и артефакты тестов.
