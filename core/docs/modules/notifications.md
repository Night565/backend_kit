# Notifications

Модуль email-уведомлений: принимает событие или прямой запрос, рендерит шаблон,
ставит письмо в PostgreSQL-очередь и отправляет через SMTP с повторами.

Модуль монтируется как `/api/v1/notifications`:

```go
notificationsModule, err := notifications.New(notifications.Config{
    DB:     pool,
    Logger: log,
    Access: accessModule,
    Bus:    bus,
    Events: []string{forms.EventSubmissionCreated},
    From:   "no-reply@example.com",
    SMTP: notifications.SMTPConfig{
        Host:     "smtp.example.com",
        Port:     587,
        TLS:      notifications.TLSStartTLS,
        Username: "mailer",
        Password: password,
    },
})
router.Mount("/api/v1/notifications", notificationsModule.Handler())
```

Worker запускается отдельно:

```go
if err := notificationsModule.Start(ctx); err != nil {
    return err
}
defer notificationsModule.Close()
```

## Публичный API

```go
type Config struct {
    DB     *pgxpool.Pool
    Logger *slog.Logger
    Clock  clock.Clock
    Access Authorizer

    Bus    *events.Bus
    Events []string

    Sender   Sender
    From     string
    FromName string
    SMTP     SMTPConfig
    Worker   WorkerConfig
    CSRF     CSRFConfig
    Auditor  Auditor

    MaxBodyBytes     int64
    MaxTemplateBytes int
    MaxMessageBytes  int
    MaxDataBytes     int
    MaxRecipients    int
    MaxAttempts      int
    Retention        time.Duration
}

func New(cfg Config) (*Module, error)
func (m *Module) Handler() http.Handler
func (m *Module) Start(ctx context.Context) error
func (m *Module) Close() error
func (m *Module) Enqueue(ctx context.Context, req EnqueueRequest) ([]uuid.UUID, error)
func (m *Module) HandleEvent(ctx context.Context, event events.Event) error
func (m *Module) ProcessOnce(ctx context.Context) (ProcessResult, error)
func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error)
func Migrations() fs.FS

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error)
```

`Sender` — публичный порт для тестов и другого транспорта:

```go
type Sender interface {
    Send(ctx context.Context, message Message) error
}

type Message struct {
    From      Address
    To        Address
    ReplyTo   *Address
    Subject   string
    Text      string
    HTML      string
    Date      time.Time
    MessageID string
}
```

Если `Sender` не передан, модуль создаёт SMTP-адаптер. `Enqueue` только
сохраняет письмо в очередь; SMTP-вызов выполняет worker.

## События

Модуль подписывается на события из `Config.Events`. Для Forms:

```go
Events: []string{forms.EventSubmissionCreated}
```

Обработчик получает JSON-представление события и применяет все включённые
правила с тем же `event_name`. События должны иметь стабильные JSON-теги:
Forms публикует `submission_id`, `form_id`, `form_slug`, `form_title`, `data`,
`created_at`.

Если событие не должно обрабатываться автоматически, приложение может вызвать
`HandleEvent` из собственного подписчика.

## Шаблоны

Данные шаблона — JSON-объект события плюс служебный ключ `_notification`:

```text
{{ .form_title }}
{{ .data.email }}
{{ ._notification.event_name }}
{{ ._notification.recipient.email }}
```

Для ключей с дефисом используется `index`:

```text
{{ index .data "first-name" }}
```

Тема и тела писем используют `text/template`; HTML — `html/template` с
автоматическим экранированием данных. Синтаксис проверяется при создании и
обновлении шаблона. Тема после рендера приводится к одной строке.

Ограничения:

- ключ — `^[a-z][a-z0-9_.-]{0,63}$`, неизменяемый;
- имя — до 200 символов;
- тема — до 998 байт;
- text body обязателен, до 128 KiB;
- HTML body опционален, до 128 KiB.

## Правила

```json
{
  "name": "Contact admin",
  "event_name": "forms.submission.created",
  "template_key": "forms.contact",
  "enabled": true,
  "recipients": {
    "static": ["ops@example.com"],
    "event_paths": ["data.email"]
  },
  "reply_to_path": "data.email"
}
```

- `static` — адреса, которые получают письмо всегда;
- `event_paths` — пути в JSON события; значение может быть строкой или массивом
  строк;
- невалидные динамические адреса пропускаются с warning;
- если после разбора не осталось получателей, правило завершается ошибкой;
- `reply_to_path` необязателен;
- максимум 50 получателей на правило.

## HTTP API

Все маршруты требуют сессию и соответствующее право. Небезопасные методы
проходят CSRF; ответы отдаются с `Cache-Control: no-store`.

| Метод | Путь | Право |
|---|---|---|
| `GET` | `/templates` | `notifications.template.read` |
| `POST` | `/templates` | `notifications.template.manage` |
| `GET` | `/templates/{templateID}` | `notifications.template.read` |
| `PUT` | `/templates/{templateID}` | `notifications.template.manage` |
| `DELETE` | `/templates/{templateID}` | `notifications.template.manage` |
| `POST` | `/templates/{templateID}/preview` | `notifications.template.read` |
| `POST` | `/templates/{templateID}/test` | `notifications.delivery.manage` |
| `GET` | `/rules` | `notifications.rule.read` |
| `POST` | `/rules` | `notifications.rule.manage` |
| `GET` | `/rules/{ruleID}` | `notifications.rule.read` |
| `PUT` | `/rules/{ruleID}` | `notifications.rule.manage` |
| `DELETE` | `/rules/{ruleID}` | `notifications.rule.manage` |
| `GET` | `/deliveries` | `notifications.delivery.read` |
| `GET` | `/deliveries/{deliveryID}` | `notifications.delivery.read` |
| `POST` | `/deliveries/{deliveryID}/retry` | `notifications.delivery.manage` |

`GET` шаблона и правила возвращает `ETag`. `PUT` и `DELETE` требуют `If-Match`;
при параллельной правке возвращается `412`.

`preview` рендерит шаблон с переданными `data` и ничего не сохраняет. `test`
ставит письмо в очередь и возвращает `202`:

```json
{
  "data": {
    "delivery_ids": ["33333333-3333-7333-8333-333333333333"]
  }
}
```

Списки используют `limit`/`cursor` и конверт `httpx.WritePage`. Deliveries
фильтруются по `status`, `event`, `rule_id`, `from` (включительно) и `to`
(исключительно); даты принимаются в RFC 3339 или `YYYY-MM-DD`.

## Доставка и повторы

Статусы:

- `pending` — ждёт отправки;
- `sending` — захвачена worker'ом;
- `sent` — SMTP-сервер принял письмо;
- `failed` — попытки исчерпаны или lease истёк на последней попытке.

Worker:

- захватывает батч через `FOR UPDATE SKIP LOCKED`;
- ставит lease на `sending`;
- восстанавливает просроченные lease;
- повторяет с exponential backoff;
- при shutdown возвращает незавершённую доставку в `pending`;
- не логирует email, тему и тело.

Повтор из admin API разрешён только для `failed` и сбрасывает счётчик попыток.
Повтор для `sent` или `sending` возвращает `409`.

Доставка — at-least-once. Если процесс упадёт после принятия письма SMTP-сервером
и до записи `sent`, возможен дубликат. Exactly-once не гарантируется.

## Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Bus` | нет | события не подписываются | — |
| `Events` | нет | — | при непустом списке нужен `Bus` |
| `Sender` | нет | SMTP-адаптер | — |
| `From` | да | — | валидный email |
| `FromName` | нет | — | без CR/LF |
| `SMTP.Host` | да без `Sender` | — | — |
| `SMTP.Port` | нет | `587` | 1–65535 |
| `SMTP.TLS` | нет | `starttls` | `starttls`, `tls`, `none` |
| `SMTP.Username` | нет | — | вместе с паролем и TLS |
| `SMTP.Password` | нет | — | `config.Secret` |
| `SMTP.Timeout` | нет | `10s` | больше нуля |
| `Worker.Disable` | нет | `false` | — |
| `Worker.PollInterval` | нет | `5s` | больше нуля |
| `Worker.BatchSize` | нет | `20` | больше нуля |
| `Worker.MaxAttempts` | нет | `8` | больше нуля |
| `Worker.Lease` | нет | `2m` | больше нуля |
| `Worker.BackoffBase` | нет | `30s` | больше нуля |
| `Worker.BackoffMax` | нет | `6h` | не меньше base |
| `Worker.ShutdownTimeout` | нет | `10s` | больше нуля |
| `MaxBodyBytes` | нет | `524288` | больше нуля |
| `MaxTemplateBytes` | нет | `131072` | больше нуля |
| `MaxMessageBytes` | нет | `262144` | больше нуля |
| `MaxDataBytes` | нет | `65536` | больше нуля |
| `MaxRecipients` | нет | `50` | больше нуля |
| `MaxAttempts` | нет | `8` | больше нуля; fallback для `Worker.MaxAttempts` |
| `Retention` | нет | `720h` | не отрицательное |
| `Auditor` | нет | slog-адаптер | — |

## Очистка

```bash
make notifications-cleanup
```

Команда удаляет батчами терминальные доставки (`sent`, `failed`) старше
`retention`. `pending` и `sending` не удаляются. Флаги `-retention`, `-batch` и
`-timeout` переопределяют конфигурацию на один запуск.

## Данные

- `notifications_templates` — шаблоны: ключ, тема, text/html body, версия.
- `notifications_rules` — правила: событие, шаблон, получатели, включение.
- `notifications_deliveries` — снимок письма, получатель, статус, попытки,
  lease, ошибка, timestamps.

Таблица доставок содержит PII. Retention обязателен для production.

## Ошибки

Используются общие коды `core/errors`:

- `validation_failed` — неверный шаблон, путь, адрес, лимит или данные;
- `conflict` — занятый ключ шаблона, шаблон используется правилом, неверный
  статус delivery;
- `precondition_failed` — несовпадение `If-Match`;
- `not_found` — шаблон, правило или delivery не найдены;
- `payload_too_large` — превышен лимит тела;
- `unavailable` — SMTP или БД временно недоступны (на уровне worker'а это
  отражается в `last_error`).

## Что не входит

- in-app, webhook, Telegram, SMS, push;
- вложения, DKIM/SPF/DMARC, bounce/complaint processing;
- SES/SendGrid/Postmark;
- мультиязычные шаблоны, дайджесты и планирование;
- exactly-once;
- межпроцессный broker/outbox.
