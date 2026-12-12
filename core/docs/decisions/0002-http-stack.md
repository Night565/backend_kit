# ADR 0002: HTTP-стек

**Статус:** принято  
**Дата:** 2026-12-10

## Контекст

Нужен предсказуемый HTTP-слой без привязки бизнес-логики к фреймворку.
Модули должны легко встраиваться в клиентские приложения.

## Решение

- Сервер — стандартный `net/http` с таймаутами и graceful shutdown.
- Маршрутизация — `chi/v5`, только на транспортном уровне.
- Модули возвращают `http.Handler`; клиент монтирует их через `router.Mount`.
- Общие middleware подключаются в приложении:
  `RequestID → Recover → AccessLog → SecurityHeaders → CORS`.
- Успешные ответы — `{"data": ...}`; ошибки — `{"error": {code, message,
  request_id, details}}`.
- Неизвестные маршруты и методы отдают тот же JSON-контракт.
- Health endpoints: `/health/live` (без зависимостей) и `/health/ready`
  (проверки с таймаутами), 200/503. Приложение должно закрыть `/health/ready`
  bearer-токеном или сетевой allowlist; приложение решает это через
  `httpx.HealthConfig.ReadyAuth`/`DisableReady`.
- CORS задаётся точным списком origins; wildcard с credentials запрещён.
- Прокси-заголовки (`X-Forwarded-For`) не доверяются по умолчанию.

## Последствия

- Модули не знают про chi и не требуют `chi.Router` в публичном API.
- Rate limiting и CSRF добавляются отдельными middleware в конкретных модулях или
  приложении, а не прячутся в core.
- Метрики и tracing можно добавить как обычные middleware позже.
