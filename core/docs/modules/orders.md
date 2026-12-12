# Orders

Модуль оформления заказов: checkout из серверной корзины, снимок покупки,
статусы, история, оплата и административное управление. Модуль не содержит
складских резервов, налогов, скидок, промокодов и зон доставки.

Модуль монтируется как `/api/v1/orders`:

```go
ordersModule, err := orders.New(orders.Config{
    DB:        pool,
    Logger:    log,
    Clock:     clock.New(),
    Cart:      ordersCart{cart: cartModule},
    Catalog:   ordersCatalog{catalog: catalogModule},
    Access:    accessModule,
    Publisher: bus,
    GuestToken: cartModule.GuestToken,
    IdempotencyStore: idempotencyStore,
    Currency:  "RUB",
    DeliveryAmount: 50000,
    CSRF: orders.CSRFConfig{
        Disable: cfg.Auth.CSRF.Disable,
        Secure:  cfg.Auth.Cookie.Secure,
        Domain:  cfg.Auth.Cookie.Domain,
    },
    RateLimit: orders.RateLimitConfig{
        Disable:    cfg.Orders.RateLimit.Disable,
        FailClosed: cfg.Orders.RateLimit.FailClosed,
        Checkout:   orders.RateLimitRule{PerMinute: 10, Burst: 5},
        Quote:      orders.RateLimitRule{PerMinute: 30, Burst: 10},
        Lookup:     orders.RateLimitRule{PerMinute: 5, Burst: 5},
    },
})
router.Mount("/api/v1/orders", ordersModule.Handler())
```

`Cart` и `Catalog` — интерфейсы, объявленные Orders. Адаптеры живут в
composition root. `Cart.Checkout` принимает `database.DBTX`: Orders открывает
транзакцию, а Cart выполняет в ней проверку версии и очистку строк. Прямого
доступа к таблицам Cart нет.

`GuestToken` читает cookie гостевой корзины. В демо передаётся
`cartModule.GuestToken`.

## API

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/quote` | Расчёт текущей корзины, `ETag` версии корзины |
| `POST` | `/` | Оформить заказ, `If-Match`, `Idempotency-Key` |
| `GET` | `/` | Заказы текущего пользователя |
| `GET` | `/{orderID}` | Заказ владельца, `ETag` |
| `POST` | `/lookup` | Гостевой поиск по номеру и email |
| `POST` | `/{orderID}/cancel` | Отмена владельцем, `If-Match` |
| `GET` | `/admin` | Все заказы, фильтры и cursor |
| `GET` | `/admin/{orderID}` | Заказ с историей |
| `PATCH` | `/admin/{orderID}` | Статус и оплата, `If-Match` |
| `POST` | `/admin/{orderID}/cancel` | Отмена администратором, `If-Match` |

Все ответы — `Cache-Control: no-store`. Checkout, quote и отмена требуют
CSRF. Lookup не требует CSRF и ограничивается rate limit по IP.

## Checkout

```http
POST /api/v1/orders/quote
Content-Type: application/json
X-CSRF-Token: <csrf cookie value>

{"shipping_method":"delivery"}
```

Quote перечитывает цену и доступность через Catalog и возвращает
`expected_total_amount`-совместимый `total_amount`, строки и `ETag` корзины.

```http
POST /api/v1/orders
If-Match: "4"
Idempotency-Key: 5f0c...
Content-Type: application/json
X-CSRF-Token: <csrf cookie value>

{
  "customer": {"name":"Alice","email":"alice@example.com","phone":"+7 999 123-45-67"},
  "shipping": {"method":"delivery","country_code":"RU","region":"Moscow","city":"Moscow","postal_code":"101000","address_line1":"Tverskaya 1"},
  "comment": "",
  "expected_total_amount": 449800
}
```

Проверки:

- корзина не пуста;
- версия совпадает с `If-Match`;
- все варианты существуют, доступны и в валюте заказа;
- `expected_total_amount` совпадает с пересчитанным итогом;
- гость передаёт валидные контакты и адрес.

Успех — `201`, `Location` и `ETag` заказа. `Idempotency-Key` обязателен;
повтор возвращает сохранённый ответ с `Idempotent-Replayed: true`. Ключ
пространственно ограничен пользователем, гостевым токеном или IP, поэтому
одинаковый ключ разных клиентов не воспроизводит чужой заказ.

## Статусы

```text
pending → confirmed → processing → shipped → completed
        ↘ cancelled
```

`cancelled` — терминальный. Клиент отменяет только `pending/confirmed` при
`payment_status=unpaid`; администратор — до `processing` включительно.

Оплата:

```text
unpaid → paid → refunded
```

Провайдера нет. Для будущего Payments публичный метод:

```go
type PaymentUpdateInput struct {
    OrderID   uuid.UUID
    Status    PaymentStatus
    Reference string
    Amount    int64
    At        time.Time
}

func (m *Module) UpdatePayment(ctx context.Context, in PaymentUpdateInput) (Order, error)
```

Повтор с той же ссылкой идемпотентен; другая ссылка при уже оплаченном или
возвращённом заказе — `409`. Сумма должна совпадать с итогом заказа. Ссылка
оплаты хранится в `payment_reference`, ссылка возврата — в `refund_reference`.

## Ответ

```json
{
  "data": {
    "id": "99999999-9999-7999-8999-999999999999",
    "number": "ORD-20261212-7F3K9Q",
    "status": "pending",
    "payment_status": "unpaid",
    "currency": "RUB",
    "customer": {"name": "Alice", "email": "alice@example.com", "phone": "+7 999 123-45-67"},
    "shipping_method": "delivery",
    "item_count": 1,
    "total_quantity": 2,
    "subtotal_amount": 399800,
    "delivery_amount": 50000,
    "discount_amount": 0,
    "tax_amount": 0,
    "total_amount": 449800,
    "version": 1,
    "placed_at": "2026-12-12T10:00:00Z",
    "updated_at": "2026-12-12T10:00:00Z",
    "shipping": {
      "method": "delivery",
      "recipient_name": "Alice",
      "phone": "+7 999 123-45-67",
      "country_code": "RU",
      "region": "Moscow",
      "city": "Moscow",
      "postal_code": "101000",
      "address_line1": "Tverskaya 1"
    },
    "items": [
      {
        "id": "aaaaaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa",
        "variant_id": "33333333-3333-7333-8333-333333333333",
        "product_id": "22222222-2222-7222-8222-222222222222",
        "product_slug": "tshirt",
        "product_title": "Футболка",
        "variant_title": "Чёрный / S",
        "sku": "TSHIRT-BLK-S",
        "quantity": 2,
        "unit_price_amount": 199900,
        "line_total_amount": 399800
      }
    ]
  }
}
```

Административный ответ дополнительно содержит `payment_reference`,
`refund_reference` и `history`.
Список отдаёт `orderSummary` без строк и истории.

## Гостевой доступ

`POST /lookup` принимает `number` и `email`. Неверная пара всегда даёт
`404 not_found`; запрос ограничен rate limit по IP. Email нормализуется в
нижний регистр. В события и логи PII не попадает; в БД она необходима для
заказа.

## События

- `orders.order.placed`
- `orders.order.status_changed`
- `orders.order.payment_changed`

Payload содержит `order_id`, `number`, `status`, `payment_status`, `customer`,
`items`, суммы и время. События публикуются после commit; ошибка публикации не
откатывает заказ. Notifications подписывается на них и отправляет письма.

Пример правила Notifications:

```json
{
  "name": "Order placed",
  "event_name": "orders.order.placed",
  "template_key": "orders.placed",
  "recipients": {
    "static": ["ops@example.com"],
    "event_paths": ["customer.email"]
  }
}
```

## Конфигурация

```yaml
orders:
  max_body_bytes: 32768
  currency: RUB
  delivery_amount: 0
  max_items: 200
  idempotency_ttl: 24h
  rate_limit:
    disable: false
    fail_closed: false
    checkout:
      per_minute: 10
      burst: 5
    quote:
      per_minute: 30
      burst: 10
    lookup:
      per_minute: 5
      burst: 5
```

`currency` должна совпадать с Cart и Catalog. `max_items` ограничивает размер
заказа и batch-запрос в Catalog (не больше 200).

## Ошибки

| Ситуация | Код | HTTP |
|---|---|---|
| Битый JSON, неверный `If-Match` | `invalid_request` | 400 |
| Нет аутентификации для клиентского списка | `unauthorized` | 401 |
| Нет permission, CSRF, чужой заказ | `forbidden` / `not_found` | 403 / 404 |
| Вариант недоступен, цена изменилась, недопустимый переход | `conflict` | 409 |
| Устаревший `If-Match` | `precondition_failed` | 412 |
| Пустая корзина, неверные поля | `validation_failed` | 422 |
| Превышен rate limit | `rate_limited` | 429 |
| Catalog недоступен | `unavailable` | 503 |

Новых кодов модуль не вводит.

## Тесты

- Domain: переходы статусов и оплаты, суммы, адрес, номер, валидация.
- Application с фейками: quote, checkout, цена/доступность, версия, retry
  номера, отмена, оплата, admin, владение заказом.
- HTTP: CSRF, Idempotency-Key, ETag/If-Match, permission, lookup, JSON.
- Integration: миграции, полный checkout Cart → Orders в одной транзакции,
  очистка корзины, идемпотентный replay, lookup.
- Contract: маршруты и OpenAPI демо.
