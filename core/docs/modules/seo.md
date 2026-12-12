# SEO

Модуль SEO закрывает задачи, которые Content сознательно оставил за его
пределами: редиректы, sitemap и robots.txt. Модуль не импортирует Content и не
читает его таблицы: URL опубликованных записей приходят через публичный
read-only метод `content.Module.PublishedRefs`, а в демо их связывает adapter в
composition root.

Модуль монтируется как `/api/v1/seo`:

```go
seoModule, err := seo.New(seo.Config{
    DB:      pool,
    Logger:  log,
    Access:  accessModule,
    SiteURL: "https://example.com",
    Sources: []seo.SitemapSource{contentSource},
})
router.Mount("/api/v1/seo", seoModule.Handler())
router.Method(http.MethodGet, "/sitemap.xml", seoModule.SitemapHandler())
router.Method(http.MethodGet, "/sitemap-{part}.xml", seoModule.SitemapHandler())
router.Method(http.MethodGet, "/robots.txt", seoModule.RobotsHandler())
```

`SitemapHandler` и `RobotsHandler` монтируются в корень публичного сайта.
`Handler()` содержит админские маршруты и публичный resolve. Если Go стоит на
edge и сам обслуживает страницы, приложение дополнительно подключает
`seoModule.RedirectMiddleware`.

## Редиректы

| Метод | Путь | Право |
|---|---|---|
| `GET` | `/redirects` | `seo.redirect.read` |
| `POST` | `/redirects` | `seo.redirect.manage` |
| `GET` | `/redirects/{redirectID}` | `seo.redirect.read` |
| `PUT` | `/redirects/{redirectID}` | `seo.redirect.manage` |
| `DELETE` | `/redirects/{redirectID}` | `seo.redirect.manage` |

Правило содержит `from_path`, `to_path`, `match_type` (`exact` или `prefix`),
`status_code` (`301`, `302`, `307`, `308`) и `enabled`.

Поиск правила:

1. Точное совпадение `from_path` с запрошенным путём.
2. Иначе — самый длинный prefix, заканчивающийся `/`.
3. Prefix не пересекает границу сегмента: `/old/` не совпадает с `/older`.
4. Точное правило побеждает prefix с тем же `from_path`.

Для prefix-правила остаток пути приклеивается к `to_path`:

```text
from /legacy/  to /new/
/legacy/a/b -> /new/a/b
```

Query string сохраняется middleware, если в `to_path` нет `?`. Сам lookup
возвращает только `location`; фронтенд добавляет query самостоятельно.

Ограничения:

- `from_path` — root-relative, без query, fragment, `//`, `..` и control-символов;
- `to_path` — root-relative путь или абсолютный `http(s)` URL;
- для prefix `to_path` не содержит query и fragment;
- абсолютный URL не содержит credentials;
- exact-правило не может указывать само на себя;
- `301`/`308` кэшируются, `302`/`307` отдаются с `no-store`.

Админские `PUT` и `DELETE` требуют `If-Match`; `GET` возвращает `ETag`.
Проверка в handler'е не заменяет compare-and-swap по `version` в репозитории.

## Публичный resolve

```http
GET /api/v1/seo/resolve?path=/old-page
```

```json
{"data":{"redirect":{"location":"/new-page","status_code":301}}}
```

Если правила нет, `redirect` равен `null`, статус ответа — `200`. Ошибка в
самом `path` — `422`. Ответ кэшируется на 60 секунд.

Это основной путь для headless-фронтенда. `RedirectMiddleware` — альтернатива
для приложений, где Go сам отвечает за страницы.

## Sitemap

`GET /sitemap.xml` отдаёт `<urlset>` либо, если URL больше 50 000,
`sitemapindex` со ссылками `/sitemap-{part}.xml`. Каждый файл ограничен
50 000 URL. `MaxEntries` ограничивает общий объём и защищает память.

Источники:

- статические записи из `StaticSitemap`;
- `Sources []SitemapSource`.

```go
type SitemapEntry struct {
    Path         string
    LastModified time.Time
    ChangeFreq   string
    Priority     float64
}

type SitemapSource interface {
    SitemapEntries(ctx context.Context) ([]SitemapEntry, error)
}
```

Дубликаты удаляются, приоритет у статической записи. Записи сортируются по
пути. `lastmod` для Content — `published_at`; `noindex`-записи не попадают в
sitemap.

Sitemap кэшируется в памяти: `sitemap.cache_ttl` (по умолчанию 5 минут) и
`sitemap.stale_ttl` (по умолчанию 1 час). Если источник упал, но stale-кэш ещё
жив, отдаётся он; иначе — `503 unavailable`. Ответы поддерживают `ETag` и
`If-None-Match` → `304`.

`lastmod` статической записи задаётся в YAML строкой RFC3339 или `YYYY-MM-DD`.

## robots.txt

`GET /robots.txt` генерируется из конфига:

```yaml
seo:
  robots:
    disallow_all: false
    user_agent: "*"
    allow: []
    disallow: ["/api/", "/admin/"]
    crawl_delay: 0
    host: ""
```

`disallow_all` оставляет только `User-agent: *` и `Disallow: /`; `Sitemap:`
при этом не выводится. В демо флаг включается автоматически вне
`production`.

Пути robots — это шаблоны, а не URL: `*` и `$` разрешены, например
`Disallow: /*?*`. `#`, CR/LF, обратный слэш и относительные пути отклоняются.

## Интеграция с Content

Content предоставляет:

```go
type PublishedRef struct {
    EntryID     uuid.UUID
    Type        string
    Slug        string
    PublishedAt time.Time
    NoIndex     bool
}

func (m *Module) PublishedRefs(ctx context.Context, cursor string, limit int) (PublishedRefsPage, error)
```

Метод возвращает только опубликованные записи с `published_at <= now()`.
`NoIndex` берётся из опубликованной ревизии. Adapter в composition root
превращает `type` и `slug` в публичный путь по конфигу:

```yaml
seo:
  sitemap:
    content:
      page_prefix: "/"
      article_prefix: "/news/"
```

SEO не знает о маршрутах фронтенда; это ответственность приложения.

## Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `SiteURL` | да | — | абсолютный `http(s)` origin |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Sources` | нет | пусто | без `nil` |
| `Sitemap.CacheTTL` | нет | `5m` | больше нуля |
| `Sitemap.StaleTTL` | нет | `1h` | не отрицательное |
| `Sitemap.MaxEntries` | нет | `100000` | 1–250000 |
| `RobotsCacheTTL` | нет | `1h` | больше нуля |
| `MaxBodyBytes` | нет | `65536` | больше нуля |
| `CSRF` | нет | включён | — |
| `Auditor` | нет | slog-адаптер | — |

## События и аудит

Модуль не публикует события. Аудит фиксирует `seo.redirect.created`,
`seo.redirect.updated` и `seo.redirect.deleted` с actor, redirect и version.
Пути и query string в аудит не попадают.

## Ошибки

Новых кодов ошибок модуль не вводит.

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый JSON, неверный Content-Type, некорректный `If-Match` |
| `unauthorized` | 401 | нет сессии |
| `forbidden` | 403 | нет permission или CSRF-токен неверен |
| `not_found` | 404 | redirect или sitemap-часть не найдены |
| `conflict` | 409 | правило для пути уже существует |
| `precondition_failed` | 412 | нет `If-Match` или версия не совпала |
| `payload_too_large` | 413 | тело больше лимита |
| `unsupported_media_type` | 415 | не `application/json` |
| `validation_failed` | 422 | нарушены правила пути, статуса или robots |
| `unavailable` | 503 | sitemap-источник недоступен и stale-кэша нет |
| `internal_error` | 500 | ошибка БД |

## Данные

```sql
CREATE TABLE seo_redirects (
    id uuid PRIMARY KEY,
    from_path text NOT NULL,
    to_path text NOT NULL,
    match_type text NOT NULL DEFAULT 'exact',
    status_code smallint NOT NULL DEFAULT 301,
    enabled boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    created_by uuid NULL,
    updated_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
```

Уникальность — `(match_type, from_path)`. Для resolve используется partial index
по `from_path WHERE enabled`; для админского списка — `(created_at DESC, id DESC)`.

## Ограничения v1

- нет мета-тегов и JSON-LD для произвольных путей;
- нет автоматического redirect при смене slug Content;
- нет regex-редиректов, лога 404, hreflang и мультиязычности;
- нет hit-счётчиков и истории изменений, кроме аудита.
