# ADR 0011: Общий rate limiting на Redis

**Статус:** принято
**Дата:** 2026-12-10

## Контекст

`httpx.RateLimit` хранит token bucket в памяти процесса. При нескольких
инстансах эффективный лимит умножается на их количество, а перебор пароля можно
распределить по репликам. Нужен общий счётчик для security-лимитов (login,
password reset, публичные формы).

PostgreSQL для этого отклонён: высокочастотные `UPSERT` дают write amplification,
блокировки на горячих ключах, рост таблицы и превращают БД в узкое место под
атакой. Redis хранит эфемерные ключи с TTL и выполняет token bucket атомарно.

## Решение

- В `core/httpx` введён интерфейс `RateLimiter`:
  `Allow(ctx, key) (allowed bool, retryAfter time.Duration, err error)`.
- `httpx.RateLimitWith(limiter, cfg)` — middleware поверх любого limiter;
  `cfg.KeyFunc` определяет ключ (по умолчанию client IP), `cfg.FailOpen`
  задаёт поведение при ошибке хранилища.
- `httpx.NewMemoryRateLimiter` и `httpx.RateLimit` остаются дефолтом для одного
  процесса и для load shedding.
- `core/httpx/ratelimitredis` реализует `RateLimiter` через Redis:
  - атомарный token bucket на Lua: `HMGET tokens/ts` → расчёт → `HSET` →
    `PEXPIRE`;
  - один ключ на вызов, поэтому скрипт совместим с Redis Cluster;
  - TTL автоматически очищает неактивные ключи; фоновая очистка не нужна;
  - ключи длиннее 128 байт хешируются SHA-256, чтобы не раздувать Redis;
  - время передаётся из приложения (`Now`), поэтому нужна синхронизация часов
    (NTP); это осознанный компромисс ради тестируемости;
  - префикс ключей задаётся конфигом, чтобы разные приложения/лимиты не
    пересекались.
- Ошибка Redis не маскируется: middleware логирует её и либо пропускает запрос
  (`FailOpen: true`), либо отдаёт `503 unavailable` (`FailOpen: false`).
  Для login/password reset выбирается fail-closed, для общего API — fail-open.
- Redis подключается только там, где нужен общий лимит. Core не создаёт
  соединение сам: клиент передаёт composition root.
- В демо лимитер опционален: без `rate_limit.redis_addr` используется
  in-memory, с адресом — Redis. Лимит применяется только к `/api/v1`, health и
  metrics не ограничиваются.

```go
client := redis.NewClient(&redis.Options{Addr: cfg.RateLimit.RedisAddr})
limiter, err := ratelimitredis.New(ratelimitredis.Config{
    Client: client,
    Rate:   cfg.RateLimit.Rate,
    Burst:  cfg.RateLimit.Burst,
    Prefix: cfg.RateLimit.Prefix,
})
if err != nil {
    return err
}

middleware, err := httpx.RateLimitWith(limiter, httpx.RateLimitMiddlewareConfig{
    FailOpen: false,
})
router.With(middleware).Post("/api/v1/auth/login", loginHandler)
```

## Отклонённые альтернативы

- **PostgreSQL.** Дорогие записи на каждый запрос, конкуренция за строки,
  очистка и деградация под атакой.
- **Только edge-лимиты (Nginx/Cloudflare).** Нужны, но не знают бизнес-ключей
  (email, user_id) и не покрывают логику приложения.
- **Sticky sessions.** Неравномерно и ломается при рестартах и масштабировании.
- **Отдельный сервис лимитов.** Избыточен для студийных проектов.

## Последствия

- Redis становится опциональной инфраструктурой для конкретного сценария, а не
  обязательной зависимостью каждого сайта.
- При недоступности Redis нужно осознанно выбрать fail-open или fail-closed;
  middleware не прячет ошибку.
- Точность лимита зависит от синхронизации часов между инстансами; при сильном
  расхождении bucket может пополняться неравномерно.
- Ключи эфемерны: persistence/AOF для rate limit не требуется, достаточно
  `maxmemory-policy` и мониторинга.
- Для распределённого лимита на несколько ключей (per-IP и per-account) нужен
  отдельный вызов на каждый ключ; middleware пока поддерживает один ключ.
