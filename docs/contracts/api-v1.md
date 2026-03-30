# API Gopherspass v1

## Статус документа

Это человекочитаемый HTTP-контракт для разработчиков и AI-агентов.

Канонический source of truth:
- JSON shape: `internal/domain`
- handler behavior и status codes: `internal/server/http.go`, `internal/server/http_test.go`

Если этот документ расходится с кодом и тестами, сначала исправляется документ в той же задаче.

## Обзор

API v1 предоставляет аутентификацию и хранение зашифрованных пользовательских элементов для CLI-клиента Gopherspass.

Базовый путь: `/api/v1`

Транспорт:
- публичный API доступен по HTTPS
- JSON в request и response body
- bearer token для защищенных endpoint

Runtime assumptions:
- CLI-клиент принимает только `https://` base URL
- текущий серверный бинарь обслуживает plain HTTP и предполагает TLS-терминацию на внешнем reverse proxy, ingress или локальном HTTPS-обертке
- `--insecure` в CLI отключает только проверку сертификата, не переводит клиент на `http://`, и требует явный opt-in `GOPHERSPASS_ALLOW_INSECURE_TLS=1`

Ключевые принципы:
- сервер аутентифицирует пользователя и проверяет владение данными
- клиент шифрует payload до отправки
- сервер хранит только ciphertext и служебные метаданные
- обновление элементов контролируется через optimistic concurrency по `version`

## Аутентификация

Защищенные endpoint требуют заголовок:

`Authorization: Bearer <token>`

Если токен отсутствует, невалиден или просрочен, сервер возвращает `401 Unauthorized`.

## Формат ошибок

Все ответы вне 2xx используют единый формат:

```json
{
  "error": "error_code",
  "message": "human readable message"
}
```

Примеры значений `error`:
- `invalid_request`
- `invalid_credentials`
- `unauthorized`
- `forbidden`
- `not_found`
- `version_conflict`
- `internal_error`

## Проверка доступности

### `GET /healthz`

Возвращает состояние сервера.

Ответ `200 OK`:

```json
{
  "status": "ok"
}
```

## Auth endpoint

### `POST /auth/register`

Регистрирует нового пользователя.

Запрос:

```json
{
  "username": "alice",
  "password": "master-password"
}
```

Ответ `201 Created`:

```json
{
  "user_id": "usr_123",
  "encryption_metadata": {
    "version": 1,
    "salt": "base64-encoded-random-salt"
  }
}
```

Правила валидации:
- `username` должен быть уникальным
- `password` должен удовлетворять минимальной политике безопасности реализации

Ошибки:
- `400 invalid_request`
- `400 invalid_request` при конфликте username, чтобы не раскрывать его существование

### `POST /auth/login`

Аутентифицирует пользователя и создает сессию.

Запрос:

```json
{
  "username": "alice",
  "password": "master-password"
}
```

Ответ `200 OK`:

```json
{
  "token": "opaque-session-token",
  "expires_at": "2026-03-23T12:00:00Z",
  "encryption_metadata": {
    "version": 1,
    "salt": "base64-encoded-random-salt"
  }
}
```

Ошибки:
- `400 invalid_request`
- `401 invalid_credentials`

### `POST /auth/logout`

Инвалидирует текущую сессию.

Заголовки:
- `Authorization: Bearer <token>`

Ответ `204 No Content`

Ошибки:
- `401 unauthorized`

## Модель элемента

Сервер хранит элементы в формате универсального зашифрованного envelope.

Поля:
- `id`
- `type`: одно из `login_password`, `text`, `binary`, `card`
- `ciphertext`: base64-представление зашифрованного payload
- `nonce`: base64-представление AEAD nonce
- `version`: монотонно растущая версия записи
- `created_at`
- `updated_at`

Зашифрованный payload содержит реальные секретные поля и произвольную метаинформацию.

## Endpoint для элементов

### `POST /items`

Создает новый элемент.

Запрос:

```json
{
  "type": "login_password",
  "ciphertext": "base64...",
  "nonce": "base64..."
}
```

Ответ `201 Created`:

```json
{
  "id": "itm_123",
  "version": 1,
  "created_at": "2026-03-23T12:00:00Z",
  "updated_at": "2026-03-23T12:00:00Z"
}
```

Ошибки:
- `400 invalid_request`
- `401 unauthorized`

### `GET /items`

Возвращает список элементов текущего пользователя.

Ответ `200 OK`:

```json
{
  "items": [
    {
      "id": "itm_123",
      "type": "login_password",
      "version": 3,
      "updated_at": "2026-03-23T12:00:00Z"
    }
  ]
}
```

Примечания:
- для приватности список не содержит расшифрованного содержимого
- `title` не возвращается в MVP, если он лежит внутри зашифрованного payload

Ошибки:
- `401 unauthorized`

### `GET /items/{id}`

Возвращает зашифрованный envelope элемента.

Ответ `200 OK`:

```json
{
  "id": "itm_123",
  "type": "login_password",
  "ciphertext": "base64...",
  "nonce": "base64...",
  "version": 3,
  "created_at": "2026-03-23T10:00:00Z",
  "updated_at": "2026-03-23T12:00:00Z"
}
```

Ошибки:
- `401 unauthorized`
- `404 not_found`

### `PUT /items/{id}`

Обновляет существующий элемент.

Запрос:

```json
{
  "type": "login_password",
  "ciphertext": "base64...",
  "nonce": "base64...",
  "version": 3
}
```

Ответ `200 OK`:

```json
{
  "id": "itm_123",
  "version": 4,
  "updated_at": "2026-03-23T12:05:00Z"
}
```

Правила:
- запрос обязан содержать актуальную `version`
- если версия в хранилище отличается, сервер отклоняет обновление

Ошибки:
- `400 invalid_request`
- `401 unauthorized`
- `404 not_found`
- `409 version_conflict`

### `DELETE /items/{id}?version=4`

Удаляет элемент.

Ответ `204 No Content`

Правила:
- удаление также требует актуальную `version`
- физическое удаление допустимо в MVP
- soft delete можно добавить позже, если синхронизация станет богаче

Ошибки:
- `401 unauthorized`
- `404 not_found`
- `409 version_conflict`

## Форма зашифрованного payload

Сервер не валидирует расшифрованную структуру, но клиент должен использовать один из следующих форматов payload.

### `login_password`

```json
{
  "title": "github",
  "login": "alice@example.com",
  "password": "secret",
  "meta": "2FA enabled"
}
```

### `text`

```json
{
  "title": "server note",
  "content": "some private text",
  "meta": "root access notes"
}
```

### `binary`

```json
{
  "title": "ssh key",
  "filename": "id_ed25519",
  "data": "base64...",
  "meta": "production host"
}
```

### `card`

```json
{
  "title": "primary card",
  "number": "4111111111111111",
  "holder": "ALICE DOE",
  "expiry": "12/28",
  "cvv": "123",
  "meta": "travel card"
}
```

## Правила версионирования

- версия API задается префиксом URL: `/api/v1`
- `version` элемента начинается с `1`
- каждое успешное обновление увеличивает `version` на `1`
- удаление также проверяет актуальную версию перед изменением

## Замечания по безопасности

- API в production должен работать только поверх TLS
- request и response body нельзя логировать вместе с секретными данными
- сервер никогда не должен хранить plaintext пользовательских секретов
