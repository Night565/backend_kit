# Модуль Auth

Контракт модуля аутентификации. Источник решений — ADR 0008 и ADR 0024; при
расхождении приоритет у ADR.

## Назначение

Email- и пароль-аутентификация для клиентских сайтов: регистрация, вход, выход,
текущий пользователь, смена и сброс пароля, управление сессиями. Модуль владеет
таблицами `auth_users`, `auth_sessions` и `auth_password_resets` и не читает
чужие таблицы.

## Текущий объём

Входит:

- публичная регистрация с режимом `open|closed`;
- админское создание пользователя через публичный метод модуля;
- вход, выход, выход из всех сессий;
- получение текущего пользователя;
- смена пароля с отзывом остальных сессий;
- сброс пароля по одноразовому токену с отзывом всех сессий;
- список и отзыв собственных сессий;
- роль `user|admin` как задел на авторизацию;
- статус `active|disabled` и аудит действий аутентификации;
- CSRF-защита unsafe-методов через `core/httpx`;
- rate limiting для register, login, password change, forgot и reset;
- очистка истёкших сессий и старых reset-токенов отдельной командой.

Не входит:

- управление статусом пользователя через HTTP;
- хранение аудита: приложение подключает свой `Auditor`;
- подтверждение email;
- OAuth и внешние провайдеры;
- RBAC, разрешения и проверка ролей на эндпоинтах;
- ограничение числа сессий.

## Публичный API

```go
package auth

type Config struct {
    DB            *pgxpool.Pool
    Logger        *slog.Logger
    Clock         clock.Clock
    Registration  RegistrationMode
    SessionTTL    time.Duration
    IdleTTL       time.Duration
    BcryptCost    int
    Cookie        CookieConfig
    CSRF          CSRFConfig
    RateLimit     RateLimitConfig
    MaxBodyBytes  int64
    PasswordReset PasswordResetConfig
}

type PasswordResetConfig struct {
    Enabled   bool
    TTL       time.Duration
    Retention time.Duration
    Notifier  PasswordResetNotifier
}

type PasswordResetEvent struct {
    UserID    uuid.UUID
    Email     string
    Token     string
    ExpiresAt time.Time
}

type PasswordResetNotifier interface {
    PasswordResetRequested(ctx context.Context, event PasswordResetEvent) error
}

type CookieConfig struct {
    Name     string
    Domain   string
    Secure   bool
    SameSite http.SameSite
}

type CSRFConfig struct {
    Disable    bool
    CookieName string
    HeaderName string
    Domain     string
    Secure     bool
    MaxAge     time.Duration
}

type RateLimitRule struct {
    PerMinute int
    Burst     int
}

type RateLimitConfig struct {
    Disable        bool
    Limiter        httpx.RateLimiter
    Register       RateLimitRule
    Login          RateLimitRule
    PasswordChange RateLimitRule
    PasswordForgot RateLimitRule
    PasswordReset  RateLimitRule
}

type RegistrationMode string

const (
    RegistrationClosed RegistrationMode = "closed"
    RegistrationOpen   RegistrationMode = "open"
)

type Role string

const (
    RoleUser  Role = "user"
    RoleAdmin Role = "admin"
)

type User struct {
    ID        uuid.UUID
    Email     string
    Role      Role
    CreatedAt time.Time
}

type CreateUserInput struct {
    Email    string
    Password string
    Role     Role
}

func New(cfg Config) (*Module, error)
func (m *Module) Handler() http.Handler
func (m *Module) Middleware(next http.Handler) http.Handler
func (m *Module) RequireAuth(next http.Handler) http.Handler
func (m *Module) AuthenticateToken(ctx context.Context, rawToken string) (Identity, error)
func (m *Module) CreateUser(ctx context.Context, in CreateUserInput) (User, error)
func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error)
func Migrations() fs.FS

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error)
```

`PasswordReset.Enabled` выключает forgot/reset маршруты. При включении обязателен
`Notifier`: Auth не импортирует Notifications, приложение передаёт адаптер,
который ставит письмо в очередь. `Cleanup` удаляет старые reset-токены и
истёкшие сессии.

`New` проверяет обязательные зависимости. `CreateUser` использует те же правила,
что публичная регистрация, но не создаёт сессию и может задать роль. Пустая роль
трактуется как `user`.

### Identity для соседних модулей

```go
type Identity struct {
    UserID    uuid.UUID
    SessionID uuid.UUID
    Role      Role
}

func IdentityFromContext(ctx context.Context) (Identity, bool)
```

`Module.Middleware` — опциональный middleware: анонимные запросы пропускаются,
невалидная cookie очищается. Ошибка хранилища в нём логируется, а запрос идёт
анонимно, чтобы публичные страницы не зависели от доступности Auth.
`Module.RequireAuth` — обязательный: без identity отдаёт `401`, при ошибке
хранилища — `500`. Если `Middleware` уже срезолвил пользователя, `RequireAuth`
не ходит в БД повторно.

```go
router.Use(authModule.Middleware)

router.Group(func(r chi.Router) {
    r.Use(authModule.RequireAuth)
    r.Get("/media/private", mediaHandler)
})
```

`AuthenticateToken` возвращает `Identity` для серверных и будущих bearer
сценариев, не трогая cookie и контекст. В контекст попадают только ID, session ID
и роль; email и токены соседним модулям не передаются.

### Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Registration` | нет | `closed` | `open` или `closed` |
| `SessionTTL` | нет | `720h` | больше нуля |
| `IdleTTL` | нет | `168h` | больше нуля |
| `BcryptCost` | нет | `12` | 10–14 |
| `Cookie.Name` | нет | `auth_session` или `__Host-auth_session` | непустое имя cookie |
| `Cookie.Domain` | нет | host-only | — |
| `Cookie.Secure` | нет | `false` | в production — `true` |
| `Cookie.SameSite` | нет | `Lax` | `Lax`, `Strict`; `None` только с `Secure` |
| `CSRF.Disable` | нет | `false` | по умолчанию защита включена |
| `CSRF.CookieName` | нет | `csrf_token` или `__Host-csrf_token` | — |
| `CSRF.HeaderName` | нет | `X-CSRF-Token` | — |
| `CSRF.MaxAge` | нет | сессионная cookie | не отрицательная |
| `RateLimit.Disable` | нет | `false` | — |
| `RateLimit.Register` | нет | 3/мин, burst 3 | положительные значения |
| `RateLimit.Login` | нет | 5/мин, burst 5 | положительные значения |
| `RateLimit.PasswordChange` | нет | 3/мин, burst 3 | положительные значения |
| `RateLimit.PasswordForgot` | нет | 3/мин, burst 3 | положительные значения |
| `RateLimit.PasswordReset` | нет | 5/мин, burst 5 | положительные значения |
| `RateLimit.Limiter` | нет | in-memory на процесс | для нескольких инстансов — Redis |
| `MaxBodyBytes` | нет | `8192` | больше нуля |
| `PasswordReset.Enabled` | нет | `false` | при `true` нужен `Notifier` |
| `PasswordReset.TTL` | нет | `1h` | больше нуля, не больше `24h` |
| `PasswordReset.Retention` | нет | `24h` | не отрицательное |
| `PasswordReset.Notifier` | при `Enabled` | — | не `nil` |

Модуль не читает конфигурацию приложения и не создаёт пул. Приложение передаёт
только нужные поля.

Если задан `RateLimit.Limiter`, его rate и burst настраивает приложение (например,
`httpx/ratelimitredis`); модуль разделяет ключи префиксом endpoint. Без
`Limiter` создаётся отдельный in-memory limiter на процесс для каждого endpoint.

## HTTP-контракт

`Handler()` возвращает маршруты относительно корня. Приложение монтирует его
как `/api/v1/auth`, поэтому полные пути ниже указаны с этим префиксом.

Все успешные ответы — `{"data": ...}`, ошибки — конверт `core/httpx`.

Небезопасные методы проходят через `httpx.CSRF`; `register`, `login`,
`password/change`, `password/forgot` и `password/reset` — через
`httpx.RateLimit` с `FailOpen: false`. Тело запроса ограничено 8 KiB, ответы
отдаются с `Cache-Control: no-store`.

### GET /api/v1/auth/csrf

Публичный safe-метод для bootstrap CSRF. Выставляет CSRF-cookie и отвечает
`204 No Content`. Клиент читает cookie и отправляет её значение в заголовке
`X-CSRF-Token` на каждом unsafe-запросе. Если CSRF выключен, endpoint остаётся
доступным и просто отвечает `204`.

### Cookie

После `register` и `login` сервер выставляет cookie:

```text
Set-Cookie: auth_session=<token>; Path=/; HttpOnly; SameSite=Lax; Max-Age=2592000; Expires=...
```

При `Secure=true` и пустом `Domain` имя по умолчанию — `__Host-auth_session`.
`Secure` и `Domain` добавляются, если заданы в конфигурации. При logout и при
`401` устаревшая cookie очищается (`Max-Age=0`).

### POST /api/v1/auth/register

Публичная регистрация и автоматический вход.

Запрос:

```json
{"email": "User@Example.com ", "password": "correct horse battery staple"}
```

Успех — `201 Created`, cookie сессии:

```json
{
  "data": {
    "user": {
      "id": "0f0f0f0f-0f0f-0f0f-0f0f-0f0f0f0f0f0f",
      "email": "user@example.com",
      "role": "user",
      "created_at": "2026-12-10T12:00:00Z"
    }
  }
}
```

Ошибки: `403` если регистрация выключена, `409` если email занят, `422` при
невалидных полях.

### POST /api/v1/auth/login

Запрос:

```json
{"email": "user@example.com", "password": "correct horse battery staple"}
```

Успех — `200 OK`, cookie сессии и пользователь в конверте `data`. Ошибка
аутентификации — всегда `401 unauthorized` с сообщением
`Invalid email or password`, без указания, что именно неверно.

### POST /api/v1/auth/logout

Идемпотентный выход: удаляет текущую сессию, если она есть, и очищает cookie.
Ответ — `204 No Content` даже без cookie или с истёкшей сессией.

### POST /api/v1/auth/logout-all

Требует действующую сессию. Удаляет все сессии пользователя и очищает cookie.
Ответ — `204 No Content`, без сессии — `401`.

### GET /api/v1/auth/me

Требует действующую сессию. Возвращает текущего пользователя в том же формате,
что `register` и `login`. Без сессии — `401`.

### POST /api/v1/auth/password/change

Требует действующую сессию.

```json
{"current_password": "old password", "new_password": "new password"}
```

Успех — `204 No Content`. Текущая сессия остаётся действующей, остальные сессии
пользователя отзываются. `new_password` должен отличаться от текущего; иначе
`422` с деталью `current_password: mismatch`. Неверный текущий пароль — `422` с
деталью `current_password: mismatch`.

### POST /api/v1/auth/password/forgot

Доступен только при `PasswordReset.Enabled`. Не требует сессии.

```json
{"email": "user@example.com"}
```

Ответ всегда `202 Accepted`, если email синтаксически валиден:

```json
{
  "data": {
    "message": "If the account exists, a password reset email has been sent"
  }
}
```

Существование аккаунта не раскрывается: для неизвестного email или
отключённого пользователя письмо не создаётся, но ответ тот же. Предыдущие
активные reset-токены пользователя инвалидируются. Ошибка отправки письма
логируется, но не меняет ответ: токен уже сохранён, пользователь может
запросить новое письмо.

### POST /api/v1/auth/password/reset

Доступен только при `PasswordReset.Enabled`. Не требует сессии.

```json
{"token": "single-use-token", "new_password": "new password"}
```

Успех — `204 No Content`, cookie текущей сессии очищается. Токен одноразовый,
живёт `PasswordReset.TTL`, хранится в БД только как SHA-256. После успешного
сброса все сессии пользователя отзываются. Неизвестный, использованный или
истёкший токен — `400 invalid_request` с общим сообщением.

### GET /api/v1/auth/sessions

Требует действующую сессию. Возвращает сессии пользователя, новые сверху:

```json
{
  "data": {
    "sessions": [
      {
        "id": "6a6a6a6a-6a6a-6a6a-6a6a-6a6a6a6a6a6a",
        "created_at": "2026-12-10T12:00:00Z",
        "last_used_at": "2026-12-10T12:30:00Z",
        "user_agent": "Mozilla/5.0",
        "ip": "203.0.113.10",
        "current": true
      }
    ]
  }
}
```

`last_used_at` может быть `null`. Хэш и сам токен не возвращаются.

### DELETE /api/v1/auth/sessions/{sessionID}

Требует действующую сессию. Отзывает собственную сессию. Ответ — `204`.
Несуществующая, чужая или некорректная `sessionID` — `404 not_found`, чтобы не
раскрывать существование чужих сессий. Отзыв текущей сессии также очищает
cookie.

## Ошибки

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый JSON, пустое тело или недействительный reset-токен |
| `validation_failed` | 422 | email, пароль или смена пароля не прошли проверку |
| `unauthorized` | 401 | нет, просрочена или отозвана сессия; неверная пара email/пароль |
| `forbidden` | 403 | публичная регистрация выключена; CSRF-токен отсутствует или неверен |
| `not_found` | 404 | сессия не найдена или принадлежит другому пользователю |
| `conflict` | 409 | email уже зарегистрирован |
| `payload_too_large` | 413 | тело запроса больше лимита |
| `unsupported_media_type` | 415 | Content-Type не `application/json` |
| `rate_limited` | 429 | превышен лимит попыток; есть `Retry-After` |
| `request_timeout` | 504 | истёк дедлайн контекста |
| `internal_error` | 500 | ошибка БД, хэшера или генератора токенов |

Наружу не отдаются SQL, cause, хэши, токены и факт существования пользователя
при логине.

## Валидация

- `email`: обязателен, валидный email, не длиннее 254 символов; обрезается и
  приводится к нижнему регистру до проверки уникальности.
- `password` / `new_password`: от 8 символов; не длиннее 72 байт, верхняя
  граница обусловлена bcrypt; NUL-байты запрещены.
- `current_password`: обязателен; при смене пароля должен совпасть с текущим.
- `new_password` не должен совпадать с `current_password`.
- `token` для reset: обязателен, обрезается, не длиннее 512 символов; сырой
  токен не логируется и не возвращается.
- Детали ошибок содержат публичные имена полей (`email`, `password`,
  `current_password`, `new_password`) и код правила.

## Модель данных

```sql
CREATE TABLE auth_users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX auth_users_email_lower_key ON auth_users (lower(email));

CREATE TABLE auth_sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth_users (id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    user_agent text,
    ip text,
    created_at timestamptz NOT NULL,
    last_used_at timestamptz,
    expires_at timestamptz NOT NULL
);

CREATE INDEX auth_sessions_user_id_idx ON auth_sessions (user_id);
CREATE INDEX auth_sessions_expires_at_idx ON auth_sessions (expires_at);

CREATE TABLE auth_password_resets (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES auth_users (id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz
);

CREATE INDEX auth_password_resets_user_idx
    ON auth_password_resets (user_id, created_at DESC);
CREATE INDEX auth_password_resets_cleanup_idx
    ON auth_password_resets (expires_at, used_at);
```

Email хранится уже нормализованным; уникальный индекс по `lower(email)`
защищает от гонок и старых данных. `token_hash` имеет длину 32 байта; сырой
токен в БД не попадает.

## Domain

`values.Email` — непрозрачный value object в `internal/domain/values`: поле
закрыто, создать значение можно только через `NewEmail`, который обрезает
пробелы, приводит к нижнему регистру и проверяет инварианты. `Role` и
`UserStatus` остаются enum'ами в `domain`: у них нет payload, и отдельный пакет
только добавил бы пустую косвенность.

## Application

Порты:

```go
type Store interface {
    Users() UserRepository
    Sessions() SessionRepository
    PasswordResets() PasswordResetRepository
    InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}

type PasswordHasher interface {
    Hash(password string) (string, error)
    Compare(hash, password string) error
    NeedsRehash(hash string) bool
    DummyHash() string
}

type SessionTokens interface {
    Generate() (raw string, hash []byte, err error)
    Hash(raw string) []byte
}

type Auditor interface {
    Record(ctx context.Context, event AuditEvent)
}

type PasswordResetNotifier interface {
    PasswordResetRequested(ctx context.Context, event PasswordResetEvent) error
}
```

`UserRepository.UpdatePassword` принимает старый и новый хэш и возвращает
`(updated bool, err error)`: это compare-and-swap, защищающий от конкурентной
перезаписи. `Store` скрывает транзакции от Application: postgres-адаптер
возвращает tx-scoped реализацию внутри `InTx`, поэтому Application не
импортирует pgx. `Auditor` по умолчанию no-op.

Сценарии:

| Сценарий | Транзакция | Поведение |
|---|---|---|
| `Register` | да | проверяет режим, создаёт активного пользователя и сессию, пишет аудит |
| `CreateUser` | нет | создаёт активного пользователя без сессии, роль задаёт вызывающий |
| `Login` | нет | ищет по email, сравнивает пароль, проверяет статус, пересчитывает устаревший хэш, создаёт сессию, пишет аудит |
| `Authenticate` | нет | находит сессию по хэшу, проверяет абсолютный и idle TTL, статус пользователя, обновляет `last_used_at` |
| `Logout` | нет | удаляет сессию по хэшу, отсутствие — не ошибка |
| `LogoutAll` | нет | удаляет все сессии пользователя |
| `ChangePassword` | да | compare-and-swap по старому хэшу и удаление всех сессий, кроме текущей; конкурентная смена — `409` |
| `RequestPasswordReset` | да | инвалидирует старые токены, создаёт новый и вызывает `Notifier` после коммита; неизвестный email не раскрывается |
| `ResetPassword` | да | блокирует токен, проверяет TTL и single-use, меняет хэш и отзывает все сессии |
| `ListSessions` | нет | отдаёт активные сессии пользователя без токенов |
| `RevokeSession` | нет | удаляет сессию, только если она принадлежит пользователю |
| `Cleanup` | нет | удаляет старые reset-токены и истёкшие сессии батчами |

`last_used_at` обновляется не чаще одного раза в минуту. Истёкшая или idle
сессия считается отсутствующей и удаляется при чтении.

## Безопасность

- Пароли — bcrypt, стоимость 12 по умолчанию; при устаревших параметрах хэш
  пересчитывается во время успешного входа.
- Токен сессии — 32 случайных байта из `crypto/rand`, base64url без padding;
  в БД — SHA-256.
- Reset-токен — тоже 32 случайных байта; в БД хранится только SHA-256, токен
  одноразовый и живёт не больше 24 часов. Запрос сброса не раскрывает
  существование email, а успешный сброс отзывает все сессии. `Notifier`
  получает сырой токен и обязан не логировать его.
- Идентификаторы — UUIDv7: время в старших битах, локальность вставок и никакой
  последовательности, которую можно предсказать.
- Логин выполняет сравнение с фиктивным хэшем при отсутствии пользователя,
  чтобы время ответа не выдавало существование email; отключённый пользователь
  получает тот же общий `401`.
- Cookie: `HttpOnly`, `SameSite=Lax`, `Secure` из конфигурации; при `Secure` и
  пустом `Domain` используется префикс `__Host-`. Токен не попадает в логи и JSON.
- CSRF — double-submit: токен в отдельной cookie и заголовке
  `X-CSRF-Token`; unsafe-методы без совпадения получают `403`.
- Rate limiting включён по умолчанию для register, login, password change,
  forgot и reset, `FailOpen: false`; для нескольких инстансов приложение
  подключает Redis limiter.
- Аудит фиксирует действие, результат и причину отказа с user/session ID, IP и
  user agent; пароли, токены и email в события не попадают.
- В контекст соседних модулей попадают только `UserID`, `SessionID` и `Role`;
  токены и email не экспортируются через `IdentityFromContext`.
- `SameSite=Lax` защищает от cross-site POST с cookie, но требует same-site
  размещения API и фронтенда. Cross-site сценарий — ответственность приложения.
- Роль не даёт прав сама по себе: `admin` трактуется модулем Access как
  суперпользователь, остальные проверки выполняет Access по permissions.
- Для защищённых маршрутов приложение монтирует `auth.Middleware` до Access и
  использует `access.Require`; Auth не проверяет бизнес-права.

## Миграции

- `01001_auth_users.sql`
- `01002_auth_sessions.sql`
- `01003_auth_password_resets.sql`

Диапазон версий Auth — 1000–1999, чтобы модули не конфликтовали при объединении
FS. `Migrations()` возвращает встроенный `fs.FS`; приложение объединяет источники
через `migrations.NewMulti`:

```go
runner, err := migrations.NewMulti(db, []migrations.Source{
    {Name: "company-site", FS: demomigrations.FS},
    {Name: "auth", FS: auth.Migrations()},
}, migrations.Config{Verbose: cfg.Log.Level == "debug"}, log)
```

Дубликат версии — ошибка запуска миграций, а не «последний победил».

## Тесты

- Unit: Domain и Application на фейковых `Store`, `PasswordHasher`,
  `SessionTokens`, `Auditor`, `clock.NewFake`.
- Fuzz: нормализация email идемпотентна и не паникует на произвольном вводе.
- Integration: PostgreSQL по `TEST_DATABASE_URL`, иначе `t.Skip`.
- HTTP: `httptest` для статусов, cookie, JSON-конверта и middleware.
- Middleware: опциональный резолв, анонимный запрос, очистка cookie, `401` у
  `RequireAuth` и отсутствие повторного запроса после `Middleware`.
- Contract: `New` с минимальной конфигурацией и проверка ошибок конфигурации.

## Интеграция в приложение

```yaml
auth:
  registration: open
  session_ttl: 720h
  idle_ttl: 168h
  bcrypt_cost: 12
  max_body_bytes: 8192
  cookie:
    secure: false
    domain: ""
  csrf:
    disable: false
  rate_limit:
    disable: false
    login:
      per_minute: 5
      burst: 5
    password_forgot:
      per_minute: 3
      burst: 3
    password_reset:
      per_minute: 5
      burst: 5
  password_reset:
    enabled: true
    ttl: 1h
    retention: 24h
```

```go
authModule, err := auth.New(auth.Config{
    DB:           pool,
    Logger:       log,
    Clock:        clock.New(),
    Registration: cfg.Auth.Registration,
    SessionTTL:   cfg.Auth.SessionTTL,
    IdleTTL:      cfg.Auth.IdleTTL,
    BcryptCost:   cfg.Auth.BcryptCost,
    Cookie:       auth.CookieConfig{Secure: cfg.Auth.Cookie.Secure, Domain: cfg.Auth.Cookie.Domain},
    MaxBodyBytes: cfg.Auth.MaxBodyBytes,
    PasswordReset: auth.PasswordResetConfig{
        Enabled:  true,
        TTL:      time.Hour,
        Notifier: passwordResetNotifier,
    },
})
router.Mount("/api/v1/auth", authModule.Handler())
```

`passwordResetNotifier` — адаптер приложения; он превращает
`auth.PasswordResetEvent` в письмо Notifications. Auth не импортирует
Notifications и не знает URL фронтенда.

Шаблон `auth.password_reset` создаётся через admin API Notifications. В данных
доступны `email`, `token`, `expires_at`, `user_id` и готовая ссылка `reset_url`:

```text
{{ .reset_url }}
```

Без шаблона Auth продолжает работать: запрос сброса принимается, но ошибка
постановки письма в очередь логируется.

Очистка истёкших сессий и старых reset-токенов:

```bash
make auth-cleanup
```

Админское создание пользователя в demo-приложении — отдельная CLI-команда,
вызывающая `authModule.CreateUser`:

```bash
printf 'password123' | go run ./examples/company-site/cmd/users create \
  -email admin@example.com -role admin
```

Модуль подключён в `examples/company-site/internal/bootstrap`, миграции
объединены в `cmd/migrate`, а `/api/v1/auth` смонтирован в роутере приложения.
