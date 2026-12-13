# Studio Backend Kit

Внутренняя библиотека веб-студии: набор независимо подключаемых Go-модулей и
общая инфраструктура для backend-части клиентских сайтов.

Текущее состояние: реализованы **Core**, модули **Auth**, **Access**, **Media**,
**Forms**, **Content**, **Catalog**, **Cart**, **Orders**, **SEO** и
**Notifications**, демонстрационное приложение подтверждает архитектуру
компиляцией, тестами и реальным запуском. Следующий этап — Payments.

## Требования

- Go 1.26+
- PostgreSQL 14+ (или Docker)
- Redis 7+ (опционально, для общего rate limit между инстансами)

## Установка и версии

Модуль публикуется тегами SemVer через Go module proxy:

```bash
go get github.com/Night565/backend_kit@v0.1.0
```

Пока API модулей не стабилизирован, используются версии `v0.x`: ломающие
изменения допускаются в minor-версии. Перед обновлением читайте release notes и
`core/docs/decisions/`.

## Быстрый старт

```bash
# 1. Поднять PostgreSQL
make up

# 2. Применить миграции демо-приложения
make migrate-up

# 3. Запустить приложение
make run
```

Проверка:

```bash
curl localhost:8080/api/v1/ping
curl localhost:8080/api/v1/demo/items
curl localhost:8080/health/live
# /health/ready закрыт bearer-токеном; без APP_READINESS_TOKEN маршрут не монтируется
curl -H "Authorization: Bearer $APP_READINESS_TOKEN" localhost:8080/health/ready
curl localhost:8080/openapi.yaml

# Auth: bootstrap CSRF, register, current user
curl -c /tmp/company-cookies -b /tmp/company-cookies localhost:8080/api/v1/auth/csrf
CSRF=$(awk '$6 == "csrf_token" {print $7}' /tmp/company-cookies)
curl -c /tmp/company-cookies -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"email":"user@example.com","password":"password123"}' \
  localhost:8080/api/v1/auth/register
curl -b /tmp/company-cookies localhost:8080/api/v1/auth/me
```

Остановка — `Ctrl+C` (graceful shutdown) и `make down` для базы.

## Структура

```text
core/
  clock/        # инъекция времени, Fake для тестов
  config/       # YAML + env, строгая валидация, redacted secrets
  database/     # pgxpool, DBTX, транзакции, ошибки PostgreSQL
  errors/       # стабильные коды и HTTP-маппинг
  events/       # синхронный внутрипроцессный dispatcher
  httpx/        # server, middleware, JSON-контракт, health
  logger/       # slog, уровни, редакция секретов
  migrations/   # goose runner поверх embedded FS
  validation/   # обёртка над validator/v10
  docs/         # архитектура, ADR, правила модулей
examples/
  company-site/ # вертикальный срез: конфиг, БД, роутер, миграция, CLI
    api/        # OpenAPI-спека демо
modules/
  auth/         # регистрация, вход, сессии, CSRF, роли
  access/       # permissions, admin-набор прав роли user
  media/        # изображения, варианты, выдача, очистка
  forms/        # динамические формы, заявки, антиспам, очистка
  content/      # страницы, статьи, блоки, публикация, ревизии
  catalog/      # категории, товары, варианты, цены и витрина
  cart/         # гостевые и пользовательские корзины, merge и очистка
  orders/       # checkout, снимки заказа, статусы, оплата и история
  seo/          # редиректы, sitemap и robots.txt
  notifications/ # email-шаблоны, правила, очередь и SMTP-доставка
```

Правило зависимостей: `Delivery` и `Infrastructure` зависят от `Application`,
`Application` — от `Domain`. Compose root находится в клиентском приложении
(`examples/company-site/internal/bootstrap`). Core не содержит бизнес-логики.

## Конфигурация

Демо читает `examples/company-site/config.yaml` (или путь из `CONFIG_FILE`) и
применяет env-переопределения с префиксом поля, например `APP_HTTP_ADDR`.
Секреты в YAML не хранятся: `postgres.dsn_env` называет переменную окружения с DSN.

```bash
export DATABASE_URL='postgres://studio:studio@localhost:5432/backend_kit?sslmode=disable'
```

В логах DSN, пароли, токены, cookie и заголовок authorization заменяются на
`[REDACTED]`.

## Auth

Модуль `modules/auth` смонтирован как `/api/v1/auth`:

- `GET /csrf` — получить CSRF-cookie;
- `POST /register`, `POST /login`, `POST /logout`;
- `GET /me`, `POST /logout-all`, `POST /password/change`;
- `POST /password/forgot`, `POST /password/reset` — при включённом password reset;
- `GET /sessions`, `DELETE /sessions/{id}`.

Сессия — непрозрачный токен в cookie `auth_session` (`HttpOnly`,
`SameSite=Lax`, `Secure` из конфигурации). Все unsafe-запросы требуют заголовок
`X-CSRF-Token` со значением cookie `csrf_token`. Публичная регистрация
включается через `auth.registration: open|closed`; админское создание не зависит
от этого режима.

```bash
printf 'password123' | go run ./examples/company-site/cmd/users create \
  -email admin@example.com -role admin
```

Пароль читается со stdin, а не из аргументов, чтобы не попадать в историю shell и
`ps`.

Сброс пароля выключен по умолчанию. Для включения нужен модуль Notifications и
шаблон `auth.password_reset`:

```yaml
auth:
  password_reset:
    enabled: true
    ttl: 1h
    retention: 24h
    template_key: auth.password_reset
    reset_url: "http://localhost:3000/reset-password"
```

Auth не импортирует Notifications: демо передаёт адаптер через
`auth.PasswordResetNotifier`, который рендерит письмо и отправляет его напрямую
через Notifications, не создавая запись в `notifications_deliveries`. Так сырой
токен не попадает в БД уведомлений; в БД Auth хранится только SHA-256. После
сброса отзываются все сессии. Очистка — `make auth-cleanup`.

Полный контракт — [core/docs/modules/auth.md](core/docs/modules/auth.md).

## Access

Модуль `modules/access` смонтирован как `/api/v1/access`:

- `GET /me` — права текущего пользователя;
- `GET /permissions` — набор прав роли `user` (только admin);
- `PUT /permissions` — замена набора с обязательным `If-Match` (только admin).

Ролевая модель фиксирована: `admin` — суперпользователь, все остальные получают
общий набор прав роли `user`. Permission имеет формат `resource.action`
(`content.article.read`) и объявляется модулем-владельцем. Защита маршрута:

```go
router.With(accessModule.Require(content.PermissionArticleRead)).
    Get("/articles", handler)
```

Изменение набора защищено compare-and-swap по версии: `GET` возвращает `ETag`,
`PUT` требует `If-Match` и отвечает `412` при параллельной правке. Полный
контракт — [core/docs/modules/access.md](core/docs/modules/access.md).

### Bootstrap прав на чистой установке

Роль `user` создаётся без прав (deny-by-default). Администратор (`admin`) —
суперпользователь и не требует выдачи permissions. Чтобы выдать роли `user`
начальный набор прав, используйте CLI после применения миграций:

```bash
go run ./examples/company-site/cmd/access set -role user \
  -permissions content.page.read,content.article.read,catalog.product.manage
```

Тот же набор можно заменить через `PUT /api/v1/access/permissions` с `If-Match`.
Permission-константы объявляет модуль-владелец:

| Модуль | Permissions |
| --- | --- |
| Content | `content.page.read`, `content.page.manage`, `content.article.read`, `content.article.manage` |
| Catalog | `catalog.category.read`, `catalog.category.manage`, `catalog.product.read`, `catalog.product.manage` |
| Media | `media.asset.read`, `media.asset.upload`, `media.asset.update`, `media.asset.delete` |
| Forms | `forms.form.read`, `forms.form.manage`, `forms.submission.read`, `forms.submission.manage` |
| Orders | `orders.order.read`, `orders.order.manage` |
| SEO | `seo.redirect.read`, `seo.redirect.manage` |
| Notifications | `notifications.template.read`, `notifications.template.manage`, `notifications.rule.read`, `notifications.rule.manage`, `notifications.delivery.read`, `notifications.delivery.manage` |

Проверка: `admin` логинится, выдаёт права, после этого `user` проходит
`GET /api/v1/access/me` и защищённые маршруты.

## Media

Модуль `modules/media` смонтирован как `/api/v1/media`:

- `POST /assets` — загрузка JPEG/PNG/WebP (multipart, до 15 MiB);
- `GET /assets` — свои ассеты; `scope=all` требует `media.asset.read`;
- `GET /assets/{id}`, `PATCH /assets/{id}`, `DELETE /assets/{id}`;
- `GET|HEAD /files/{id}/{variant}` — `original`, `thumb`, `large`.

Изображения декодируются, поворачиваются по EXIF, очищаются от метаданных и
перекодируются; варианты создаются автоматически. Публичные файлы кэшируются
как immutable, приватные доступны только владельцу или по праву
`media.asset.read`. Удаление — soft delete, физическая очистка — отдельной
командой `make media-cleanup`.

```bash
# загрузка (после login и CSRF bootstrap)
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" \
  -F 'file=@cover.jpg' \
  -F 'visibility=public' \
  -F 'alt=Обложка' \
  localhost:8080/api/v1/media/assets

# публичный файл
curl -I localhost:8080/api/v1/media/files/<asset-id>/original
```

Тело запроса ограничено 17 MiB (`app.max_body_bytes`); reverse proxy должен
пропускать не меньше этого значения. Полный контракт —
[core/docs/modules/media.md](core/docs/modules/media.md).

## Forms

Модуль `modules/forms` смонтирован как `/api/v1/forms`:

- `GET /public/{slug}` — активная форма для сайта;
- `POST /public/{slug}/submissions` — отправка заявки без auth и CSRF;
- `GET|POST /` — список и создание форм;
- `GET|PUT|DELETE /{id}` — чтение, замена и архивация;
- `GET /{id}/submissions` — заявки с фильтрами и курсором;
- `GET|PATCH|DELETE /{id}/submissions/{submissionID}` — карточка и обработка.

Поля формы описаны JSONB-схемой: `text`, `email`, `tel`, `url`, `textarea`,
`select`, `radio`, `checkbox`, `checkbox_group`, `number`, `date`. Публичная
отправка ограничена rate limit по IP и ханипотом; заполненный ханипот
сохраняется как `spam` с ответом `201`. После не-спамовой заявки публикуется
`forms.submission.created` в `core/events`; Notifications подписывается на него
и отправляет письмо.

```bash
# создать форму (после login и CSRF bootstrap)
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"slug":"contact","title":"Contact","status":"active","fields":[{"key":"email","type":"email","label":"Email","required":true}],"settings":{"honeypot_field":"_hp"}}' \
  localhost:8080/api/v1/forms

# отправить заявку без auth и CSRF
curl -H 'Content-Type: application/json' \
  -d '{"data":{"email":"alice@example.com"}}' \
  localhost:8080/api/v1/forms/public/contact/submissions
```

Retention и очистка: `make forms-cleanup`. Полный контракт —
[core/docs/modules/forms.md](core/docs/modules/forms.md).

## Content

Модуль `modules/content` смонтирован как `/api/v1/content`:

- `GET /public/pages`, `GET /public/pages/{slug}` — опубликованные страницы;
- `GET /public/articles`, `GET /public/articles/{slug}` — опубликованные статьи;
- `GET|POST /pages`, `/articles` — списки и создание;
- `GET|PUT|DELETE /pages/{id}`, `/articles/{id}` — чтение, замена, архивация;
- `POST /pages/{id}/publish|unpublish|unarchive`;
- `GET /pages/{id}/revisions`, `GET .../revisions/{revisionID}`;
- `POST /pages/{id}/revisions/{revisionID}/restore`.

Страницы и статьи хранят тело как JSONB-массив блоков (`heading`, `paragraph`,
`image`, `gallery`, `quote`, `list`, `cta`) и SEO-поля. HTML и Markdown не
принимаются: текстовые поля — plain text, клиент обязан их экранировать.
Изображения адресуются по `asset_id` Media без проверки существования в Content.

Опубликованная версия — неизменяемый снимок в `content_revisions`. Правки
опубликованной записи меняют только черновик; сайт обновляется после повторной
публикации. `published_at` в будущем даёт статус `scheduled`. Публичный API
отдаёт только записи с прошедшей публикацией и поддерживает `ETag`.

Права: `content.page.read`, `content.page.manage`, `content.article.read`,
`content.article.manage`. Все unsafe-запросы требуют CSRF и `If-Match`.
События `content.entry.published`, `content.entry.scheduled` и
`content.entry.unpublished` публикуются после коммита.

```bash
# создать страницу (после login и CSRF bootstrap)
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"slug":"about","title":"About","blocks":[{"type":"paragraph","text":"Hello"}]}' \
  localhost:8080/api/v1/content/pages

# опубликовать (ETag из ответа создания)
curl -b /tmp/company-cookies -X POST \
  -H "X-CSRF-Token: $CSRF" -H 'If-Match: "1"' \
  localhost:8080/api/v1/content/pages/<entry-id>/publish

# публичное чтение
curl localhost:8080/api/v1/content/public/pages/about
```

Очистка истории и архива — `make content-cleanup`. Полный контракт —
[core/docs/modules/content.md](core/docs/modules/content.md).

## Catalog

Модуль `modules/catalog` смонтирован как `/api/v1/catalog`:

- `GET /public/categories`, `GET /public/categories/{slug}` — видимое дерево
  категорий;
- `GET /public/products`, `GET /public/products/{slug}` — опубликованные товары
  с фильтрами, сортировками и курсором;
- `GET|POST /categories`, `GET|PUT|DELETE /categories/{id}` — управление
  категориями;
- `POST /categories/{id}/unarchive` — возврат категории из архива;
- `GET|POST /products`, `GET|PUT|DELETE /products/{id}` — управление товарами;
- `POST /products/{id}/publish|unpublish|unarchive` — жизненный цикл;
- `GET /schema` — схема опций и атрибутов для админки.

Схема описывается в коде клиентского проекта и передаётся в `catalog.New`.
Товар — агрегат: опции, варианты, изображения и категории меняются одним `PUT` с
`If-Match`; отсутствующие варианты архивируются только при явном
`archive_missing_variants`. Цена хранится на варианте в minor units, валюта одна
на инсталляцию. Остатков в v1 нет: `available` — ручной флаг, а не склад.

```bash
# создать категорию (после login и CSRF bootstrap)
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"slug":"clothing","title":"Одежда"}' \
  localhost:8080/api/v1/catalog/categories

# создать товар
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"slug":"tshirt","title":"Футболка","attributes":{"material":"хлопок"},"options":[{"key":"color","values":["black","white"]}],"variants":[{"sku":"TSHIRT-BLK","option_values":{"color":"black"},"price_amount":199900,"available":true}]}' \
  localhost:8080/api/v1/catalog/products

# публичное чтение
curl localhost:8080/api/v1/catalog/public/products/tshirt
```

События `catalog.product.published`, `catalog.product.scheduled`,
`catalog.product.unpublished`, `catalog.product.updated` и
`catalog.*.slug_changed` публикуются после коммита.

### Сервисный API и проверка данных вне HTTP

Для seed-скриптов и внутренних задач модуль предоставляет методы без HTTP:

```go
category, err := catalogModule.CreateCategory(ctx, catalog.CreateCategoryInput{
    ActorID: adminID,
    CategoryInput: catalogcheck.CategoryInput{Slug: "clothing", Title: "Одежда"},
})
product, err := catalogModule.CreateProduct(ctx, catalog.CreateProductInput{
    ActorID: adminID,
    ProductInput: catalogcheck.ProductInput{
        Slug:        "tshirt",
        Title:       "Футболка",
        CategoryIDs: []uuid.UUID{category.ID},
        Variants: []catalogcheck.VariantDraft{{
            SKU: "TSHIRT-1", PriceAmount: 199900, Available: true,
        }},
    },
})
```

Пакет `modules/catalog/catalogcheck` экспортирует `ValidateProduct`,
`NormalizeProduct`, `ValidateCategory` и `NormalizeCategory`. Ими можно проверять
данные до записи в БД, не поднимая HTTP и не создавая модуль.

### Бенчмарки и план запросов

```bash
TEST_DATABASE_URL='postgres://studio:studio@localhost:5432/backend_kit?sslmode=disable' \
  go test ./modules/catalog/internal/adapters/postgres \
  -run TestProductListQueryPlan -bench BenchmarkProductList -benchtime=1x
```

Бенчмарк наполняет временную схему 1000 товарами и измеряет публичный,
административный и категорийный списки. `TestProductListQueryPlan` проверяет,
что публичный список использует индекс. При росте каталога следующие кандидаты
на денормализацию — `available` и `cover_asset_id`, которые сейчас считаются
подзапросами на каждый список.

Полный шаблон приложения для копирования — [templates/company-site](templates/company-site/README.md).
Sitemap получает товары и видимые категории через `SitemapRefs`. Очистка архива —
`make catalog-cleanup`. Полный контракт —
[core/docs/modules/catalog.md](core/docs/modules/catalog.md).

## Cart

Модуль `modules/cart` смонтирован как `/api/v1/cart`:

- `GET /` — текущая корзина, `ETag` и `If-None-Match`;
- `POST /items` — добавить вариант;
- `PATCH /items/{itemID}` — установить количество, нужен `If-Match`;
- `DELETE /items/{itemID}` — удалить строку;
- `DELETE /` — очистить корзину.

Гостевая корзина живёт на httpOnly-cookie `cart_token`; в БД хранится только
SHA-256 токена. После входа гостевая корзина автоматически вливается в
пользовательскую. Цена в ответе — актуальная из Catalog, а цена на момент
добавления и флаг `price_changed` позволяют показать изменение. Недоступная
строка остаётся в корзине, но не входит в `subtotal_amount`.

```bash
# гостевая корзина: первый GET выдаёт CSRF-cookie, POST создаёт корзину
curl -c /tmp/cart-cookies -b /tmp/cart-cookies localhost:8080/api/v1/cart
CART_CSRF=$(awk '$6 == "csrf_token" {print $7}' /tmp/cart-cookies)
curl -c /tmp/cart-cookies -b /tmp/cart-cookies \
  -H "X-CSRF-Token: $CART_CSRF" -H 'Content-Type: application/json' \
  -d '{"variant_id":"33333333-3333-7333-8333-333333333333","quantity":2}' \
  localhost:8080/api/v1/cart/items

# прочитать корзину и ETag
curl -i -b /tmp/cart-cookies localhost:8080/api/v1/cart
```

Мутации защищены CSRF и rate limit. Для Orders модуль публикует
`CheckoutSnapshot` и `Checkout`, который выполняется в транзакции вызывающей
стороны. Событие `cart.updated` публикуется после коммита. Очистка старых
гостевых и пустых корзин — `make cart-cleanup`. Полный контракт —
[core/docs/modules/cart.md](core/docs/modules/cart.md).

## Orders

Модуль `modules/orders` смонтирован как `/api/v1/orders`:

- `POST /quote` — расчёт текущей корзины и `ETag` для checkout;
- `POST /` — оформление заказа из Cart, `If-Match` и `Idempotency-Key`;
- `GET /` — заказы текущего пользователя;
- `GET /{id}` — заказ владельца;
- `POST /lookup` — гостевой поиск по номеру и email;
- `POST /{id}/cancel` — отмена владельцем;
- `GET|PATCH /admin/...` — список, карточка, статусы и отмена для админа.

Заказ хранит собственный снимок покупателя, адреса, товаров, цен и итогов.
Checkout перечитывает Catalog, требует совпадения `expected_total_amount` и
выполняет очистку Cart в одной транзакции с вставкой заказа. Ошибка откатывает
всё; параллельный checkout получает `412`. Гость получает доступ по номеру
заказа и email.

Статусы: `pending → confirmed → processing → shipped → completed`, терминальный
`cancelled`. `payment_status`: `unpaid → paid → refunded`; провайдера оплаты в
v1 нет, публичный `UpdatePayment` подготовлен для будущего Payments. События
`orders.order.placed`, `orders.order.status_changed` и
`orders.order.payment_changed` используются Notifications.

Права: `orders.order.read`, `orders.order.manage`. Полный контракт —
[core/docs/modules/orders.md](core/docs/modules/orders.md).

## SEO

Модуль `modules/seo` монтируется как `/api/v1/seo` и закрывает задачи, которые
Content оставил за своими пределами:

- `GET|POST /redirects`, `GET|PUT|DELETE /redirects/{id}` — управление
  редиректами (exact и prefix, `301/302/307/308`);
- `GET /resolve?path=/old` — публичный lookup для headless-фронтенда;
- `GET /sitemap.xml`, `GET /sitemap-{part}.xml` — sitemap с индексом при
  >50 000 URL;
- `GET /robots.txt` — robots из конфига.

Sitemap собирает статические URL и опубликованные записи Content через
`PublishedRefs`; `noindex`-записи исключаются. Sitemap кэшируется, поддерживает
stale-кэш при отказе источника, `ETag` и `304`. Редиректы защищены CSRF,
`ETag`/`If-Match` и аудитом.

```bash
# публичный lookup
curl 'localhost:8080/api/v1/seo/resolve?path=/old-page'

# sitemap и robots
curl localhost:8080/sitemap.xml
curl localhost:8080/robots.txt
```

В демо sitemap/robots отдаются в корне, `SiteURL` указывает на фронтенд
(`http://localhost:3000`). В production reverse proxy или фронтенд проксирует
эти пути на backend. Полный контракт —
[core/docs/modules/seo.md](core/docs/modules/seo.md).

## Notifications

Модуль `modules/notifications` смонтирован как `/api/v1/notifications`. Он
подписывается на `forms.submission.created`, применяет правила, рендерит шаблон
и ставит письмо в PostgreSQL-очередь. SMTP-отправка выполняется worker'ом с
повторами и exponential backoff.

В демо модуль выключен по умолчанию, поэтому `make run` не требует SMTP.
Включение:

```yaml
notifications:
  enabled: true
  from: "no-reply@example.com"
  smtp:
    host: "smtp.example.com"
    port: 587
    tls: "starttls"
    username: "mailer"
    password_env: NOTIFICATIONS_SMTP_PASSWORD
```

Пароль передаётся только через env, имя переменной задаётся в
`password_env`. После миграций администратор создаёт шаблон и правило:

```bash
# шаблон
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"key":"forms.contact","name":"Contact","subject":"New: {{ .data.email }}","text_body":"Name: {{ .data.name }}"}' \
  localhost:8080/api/v1/notifications/templates

# правило: статический адрес + email из заявки
curl -b /tmp/company-cookies \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"name":"Contact admin","event_name":"forms.submission.created","template_key":"forms.contact","recipients":{"static":["ops@example.com"],"event_paths":["data.email"]}}' \
  localhost:8080/api/v1/notifications/rules
```

Административные маршруты:

- `GET|POST /templates`, `GET|PUT|DELETE /templates/{id}`;
- `GET|POST /rules`, `GET|PUT|DELETE /rules/{id}`;
- `GET /deliveries`, `GET /deliveries/{id}`, `POST /deliveries/{id}/retry`;
- `POST /templates/{id}/preview` и `POST /templates/{id}/test`.

Шаблоны и правила защищены `ETag`/`If-Match`, все ответы — `no-store`.
Доставка работает по принципу at-least-once; при аварийном завершении возможен
дубликат. Retention и очистка: `make notifications-cleanup`. Полный контракт —
[core/docs/modules/notifications.md](core/docs/modules/notifications.md).

## Метрики

Если в приложении подключён `prommetrics`, `/metrics` отдаёт:

- `kit_http_requests_total`, `kit_http_request_duration_seconds`, `kit_http_requests_in_flight`
- `kit_db_pool_*` — соединения, ожидания и закрытия пула (`pgxmetrics`)
- `kit_rate_limit_decisions_total{outcome}`
- `kit_idempotency_requests_total{outcome}`

Демо не публикует `/metrics` и `/health/ready` без токена: задай
`app.metrics_token_env: APP_METRICS_TOKEN` и/или
`app.readiness_token_env: APP_READINESS_TOKEN` (или соответствующие env
`APP_METRICS_TOKEN_ENV`/`APP_READINESS_TOKEN_ENV`) и сами токены в окружении,
затем передавай `Authorization: Bearer <token>`. Если для readiness отдельный
токен не задан, используется metrics-токен. Без токена маршруты не монтируются
(`/health/ready` отвечает `404`).

`postgres.statement_timeout` ограничивает время выполнения запроса; в демо — 5s.
Миграции этот лимит не наследуют.

## Rate limiting

Демо ограничивает весь `/api/v1`, включая смонтированные модули, через
`httpx.RateLimitWith`. Без `APP_RATE_LIMIT_REDIS_ADDR` используется in-memory
limiter (один процесс), с адресом — общий Redis token bucket:

```bash
export APP_RATE_LIMIT_REDIS_ADDR=localhost:6379
export APP_RATE_LIMIT_PREFIX=company-site
export APP_RATE_LIMIT_RATE=50
export APP_RATE_LIMIT_BURST=100
```

Для login/password reset используй `FailOpen: false` (fail-closed), для общего
API — `true`, чтобы падение Redis не роняло сайт. При включённом Redis демо
передаёт модулям `LimiterFactory`, поэтому Auth/Forms/Cart/Orders/Media создают
свои limiter'ы поверх того же Redis и сохраняют собственные per-rule лимиты;
состояние общее для всех инстансов. Без Redis модули используют локальные
memory-limiter'ы.

## Tracing

OpenTelemetry выключен по умолчанию: без `Provider` middleware `httpx.Tracing`
возвращает handler без обёртки. Приложение само добавляет OTel SDK и экспортёр:

```go
provider := sdktrace.NewTracerProvider(
    sdktrace.WithBatcher(exporter),
)
defer provider.Shutdown(ctx)

router.Use(httpx.Tracing(httpx.TracingConfig{
    Provider:   provider,
    Propagator: propagation.TraceContext{},
    RouteFunc:  chiRoute,
    Skip:       func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/health") },
}))
```

При включённом tracing `trace_id` и `span_id` попадают в access log. SDK и
экспортёр в библиотеку не входят.

## Команды

| Команда | Назначение |
|---|---|
| `make run` | запустить демо-приложение |
| `make build` | собрать все пакеты |
| `make test` | unit-тесты (integration пропускаются) |
| `make test-integration` | тесты с `TEST_DATABASE_URL` |
| `make race` | тесты с race detector |
| `make lint` | golangci-lint (нужен `make tools`) |
| `make vuln` | govulncheck по вызываемому коду |
| `make tools` | установить golangci-lint и govulncheck |
| `make check` | gofmt + go vet + тесты + golangci-lint |
| `make migrate-up/down/status/version` | управление миграциями |
| `make idempotency-cleanup` | удалить истёкшие ключи идемпотентности |
| `make media-cleanup` | очистить blob'ы и удалённые ассеты Media |
| `make forms-cleanup` | очистить спам и удалённые заявки Forms |
| `make content-cleanup` | обрезать старые ревизии и архивные записи Content |
| `make catalog-cleanup` | удалить архивные товары и категории Catalog |
| `make catalog-schema-check` | проверить товары на соответствие схеме Catalog |
| `make cart-cleanup` | удалить истёкшие гостевые и пустые корзины Cart |
| `make notifications-cleanup` | очистить терминальные доставки Notifications |
| `make auth-cleanup` | удалить старые reset-токены и истёкшие сессии Auth |

## CI

GitHub Actions (`.github/workflows/ci.yml`) запускается на PR и push в `main`:

- **lint**: `gofmt`, `go vet`, `golangci-lint` v2.10.0, `govulncheck` v1.4.0;
- **test**: сборка, `go test -race` с PostgreSQL-сервисом, демо-миграции.

`make check` включает линтер, поэтому локально нужен `make tools` и
`$GOPATH/bin` в `PATH`. `make vuln` обращается к базе уязвимостей Go.

## HTTP-контракт

Успех: `{"data": ...}`. Ошибка:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Validation failed",
    "request_id": "...",
    "details": [{"field": "email", "code": "email"}]
  }
}
```

Статусы: 400 — некорректный запрос, 401/403 — доступ, 404 — не найдено,
409 — конфликт, 413 — тело слишком большое, 415 — неподдерживаемый
Content-Type, 422 — ошибка валидации, 429 — лимит, 500/503/504 — внутренние
проблемы. Внутренние детали и stack trace клиенту не отдаются.

## Документация

- [Архитектура](core/docs/architecture/overview.md)
- [Правила модулей](core/docs/module-guidelines.md)
- [Инженерные стандарты](core/docs/engineering-standards.md)
- [Readiness backlog](core/docs/readiness-backlog.md)
- [Коды ошибок](core/docs/error-codes.md)
- [Модуль Auth](core/docs/modules/auth.md)
- [Модуль Access](core/docs/modules/access.md)
- [Модуль Media](core/docs/modules/media.md)
- [Модуль Forms](core/docs/modules/forms.md)
- [Модуль Content](core/docs/modules/content.md)
- [Модуль SEO](core/docs/modules/seo.md)
- [Модуль Notifications](core/docs/modules/notifications.md)
- [Модуль Catalog](core/docs/modules/catalog.md)
- [Модуль Cart](core/docs/modules/cart.md)
- [Модуль Orders](core/docs/modules/orders.md)
- ADR: [репозиторий и Go](core/docs/decisions/0001-repository-and-go-version.md),
  [HTTP](core/docs/decisions/0002-http-stack.md),
  [БД и миграции](core/docs/decisions/0003-database-and-migrations.md),
  [ошибки](core/docs/decisions/0004-error-contract.md),
  [события](core/docs/decisions/0005-events.md),
  [логирование](core/docs/decisions/0006-logging.md),
  [конфигурация](core/docs/decisions/0007-configuration.md),
  [аутентификация](core/docs/decisions/0008-auth.md),
  [identity для модулей](core/docs/decisions/0019-auth-identity.md),
  [Access](core/docs/decisions/0020-access.md),
  [Media](core/docs/decisions/0021-media.md),
  [Forms](core/docs/decisions/0022-forms.md),
  [Notifications](core/docs/decisions/0023-notifications.md),
  [Content](core/docs/decisions/0026-content.md),
  [SEO](core/docs/decisions/0027-seo.md),
  [Catalog](core/docs/decisions/0028-catalog.md),
  [Cart](core/docs/decisions/0029-cart.md),
  [Orders](core/docs/decisions/0030-orders.md),
  [Password reset](core/docs/decisions/0024-password-reset.md),
  [Out-of-order migrations](core/docs/decisions/0025-out-of-order-migrations.md),
  [OpenAPI](core/docs/decisions/0015-openapi-contract.md),
  [ETag](core/docs/decisions/0016-etag-if-match.md),
  [реестр ошибок](core/docs/decisions/0017-error-code-registry.md),
  [CI и линтеры](core/docs/decisions/0018-ci-linters-govulncheck.md)
