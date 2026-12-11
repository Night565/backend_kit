# Модуль Media

Контракт модуля загрузки и выдачи изображений. Источник решений — ADR 0021; при
расхождении приоритет у ADR.

## Назначение

Приём изображений, безопасная обработка, хранение вариантов и выдача файлов.
Модуль владеет таблицами `media_assets`, `media_variants` и
`media_blob_intents` и не читает таблицы Auth или Access.

## Текущий объём

Входит:

- загрузка JPEG, PNG и WebP через multipart;
- декодирование, применение EXIF orientation, удаление метаданных и
  перекодирование;
- варианты `original`, `thumb`, `large`;
- метаданные `alt`, `title`, `visibility`;
- список с cursor-пагинацией, чтение, изменение, soft delete;
- выдача файлов с `ETag`, `If-None-Match` и `Range`;
- права через Access, владелец управляет своими ассетами;
- аудит загрузки, изменения и удаления;
- очистка осиротевших blob'ов и удалённых ассетов.

Не входит:

- PDF, документы и произвольные файлы;
- SVG, GIF, HEIC, AVIF;
- S3-драйвер (порт `BlobStore` готов);
- подписанные URL;
- дедупликация по checksum;
- кроп, редактор изображений, видео;
- фоновая обработка и скрытые goroutine.

## Публичный API

```go
package media

const (
    PermissionAssetRead   = "media.asset.read"
    PermissionAssetUpload = "media.asset.upload"
    PermissionAssetUpdate = "media.asset.update"
    PermissionAssetDelete = "media.asset.delete"
)

type Authorizer interface {
    Can(ctx context.Context, identity auth.Identity, permission string) (bool, error)
    Require(permission string) func(http.Handler) http.Handler
}

type BlobStore interface {
    Put(ctx context.Context, key string, data []byte) error
    Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
    Delete(ctx context.Context, key string) error
}

type VariantSpec struct {
    Name     string
    LongEdge int
}

type Config struct {
    DB         *pgxpool.Pool
    Logger     *slog.Logger
    Clock      clock.Clock
    Access     Authorizer
    StorageDir string
    Storage    BlobStore
    PublicBaseURL  string
    MaxUploadBytes int64
    MaxBodyBytes   int64
    MaxPixels      int64
    MaxConcurrent  int
    AllowedTypes   []string
    Variants       []VariantSpec
    Retention      time.Duration
    CSRF         CSRFConfig
    RateLimit    RateLimitConfig
    Auditor      Auditor
}

func New(cfg Config) (*Module, error)
func (m *Module) Handler() http.Handler
func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error)
func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error)
func Migrations() fs.FS
```

`Access` — интерфейс, которому удовлетворяет `access.Module`. Модуль не
импортирует Access и не копирует его проверку 401/403: `Require` используется для
загрузки, `Can` — для владения и приватных файлов.

`Cleanup` как функция позволяет maintenance-команде не создавать `Authorizer` и
не поднимать HTTP.

### Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `StorageDir` | да, если нет `Storage` | — | записываемый каталог |
| `Storage` | нет | локальный диск | реализация `BlobStore` |
| `PublicBaseURL` | нет | относительные URL | абсолютный URL модуля, без query |
| `MaxUploadBytes` | нет | 15 MiB | больше нуля |
| `MaxBodyBytes` | нет | `MaxUploadBytes + 2 MiB` | не меньше upload |
| `MaxPixels` | нет | 24 000 000 | больше нуля |
| `MaxConcurrent` | нет | 2 | больше нуля |
| `AllowedTypes` | нет | JPEG, PNG, WebP | только поддерживаемые типы |
| `Variants` | нет | `thumb` 400, `large` 1600 | до 4, имя `[a-z][a-z0-9_]*` |
| `Retention` | нет | 7 дней | не отрицательная |
| `CSRF.Disable` | нет | `false` | по умолчанию защита включена |
| `RateLimit.Disable` | нет | `false` | — |
| `RateLimit.Upload` | нет | 30/мин, burst 10 | положительные значения |
| `RateLimit.Limiter` | нет | in-memory на процесс | общий limiter для нескольких инстансов |
| `Auditor` | нет | slog-адаптер | — |

`PublicBaseURL` — база монтирования модуля, например
`https://example.com/api/v1/media`. Если поле пустое, в ответах используются
пути вида `/files/{id}/{variant}`.

`MaxBodyBytes` должен покрывать multipart-тело с запасом. При деплое reverse
proxy обязан пропускать не меньше 17 MiB, иначе клиент получит `413` от прокси.

## Права и владение

- `media.asset.upload` — загрузка.
- `media.asset.read` — список `scope=all`, чтение чужих приватных ассетов.
- `media.asset.update` — изменение чужих ассетов.
- `media.asset.delete` — удаление чужих ассетов.
- Владелец может читать, изменять и удалять свой ассет без дополнительных прав.
- `admin` проходит любую проверку через Access.
- Публичный ассет читается анонимно; чужой приватный отдаёт `404`.

## HTTP-контракт

`Handler()` возвращает маршруты относительно корня. Приложение монтирует его
как `/api/v1/media`. Успешные ответы — `{"data": ...}`, ошибки — конверт
`core/httpx`.

Ресурсные маршруты отдают `Cache-Control: no-store`; файлы — собственный кэш.
Небезопасные методы проходят через CSRF. Загрузка дополнительно ограничена rate
limit с ключом по пользователю (fallback — IP) и `FailOpen: true`: падение
limiter не должно ломать загрузку.

### POST /api/v1/media/assets

Требует действующую сессию и `media.asset.upload`. `multipart/form-data`:

| Поле | Обязательное | Описание |
|---|---|---|
| `file` | да | JPEG, PNG или WebP |
| `alt` | нет | до 500 символов |
| `title` | нет | до 200 символов |
| `visibility` | нет | `public` или `private`, по умолчанию `private` |

Неизвестные поля и повторный `file` отклоняются. Ответ — `201 Created`, `ETag` с
версией и ассет с вариантами:

```json
{
  "data": {
    "id": "33333333-3333-7333-8333-333333333333",
    "owner_id": "11111111-1111-7111-8111-111111111111",
    "visibility": "public",
    "mime": "image/jpeg",
    "size_bytes": 184320,
    "width": 1600,
    "height": 900,
    "original_name": "cover.jpg",
    "alt": "Обложка",
    "title": "",
    "version": 1,
    "created_at": "2026-12-11T12:00:00Z",
    "updated_at": "2026-12-11T12:00:00Z",
    "variants": [
      {
        "name": "original",
        "mime": "image/jpeg",
        "size_bytes": 184320,
        "width": 1600,
        "height": 900,
        "url": "https://example.com/api/v1/media/files/33333333-3333-7333-8333-333333333333/original"
      }
    ]
  }
}
```

### GET /api/v1/media/assets

Требует сессию. Параметры:

- `scope=mine|all` — по умолчанию `mine`; `all` требует `media.asset.read`;
- `visibility=public|private` — фильтр;
- `limit` — 1–100, по умолчанию 20;
- `cursor` — непрозрачный курсор из `pagination.next_cursor`.

```json
{
  "data": {
    "assets": []
  },
  "pagination": {
    "limit": 20,
    "next_cursor": null
  }
}
```

### GET /api/v1/media/assets/{assetID}

Публичный ассет доступен анонимно. Приватный — владельцу или при наличии
`media.asset.read`. Возвращает `ETag` версии; `If-None-Match` даёт `304`.
Недоступный ассет — `404`.

### PATCH /api/v1/media/assets/{assetID}

Требует сессию; владелец или `media.asset.update`. Обязателен `If-Match` с ETag
из `GET`/предыдущего ответа. Тело:

```json
{"alt": "Новая подпись", "title": "", "visibility": "public"}
```

Хотя бы одно поле обязательно. Версия увеличивается только при успешном
compare-and-swap. Успех — `200`, новый `ETag`. Несовпадение версии — `412`.

### DELETE /api/v1/media/assets/{assetID}

Требует сессию; владелец или `media.asset.delete`. Выполняет soft delete и
отвечает `204`. Повторное удаление и чужой ассет — `404`. Файлы удаляются
командой очистки после retention.

### GET/HEAD /api/v1/media/files/{assetID}/{variant}

`variant` — `original`, `thumb` или `large`. Публичный файл отдаётся анонимно с
`Cache-Control: public, max-age=31536000, immutable`. Приватный — только
владельцу или при `media.asset.read`, с `Cache-Control: private, max-age=300` и
`Vary: Cookie`.

Поддерживаются `ETag`, `If-None-Match`, `Range` и `HEAD`. Заголовки:
`Content-Type`, `Content-Disposition` с безопасным именем, `X-Content-Type-Options:
nosniff`.

### Ошибки

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый multipart или JSON |
| `unauthorized` | 401 | нет действующей сессии |
| `forbidden` | 403 | нет permission; CSRF-токен неверен |
| `not_found` | 404 | ассет/вариант не найден или недоступен |
| `precondition_failed` | 412 | нет `If-Match` или версия не совпала |
| `payload_too_large` | 413 | файл или тело больше лимита |
| `unsupported_media_type` | 415 | не multipart, не image или битое изображение |
| `validation_failed` | 422 | пустой файл, пиксели, alt/title, visibility, неизвестное поле |
| `rate_limited` | 429 | превышен лимит загрузок |
| `request_timeout` | 504 | истёк дедлайн контекста |
| `internal_error` | 500 | ошибка БД, хранилища или обработки |

Новых кодов ошибок модуль не вводит.

## Обработка изображений

1. `http.DetectContentType` по первым 512 байтам и сверка с фактическим форматом
   декодера; несовпадение — отказ.
2. `image.DecodeConfig` и проверка пикселей/сторон **до** полного декодирования.
3. `image.Decode`.
4. Для JPEG — чтение EXIF orientation и поворот/отражение.
5. Перекодирование: JPEG quality 92 для `original`, 85 для вариантов; PNG
   сохраняет прозрачность; WebP становится JPEG или PNG.
6. Ресайз по длинной стороне без upscale (`golang.org/x/image/draw`,
   CatmullRom).
7. Ограниченная конкурентность: не более `MaxConcurrent` обработок, ожидание
   уважает `ctx`.

Память ограничена пикселями, а не размером файла: PNG/WebP на 15 MiB может
декодироваться в очень большое изображение, поэтому `MaxPixels` проверяется до
декодирования.

## Модель данных

```sql
CREATE TABLE media_assets (
    id uuid PRIMARY KEY,
    owner_id uuid NOT NULL,
    visibility text NOT NULL DEFAULT 'private'
        CHECK (visibility IN ('public', 'private')),
    mime text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0),
    width integer NOT NULL CHECK (width > 0),
    height integer NOT NULL CHECK (height > 0),
    checksum bytea NOT NULL CHECK (octet_length(checksum) = 32),
    original_name text NOT NULL,
    alt text NOT NULL DEFAULT '',
    title text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    deleted_at timestamptz
);

CREATE TABLE media_variants (
    asset_id uuid NOT NULL REFERENCES media_assets (id) ON DELETE CASCADE,
    name text NOT NULL,
    mime text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0),
    width integer NOT NULL CHECK (width > 0),
    height integer NOT NULL CHECK (height > 0),
    checksum bytea NOT NULL CHECK (octet_length(checksum) = 32),
    storage_key text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (asset_id, name)
);

CREATE TABLE media_blob_intents (
    storage_key text PRIMARY KEY,
    created_at timestamptz NOT NULL
);
```

Индексы: `(owner_id, id DESC)` и `(visibility, id DESC)` для активных ассетов,
`deleted_at` для очистки, `created_at` для intents. `owner_id` — ссылка без FK:
модуль не зависит от таблиц Auth.

## Application

Порты:

```go
type Store interface {
    Assets() AssetRepository
    InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}

type AssetRepository interface {
    Insert(ctx context.Context, asset domain.Asset, variants []domain.Variant) error
    Get(ctx context.Context, id uuid.UUID) (domain.Asset, error)
    List(ctx context.Context, filter ListFilter) ([]domain.Asset, error)
    UpdateMetadata(ctx context.Context, id uuid.UUID, expectedVersion int64, update MetadataUpdate, at time.Time) (domain.Asset, error)
    SoftDelete(ctx context.Context, id uuid.UUID, at time.Time) (bool, error)
    DeletedBefore(ctx context.Context, cutoff time.Time, limit int) ([]domain.Asset, error)
    HardDelete(ctx context.Context, id uuid.UUID) error
    InsertIntents(ctx context.Context, keys []string, at time.Time) error
    DeleteIntents(ctx context.Context, keys []string) error
    ExpiredIntents(ctx context.Context, before time.Time, limit int) ([]string, error)
}

type BlobStore interface {
    Put(ctx context.Context, key string, data []byte) error
    Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
    Delete(ctx context.Context, key string) error
}

type Processor interface {
    Process(ctx context.Context, data []byte) (ProcessedImage, error)
}

type Auditor interface {
    Record(ctx context.Context, event AuditEvent)
}
```

Сценарии:

| Сценарий | Транзакция | Поведение |
|---|---|---|
| `Upload` | две | валидация, обработка, intents, запись blob'ов, вставка ассета и вариантов, удаление intents |
| `Update` | нет | проверка владельца/прав, CAS по версии, аудит |
| `Delete` | нет | проверка владельца/прав, soft delete, аудит |
| `List` | нет | keyset-пагинация по UUIDv7 |
| `Get` | нет | активный ассет с вариантами |
| `Open` | нет | поток blob'а для выдачи |
| `Cleanup` | нет | intents старше часа и soft-deleted ассеты старше retention |

Порядок загрузки:

1. Транзакция вставляет intents для всех ключей.
2. Файлы пишутся атомарно: temp → sync → rename.
3. Транзакция вставляет ассет и варианты и удаляет intents.
4. При сбое записанные файлы удаляются best-effort; оставшиеся intents
   обрабатывает очистка.

## Очистка

```bash
make media-cleanup
```

- intents старше 1 часа: удалить blob, затем строку;
- soft-deleted ассеты старше `retention` (7 дней): удалить все варианты, затем
  строку `media_assets` (варианты уходят каскадом);
- батч по умолчанию 100, максимум 1000; ошибка хранилища останавливает прогон и
  повторяется в следующий раз;
- скрытых goroutine нет, запуск — явная команда или cron.

API функции: `media.Cleanup(ctx, CleanupConfig{...}, CleanupOptions{Batch,
Retention})`.

## Безопасность

- Deny-by-default: без сессии нет загрузки и изменения; приватный файл — `404`.
- Только изображения с проверкой magic bytes и декодера; SVG и документы
  отклоняются.
- Метаданные EXIF/GPS удаляются, все байты перекодируются модулем.
- Лимиты файла, тела, пикселей, сторон и конкурентности.
- Ключи хранения генерирует сервер; пользовательское имя не попадает в путь.
- Локальное хранилище проверяет ключ регулярным выражением и пишет атомарно.
- CSRF, rate limit и `Cache-Control` настроены по умолчанию.
- В логи и аудит не попадают имена файлов, alt/title, токены и cookie.

## Интеграция в приложение

```go
authModule, err := auth.New(auth.Config{ /* ... */ })
accessModule, err := access.New(access.Config{ /* ... */ })
mediaModule, err := media.New(media.Config{
    DB:         pool,
    Logger:     log,
    Clock:      clock.New(),
    Access:     accessModule,
    StorageDir: cfg.Media.StorageDir,
    CSRF: media.CSRFConfig{
        Disable: cfg.Auth.CSRF.Disable,
        Secure:  cfg.Auth.Cookie.Secure,
        Domain:  cfg.Auth.Cookie.Domain,
    },
})

router.Use(authModule.Middleware)
router.Mount("/api/v1/auth", authModule.Handler())
router.Mount("/api/v1/access", accessModule.Handler())
router.Mount("/api/v1/media", mediaModule.Handler())
```

`auth.Middleware` должен быть смонтирован до Media: он кладёт identity в
контекст. `access.Module` передаётся как `Authorizer`.

Миграции подключаются через `migrations.NewMulti`:

```go
runner, err := migrations.NewMulti(db, []migrations.Source{
    {Name: "company-site", FS: demomigrations.FS},
    {Name: "auth", FS: auth.Migrations()},
    {Name: "access", FS: access.Migrations()},
    {Name: "media", FS: media.Migrations()},
}, migrations.Config{}, log)
```

Диапазон версий Media — 3000–3999.

## Тесты

- Unit: domain-валидация, application на фейковых портах, image processor
  (ориентация, альфа, лимиты, отсутствие upscale), локальное хранилище.
- Fuzz: EXIF/TIFF-парсер не паникует на произвольном вводе.
- HTTP: multipart, статусы, CSRF, rate limit, `ETag`/`If-Match`,
  `If-None-Match`, `Range`, кэш, скрытие приватных файлов.
- Integration: PostgreSQL по `TEST_DATABASE_URL`, уникальная схема, миграции;
  ограничения, cascade, CAS, курсор, soft delete, intents.
- Contract: `New` с минимальной конфигурацией, маршруты против OpenAPI, embed
  миграций.

## Ограничения

- Локальный диск — для одного инстанса или общего volume; S3-драйвер появится
  отдельно.
- Подписанных URL нет; приватные файлы требуют сессию.
- Дедупликации нет: одинаковые изображения хранятся отдельно.
- WebP перекодируется в JPEG/PNG.
- Удаление пользователя не удаляет его ассеты.
