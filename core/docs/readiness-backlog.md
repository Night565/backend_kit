# Backend Kit — readiness backlog

**Дата:** 2026-12-12  
**Ветка:** `fix/readiness-backlog`  
**Статус:** P0/P1/P2 из этого backlog закрыты; release candidate  
**Область:** Core + модули Auth, Access, Media, Forms, Content, Catalog, Cart, Orders, SEO, Notifications.  
**Вне области:** Payments (следующий этап).

Документ фиксирует результаты независимого аудита и backlog доработок. Код и
конфигурация на момент аудита не изменялись. Проверки выполнялись на реальном
PostgreSQL и Redis из `docker compose`.

---

## 1. Что уже проверено

Успешно:

```text
go build ./...
go test -count=1 ./...                         (с TEST_DATABASE_URL)
go test -race -count=1 ./...                   (с TEST_DATABASE_URL)
gofmt -l .
go vet ./...
golangci-lint run                              (0 issues)
govulncheck ./...                              (0 вызываемых уязвимостей)
migrate status                                 (29 миграций applied)
```

Runtime smoke demo:

```text
GET /health/live                          200
GET /health/ready                         200
GET /openapi.yaml                         200
GET /robots.txt                           200
GET /api/v1/catalog/public/products       200
GET /api/v1/cart                          200
GET /api/v1/auth/csrf                     204
```

Вывод: код собирается, тесты и integration-тесты проходят, demo поднимается.
Проблемы ниже — не «оно не работает», а расхождения на production-границах и
несколько security/operations-дефектов.

---

## 2. P0 — исправить до production

### 2.1. CORS не разрешает `Idempotency-Key`

**Где:** `examples/company-site/internal/httpapi/router.go:69`.

В `AllowedHeaders` есть `X-CSRF-Token`, `If-Match`, `If-None-Match`, но нет
`Idempotency-Key`. Orders checkout (`POST /api/v1/orders`) требует
`Idempotency-Key`, поэтому cross-origin SPA не пройдёт preflight.

Проверено реальным запросом:

```text
Access-Control-Allow-Headers: Accept, Authorization, Content-Type,
X-Request-Id, X-CSRF-Token, If-Match, If-None-Match
```

`Idempotency-Key` отсутствует.

Дополнительно в `ExposedHeaders` нет `Retry-After` и `Idempotent-Replayed` —
фронтенд не сможет прочитать эти заголовки.

**Сделать:**

- добавить `Idempotency-Key` в `AllowedHeaders`;
- добавить `Retry-After`, `Idempotent-Replayed` (и при необходимости другие
  публичные заголовки) в `ExposedHeaders`;
- добавить тест preflight для Orders checkout;
- проверить, что preflight не кэшируется без `Vary: Origin` (см. 3.7).

**Критерий готовности:** браузерный preflight на `POST /api/v1/orders` с
`Idempotency-Key` и `X-CSRF-Token` проходит.

---

### 2.2. Reset-токен сохраняется в Notifications в открытом виде

**Где:**

- `examples/company-site/internal/bootstrap/password_reset.go`;
- `modules/notifications/internal/application/enqueue.go:93-94`;
- `modules/notifications/internal/adapters/httpapi/dto.go:201-202`.

`passwordResetNotifier` передаёт `token` и `reset_url` в `EnqueueRequest.Data`.
Notifications рендерит письмо сразу и сохраняет `BodyText`/`BodyHTML` в
`notifications_deliveries`. `GET /deliveries/{id}` возвращает эти тела.

Следствия:

- сырой reset-токен лежит в БД Notifications;
- его видит любой, у кого есть `notifications.delivery.read`;
- это противоречит ADR 0024 («сырой токен существует только в памяти Auth и в
  письме; в БД и логах его нет»).

Password reset по умолчанию выключен, поэтому дефолтный demo не затронут. Но
включать его в production до исправления нельзя.

**Сделать (выбрать одно решение):**

- не хранить тело reset-письма: отправлять его через отдельный sender без
  таблицы deliveries;
- хранить только ссылку/идентификатор, а тело собирать при отправке;
- шифровать чувствительные поля delivery;
- убрать `token` из `Data` и передавать в письмо непрозрачную ссылку;
- ограничить `delivery.read` и не отдавать body в admin API.

**Критерий готовности:** тест подтверждает, что после `password/forgot` ни в
одной таблице Notifications нет сырого reset-токена.

---

### 2.3. Глобальный rate limit не покрывает модули

**Где:** `examples/company-site/internal/httpapi/router.go:120-150`.

Модули монтируются через `router.Mount("/api/v1/...")` **до**
`router.Route("/api/v1", ...)`, где устанавливается общий limiter. Поэтому
лимит применяется только к `ping` и `demo/items`, а не к остальным модулям.

Проверено с `APP_RATE_LIMIT_RATE=1`, `APP_RATE_LIMIT_BURST=1`:

```text
GET /api/v1/ping                       200
GET /api/v1/ping                       429

GET /api/v1/catalog/public/products    200
GET /api/v1/catalog/public/products    200
```

Публичные Content, Catalog, SEO и выдача Media-файлов не имеют собственного
rate limit. Auth, Forms, Cart, Orders и Media upload имеют собственные лимиты,
но это не покрывает все публичные read-endpoint'ы.

**Сделать:**

- либо применить общий limiter на все `/api/v1/*`;
- либо добавить точечные лимиты на публичные read-endpoint'ы Content, Catalog,
  SEO и Media files;
- добавить тест: при `rate=1` второй запрос к публичному модульному endpoint
  получает `429`.

**Критерий готовности:** ни один публичный endpoint не остаётся без
rate limit/edge-лимита.

---

### 2.4. Redis limiter не передаётся в модули

**Где:** `examples/company-site/internal/bootstrap/bootstrap.go:187` и
`NewAuthModule` / `NewFormsModule` / `NewCartModule` / `NewOrdersModule` /
`NewMediaModule`.

`bootstrap` создаёт общий `limiter`, но передаёт его только в `NewRouter`.
Модули создают собственные in-memory limiter. В multi-instance деплое:

- login/register/checkout/forms limits умножаются на число инстансов;
- `APP_RATE_LIMIT_REDIS_ADDR` фактически влияет только на `ping`/`items`;
- README создаёт впечатление, что Redis покрывает security-лимиты.

**Сделать:**

- передавать один `httpx.RateLimiter` в `RateLimit.Limiter` каждого модуля;
- либо явно задокументировать, что demo использует per-module memory limiter;
- добавить integration-тест с miniredis: два инстанса/два limiter-клиента
  делят состояние.

**Критерий готовности:** при включённом Redis security-лимиты Auth/Forms/Cart/
Orders/Media используют общий backend.

---

## 3. P1 — высокий приоритет

### 3.1. `migrate` отменяет ожидание advisory lock через 1 минуту

**Где:** `examples/company-site/cmd/migrate/main.go:90`,
`core/migrations/runner.go`.

Runner настроен ждать lock до 5 минут, но CLI создаёт
`context.WithTimeout(..., time.Minute)`. Второй deploy-job при долгой миграции
упадёт через минуту, а не через 5.

**Сделать:**

- вынести timeout в флаг/конфиг;
- сделать его больше `LockTimeout + UnlockTimeout`;
- добавить тест/документацию для параллельного deploy.

**Критерий готовности:** ожидание lock соответствует ADR 0012.

---

### 3.2. После миграций роль `user` не имеет permissions

**Где:** `modules/access/migrations/02001_access_roles.sql`,
`modules/access/migrations/02002_access_role_permissions.sql`.

Роль `user` создаётся, но набор permissions пуст. Это корректный
deny-by-default, но на свежей установке зарегистрированный пользователь не
сможет выполнить ни одного admin-действия, пока администратор вручную не
выполнит `PUT /api/v1/access/permissions`.

В README нет шага bootstrap permissions.

**Сделать:**

- добавить CLI/seed или документированный checklist начальных permissions;
- перечислить permission-константы всех модулей;
- добавить smoke-сценарий: admin login → назначить права → user получает доступ.

**Критерий готовности:** новая установка имеет понятный и воспроизводимый
bootstrap прав.

---

### 3.3. Health-check не изолирует панику; readiness публичен

**Где:** `core/httpx/health.go`, `examples/company-site/internal/httpapi/router.go:87,98`.

- `check.Check(ctx)` вызывается в goroutine без `recover`; паника в проверке
  завершает процесс.
- `Check` с `nil` функцией не валидируется.
- `wg.Wait()` ждёт бесконечно; timeout — только контекст, проверка должна его
  уважать.
- `/health/ready` публично дёргает БД на каждый запрос.
- `/metrics` публичен, без auth и rate limit.

**Сделать:**

- recover вокруг каждой проверки;
- валидировать `Check != nil`;
- ограничить общее время readiness;
- вынести `/metrics` на admin-listener или закрыть auth/allowlist;
- ограничить/кэшировать readiness;
- добавить тесты на panic в check и на защиту metrics.

---

### 3.4. Core Idempotency: остаточные риски

**Где:** `core/httpx/idempotency.go`,
`core/httpx/idempotencypg/store.go`.

Что осталось:

1. `replay` копирует `Set-Cookie`; в Orders ключ scoped, но для будущих
   Payments/cookie-endpoint'ов это опасно.
2. `readRequestBody` возвращает `400 invalid_request` при внешнем
   `MaxBytesReader`, а не `413 payload_too_large`.
3. `Complete` в PG делает CAS по `key + fingerprint + in_progress`, но не по
   attempt/lease id. Если TTL истечёт, пока handler выполняется, старая попытка
   может завершить запись новой попытки с тем же fingerprint.
4. `Abort`/`Complete` используют `context.WithoutCancel` без timeout; при
   недоступной БД cleanup может зависнуть.
5. Ошибка `Abort` игнорируется (`_ =`).
6. `429`/`408`/`425` кэшируются на весь TTL; транзиентные статусы нужно не
   кэшировать или давать им короткий TTL.

**Сделать:**

- исключить `Set-Cookie` и другие security-заголовки из replay;
- распознавать `*http.MaxBytesError` → `413`;
- добавить attempt id/lease и CAS по нему;
- ограничить cleanup/complete отдельным timeout;
- логировать/метрить ошибки Abort;
- не кэшировать транзиентные статусы;
- тесты: TTL истёк во время handler, DB недоступна, ответ с Set-Cookie.

---

### 3.5. Orders: ключ идемпотентности зависит от CSRF/If-Match

**Где:** `modules/orders/internal/adapters/httpapi/handler.go:88-101`.

`KeyFunc` включает `X-CSRF-Token` и `If-Match` в вычисляемый ключ. Это
уменьшает предсказуемость повторной попытки: при обновлении CSRF-токена или
повторном quote с новым `If-Match` тот же клиентский `Idempotency-Key` создаст
новую запись и checkout может выполниться повторно.

**Сделать:**

- ключ = `Idempotency-Key` + identity (user/guest);
- fingerprint = method/path/query/body + identity + cart version;
- CSRF и If-Match проверять отдельно, не смешивать с ключом;
- добавить тест: повтор с тем же ключом и новым CSRF получает replay/409, а не
  новое выполнение.

---

### 3.6. Редакция логов не защищает значения ошибок и panic

**Где:** `core/logger/redact.go`,
`core/httpx/response.go:56-61`,
`core/httpx/middleware.go:55-61`.

Редакция работает по имени ключа. `slog.Any("error", err)`, `"cause"`,
`"panic"` не считаются чувствительными:

- 5xx логирует raw `err` и `cause`;
- `pgx.PgError.Detail` может содержать email/значения constraint;
- panic value пишется как есть; тест `middleware_test.go` паникует строкой
  `secret=abc`, и она попадает в лог;
- `email`, `ip`, `user_agent` не входят в sensitive keys, хотя стандарты
  говорят об отсутствии PII в логах.

**Сделать:**

- не логировать raw cause без санитизации;
- добавить политику для `error`/`cause`/`panic`;
- маппить ошибки БД в безопасные доменные ошибки;
- не писать PII в access/audit/логи;
- тест на редактирование panic/error значений.

---

### 3.7. CORS: `Vary` для запрещённого Origin

**Где:** `core/httpx/cors.go:68-103`.

`Vary: Origin` добавляется только для разрешённого origin. Для запрещённого
ответ уходит без `Vary`; shared cache может сохранить ответ без CORS-заголовков
и отдать его разрешённому origin.

**Сделать:** выставлять `Vary: Origin` при любом наличии `Origin`.

---

### 3.8. Notifications в demo не подписан на Orders-события

**Где:** `examples/company-site/internal/bootstrap/notifications.go:33`.

Подписка только на `forms.submission.created`. События
`orders.order.placed`, `orders.order.status_changed`,
`orders.order.payment_changed` не подключаются, хотя документация говорит, что
Notifications их использует.

**Сделать:** добавить Orders-события в `Events` при включённых Notifications;
добавить тест подписки.

---

## 4. P2 — средний приоритет

### 4.1. Email допускает управляющие символы

**Где:** `modules/auth/internal/domain/values/email.go`.

Проверяются только пробел, `\t`, `\r`, `\n`. NUL и другие control chars
проходят валидацию, а PostgreSQL `text` не принимает NUL → внутренняя ошибка
вместо `422 validation_failed`.

**Сделать:** отклонять все C0/C1 control chars; добавить fuzz/табличный тест.

### 4.2. HTTP-контракт: мелкие расхождения

- `MethodNotAllowed` не выставляет `Allow` (`core/httpx/response.go`).
- `parseETagValues` делит по запятым, хотя `validETag` разрешает запятую внутри
  opaque-tag (`core/httpx/etag.go`).
- `DecodeJSON` проверяет Content-Type префиксом и принимает `application/jsonx`.
- `WriteJSON`/`WritePage` отправляют статус до кодирования; ошибка кодирования
  даёт успешный статус с обрезанным телом.
- `Retry-After` обещан для `503`, но `Unavailable`/`RequestTimeout` его не
  выставляют.
- `contract_test` проверяет только «маршрут есть в спеке», но не «все пути спеки
  реализованы» и не валидирует структуру ответов.

**Сделать:** исправить/добавить тесты; расширить contract-test в обе стороны.

### 4.3. Config/DB validation

- `database.Config.Validate` пропускает `MinConns > default MaxConns` при
  `MaxConns=0`.
- `applyEnv` не поддерживает срезы/сложные структуры, но молча игнорирует их.
- `config.Load` читает только первый YAML-документ.
- `config.Secret.UnmarshalYAML` разрешает секрет в YAML, хотя ADR говорит
  «только env».
- Диапазоны версий миграций декларируются, но `migrations.Merge` проверяет
  только дубликаты, не диапазоны.

**Сделать:** валидировать, документировать или явно отклонять.

### 4.4. Дублирование и мёртвый код

- Три ResponseWriter-обёртки (`trackingWriter`, `responseRecorder`,
  `captureWriter`) с разной семантикой Flush/WriteHeader.
- `clientIP` и `peerIP` дублируют парсинг RemoteAddr.
- `idempotencypg.Schema` дублирует миграцию `00002_create_idempotency.sql`.
- `events.NewBus` больше не мёртвый (используется), но composition root стоит
  проверить на неиспользуемые зависимости.

**Сделать:** один wrapper с корректными `Flush`/`Hijack`/`Unwrap`; один источник
DDL.

### 4.5. Внутренние секреты в Auth

`AuthResult`/`domain.User` содержат `PasswordHash`, `Session.TokenHash`,
`RawToken`. Пока HTTP-handler их не сериализует, но нужна явная DTO-граница и
тест, что ответы не содержат hash/token.

### 4.6. Session hygiene

- `ListSessions` фильтрует inactive-сессии, но не удаляет их; документация
  говорит «удаляется при чтении».
- Нет ограничения числа сессий; cleanup есть, но login создаёт новую сессию
  каждый раз.
- `Auditor` по умолчанию no-op и `Record` не возвращает ошибку; production
  должен обязательно подключать реальный аудит.

---

## 5. Production-конфигурация demo

Перед использованием demo как основы production проверить:

- `app.trusted_proxies` — задать реальные prefix'ы reverse proxy;
- `auth.cookie.secure` — `true`;
- `auth.registration` — `closed`, если публичная регистрация не нужна;
- `cors.allowed_origins` — точный фронтенд-origin;
- `cors.allow_credentials` — осознанно;
- `seo.site_url` — публичный URL фронтенда;
- `media.storage_dir` — persistent volume; local disk не подходит для
  multi-instance;
- `notifications.enabled` + SMTP + шаблон `auth.password_reset`, если нужен
  password reset;
- `rate_limit.redis_addr` — для multi-instance, но см. 2.4;
- `/metrics` — закрыть на edge/admin-listener;
- `/health/ready` — internal-only или ограничить;
- `password_reset.enabled` — не включать до исправления 2.2.

---

## 6. Осознанно не входит в v1 (не считать дефектами)

Это зафиксировано в документации/ADR, но важно для ожиданий:

- **Payments** — провайдера оплаты нет; Orders умеет менять `payment_status`
  вручную/через `UpdatePayment` для будущего модуля.
- **Auth** — нет email verification, OAuth, управления статусом пользователя
  через HTTP, ограничения числа сессий.
- **Access** — фиксированные роли, нет произвольного RBAC.
- **Media** — только local disk, нет S3/signed URL, SVG/GIF/HEIC/AVIF,
  дедупликации.
- **Forms** — нет загрузки файлов, CAPTCHA, idempotency публичной отправки.
- **Content** — нет HTML/Markdown, авто-редиректов при смене slug.
- **Catalog** — нет склада/резервов, мультивалютности, скидок, отзывов,
  импорта/экспорта, проверки Media-ассетов.
- **Cart** — нет резервов, скидок, налогов, доставки.
- **Orders** — нет налогов, скидок, зон доставки, складских резервов,
  платёжного провайдера.
- **SEO** — нет мета-тегов/JSON-LD для произвольных путей, regex-редиректов,
  hreflang, истории hit-счётчиков.
- **Notifications** — нет SMS/webhook/Telegram/push, вложений, DKIM/SPF/DMARC,
  exactly-once, внешнего broker/outbox.

---

## 7. Тесты, которые стоит добавить

1. CORS preflight для Orders с `Idempotency-Key`.
2. Rate limit: второй запрос к каждому публичному модульному endpoint → `429`.
3. Shared Redis limiter: два инстанса/два клиента делят bucket.
4. Password reset: сырой токен отсутствует в БД Notifications и в delivery API.
5. `migrate` lock: параллельный deploy ждёт дольше 1 минуты.
6. Health: panic в check не роняет процесс; nil check даёт ошибку, не panic.
7. Metrics: `/metrics` закрыт или доступен только с разрешённого адреса.
8. Idempotency: TTL истёк во время handler; `Set-Cookie` не replay; `413`.
9. Orders: повтор с тем же ключом и новым CSRF/If-Match не создаёт второй заказ.
10. Logger: panic/error с секретом не попадает в лог.
11. Contract: все пути OpenAPI реализованы и ответы соответствуют схемам.
12. Fresh install: миграции → admin → permissions → user access smoke.

---

## 8. Рекомендуемый порядок работ

1. **CORS + idempotency header** — иначе ecommerce SPA не работает.
2. **Password reset token storage** — security.
3. **Rate limit coverage + shared Redis limiter** — availability/security.
4. **Migration timeout** — deploy reliability.
5. **Access bootstrap permissions** — первая установка.
6. **Health/metrics** — production hardening.
7. **Core idempotency hardening** — перед Payments.
8. **Logging/PII, HTTP edge cases, config validation** — плановое качество.
9. **Тесты и CI** — закрепить поведение.
10. **Payments** — отдельный этап после стабилизации Orders.

---

## 9. Definition of Done для «готово к production»

- [x] CORS preflight для всех публичных заголовков проходит.
- [x] Нет публичных endpoint'ов без rate limit/edge-лимита.
- [x] Redis limiter реально общий для security-модулей.
- [x] Reset-токены не хранятся в Notifications/логах.
- [x] `migrate` уважает `LockTimeout`.
- [x] Есть bootstrap permissions для `user`.
- [x] `/metrics` и `/health/ready` защищены.
- [x] Health-check не падает от паники.
- [x] Idempotency не replay'ит `Set-Cookie`; `413` корректен; cleanup ограничен.
- [x] Логи не содержат секретов/PII.
- [x] `make check`, `make test-integration`, `make race`, `make vuln` зелёные.
- [x] Fresh install + smoke сценарий (auth → access → content/catalog → cart →
      orders) проходит на чистой БД.
