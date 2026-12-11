# Модуль Access

Контракт модуля авторизации. Источник решений — ADR 0020; при расхождении
приоритет у ADR.

## Назначение

Проверка прав и управление набором прав роли `user`. Модуль работает поверх
`auth.Identity` и не читает таблицы Auth. Access владеет таблицами
`access_roles` и `access_role_permissions`.

## Текущий объём

Входит:

- фиксированные роли `admin` и `user`;
- `admin` как суперпользователь;
- один общий набор permission-ов для всех не-администраторов;
- проверка одного permission в middleware и в use case;
- выдача текущих прав пользователя для UI;
- админское чтение и замена набора прав с `ETag`/`If-Match`;
- аудит изменений набора прав.

Не входит:

- произвольные роли, CRUD ролей и назначение ролей пользователям;
- персональные права;
- хранение каталога permissions в БД;
- роли как иерархия или наследование;
- управление пользователями и их статусом;
- выдача прав через CLI.

## Публичный API

```go
package access

type Config struct {
    DB           *pgxpool.Pool
    Logger       *slog.Logger
    Clock        clock.Clock
    CSRF         CSRFConfig
    MaxBodyBytes int64
    Auditor      Auditor
}

type CSRFConfig struct {
    Disable    bool
    CookieName string
    HeaderName string
    Domain     string
    Secure     bool
    MaxAge     time.Duration
}

type AuditEvent struct {
    Action  string
    Outcome string
    ActorID uuid.UUID
    Added   []string
    Removed []string
    Version int64
}

type Auditor interface {
    Record(ctx context.Context, event AuditEvent)
}

type Rights struct {
    Superuser   bool
    Permissions []string
}

func New(cfg Config) (*Module, error)
func (m *Module) Handler() http.Handler
func (m *Module) Require(permission string) func(http.Handler) http.Handler
func (m *Module) Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
func (m *Module) Rights(ctx context.Context, identity auth.Identity) (Rights, error)
func Migrations() fs.FS
```

`New` проверяет обязательные зависимости и параметры. `Can` возвращает `true`
для `admin` без запроса в БД. Для `user` проверяется общий набор; для остальных
ролей — `false`. Невалидный permission в `Can`/`Require` считается ошибкой
программиста и возвращается как `500`, а не молчаливым запретом.

`Require` — middleware для защищённых маршрутов. Без identity отдаёт `401`,
при ошибке хранилища — `500`, без права — `403`. Отказы логируются с request ID,
permission и user ID.

### Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `CSRF.Disable` | нет | `false` | по умолчанию защита включена |
| `CSRF.CookieName` | нет | `csrf_token` или `__Host-csrf_token` | валидное имя cookie |
| `CSRF.HeaderName` | нет | `X-CSRF-Token` | — |
| `CSRF.MaxAge` | нет | сессионная cookie | не отрицательная |
| `MaxBodyBytes` | нет | `65536` | больше нуля |
| `Auditor` | нет | slog-адаптер | — |

Модуль не читает конфигурацию приложения и не создаёт пул. Для общего с Auth
CSRF приложение передаёт одинаковые `CSRFConfig` в оба модуля.

## Permission

Формат — `resource.action`, минимум два сегмента:

```text
content.article.read
media.asset.upload
forms.submission.read
```

Правила:

- только `a-z`, `0-9` и `_` внутри сегмента;
- сегменты разделяются точкой, пустых сегментов нет;
- длина от 3 до 128 символов;
- значения приводятся к нижнему регистру и обрезаются по краям;
- дубликаты в одном запросе отклоняются;
- не более 200 permission-ов в наборе.

Владелец функциональности объявляет константу в своём корневом пакете:

```go
package content

const PermissionArticleRead = "content.article.read"
```

Приложение применяет её на маршруте и/или передаёт в use case:

```go
router.With(accessModule.Require(content.PermissionArticleRead)).
    Get("/articles", handler)
```

## HTTP-контракт

`Handler()` возвращает маршруты относительно корня. Приложение монтирует его
как `/api/v1/access`.

Все успешные ответы — `{"data": ...}`, ошибки — конверт `core/httpx`.
Небезопасные методы проходят через `httpx.CSRF`; тело запроса ограничено
64 KiB; ответы отдаются с `Cache-Control: no-store`.

### GET /api/v1/access/me

Требует действующую сессию. Возвращает права текущего пользователя:

```json
{
  "data": {
    "superuser": false,
    "permissions": ["content.article.read", "media.asset.upload"]
  }
}
```

Для администратора `superuser` равен `true`, а `permissions` — пустой массив:
права не перечисляются, потому что администратор не ограничен набором.

### GET /api/v1/access/permissions

Только для администратора. Возвращает набор прав роли `user` и его версию.
Заголовок `ETag` содержит версию набора.

```json
{
  "data": {
    "role": "user",
    "version": 3,
    "permissions": ["content.article.read", "media.asset.upload"],
    "updated_at": "2026-12-11T12:00:00Z"
  }
}
```

### PUT /api/v1/access/permissions

Только для администратора. Полностью заменяет набор прав роли `user`.

Обязательный заголовок `If-Match` со значением `ETag` из `GET`. Без заголовка
или при несовпадении — `412 precondition_failed`: параллельная правка не
перетирается.

```http
PUT /api/v1/access/permissions
If-Match: "3"
Content-Type: application/json

{"permissions": ["content.article.read", "content.article.update"]}
```

Успех — `200 OK`, новое состояние и новый `ETag`:

```json
{
  "data": {
    "role": "user",
    "version": 4,
    "permissions": ["content.article.read", "content.article.update"],
    "updated_at": "2026-12-11T12:05:00Z"
  }
}
```

Если набор не изменился, версия не увеличивается и ответ остаётся прежним.
Пустой массив допустим и означает, что у роли `user` нет прав.

Ошибки:

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый JSON или пустое тело |
| `validation_failed` | 422 | невалидный permission, дубликат или больше 200 |
| `unauthorized` | 401 | нет действующей сессии |
| `forbidden` | 403 | пользователь не администратор; CSRF-токен отсутствует или неверен |
| `precondition_failed` | 412 | нет `If-Match` или версия не совпала |
| `payload_too_large` | 413 | тело больше лимита |
| `unsupported_media_type` | 415 | Content-Type не `application/json` |
| `request_timeout` | 504 | истёк дедлайн контекста |
| `internal_error` | 500 | ошибка БД или отсутствует строка роли |

## Модель данных

```sql
CREATE TABLE access_roles (
    name text PRIMARY KEY,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT access_roles_name_check
        CHECK (name ~ '^[a-z][a-z0-9_]*$')
);

INSERT INTO access_roles (name, version, created_at, updated_at)
VALUES ('user', 1, now(), now());

CREATE TABLE access_role_permissions (
    role text NOT NULL REFERENCES access_roles (name) ON DELETE CASCADE,
    permission text NOT NULL,
    PRIMARY KEY (role, permission),
    CONSTRAINT access_role_permissions_permission_check
        CHECK (char_length(permission) BETWEEN 3 AND 128
               AND permission ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$')
);
```

`admin` в таблице не хранится: это bootstrap-суперпользователь из Auth.
Строка `user` создаётся миграцией. `version` защищает набор от конкурентной
перезаписи и формирует `ETag`.

## Application

Порты:

```go
type Store interface {
    Permissions() PermissionRepository
    InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}

type PermissionRepository interface {
    Role(ctx context.Context, name string) (domain.RoleInfo, error)
    LockRole(ctx context.Context, name string) (domain.RoleInfo, error)
    Permissions(ctx context.Context, role string) ([]domain.Permission, error)
    HasPermission(ctx context.Context, role, permission string) (bool, error)
    Replace(ctx context.Context, role string, permissions []domain.Permission) error
    BumpVersion(ctx context.Context, role string, at time.Time) (int64, error)
}

type Auditor interface {
    Record(ctx context.Context, event AuditEvent)
}
```

Сценарии:

| Сценарий | Транзакция | Поведение |
|---|---|---|
| `Can` | нет | admin — `true`; user — проверка permission; остальные — `false` |
| `Rights` | нет | admin — суперпользователь; user — весь набор |
| `PermissionSet` | нет | версия и набор прав роли `user` |
| `UpdateUserPermissions` | да | валидация, блокировка роли, CAS по версии, замена, bump версии, аудит |

`UpdateUserPermissions` не пишет версию, если набор не изменился. Внутри
транзакции нет HTTP-вызовов; аудит пишется после успешного коммита.

Кэш прав живёт в контексте запроса. `Require` создаёт кэш до проверки, поэтому
несколько проверок в одном запросе не повторяют запрос в БД. Кэш между
запросами не сохраняется.

## Безопасность

- Deny-by-default: нет identity — `401`, неизвестная роль — нет прав.
- `admin` — единственная роль с полным доступом; она не перечисляется в
  permissions.
- Admin-маршруты проверяют роль до чтения тела запроса.
- CSRF защищает `PUT`; cookie и заголовок по умолчанию совпадают с Auth.
- `If-Match` обязателен для изменения набора, проверка в handler дополняется
  compare-and-swap в репозитории.
- В логи и аудит не попадают email, токены и cookie. Аудит фиксирует актора,
  версию и добавленные/убранные permission-ы.
- Permission-ы не содержат секретов и PII; это стабильные идентификаторы.

## Интеграция в приложение

```go
authModule, err := auth.New(auth.Config{ /* ... */ })
accessModule, err := access.New(access.Config{
    DB:     pool,
    Logger: log,
    Clock:  clk,
    CSRF: access.CSRFConfig{
        Disable: cfg.Auth.CSRF.Disable,
        Secure:  cfg.Auth.Cookie.Secure,
        Domain:  cfg.Auth.Cookie.Domain,
    },
})

router.Use(authModule.Middleware)
router.Mount("/api/v1/auth", authModule.Handler())
router.Mount("/api/v1/access", accessModule.Handler())
```

`auth.Middleware` должен быть смонтирован до Access: он кладёт identity в
контекст. Если identity нет, Access вернёт `401`, но не будет очищать
auth-cookie — это ответственность `auth.RequireAuth` на защищённых маршрутах.

Миграции подключаются через `migrations.NewMulti`:

```go
runner, err := migrations.NewMulti(db, []migrations.Source{
    {Name: "company-site", FS: demomigrations.FS},
    {Name: "auth", FS: auth.Migrations()},
    {Name: "access", FS: access.Migrations()},
}, migrations.Config{}, log)
```

## Тесты

- Unit: Domain и Application с фейковыми портами, без БД и сети.
- Integration: PostgreSQL по `TEST_DATABASE_URL`, уникальная схема, миграции
  Auth + Access; проверяются ограничения, CAS, конкурентная замена, откат.
- HTTP: `httptest` для статусов, cookie, CSRF, ETag, `If-Match`, JSON-конверта и
  middleware.
- Contract: `New` с минимальной конфигурацией, маршруты демо и OpenAPI.
- Fuzz: валидатор permission на произвольном вводе.
