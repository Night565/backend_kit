# ADR 0013: Опциональный OpenTelemetry tracing

**Статус:** принято
**Дата:** 2026-12-10

## Контекст

Метрики и структурные логи уже есть, но при инциденте нужно видеть путь запроса
через HTTP и БД. OpenTelemetry — стандарт, но SDK и экспортёр не должны быть
обязательной инфраструктурой каждого студийного сайта. ТЗ требует не добавлять
инфраструктуру без конкретного сценария.

## Решение

- Core использует только **OpenTelemetry API** (`go.opentelemetry.io/otel`,
  `trace`, `propagation`). SDK, экспортёры и collector в библиотеку не входят.
- `httpx.Tracing(TracingConfig)` — middleware с явной передачей зависимостей:
  - `Provider trace.TracerProvider` — если `nil`, middleware возвращает handler
    без обёртки, то есть tracing полностью выключен и не создаёт аллокаций;
  - `Propagator` — по умолчанию W3C `TraceContext`;
  - `RouteFunc` — низкокардинальное имя маршрута (в chi передаётся из приложения);
  - `Skip` — исключить health/metrics или другие шумные пути.
- Span создаётся с `SpanKindServer`, имя `METHOD route` выставляется после
  маршрутизации. Атрибуты: `http.request.method`, `url.path`, `http.route`,
  `http.response.status_code`, `request.id`. Для 5xx статус span — `Error`.
- `traceparent` извлекается из входящих заголовков. Исходящий propagation — задача
  инструментированного HTTP-клиента приложения.
- Если span валиден, в контекст кладётся logger с `trace_id` и `span_id`, поэтому
  access log и логи handlers автоматически коррелируют с трейсом.
- Порядок middleware: `RequestID -> RealIP -> Tracing -> Metrics -> AccessLog ->
  Recover -> Timeout -> ...`. Tracing должен быть до AccessLog, иначе access log
  не увидит trace ID.
- Приложение само решает, включать ли tracing, и само настраивает SDK:

```go
provider := sdktrace.NewTracerProvider(
    sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.1))),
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

- Отключение — просто не передавать provider (или не добавлять middleware).
- Глобальный `otel.SetTracerProvider` не используется: зависимости явные, тесты
  изолированы.

## Отклонённые альтернативы

- **Собственный интерфейс `Tracer`.** Дублирует OTel API, теряет совместимость с
  готовыми инструментами и требует поддержки своей семантики.
- **SDK и OTLP-экспортёр в Core.** Навязывает collector, сетевые вызовы и
  фоновые goroutine каждому приложению.
- **Глобальный tracer provider.** Скрытая зависимость, сложно тестировать и
  комбинировать несколько приложений в одном процессе.
- **Автоматическое включение по env.** Библиотека не должна читать глобальный
  конфиг; решение принимает composition root.

## Последствия

- По умолчанию tracing отсутствует: нулевые накладные расходы и никаких сетевых
  вызовов.
- При включении приложение отвечает за sampling, экспортёр, flush при shutdown и
  стоимость хранения трейсов.
- Имена span'ов и атрибут `http.route` зависят от `RouteFunc`; без него
  используется `http.Request.Pattern`, иначе `unmatched`, чтобы не плодить
  кардинальность.
- `trace_id`/`span_id` появляются в логах только при валидном span.
- SDK добавляется в `go.mod` клиента, а не библиотеки; в Core SDK присутствует
  только как тестовая зависимость.
