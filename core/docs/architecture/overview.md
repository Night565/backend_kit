# Архитектура Studio Backend Kit

## Назначение

Библиотека ускоряет создание backend-части клиентских сайтов: модули авторизации,
медиа, форм, уведомлений, контента и ecommerce подключаются в обычное
Go-приложение без копирования исходников. Каждый сайт — отдельный процесс,
конфигурация и база.

## Слои

```text
Delivery ───────┐
Infrastructure ─┼──> Application ───> Domain
                │
Composition Root┘
```

- **Domain** — сущности, value objects, инварианты, доменные ошибки.
- **Application** — сценарии (commands/queries), порты зависимостей.
- **Infrastructure** — PostgreSQL, файловые хранилища, криптография, внешние API.
- **Delivery** — HTTP-обработчики, DTO, маршруты.
- **Composition Root** — клиентское приложение, обычно `internal/bootstrap`.

Domain не импортирует Application, Infrastructure, `net/http`, chi, pgx или SDK.
Application не знает о транспорте и конкретной БД.

## Core

Core содержит только технические примитивы, полезные нескольким модулям:

| Пакет | Ответственность |
|---|---|
| `core/errors` | стабильные коды ошибок и HTTP-статусы |
| `core/clock` | инъекция времени |
| `core/validation` | validator/v10 → единый формат field errors |
| `core/config` | YAML + env, строгая валидация, redacted secrets |
| `core/logger` | slog, уровни, редакция секретов, request ID |
| `core/database` | pgxpool, DBTX, транзакции, классы ошибок PostgreSQL, метрики пула |
| `core/httpx` | server, middleware, JSON-контракт, CORS, health |
| `core/events` | синхронный in-process dispatcher |
| `core/migrations` | goose runner поверх embedded FS |

Публичные пакеты Core не импортируют `modules/*`. Бизнес-правил в Core нет.

## Модуль

Модуль — отдельный пакетный набор с публичной точкой входа:

```text
modules/<name>/
  module.go          # New, Config, Handler
  api.go             # публичные контракты для соседних модулей
  internal/
    domain/
    application/{commands,queries,ports}
    adapters/{postgres,http,...}
  migrations/
  tests/
```

Правила:

1. Клиент импортирует только `modules/<name>`, не `internal/*`.
2. Зависимости (`*pgxpool.Pool`, logger, clock, hasher) передаются в `New`.
3. Модуль не читает глобальный конфиг и не создаёт собственный пул.
4. Модуль возвращает `http.Handler`, приложение монтирует его через `router.Mount`.
5. Модуль владеет своими таблицами и миграциями; чужие таблицы не читает.
6. Фоновые workers запускаются только через явный lifecycle (`Start(ctx)`/`Close`).
7. Межмодульное взаимодействие — синхронный интерфейс, объявленный потребителем,
   либо событие после успешного коммита.

## Поток запроса

```text
RequestID → RealIP → Tracing → Metrics → AccessLog → Recover → Timeout → SecurityHeaders → CORS → router → module handler
```

- Request ID генерируется или принимается только в безопасном формате, попадает в
  контекст, ответ и логи.
- Метрики HTTP, пула БД, rate limit и идемпотентности опциональны: без
  `prommetrics`/`pgxmetrics` они не создаются и не занимают память.
- Tracing опционален: без переданного OTel provider middleware ничего не делает;
  при включении `trace_id`/`span_id` попадают в логи.
- Паника превращается в 500 с безопасным телом; stack trace остаётся в логах.
- Ошибки модулей уже имеют код и статус, `httpx.WriteError` только сериализует их.

## Транзакции

Транзакция открывается в Application use case, которому нужна атомарность.
Репозитории принимают `database.DBTX`, поэтому работают и с пулом, и с `pgx.Tx`.
Внешние HTTP-вызовы и отправка email внутри транзакции не выполняются.

## Конфигурация и секреты

Каждое приложение объявляет свою структуру и передаёт модулю только нужные поля.
YAML парсится строго (неизвестный ключ — ошибка). Секреты описываются как
`config.Secret` и читаются из окружения через `config.SecretFromEnv`; при печати,
JSON/YAML-сериализации и логировании значение заменяется на `[REDACTED]`.

## Следующие шаги

1. Auth — реализован: domain, application, postgres/http adapters, миграции,
   CSRF, rate limiting, password reset через Notifications и тесты.
2. Access — реализован: фиксированные роли `admin`/`user`, permissions,
   admin-набор прав с ETag/If-Match, аудит и тесты.
3. Media — реализован: изображения, варианты, локальное хранилище, выдача,
   права, аудит и очистка.
4. Forms — реализован: динамические формы, публичная отправка, заявки, права,
   антиспам, события, retention и очистка.
5. Notifications — реализован: SMTP, шаблоны, правила, очередь доставки,
   повторы, права, аудит и очистка.
6. Content — реализован: страницы, статьи, блоки, SEO, публикация по
   расписанию, ревизии, архив, события и очистка.
7. SEO — реализован: редиректы, sitemap, robots, публичный resolve и интеграция
   с опубликованными записями Content.
8. Catalog — реализован: категории, товары, варианты, опции, атрибуты, цены,
   витрина, schema-check, sitemap и очистка.
9. Cart — реализован: гостевые и пользовательские корзины, merge, актуальные
   цены Catalog, события и очистка.
10. Orders — реализован: checkout из Cart в общей транзакции, снимки заказа,
    статусы, история, гостевая выдача, события и оплата через публичный контракт.
11. Следующий модуль ecommerce — Payments.
12. Стабилизация публичных контрактов и `v1.0.0`.
