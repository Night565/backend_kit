# ADR 0009: Усиление Core до production-уровня

**Статус:** принято
**Дата:** 2026-12-10

## Контекст

Core MVP покрывал базовые требования: конфиг, БД, логи, HTTP, ошибки, события,
миграции. Для эксплуатации в проектах с реальной нагрузкой нужны явные лимиты,
защита от злоупотреблений, наблюдаемость и предсказуемые контракты повторных
запросов. При этом проект остаётся внутренней библиотекой, а не платформой:
микросервисы, брокеры и распределённый CQRS не добавляются.

## Решение

### Надёжность

- `httpx.Timeout` устанавливает deadline на контекст запроса. Если handler
  завершился после deadline и ещё не начал ответ, клиент получает `504
  request_timeout`. Таймаут кооперативный: handler обязан уважать `ctx`.
- `httpx.MaxBodyBytes` ограничивает тело запроса на уровне роутера;
  `httpx.DecodeJSON` возвращает `413 payload_too_large`.
- `ServerConfig.MaxHeaderBytes` ограничивает заголовки, по умолчанию 64 KiB.
- `httpx.RateLimit` — token bucket на ключ (по умолчанию client IP), с
  `429 rate_limited`, заголовком `Retry-After`, ленивой очисткой и лимитом
  количества ключей. Состояние локальное для процесса.
- `httpx.Idempotency` защищает POST/PATCH/DELETE от повторного выполнения:
  ключ `Idempotency-Key`, fingerprint метода/пути/query/тела, replay
  сохранённого ответа, `409` при переиспользовании ключа с другим телом или
  параллельном запросе, `5xx` не кешируется. Ответы буферизуются, поэтому
  middleware предназначен для JSON API, а не для streaming.
- `httpx.MemoryIdempotencyStore` — реализация для одного процесса и тестов.
  Для нескольких инстансов нужен общий store (PostgreSQL/Redis) через интерфейс
  `IdempotencyStore`.

### Безопасность

- `httpx.RealIP` принимает `X-Forwarded-For` только от доверенных прокси
  (`netip.Prefix`), иначе использует `RemoteAddr`. Это исключает подмену IP и
  обход rate limit.
- `httpx.CSRF` реализует double-submit cookie: токен в cookie, сравнение с
  заголовком для unsafe-методов, constant-time сравнение, `403` при отсутствии
  или несовпадении. Безопасные методы получают cookie автоматически.
- `SecurityHeaders` конфигурируется: HSTS только при явном включении, CSP
  опционально, значения по умолчанию сохраняются.
- `415 unsupported_media_type` для неверного `Content-Type`, `413` для
  превышения тела.

### Наблюдаемость

- `httpx.MetricsMiddleware` вызывает `Metrics.ObserveRequest` с method, route,
  status, duration, request ID и client IP. Route берётся из `RouteFunc` (chi)
  или `http.Request.Pattern`; при отсутствии — `unmatched`, чтобы не плодить
  кардинальность.
- `core/httpx/prommetrics` реализует `Metrics` на
  `prometheus/client_golang` с отдельным реестром: счётчик запросов, гистограмма
  длительности, gauge in-flight, handler `/metrics`.
- Access log уже содержит method, path, status, duration, client IP и request ID.
  Tracing/OpenTelemetry не входит в этот этап.

### API-контракты

- `httpx.ParsePage` и `httpx.WritePage` задают единый формат пагинации:
  `{"data": ..., "pagination": {"limit": 20, "next_cursor": null|"..."}}`.
  `limit` ограничен сверху, неверные значения дают `422 validation_failed`.
- Новые коды ошибок: `payload_too_large` (413), `unsupported_media_type` (415),
  `request_timeout` (504).

### Порядок middleware

```text
RequestID -> RealIP -> Metrics -> AccessLog -> Recover -> Timeout
          -> MaxBodyBytes -> SecurityHeaders -> CORS -> router -> handler
```

`Recover` находится внутри `AccessLog`, чтобы паника попадала в лог как 500.
`Metrics` снаружи, чтобы видеть финальный статус. `RealIP` должен быть до
rate limit, idempotency и access log.

## Отклонённые альтернативы

- **`http.TimeoutHandler`.** Буферизует весь ответ в stdlib и отдаёт plain text;
  не подходит для единого JSON-контракта и потоковых ответов.
- **Rate limit в Redis.** Нет подтверждённого сценария с несколькими
  инстансами; интерфейс позволит добавить адаптер позже.
- **JWT/stateless idempotency.** Не решает повторного выполнения и конфликтов.
- **OpenTelemetry сейчас.** Даёт ценность при наличии collector и SLO; добавим
  отдельным этапом, не блокируя текущие метрики.
- **CSP по умолчанию.** Может сломать сайты со статикой; включается явно.

## Последствия

- Rate limit и idempotency в памяти действуют в пределах процесса; при
  горизонтальном масштабировании нужен общий store и/или sticky-маршрутизация.
- Idempotency не поддерживает streaming и очень большие ответы: при превышении
  лимита ответ отдаётся, но не кешируется.
- Таймаут не прерывает handler принудительно; зависший код всё равно занимает
  соединение до `WriteTimeout` сервера.
- Prometheus добавляет зависимости; версия выбрана совместимой с Go 1.24.
- Для cookie-auth приложение обязано включить CSRF и настроить `SameSite`,
  `Secure`, доверенные прокси и точный список CORS origins.
