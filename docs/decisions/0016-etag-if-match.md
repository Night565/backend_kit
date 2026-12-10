# ADR 0016: ETag, If-Match и оптимистичные блокировки

**Статус:** принято
**Дата:** 2026-12-10

## Контекст

Два пользователя могут одновременно редактировать одну сущность. Без проверки
версии второй запрос молча затирает изменения первого (lost update). Нужен
стандартный HTTP-механизм: клиент получает ETag, отправляет его в `If-Match`, а
сервер отклоняет устаревшее изменение кодом `412`.

## Решение

- Добавлен код ошибки `precondition_failed` → HTTP 412, сообщение по умолчанию
  «Precondition failed».
- `core/httpx` предоставляет хелперы, а не middleware: текущая версия ресурса
  известна только handler'у/репозиторию, поэтому проверка выполняется там.
- Генерация ETag:
  - `httpx.ETagFromBytes(data)` — сильный ETag на SHA-256 содержимого;
  - `httpx.ETagFromString(value)`;
  - `httpx.ETagFromVersion(version)` — сильный ETag из версии/номера ревизии,
    недопустимые символы отклоняются.
- `httpx.SetETag(w, etag)` выставляет заголовок; `httpx.NotModified(w)` отдаёт
  304 без тела.
- `httpx.CheckIfMatch(r, current)`:
  - нет заголовка — проверка не требуется;
  - `*` — ресурс должен существовать;
  - сильное сравнение по RFC 9110: weak-теги (`W/"..."`) не совпадают;
  - список тегов поддерживается, в том числе несколько заголовков;
  - несовпадение — `412`, синтаксически неверный заголовок — `400`.
- `httpx.CheckIfNoneMatch(r, current)` — для GET/HEAD и кэширования:
  - weak-сравнение, `*` совпадает при существующем ресурсе;
  - результат использует handler: при совпадении вызывает `httpx.NotModified`.
- ETag должен меняться при каждом изменении представления; для версионируемых
  сущностей удобнее `ETagFromVersion(strconv.FormatInt(version, 10))`, для
  неизменяемых ответов — хеш тела.
- OpenAPI-контракт содержит код `precondition_failed` и компонент ответа
  `PreconditionFailed`.

## Пример

```go
func updateItem(w http.ResponseWriter, r *http.Request) {
    item, err := repo.Get(ctx, id)
    if err != nil {
        httpx.WriteError(w, r, err)
        return
    }

    etag, _ := httpx.ETagFromVersion(item.Version)
    if err := httpx.CheckIfMatch(r, etag); err != nil {
        httpx.WriteError(w, r, err)
        return
    }

    updated, err := repo.Update(ctx, id, input, item.Version)
    if err != nil {
        httpx.WriteError(w, r, err)
        return
    }

    newETag, _ := httpx.ETagFromVersion(updated.Version)
    httpx.SetETag(w, newETag)
    httpx.WriteJSON(w, http.StatusOK, updated)
}
```

## Отклонённые альтернативы

- **Middleware с автоматической проверкой.** Не знает, какую версию ресурса
  считать текущей, и требует лишних запросов к БД.
- **Собственный заголовок `X-Version`.** ETag/If-Match — стандарт, поддерживается
  прокси и клиентами.
- **Слабое сравнение для If-Match.** RFC требует сильного сравнения; иначе
  сжатые/трансформированные представления могут считаться совпадающими.
- **Автоматический ETag на все JSON-ответы.** Требует буферизации и усложняет
  streaming; handler решает сам.

## Последствия

- Изменяющие endpoint'ы должны явно вызывать `CheckIfMatch`; это правило
  фиксируется в code review.
- Клиент обязан сохранить ETag из GET и отправить его в `If-Match`; без заголовка
  поведение остаётся необусловленным (обратная совместимость).
- Для конкурентных обновлений репозиторий должен использовать compare-and-swap
  по версии; ETag-проверка в handler'е не заменяет транзакционную защиту.
- `If-None-Match`/304 не реализованы как middleware; handler вызывает
  `NotModified` после проверки.
