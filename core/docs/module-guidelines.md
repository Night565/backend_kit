# Правила модулей

Документ фиксирует контракт модуля после реализации Core MVP. Менять его следует
осознанно, через ADR.

## Публичный API

```go
package auth

type Config struct {
    DB             *pgxpool.Pool
    Logger         *slog.Logger
    Clock          clock.Clock
    SessionCookie  string
    // ... только то, что нужно модулю
}

func New(cfg Config) (*Module, error)
func (m *Module) Handler() http.Handler
func (m *Module) Close() error // только если модуль владеет ресурсами
```

Требования:

- `New` проверяет обязательные зависимости и возвращает понятную ошибку.
- Модуль не читает глобальный конфиг, не создаёт пул БД и не слушает порт.
- Опциональные возможности выключены по умолчанию.
- Domain-сущности и репозитории не экспортируются без необходимости.
- Публичные контракты для соседних модулей лежат в `api.go` и минимальны.

## Внутренняя структура

```text
internal/
  domain/          # сущности, value objects, ошибки, инварианты
  application/
    commands/      # изменение состояния
    queries/       # чтение и read models
    ports/         # интерфейсы зависимостей
  adapters/
    postgres/      # реализации портов
    http/          # DTO, handlers, routes
```

CQRS-lite: папки `commands`/`queries` используются там, где это делает код
понятнее. Простой модуль может обойтись обычными use case.

## HTTP

- DTO запросов/ответов отделены от Domain.
- Вход валидируется на границе через `core/validation`, бизнес-инварианты
  повторно проверяются в Application/Domain.
- Ответы пишутся через `httpx.WriteJSON` / `httpx.WriteError`.
- Модуль возвращает `http.Handler`; приложение монтирует его с версией API:
  `router.Mount("/api/v1/auth", authModule.Handler())`.
- Модульные middleware — обычные `func(http.Handler) http.Handler`.
- Модуль документирует свои endpoints OpenAPI-фрагментом или разделом в
  `core/docs/modules/`; коды ошибок берутся из `core/errors`.

## Данные

- Модуль владеет префиксованными таблицами (`auth_users`, `auth_sessions`).
- Миграции модуля лежат в `migrations/` и встраиваются через `embed`.
- Версии миграций уникальны в рамках приложения и попадают в диапазон модуля:
  приложение 1–999, Auth 1000–1999, Access 2000–2999, Media 3000–3999,
  Forms 4000–4999 и далее по ADR 0012.
- Приложение собирает источники через `migrations.NewMulti`; дубликат версии —
  ошибка, а не «последний победил».
- Runner берёт PostgreSQL advisory lock, поэтому параллельные deploy-job'ы не
  применяют миграции одновременно.
- Чужой идентификатор хранится как ссылка; чужая таблица не изменяется.

## Ошибки и логи

- Application возвращает `*errors.Error` с кодом из `core/errors`.
- Cause сохраняется для логов, но не попадает в HTTP-ответ.
- Пароли, токены, cookie и DSN не логируются; logger дополнительно редактирует
  чувствительные ключи.
- Ошибки обработчиков событий логируются; политика повторов должна быть явной.

## Тесты

1. Unit: Domain и Application с фейковыми портами.
2. Integration: PostgreSQL из `TEST_DATABASE_URL`.
3. HTTP: `httptest` для маршрутов, статусов и JSON-контракта.
4. Contract: `New` работает с минимальной конфигурацией.

Definition of Done модуля описан в техническом задании, раздел 10.3.
