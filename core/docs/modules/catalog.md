# Catalog

Модуль ecommerce-каталога: дерево категорий, товары, варианты, опции, цены,
изображения, публичный API витрины и админское управление.

Модуль монтируется как `/api/v1/catalog`:

```go
catalogModule, err := catalog.New(catalog.Config{
    DB:     pool,
    Access: accessModule,
    Schema: catalogSchema,
})
router.Mount("/api/v1/catalog", catalogModule.Handler())
```

## Схема опций и атрибутов

Схема описывается в коде клиентского проекта и передаётся в `catalog.New`. Она
является единственным источником истины для ключей, значений, названий и типов.

```go
var catalogSchema = catalog.Schema{
    Options: []catalog.OptionDefinition{
        {
            Key:   "color",
            Title: "Цвет",
            Values: []catalog.OptionValue{
                {Value: "black", Title: "Чёрный"},
                {Value: "white", Title: "Белый"},
            },
        },
        {
            Key:   "size",
            Title: "Размер",
            Values: []catalog.OptionValue{
                {Value: "s", Title: "S"},
                {Value: "m", Title: "M"},
                {Value: "l", Title: "L"},
            },
        },
    },
    Attributes: []catalog.AttributeDefinition{
        {Key: "material", Title: "Материал", Type: catalog.AttributeString, Required: true},
        {Key: "weight", Title: "Вес", Type: catalog.AttributeNumber, Unit: "г"},
        {Key: "season", Title: "Сезон", Type: catalog.AttributeEnum, Values: []string{"summer", "winter"}},
    },
}
```

`New` валидирует схему до старта:

- ключи опций и атрибутов уникальны и не пересекаются;
- ключ опции — `^[a-z][a-z0-9_]{0,31}$`;
- значение опции — `^[a-z0-9][a-z0-9_-]{0,63}$`;
- ключ атрибута — `^[a-z][a-z0-9_]{0,63}$`;
- у опции есть хотя бы одно значение;
- тип атрибута — `string`, `number`, `boolean` или `enum`;
- `enum` требует непустой список значений;
- `min <= max` для чисел;
- до 50 опций, 100 значений на опцию, 100 атрибутов.

Схема не изменяется в рантайме: изменение — обычный деплой. Админка получает её
через `GET /schema`.

## Публичный API

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/public/categories` | Дерево видимых категорий |
| `GET` | `/public/categories/{slug}` | Категория с breadcrumbs и детьми |
| `GET` | `/public/products` | Список опубликованных товаров |
| `GET` | `/public/products/{slug}` | Карточка опубликованного товара |

Публичные маршруты не требуют сессии и CSRF. Товар виден, только если он
`published` и `published_at <= now()`; категория — если она `active` и все её
предки `active`.

Списки принимают `limit` (1–100, по умолчанию 20) и непрозрачный `cursor`.
Категории не пагинируются: дерево ограничено глубиной и реальным числом
категорий.

`GET /public/products/{slug}` возвращает `ETag`, поддерживает `If-None-Match` →
`304` и `Cache-Control: no-cache`. Публичная категория отдаётся с `no-cache` без
`ETag`, потому что её представление включает breadcrumbs и детей.

### Карточка товара

```json
{
  "data": {
    "id": "22222222-2222-7222-8222-222222222222",
    "slug": "tshirt",
    "title": "Футболка",
    "short_description": "Базовая футболка",
    "description": "Плотный хлопок",
    "currency": "RUB",
    "price_from_amount": 199900,
    "price_to_amount": 209900,
    "available": true,
    "featured": false,
    "attributes": {"material": "хлопок", "weight": 180},
    "seo": {
      "title": "Футболка",
      "description": "Базовая футболка",
      "canonical_url": "https://example.com/catalog/tshirt",
      "noindex": false
    },
    "options": [
      {
        "key": "color",
        "title": "Цвет",
        "values": [
          {"value": "black", "title": "Чёрный"},
          {"value": "white", "title": "Белый"}
        ]
      }
    ],
    "variants": [
      {
        "id": "33333333-3333-7333-8333-333333333333",
        "sku": "TSHIRT-BLK-S",
        "title": "Чёрный / S",
        "option_values": {"color": "black", "size": "s"},
        "price_amount": 199900,
        "compare_at_amount": 249900,
        "available": true,
        "position": 0
      }
    ],
    "images": [
      {"asset_id": "11111111-1111-7111-8111-111111111111", "alt": "Футболка", "position": 0}
    ],
    "categories": [
      {"id": "44444444-4444-7444-8444-444444444444", "slug": "clothing", "title": "Одежда"}
    ],
    "published_at": "2026-12-11T12:00:00Z",
    "updated_at": "2026-12-11T12:00:00Z"
  }
}
```

Краткая карточка списка содержит `id`, `slug`, `title`, `short_description`,
`price_from_amount`, `price_to_amount`, `currency`, `available`, `featured`,
`cover_asset_id`, `published_at`, `updated_at`. `cover_asset_id` — первое
изображение по `position`.

### Список товаров

Параметры:

| Параметр | Значение |
|---|---|
| `category` | slug категории; включает всех активных потомков |
| `q` | 2–100 символов, поиск по названию товара и SKU активных вариантов |
| `min_price`, `max_price` | minor units; фильтр пересечения диапазонов |
| `available` | `true`/`false`; хотя бы один доступный вариант |
| `featured` | `true`/`false` |
| `sort` | `new`, `price_asc`, `price_desc`, `title` |
| `limit`, `cursor` | пагинация |

`q` экранирует `%`, `_` и `\`; поиск использует `pg_trgm` (расширение
устанавливается в `public` миграцией и требует прав на `CREATE EXTENSION`).
Для `q` короче 3
символов индекс может не использоваться. Неизвестная или невидимая категория в
`category` даёт `404`.

`new` сортирует по `published_at DESC, id DESC`; `price_asc` и `price_desc` — по
`price_from_amount`; `title` — по `lower(title)`. Курсор непрозрачен и привязан к
сортировке.

## Административный API

| Метод | Путь | Право |
|---|---|---|
| `GET` | `/schema` | `catalog.product.read` |
| `GET` | `/categories` | `catalog.category.read` |
| `POST` | `/categories` | `catalog.category.manage` |
| `GET` | `/categories/{categoryID}` | `catalog.category.read` |
| `PUT` | `/categories/{categoryID}` | `catalog.category.manage` |
| `DELETE` | `/categories/{categoryID}` | `catalog.category.manage` |
| `POST` | `/categories/{categoryID}/unarchive` | `catalog.category.manage` |
| `GET` | `/products` | `catalog.product.read` |
| `POST` | `/products` | `catalog.product.manage` |
| `GET` | `/products/{productID}` | `catalog.product.read` |
| `PUT` | `/products/{productID}` | `catalog.product.manage` |
| `DELETE` | `/products/{productID}` | `catalog.product.manage` |
| `POST` | `/products/{productID}/publish` | `catalog.product.manage` |
| `POST` | `/products/{productID}/unpublish` | `catalog.product.manage` |
| `POST` | `/products/{productID}/unarchive` | `catalog.product.manage` |

Все маршруты требуют сессию; unsafe-методы проходят через CSRF. `GET` товара и
категории возвращает `ETag`. `PUT`, `DELETE`, publish/unpublish/unarchive
требуют `If-Match`; при параллельной правке — `412`, при конфликте slug/SKU —
`409`. Проверка в handler не заменяет compare-and-swap в репозитории.

Админский список товаров дополнительно принимает `status` (`draft`, `scheduled`,
`published`, `archived`); без статуса архивные скрыты. `new` сортирует по
`updated_at`. Админский список категорий принимает `status` и возвращает плоский
список, упорядоченный по родителю и `position`.

## Создание и замена товара

`POST /products` создаёт черновик. `PUT /products/{productID}` заменяет агрегат
целиком.

```json
{
  "slug": "tshirt",
  "title": "Футболка",
  "short_description": "Базовая футболка",
  "description": "Плотный хлопок",
  "featured": false,
  "attributes": {"material": "хлопок", "weight": 180},
  "seo": {
    "title": "Футболка",
    "description": "Базовая футболка",
    "canonical_url": "https://example.com/catalog/tshirt",
    "og_asset_id": null,
    "noindex": false
  },
  "category_ids": ["44444444-4444-7444-8444-444444444444"],
  "images": [
    {"asset_id": "11111111-1111-7111-8111-111111111111", "alt": "Футболка", "position": 0}
  ],
  "options": [
    {"key": "color", "values": ["black", "white"]},
    {"key": "size", "values": ["s", "m"]}
  ],
  "variants": [
    {
      "sku": "TSHIRT-BLK-S",
      "title": "Чёрный / S",
      "option_values": {"color": "black", "size": "s"},
      "price_amount": 199900,
      "compare_at_amount": 249900,
      "available": true,
      "position": 0
    }
  ],
  "archive_missing_variants": false
}
```

Правила:

- `currency` не передаётся: она берётся из конфига и возвращается в ответе.
- `status` не передаётся: жизненный цикл меняется только publish-маршрутами.
- ключи `options` и `option_values` обязаны быть в схеме;
- значения `options` — подмножество значений схемы;
- если у товара есть опции, каждый активный вариант обязан содержать все ключи
  и только разрешённые значения;
- две активные варианта не могут иметь одинаковую комбинацию;
- варианты без `id` создаются, с `id` обновляются; чужой `id` отклоняется;
- отсутствующие варианты архивируются только при
  `archive_missing_variants: true`, иначе `409`;
- опубликованный товар не может остаться без активных вариантов;
- до 10 опций, 50 значений на опцию, 20 изображений, 20 категорий и 200
  вариантов.

## Статусы

| Статус API | Значение |
|---|---|
| `draft` | Черновик, публично недоступен |
| `scheduled` | Опубликован, но `published_at` в будущем |
| `published` | Публично доступен |
| `archived` | В архиве, публично недоступен |

В БД товара хранятся `draft`, `published`, `archived`; `scheduled` вычисляется.
Publish разрешён из `draft` и `published` (повторная публикация меняет дату), но
не из `archived`. Unpublish — только из `published`; очищает `published_at` и
возвращает `draft`. `DELETE` архивирует и идемпотентен. Unarchive возвращает
`draft`.

Правка опубликованного товара применяется сразу: ревизий и черновика-снимка нет.
Запланированный товар можно править до наступления `published_at`.

Категории: `active`, `hidden`, `archived`. `POST`/`PUT` принимают `active` или
`hidden`; архив — через `DELETE`; `unarchive` возвращает `hidden`. Правка
архивной категории запрещена до unarchive.

## Цена, валюта и наличие

Цена — целое число в minor units. `price_amount >= 0`,
`compare_at_amount > price_amount`, если задан. Валюта одна на инсталляцию,
задаётся `Config.Currency` (по умолчанию `RUB`) и сохраняется в товаре.

На товаре хранятся `price_from_amount` и `price_to_amount` — минимум и максимум
среди активных вариантов. Они пересчитываются в той же транзакции, что и запись
вариантов. Публичный фильтр цены — пересечение:
`price_from_amount <= max AND price_to_amount >= min`.

`available` варианта — ручной флаг. `available` товара — `true`, если есть хотя
бы один активный доступный вариант. Это не складской учёт: количества и резервы
появятся в отдельном модуле Inventory.

## Категории

```json
{
  "slug": "clothing",
  "title": "Одежда",
  "description": "Верхняя одежда и аксессуары",
  "parent_id": null,
  "position": 0,
  "status": "active",
  "cover_asset_id": null,
  "seo": {
    "title": "Одежда",
    "description": "Каталог одежды",
    "canonical_url": "https://example.com/catalog/c/clothing",
    "noindex": false
  }
}
```

Публичное дерево содержит только `active` категории с активными предками.
Админский список видит все статусы. Slug уникален глобально, глубина ограничена
`MaxCategoryDepth` (по умолчанию 8). Перемещение под собственного потомка или
превышение глубины — `422`.

Мутации дерева выполняются под advisory lock, чтобы два параллельных переноса
не создали цикл. Архивная категория скрывает всё поддерево из публичного дерева;
товары при этом остаются доступны по прямым ссылкам.

## Атрибуты, изображения и SEO

`attributes` — JSONB-объект, ключи и типы описаны схемой. Атрибуты только
описывают товар и не создают варианты или фасеты. Обязательные атрибуты
проверяются на publish; на сохранении проверяются ключ, тип и лимиты. Размер
объекта — до `MaxAttributesBytes` (по умолчанию 16 KiB).

Изображения адресуются по `asset_id` Media без проверки существования. `alt` до
300 символов, порядок задаётся `position`; дубликаты `asset_id` отклоняются.
Изображения и `asset_id` в SEO не удаляются вместе с товаром: ими владеет Media.

SEO-поля совпадают с Content: `title` до 200, `description` до 500,
`canonical_url` — абсолютный `http(s)` или пустая строка, `og_asset_id` — ссылка
на Media, `noindex` исключает запись из sitemap.

## События

| Событие | Когда |
|---|---|
| `catalog.product.published` | Публикация вступила в силу |
| `catalog.product.scheduled` | Публикация запланирована на будущее |
| `catalog.product.unpublished` | Unpublish или archive |
| `catalog.product.updated` | Товар изменён |
| `catalog.product.slug_changed` | Изменился публичный slug товара |
| `catalog.category.slug_changed` | Изменился slug категории |

```go
type ProductPublishedEvent struct {
    ProductID   uuid.UUID `json:"product_id"`
    Slug        string    `json:"slug"`
    Version     int64     `json:"version"`
    PublishedAt time.Time `json:"published_at"`
    ActorID     uuid.UUID `json:"actor_id"`
}
```

События публикуются после коммита. Ошибка публикации события логируется и не
отменяет изменение. Смена slug не создаёт редирект автоматически: это
ответственность SEO или приложения.

## Sitemap

`SitemapRefs(ctx, cursor, limit)` возвращает опубликованные товары и видимые
категории с `kind` (`product`/`category`), `slug`, `updated_at` и `noindex`.
`noindex`-записи исключаются. Demo подключает источник к SEO с настраиваемыми
префиксами, по умолчанию `/catalog/` для товаров и `/catalog/c/` для категорий.

## Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `Schema` | да | — | пустая схема допустима |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Publisher` | нет | события не публикуются | — |
| `Auditor` | нет | slog-адаптер | — |
| `Currency` | нет | `RUB` | ISO 4217, 3 заглавные буквы |
| `MaxBodyBytes` | нет | `1048576` | больше нуля |
| `MaxVariantsPerProduct` | нет | `200` | больше нуля |
| `MaxImagesPerProduct` | нет | `20` | больше нуля |
| `MaxAttributesBytes` | нет | `16384` | больше нуля и меньше `MaxBodyBytes` |
| `MaxCategoryDepth` | нет | `8` | больше нуля |
| `ArchivedRetention` | нет | `0` | не отрицательное |
| `CSRF.Disable` | нет | `false` | — |

## Схема и данные

Кодовая схема может разойтись с БД после удаления ключа или значения. Политика:

- удаление ключа/значения требует миграции или backfill в том же релизе;
- `Required`-атрибуты проверяются на publish, не на сохранении;
- `catalog-schema-check` сканирует каталог и сообщает нарушения
  (`make catalog-schema-check`);
- на чтении неизвестное значение отдаётся как есть с warning, на записи — `422`.

## Очистка

`catalog-cleanup` удаляет архивные товары и категории старше
`ArchivedRetention`. Товар удаляется вместе с вариантами, изображениями и
связями; категория — только если у неё нет товаров и детей. Медиа-ассеты не
удаляются. При `ArchivedRetention = 0` очистка выключена.

```bash
make catalog-cleanup
```

Orders должны хранить собственные снимки товара и варианта: cleanup не
гарантирует их существование навсегда.

## Ошибки

Новых кодов модуль не вводит.

| Код | HTTP | Когда |
|---|---|---|
| `invalid_request` | 400 | битый JSON, неверный Content-Type, некорректный `If-Match` |
| `unauthorized` | 401 | нет сессии |
| `forbidden` | 403 | нет permission или CSRF-токен неверен |
| `not_found` | 404 | товар, категория или видимая запись не найдены |
| `conflict` | 409 | slug/SKU занят, недопустимый переход, отсутствующие варианты без флага |
| `precondition_failed` | 412 | нет `If-Match` или версия не совпала |
| `payload_too_large` | 413 | тело больше лимита |
| `unsupported_media_type` | 415 | не `application/json` |
| `validation_failed` | 422 | нарушены правила полей, схемы, опций, атрибутов или SEO |
| `internal_error` | 500 | ошибка БД |

## Данные

```sql
CREATE TABLE catalog_categories (
    id uuid PRIMARY KEY,
    parent_id uuid NULL REFERENCES catalog_categories (id) ON DELETE RESTRICT,
    slug text NOT NULL,
    title text NOT NULL,
    description text NOT NULL DEFAULT '',
    cover_asset_id uuid NULL,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    position integer NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'active',
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL
);

CREATE TABLE catalog_products (
    id uuid PRIMARY KEY,
    slug text NOT NULL,
    title text NOT NULL,
    short_description text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft',
    currency text NOT NULL,
    featured boolean NOT NULL DEFAULT false,
    attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
    options jsonb NOT NULL DEFAULT '[]'::jsonb,
    seo jsonb NOT NULL DEFAULT '{}'::jsonb,
    price_from_amount bigint NULL,
    price_to_amount bigint NULL,
    published_at timestamptz NULL,
    version bigint NOT NULL DEFAULT 1,
    created_by uuid NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    archived_at timestamptz NULL
);

CREATE TABLE catalog_product_categories (
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    category_id uuid NOT NULL REFERENCES catalog_categories (id) ON DELETE RESTRICT,
    position integer NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, category_id)
);

CREATE TABLE catalog_product_variants (
    id uuid PRIMARY KEY,
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    sku text NOT NULL,
    title text NOT NULL DEFAULT '',
    option_values jsonb NOT NULL DEFAULT '{}'::jsonb,
    price_amount bigint NOT NULL,
    compare_at_amount bigint NULL,
    available boolean NOT NULL DEFAULT true,
    position integer NOT NULL DEFAULT 0,
    archived_at timestamptz NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE catalog_product_images (
    product_id uuid NOT NULL REFERENCES catalog_products (id) ON DELETE CASCADE,
    asset_id uuid NOT NULL,
    alt text NOT NULL DEFAULT '',
    position integer NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, asset_id)
);
```

Ограничения: допустимые статусы, `price >= 0`, `compare_at > price`,
`price_from <= price_to`, `position >= 0`, ISO-валюта, `jsonb_typeof` для
`seo`/`attributes`/`options`/`option_values`, длина строк, `archived_at` соответствует
статусу. Уникальность: `catalog_categories.slug`, `catalog_products.slug`,
`catalog_product_variants (lower(sku)) WHERE archived_at IS NULL`.
Индексы: `(parent_id, position, id)`, `(status, published_at DESC, id DESC)`,
`(price_from_amount, id)`, GIN trigram по `title` и `sku`, FK-индексы.

## Контракт для Cart

Cart не читает таблицы Catalog. Публичный пакет отдаёт батчевый read-only метод:

```go
func (m *Module) Variants(ctx context.Context, ids []uuid.UUID) ([]VariantSnapshot, error)
```

```go
type VariantSnapshot struct {
    ID              uuid.UUID
    ProductID       uuid.UUID
    ProductSlug     string
    ProductTitle    string
    Title           string
    SKU             string
    PriceAmount     int64
    CompareAtAmount *int64
    Currency        string
    Available       bool
    CoverAssetID    *uuid.UUID
}
```

- до 200 ID за вызов, дубликаты удаляются, пустой список даёт пустой результат;
- возвращаются и недоступные варианты, чтобы Cart отличал снятый с продажи
  вариант от удалённого;
- `Available` требует `status = published`, `published_at <= now()`,
  `archived_at IS NULL` и `available = true`;
- `CoverAssetID` — первое изображение товара по `position`, затем `asset_id`;
- метод не требует прав и не публикуется как HTTP endpoint: это внутренний
  Go-контракт для соседних модулей.

## Сервисный API и catalogcheck

Помимо HTTP и `Variants`, модуль отдаёт методы для seed-скриптов:

```go
func (m *Module) CreateCategory(ctx context.Context, in CreateCategoryInput) (Category, error)
func (m *Module) CreateProduct(ctx context.Context, in CreateProductInput) (Product, error)
```

`ActorID` обязателен: создание пишется в audit. Входные DTO описаны в
`modules/catalog/catalogcheck`, чтобы те же данные можно было проверить без
HTTP и БД:

```go
catalogcheck.ValidateProduct(input, catalogcheck.Options{Schema: schema, Limits: limits})
catalogcheck.NormalizeCategory(input)
```

Ошибки валидации возвращаются через `core/errors` с `validation_failed` и
field details.

## Проверки PostgreSQL

`TestCatalogFlow` покрывает каждый HTTP-маршрут модуля, включая административный
список товаров без `status`. `BenchmarkProductList` и
`TestProductListQueryPlan` проверяют публичный, административный и категорийный
списки на временной схеме с 1000 товарами. `available` и `cover_asset_id`
считаются подзапросами; при росте каталога их стоит денормализовать.

## Вне v1

Складские количества и резервы, мультивалютность, ревизии и staged-публикация,
фасеты по атрибутам, импорт/экспорт, связанные товары, скидки и промо, отзывы,
локализация, проверка существования Media-ассетов.
