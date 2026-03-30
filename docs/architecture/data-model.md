# Модель данных Gopherspass

## Статус документа

Этот документ человекочитаемо описывает модель данных для разработчиков и AI-агентов.

Канонический source of truth:
- SQL-схема: `migrations/*.sql`
- transport DTO: `internal/domain`
- server persistence semantics: `internal/server/store.go`

## Обзор

Модель данных намеренно разделена на:
- сущности, видимые серверу
- payload, зашифрованные на клиенте

Это позволяет серверу проверять владение и правила синхронизации, не храня plaintext секретов.

## Серверные сущности

### User

Поля:
- `id`
- `username`
- `password_hash`
- `password_salt`
- `encryption_salt`
- `created_at`

Ограничения:
- `username` должен быть уникальным
- `password_hash` никогда не хранит plaintext
- `password_salt` используется для проверки пароля на сервере и не должен трактоваться как готовый ключ шифрования или как замена domain-separated client KDF
- `encryption_salt` должен быть случайным, non-null и возвращаться клиенту как non-secret metadata для item key derivation

### Session

Поля:
- колонка `token`, которая хранит digest bearer token
- `user_id`
- `created_at`
- `expires_at`

Ограничения:
- raw bearer token возвращается клиенту один раз и не должен сохраняться в БД в replayable виде
- digest в колонке `token` должен быть уникальным
- просроченные сессии считаются невалидными

### Item

Поля:
- `id`
- `user_id`
- `type`
- `ciphertext`
- `nonce`
- `version`
- `created_at`
- `updated_at`
- `deleted_at` как опциональное поле

Ограничения:
- `type` должен быть одним из `login_password`, `text`, `binary`, `card`
- `version` начинается с `1`
- `user_id` задает границу владения

## Зашифрованные payload

Сервер хранит payload как непрозрачные blobs. Клиент полностью владеет схемой каждого payload.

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

## Принципы моделирования

- `title` находится внутри зашифрованного payload ради приватности
- `meta` всегда трактуется как секретные пользовательские данные
- бинарное содержимое кодируется до шифрования
- сервер не валидирует внутренние поля payload за пределами типа записи и формы envelope

## Правила конкурентности

- создание записи начинает с `version = 1`
- обновление требует актуальную версию
- успешное обновление увеличивает версию
- устаревшее обновление возвращает `409 Conflict`

## Правила удаления

В MVP:
- допустимо физическое удаление

Вариант для будущего:
- заменить физическое удаление на soft delete через `deleted_at`
- хранить tombstones, если семантика синхронизации станет богаче

## Компромисс по приватности

Чтобы сохранить приватность в MVP:
- `list` возвращает `id`, `type`, `version`, `updated_at`
- пользовательские названия показываются только после `get` и локальной расшифровки

Это делает список менее удобным, но не раскрывает серверу названия пользовательских секретов.
