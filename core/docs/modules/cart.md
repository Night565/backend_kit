# Cart

Модуль серверной корзины: гостевые и пользовательские корзины, снимок
добавленных вариантов, актуальные цены Catalog и автоматический merge после
входа. Не содержит резервов, скидок, доставки и налогов; заказ оформляет
модуль Orders.

Модуль монтируется как `/api/v1/cart`:

```go
cartModule, err := cart.New(cart.Config{
    DB:        pool,
    Logger:    log,
    Clock:     clock.New(),
    Catalog:   catalogAdapter{module: catalogModule},
    Publisher: bus,
    Currency:  "RUB",
    CSRF: cart.CSRFConfig{
        Disable: cfg.Auth.CSRF.Disable,
        Secure:  cfg.Auth.Cookie.Secure,
        Domain:  cfg.Auth.Cookie.Domain,
    },
    Cookie: cart.CookieConfig{
        Secure: cfg.Auth.Cookie.Secure,
        Domain: cfg.Auth.Cookie.Domain,
        MaxAge: 30 * 24 * time.Hour,
    },
})
router.Mount("/api/v1/cart", cartModule.Handler())
```

`Catalog` — интерфейс, объявленный Cart:

```go
type Catalog interface {
    Variants(ctx context.Context, ids []uuid.UUID) ([]cart.Variant, error)
}
```

В демо его реализует адаптер над `catalog.Module.Variants`. Модуль не читает
таблицы Catalog.

## API

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/` | Текущая корзина |
| `POST` | `/items` | Добавить вариант |
| `PATCH` | `/items/{itemID}` | Установить количество, нужен `If-Match` |
| `DELETE` | `/items/{itemID}` | Удалить строку |
| `DELETE` | `/` | Очистить корзину, `204` |

`GET /` и все мутации возвращают `Cache-Control: no-store`, `Vary: Cookie` и
`ETag` с версией корзины. `GET` поддерживает `If-None-Match` → `304`.

### Ответ

```json
{
  "data": {
    "id": "99999999-9999-7999-8999-999999999999",
    "currency": "RUB",
    "version": 4,
    "items": [
      {
        "id": "aaaaaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa",
        "variant_id": "33333333-3333-7333-8333-333333333333",
        "product_id": "22222222-2222-7222-8222-222222222222",
        "product_slug": "tshirt",
        "product_title": "Футболка",
        "variant_title": "Чёрный / S",
        "sku": "TSHIRT-BLK-S",
        "cover_asset_id": "11111111-1111-7111-8111-111111111111",
        "quantity": 2,
        "unit_price_amount": 199900,
        "added_unit_price_amount": 189900,
        "compare_at_amount": 249900,
        "line_total_amount": 399800,
        "available": true,
        "price_changed": true,
        "created_at": "2026-12-12T10:00:00Z",
        "updated_at": "2026-12-12T10:05:00Z"
      }
    ],
    "item_count": 1,
    "total_quantity": 2,
    "unavailable_item_count": 0,
    "subtotal_amount": 399800,
    "updated_at": "2026-12-12T10:05:00Z",
    "expires_at": "2027-01-11T10:05:00Z"
  }
}
```

`unit_price_amount` — текущая цена Catalog, по ней считается
`line_total_amount` и `subtotal_amount`. `added_unit_price_amount` — цена на
момент добавления. `price_changed=true`, если цены расходятся.
`subtotal_amount` включает только доступные строки; недоступные остаются в
`items` с `available=false` и учитываются в `unavailable_item_count`.

Ответ на мутацию собирается после коммита: транзакция Cart не вызывает Catalog,
чтобы не держать соединение и блокировку строки во время чтения другого модуля.
Если Catalog недоступен уже после успешного коммита, ответ строится по снимкам
(цены на момент добавления, `available=true`, `price_changed=false`) и в лог
пишется warning; следующий `GET` пересчитает цены. Если Catalog недоступен при
`GET`, возвращается `503 unavailable`.

### Добавление

```http
POST /api/v1/cart/items
X-CSRF-Token: <csrf cookie value>
Content-Type: application/json

{"variant_id":"33333333-3333-7333-8333-333333333333","quantity":2}
```

Повторное добавление того же варианта увеличивает количество. Лимиты по
умолчанию: 100 строк, 99 единиц на строку, тело 16 KiB. Добавление строки сверх
лимита — `422`; неизвестный вариант — `404`; недоступный вариант или чужая
валюта — `409`.

### Изменение количества

```http
PATCH /api/v1/cart/items/aaaaaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa
If-Match: "4"
X-CSRF-Token: <csrf cookie value>
Content-Type: application/json

{"quantity":3}
```

`If-Match` обязателен и содержит `ETag` последнего ответа корзины. Устаревшая
версия — `412`; клиент перечитывает корзину. Merge после логина меняет версию,
поэтому старый `ETag` перестаёт действовать.

### Удаление

`DELETE /items/{itemID}` возвращает корзину. `DELETE /` очищает строки и
возвращает `204`, сохраняя саму корзину и cookie.

## Гостевые корзины

Без identity и cookie `GET /` возвращает пустую корзину без записи в БД и без
`Set-Cookie`. Первая мутация создаёт гостевую корзину и выдаёт cookie
`cart_token` (`__Host-cart_token` при `Secure` без домена). В БД хранится только
SHA-256 токена.

При запросе с identity и гостевой cookie корзина объединяется с пользовательской,
после чего cookie очищается. Если пользовательской корзины нет, гостевая
усыновляется с сохранением ID и строк. Истёкшая или неизвестная гостевая
корзина удаляется лениво, cookie очищается.

Гостевая корзина живёт `GuestRetention` (по умолчанию 30 дней); срок продлевается
на каждой мутации. Пользовательская корзина не истекает.

## CSRF и rate limit

Все unsafe-методы требуют `X-CSRF-Token`. Cookie `csrf_token` выдаёт сам CSRF
middleware на любом запросе через модуль (а также `GET /api/v1/auth/csrf`).
CSRF обязателен и для гостевых мутаций: cookie корзины — bearer-секрет.

Мутации ограничиваются rate limit: ключ `user:<id>` для авторизованных,
`ip:<addr>` для гостей. По умолчанию 60 запросов в минуту, burst 20, ошибка
limiter'а не блокирует запрос (`FailOpen`). Для нескольких инстансов передайте
`core/httpx/ratelimitredis.RateLimiter`.

## Конфигурация

```yaml
cart:
  max_body_bytes: 16384
  currency: RUB
  max_items: 100
  max_quantity_per_line: 99
  guest_retention: 720h
  empty_retention: 2160h
  rate_limit:
    disable: false
    fail_closed: false
    mutations:
      per_minute: 60
      burst: 20
```

`currency` должна совпадать с Catalog. Cookie `Secure`, `Domain`, `SameSite` и
`MaxAge` задаются в коде приложения. В продакшене используется `Secure=true` без
домена, чтобы получить `__Host-` префикс.

## Checkout для Orders

Публичный API Cart содержит два метода для оформления заказа:

```go
type CheckoutIdentity struct {
    UserID     uuid.UUID
    GuestToken string
}

func (m *Module) CheckoutSnapshot(ctx context.Context, identity CheckoutIdentity) (CheckoutSnapshot, error)

func (m *Module) Checkout(
    ctx context.Context,
    tx database.DBTX,
    identity CheckoutIdentity,
    expectedVersion int64,
) (CheckoutResult, error)
```

`CheckoutSnapshot` разрешает гостевую и пользовательскую корзину (включая
merge), но не удаляет строки. `Checkout` выполняется в транзакции вызывающей
стороны: блокирует корзину, сверяет версию, удаляет строки, увеличивает версию
и возвращает снимок. Пустая корзина и устаревшая версия возвращают ошибку;
транзакция Orders при этом откатывается. Событие `cart.updated` возвращается в
`CheckoutResult.Event`, но публикуется только после commit вызывающей стороны.

Прямого доступа к таблицам Cart у Orders нет. Общая транзакция — осознанное
решение для атомарного checkout, зафиксированное в ADR 0030.

## События

После успешного коммита публикуется `cart.updated`:

```json
{
  "cart_id": "99999999-9999-7999-8999-999999999999",
  "user_id": "44444444-4444-7444-8444-444444444444",
  "item_count": 1,
  "total_quantity": 2,
  "subtotal_amount": 399800,
  "currency": "RUB",
  "at": "2026-12-12T10:05:00Z"
}
```

Событие публикуется на add/update/remove/clear и при merge. Ошибка публикации
логируется и не откатывает изменение.

## Ошибки

| Ситуация | Код | HTTP |
|---|---|---|
| Битый JSON, неверный `If-Match` | `invalid_request` | 400 |
| Нет CSRF-токена | `forbidden` | 403 |
| Вариант/строка не найдены | `not_found` | 404 |
| Вариант недоступен, валюта не совпадает | `conflict` | 409 |
| Устаревший `If-Match` | `precondition_failed` | 412 |
| Количество или число строк вне лимита | `validation_failed` | 422 |
| Превышен rate limit | `rate_limited` | 429 |
| Catalog недоступен | `unavailable` | 503 |

Новых кодов ошибок модуль не вводит: используется реестр `core/errors`.

## Очистка

`cart.Cleanup` удаляет истёкшие гостевые корзины и пустые корзины старше
`EmptyRetention` (по умолчанию 90 дней) батчами. Запуск:

```bash
make cart-cleanup
```

CLI принимает `-batch`, `-empty-retention` и `-timeout`. Строки удаляются
каскадом; фоновых goroutine нет.

## Тесты

- Domain: количество, лимиты, валюта, истечение.
- Application с фейковыми портами: add/update/remove/clear, лимиты, merge,
  claim, price change, unavailable/removed вариант, события, ошибка Catalog.
- HTTP: cookie, CSRF, ETag/If-Match/If-None-Match, `no-store`, лимит тела,
  rate limit, JSON-контракт и коды ошибок.
- Integration с PostgreSQL: миграции, ограничения владельца и уникальности,
  каскад, реальный merge, cleanup.
- Contract: маршруты и OpenAPI демо.
