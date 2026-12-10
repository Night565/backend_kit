# ADR 0014: Метрики БД и защита от зависших запросов

**Статус:** принято
**Дата:** 2026-12-10

## Контекст

Метрики HTTP уже есть, но при деградации сайта нужно понимать, упирается ли он в
пул PostgreSQL и сколько запросов ждут соединение. Кроме того, один забытый
`SELECT` без `LIMIT` может занять соединение на минуты и обрушить latency.
Метрики лимитера и идемпотентности тоже нужны для эксплуатации: без них не
видно, что клиентов режет rate limit или что ключи идемпотентности конфликтуют.

## Решение

### statement_timeout

- `database.Config.StatementTimeout` применяется ко всем соединениям пула через
  `RuntimeParams["statement_timeout"]`.
- Ноль означает «не задавать»: остаётся серверное значение или значение из DSN.
- Явная настройка в `database.Config` перекрывает `statement_timeout` в DSN.
- Миграции используют отдельный `database/sql` handle и этот параметр не
  наследуют, поэтому долгие миграции не ломаются.
- Для аналитических запросов нужен отдельный пул/соединение с другим таймаутом,
  а не отключение защиты для всего приложения.

### Метрики пула

- `core/database/pgxmetrics` — Prometheus collector поверх `pgxpool.Stat()`.
- Метрики: `kit_db_pool_acquired_conns`, `idle_conns`, `max_conns`,
  `total_conns`, `acquire_total`, `acquire_duration_seconds_total`,
  `empty_acquire_total`, `canceled_acquire_total`, `new_conns_total`,
  `max_lifetime_destroy_total`, `max_idle_destroy_total`.
- Collector не создаёт свой registry и не использует глобальный: приложение
  регистрирует его в своём registry (в демо — в registry `prommetrics`).
- Метрики не содержат DSN, имён таблиц и других чувствительных данных.

### Метрики лимитера и идемпотентности

- `httpx.RateLimitMiddlewareConfig.Observe` получает `RateLimitEvent` с
  `Outcome`: `allowed`, `denied`, `error`. Ключ передаётся, но не используется
  как label.
- `httpx.IdempotencyConfig.Observe` получает `IdempotencyEvent` с `Outcome`:
  `skipped`, `missing_key`, `invalid_key`, `request_error`, `store_error`,
  `conflict`, `in_progress`, `replayed`, `server_error`, `oversized`, `stored`.
- `prommetrics` реализует методы `ObserveRateLimit` и `ObserveIdempotency` и
  публикует `kit_rate_limit_decisions_total{outcome}` и
  `kit_idempotency_requests_total{outcome}`.
- В метрики не попадают ключи, тела запросов и email: только ограниченный набор
  outcome-значений.

### Демо

- Пул создаётся со `statement_timeout: 5s`.
- `pgxmetrics` регистрируется в registry `prommetrics`.
- Rate limit middleware передаёт `ObserveRateLimit` в `prommetrics`, поэтому
  решения лимитера видны в `/metrics`.
- Идемпотентность в демо пока не подключена к маршруту; при подключении
  достаточно передать `ObserveIdempotency` тем же способом.

## Последствия

- Зависшие запросы завершаются ошибкой `statement_timeout` вместо удержания
  соединения; приложение должно возвращать 500/503 и логировать cause.
- Метрики пула показывают насыщение и ожидание соединений, но не заменяют
  pg_stat_statements и логи медленных запросов.
- Коллектор опрашивает `Stat()` при scrape, дополнительных goroutine нет.
- Значения outcome ограничены кодом; добавление нового outcome требует
  обновления документации и дашбордов.
- Слишком маленький `statement_timeout` может ломать легитимные тяжёлые
  операции; значение подбирается под конкретный сайт.
