# Forms

Модуль динамических форм для клиентских сайтов: администратор описывает форму и
набор полей, публичная часть получает схему и отправляет заявки, администратор
читает и обрабатывает их.

Модуль монтируется как `/api/v1/forms`:

```go
formsModule, err := forms.New(forms.Config{
    DB:     pool,
    Logger: log,
    Access: accessModule,
})
router.Mount("/api/v1/forms", formsModule.Handler())
```

## Публичный API

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/public/{slug}` | Активная форма: поля и настройки |
| `POST` | `/public/{slug}/submissions` | Отправка заявки |

Публичные маршруты не требуют аутентификации и **не проходят CSRF**: форма может
отправляться с другого origin. Защита — rate limit, ханипот и строгая валидация.

`GET` возвращает `404`, если форма не существует или не находится в статусе
`active`.

`POST` принимает:

```json
{
  "data": {
    "name": "Alice",
    "email": "alice@example.com"
  }
}
```

Успех — `201`:

```json
{
  "data": {
    "id": "33333333-3333-7333-8333-333333333333",
    "created_at": "2026-12-11T12:00:00Z"
  }
}
```

Если заполнено поле-ханипот, заявка сохраняется со статусом `spam`, событие не
публикуется, а клиент получает тот же `201`. Это не даёт боту понять, что его
распознали.

## Административный API

Все маршруты требуют сессию, CSRF на unsafe-методах и соответствующее право.

| Метод | Путь | Право |
|---|---|---|
| `GET` | `/` | `forms.form.read` |
| `POST` | `/` | `forms.form.manage` |
| `GET` | `/{formID}` | `forms.form.read` |
| `PUT` | `/{formID}` | `forms.form.manage` |
| `DELETE` | `/{formID}` | `forms.form.manage` |
| `GET` | `/{formID}/submissions` | `forms.submission.read` |
| `GET` | `/{formID}/submissions/{submissionID}` | `forms.submission.read` |
| `PATCH` | `/{formID}/submissions/{submissionID}` | `forms.submission.manage` |
| `DELETE` | `/{formID}/submissions/{submissionID}` | `forms.submission.manage` |

`DELETE /{formID}` переводит форму в `archived`; публичный API перестаёт её
отдавать, но заявки остаются доступны администратору.

`GET` формы и заявки возвращает `ETag`. `PUT`, `DELETE` формы, `PATCH` и
`DELETE` заявки требуют `If-Match`; при параллельной правке возвращается `412`.
Проверка в handler'е не заменяет compare-and-swap в репозитории.

Список форм и заявок использует `limit`/`cursor` и конверт `httpx.WritePage`.
Заявки фильтруются по `status`, `from` (включительно) и `to` (исключительно);
даты принимаются в RFC 3339 или `YYYY-MM-DD`.

## Модель формы

```json
{
  "slug": "contact",
  "title": "Связаться с нами",
  "description": "Оставьте заявку, мы перезвоним",
  "status": "active",
  "fields": [
    {
      "key": "email",
      "type": "email",
      "label": "Email",
      "required": true
    },
    {
      "key": "topic",
      "type": "select",
      "label": "Тема",
      "options": [
        {"value": "sales", "label": "Продажи"},
        {"value": "support", "label": "Поддержка"}
      ]
    }
  ],
  "settings": {
    "success_message": "Спасибо!",
    "submit_label": "Отправить",
    "honeypot_field": "_hp"
  }
}
```

Статусы формы: `draft`, `active`, `archived`. Активная форма должна содержать
хотя бы одно поле.

Типы полей: `text`, `email`, `tel`, `url`, `textarea`, `select`, `radio`,
`checkbox`, `checkbox_group`, `number`, `date`.

Ограничения:

- до 50 полей;
- ключ поля — `^[a-z][a-z0-9_]{0,63}$`, уникален в форме;
- заголовок — до 200 символов, описание — до 2000;
- до 100 опций у `select`, `radio`, `checkbox_group`;
- `min_length`/`max_length` — только для `text`/`textarea`, до 10 000;
- `min`/`max` — только для `number`;
- произвольные регулярные выражения не поддерживаются;
- неизвестные ключи в заявке отклоняются;
- строки обрезаются, управляющие символы запрещены;
- HTML не принимается: значения хранятся как plain text и должны экранироваться
  при выводе.

`redirect_url` может быть относительным путём `/...` или абсолютным `http(s)`.
Протокол-относительные `//host` и URL с credentials отклоняются.

## Заявки

Статусы: `new`, `read`, `processed`, `spam`.

Заявка хранит снимок схемы (`schema_snapshot`) и версию формы. Это сохраняет
подписи и типы полей даже после изменения формы.

Список заявок возвращает краткие карточки без `data` и `schema`; карточка
заявки — полный снимок и значения.

Удаление заявки — soft delete. Физическая очистка выполняется отдельной
командой.

## События

После успешного сохранения не-спамовой заявки модуль публикует событие
`forms.submission.created`:

```go
type SubmissionCreatedEvent struct {
    SubmissionID uuid.UUID      `json:"submission_id"`
    FormID       uuid.UUID      `json:"form_id"`
    FormSlug     string         `json:"form_slug"`
    FormTitle    string         `json:"form_title"`
    Data         map[string]any `json:"data"`
    CreatedAt    time.Time      `json:"created_at"`
}
```

JSON-теги фиксируют имена полей для шаблонов Notifications (`{{ .data.email }}`,
`{{ .form_title }}`).

`Publisher` — опциональная зависимость. В демо передаётся `core/events.Bus`.
Ошибка публикации логируется и не отменяет уже сохранённую заявку: иначе клиент
повторит отправку и создаст дубликат. Notifications подписывается на событие и
формирует письмо; SMTP внутри Forms отсутствует.

Данные заявки могут содержать персональные сведения. Подписчик не должен
логировать `Data` целиком.

## Конфигурация

| Поле | Обязательное | По умолчанию | Ограничения |
|---|---|---|---|
| `DB` | да | — | не `nil` |
| `Access` | да | — | не `nil` |
| `Logger` | нет | `logger.Nop()` | — |
| `Clock` | нет | системные часы | — |
| `Publisher` | нет | события не публикуются | — |
| `CSRF.Disable` | нет | `false` | по умолчанию защита включена |
| `RateLimit.Disable` | нет | `false` | — |
| `RateLimit.FailClosed` | нет | `false` | при ошибке limiter'а запрос пропускается |
| `RateLimit.Submit.PerMinute` | нет | `5` | больше нуля |
| `RateLimit.Submit.Burst` | нет | `5` | больше нуля |
| `MaxBodyBytes` | нет | `262144` | больше нуля |
| `PublicMaxBodyBytes` | нет | `65536` | не больше `MaxBodyBytes` |
| `MaxDataBytes` | нет | `65536` | больше нуля |
| `Retention` | нет | `0` (бессрочно) | не отрицательное |
| `SpamRetention` | нет | `720h` | не отрицательное |
| `DeletedRetention` | нет | `168h` | не отрицательное |
| `Auditor` | нет | slog-адаптер | — |

Rate limit публичной отправки считается по client IP. Для нескольких инстансов
передайте общий `httpx.RateLimiter` (например, `ratelimitredis`) в
`RateLimit.Limiter`.

## Очистка

```bash
make forms-cleanup
```

Команда удаляет батчами:

- спам старше `spam_retention`;
- soft-deleted заявки старше `deleted_retention`;
- все заявки старше `retention`, если срок задан.

Флаги `-retention`, `-spam-retention`, `-deleted-retention` переопределяют
конфигурацию на один запуск; `-batch` ограничивает число записей.

## Данные

- `forms_forms` — определения форм: `slug`, `title`, `description`, `status`,
  `fields` (JSONB), `settings` (JSONB), `version`, timestamps.
- `forms_submissions` — заявки: `form_id`, снимок `form_slug`/`form_title`/
  `form_version`/`schema_snapshot`, `data` (JSONB), `status`, `source_url`,
  `user_agent`, `version`, timestamps, `deleted_at`.

Сырой IP не хранится. `source_url` и `user_agent` обрезаются по длине.

## Ошибки

Модуль использует общий конверт `core/httpx` и коды `core/errors`:

- `validation_failed` — неизвестное поле, неверный тип, обязательное значение,
  недопустимая опция, нарушение границ;
- `conflict` — занятый `slug`;
- `precondition_failed` — несовпадение `If-Match` или отсутствие версии;
- `not_found` — форма/заявка не найдена или форма не активна;
- `rate_limited` — превышен лимит публичных отправок;
- `payload_too_large` — превышен лимит тела.

## Что не входит

- CSV-экспорт;
- загрузка файлов (подключается через Media отдельным полем);
- captcha и другие внешние проверки;
- идемпотентность публичной отправки;
- прямая отправка email.
