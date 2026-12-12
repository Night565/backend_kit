# Content

Модуль страниц и статей для клиентских сайтов: редакционный черновик,
публикация по расписанию, архив, история опубликованных ревизий и публичный API
для фронтенда.

Модуль монтируется как `/api/v1/content`:

```go
contentModule, err := content.New(content.Config{
    DB:     pool,
    Logger: log,
    Access: accessModule,
})
router.Mount("/api/v1/content", contentModule.Handler())
```

## Публичный API

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/public/pages` | Опубликованные страницы |
| `GET` | `/public/pages/{slug}` | Опубликованная страница |
| `GET` | `/public/articles` | Опубликованные статьи |
| `GET` | `/public/articles/{slug}` | Опубликованная статья |

Публичные маршруты не требуют сессии и CSRF. Запись доступна, только если она
опубликована и `published_at` не в будущем. Иначе — `404`.

Списки принимают `limit` (1–100, по умолчанию 20) и непрозрачный `cursor`.
Статьи дополнительно фильтруются по `tag` и `featured`. Список возвращает
краткие карточки без блоков; одиночная запись — полный снимок с блоками и SEO.

`GET` одиночной записи возвращает `ETag` опубликованной ревизии, поддерживает
`If-None-Match` → `304` и `Cache-Control: no-cache`.

```json
{
  "data": {
    "id": "22222222-2222-7222-8222-222222222222",
    "type": "article",
    "slug": "company-news",
    "title": "Новости компании",
    "excerpt": "Короткое описание",
    "seo": {
      "title": "Новости компании",
      "description": "Что нового",
      "canonical_url": "https://example.com/news/company-news",
      "noindex": false
    },
    "cover_asset_id": "11111111-1111-7111-8111-111111111111",
    "tags": ["news"],
    "featured": true,
    "published_at": "2026-12-11T12:00:00Z",
    "updated_at": "2026-12-11T12:00:00Z",
    "blocks": [
      {"type": "paragraph", "text": "Текст новости"}
    ]
  }
}
```

## Административный API

Маршруты повторяются для `pages` и `articles`.

| Метод | Путь | Право |
|---|---|---|
| `GET` | `/{type}` | `content.{type}.read` |
| `POST` | `/{type}` | `content.{type}.manage` |
| `GET` | `/{type}/{entryID}` | `content.{type}.read` |
| `PUT` | `/{type}/{entryID}` | `content.{type}.manage` |
| `DELETE` | `/{type}/{entryID}` | `content.{type}.manage` |
| `POST` | `/{type}/{entryID}/publish` | `content.{type}.manage` |
| `POST` | `/{type}/{entryID}/unpublish` | `content.{type}.manage` |
| `POST` | `/{type}/{entryID}/unarchive` | `content.{type}.manage` |
| `GET` | `/{type}/{entryID}/revisions` | `content.{type}.read` |
| `GET` | `/{type}/{entryID}/revisions/{revisionID}` | `content.{type}.read` |
| `POST` | `/{type}/{entryID}/revisions/{revisionID}/restore` | `content.{type}.manage` |

`{type}` — `pages` или `articles`, права — `content.page.*` или
`content.article.*`.

Все маршруты требуют сессию; unsafe-методы проходят через CSRF. `GET` возвращает
`ETag` версии. `PUT`, `DELETE`, publish/unpublish/unarchive и restore требуют
`If-Match`; при параллельной правке возвращается `412`, при конфликте slug —
`409`. Проверка в handler'е не заменяет compare-and-swap в репозитории.

`DELETE` переводит запись в `archived`, а не удаляет физически. `unarchive`
возвращает её в `draft`.

Список админских записей принимает `status` (`draft`, `scheduled`, `published`,
`archived`), `limit`, `cursor`; без `status` архивные записи скрыты. Для статей
доступны `tag` и `featured`.

## Статусы

| Статус API | Значение |
|---|---|
| `draft` | Черновик, публично недоступен |
| `scheduled` | Опубликован, но `published_at` в будущем |
| `published` | Публично доступен |
| `archived` | В архиве, публично недоступен |

В БД хранятся только `draft`, `published`, `archived`; `scheduled` вычисляется
по времени.

Редактирование опубликованной записи меняет черновик, но не живой снимок.
`has_unpublished_changes` показывает, отличается ли черновик от текущей
публикации.

## Блоки

Тело — массив блоков:

| Тип | Поля |
|---|---|
| `heading` | `text`, `level` 2–6 (по умолчанию 2) |
| `paragraph` | `text` |
| `image` | `asset_id`, `alt`, `caption`, `link_url` |
| `gallery` | `images` (до 20): `asset_id`, `alt`, `caption` |
| `quote` | `text`, `attribution` |
| `list` | `ordered`, `items` (до 100) |
| `cta` | `title`, `text`, `label`, `url` |

Ограничения:

- до 200 блоков и 256 KiB JSON;
- тексты — plain text, переводы строк сохраняются, управляющие символы
  отклоняются;
- HTML не принимается; клиент обязан экранировать значения;
- `asset_id` — UUID Media без проверки существования;
- URL — относительный `/...` или абсолютный `http(s)`, без `//host` и
  credentials;
- неизвестный `type` отклоняется.

## SEO

```json
{
  "title": "Заголовок для поиска",
  "description": "Описание",
  "canonical_url": "https://example.com/about",
  "og_asset_id": "11111111-1111-7111-8111-111111111111",
  "noindex": false
}
```

`canonical_url` — только абсолютный `http(s)` или пустая строка. `og_asset_id` —
ссылка на Media. Sitemap, redirects и robots — ответственность модуля SEO.

Для sitemap Content публикует read-only метод `PublishedRefs`: он возвращает
только записи с `status='published'` и `published_at <= now()`, включая флаг
`noindex` из опубликованной ревизии. Модуль SEO не читает таблицы Content.

## Ревизии

Каждая публикация создаёт неизменяемый снимок в `content_revisions` с номером
внутри записи. Восстановление копирует снимок в черновик и не меняет живую
публикацию; для выхода на сайт нужна повторная публикация.

Список ревизий возвращает краткие карточки, карточка ревизии — полный снимок.
`GET` ревизии возвращает `ETag`, поддерживает `If-None-Match`.

## События

| Событие | Когда |
|---|---|
| `content.entry.published` | Публикация вступила в силу |
| `content.entry.scheduled` | Публикация запланирована на будущее |
| `content.entry.unpublished` | Unpublish или archive |

```go
type EntryPublishedEvent struct {
    EntryID     uuid.UUID `json:"entry_id"`
    Type        string    `json:"type"`
    Slug        string    `json:"slug"`
    Revision    int       `json:"revision"`
    PublishedAt time.Time `json:"published_at"`
    ActorID     uuid.UUID `json:"actor_id"`
}
```

`Publisher` — опциональная зависимость. Ошибка публикации логируется и не
отменяет изменение. События публикуются после коммита.

## Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Publisher` | нет | события не публикуются | — |
| `CSRF.Disable` | нет | `false` | — |
| `MaxBodyBytes` | нет | `524288` | больше нуля |
| `MaxContentBytes` | нет | `262144` | больше нуля и меньше `MaxBodyBytes` |
| `RevisionsPerEntry` | нет | `50` | больше нуля |
| `ArchivedRetention` | нет | `0` (не удалять) | не отрицательное |
| `Auditor` | нет | slog-адаптер | — |

## Очистка

`content-cleanup` обрезает ревизии сверх `RevisionsPerEntry` и не удаляет
текущую опубликованную ревизию. Если `ArchivedRetention > 0`, архивные записи
старше срока удаляются вместе с ревизиями.

```bash
make content-cleanup
```

## Ошибки

Новых кодов ошибок модуль не вводит.

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый JSON, неверный Content-Type, некорректный `If-Match` |
| `unauthorized` | 401 | нет сессии |
| `forbidden` | 403 | нет permission или CSRF-токен неверен |
| `not_found` | 404 | запись/ревизия не найдена или не опубликована |
| `conflict` | 409 | slug занят, недопустимый переход состояния |
| `precondition_failed` | 412 | нет `If-Match` или версия не совпала |
| `payload_too_large` | 413 | тело больше лимита |
| `unsupported_media_type` | 415 | не `application/json` |
| `validation_failed` | 422 | нарушены правила полей, блоков или SEO |
| `internal_error` | 500 | ошибка БД |

## Данные

```sql
CREATE TABLE content_entries (
    id uuid PRIMARY KEY,
    type text NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    excerpt text NOT NULL DEFAULT '',
    blocks jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    cover_asset_id uuid NULL,
    tags text[] NOT NULL DEFAULT '{}'::text[],
    featured boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'draft',
    version bigint NOT NULL DEFAULT 1,
    published_revision_id uuid NULL,
    published_slug text NULL,
    published_at timestamptz NULL,
    created_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL
);

CREATE TABLE content_revisions (
    id uuid PRIMARY KEY,
    entry_id uuid NOT NULL REFERENCES content_entries (id) ON DELETE CASCADE,
    revision integer NOT NULL,
    slug text NOT NULL,
    title text NOT NULL,
    excerpt text NOT NULL DEFAULT '',
    blocks jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    cover_asset_id uuid NULL,
    tags text[] NOT NULL DEFAULT '{}'::text[],
    featured boolean NOT NULL DEFAULT false,
    created_by uuid NULL,
    created_at timestamptz NOT NULL
);
```

Уникальность: `(type, slug)` для черновика и `(type, published_slug)` для
опубликованного URL. `created_by` — ссылка на Auth без внешнего ключа.
