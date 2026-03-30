# Спецификация CLI Gopherspass

## Статус документа

Это человекочитаемый CLI-контракт для разработчиков и AI-агентов.

Канонический source of truth:
- команда `gopherspass help`
- пакет `internal/client`
- CLI-тесты в `internal/client/*_test.go`

Документ описывает поведение и инварианты, но не должен становиться вторым независимым источником истины по всем флагам и строкам вывода.

## Цель

CLI является основным пользовательским интерфейсом Gopherspass в MVP.

Он должен позволять пользователю:
- аутентифицироваться на удаленном сервере
- создавать и управлять зашифрованными элементами
- получать и отображать приватные данные
- смотреть информацию о версии и дате сборки клиента

## Принципы проектирования команд

- команды должны быть явными и дружелюбными к скриптам
- вывод должен быть предсказуемым
- секреты не должны лишний раз печататься на экран
- операции над элементами должны быть единообразными для всех типов данных
- интерактивные prompts допустимы для чувствительных полей, если флаг не передан

## Общее поведение

### Имя бинаря

`gopherspass`

### Глобальные флаги

- `--server <url>`: базовый HTTPS URL сервера
- `--timeout <duration>`: таймаут запроса
- `--output <format>`: `text` или `json`
- `--insecure`: отключение проверки TLS-сертификата только для локальной разработки при `GOPHERSPASS_ALLOW_INSECURE_TLS=1`

Примечания:
- клиент принимает только `https://` base URL
- для команд `list`, `get`, `add`, `update`, `delete`, `logout` по умолчанию используется сервер из активной локальной сессии
- для команд `list`, `get`, `add`, `update`, `delete` флаг `--server` допустим только если совпадает с сервером в активной сессии
- команда `logout` принимает `--server` только если он совпадает с сервером в активной локальной сессии
- команда `logout` успешна только при ответе `204 No Content` от активного сервера

## Bootstrap-порядок

Подробный локальный bootstrap и команды разработки находятся в [`../runbooks/local-development.md`](/home/avi/GoProjects/gopherspass/docs/runbooks/local-development.md).

### Базовый bootstrap на чистом checkout

Этот сценарий воспроизводим средствами репозитория и покрывает:
- локальный PostgreSQL
- server binary
- CLI usage/version
- автоматизированные auth/item flows через `go test ./...`

1. Поднимите PostgreSQL:

```bash
make dev-up
make db-wait
```

2. Запустите сервер:

```bash
GOPHERSPASS_POSTGRES_DSN='postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable' \
GOPHERSPASS_SERVER_ADDR='127.0.0.1:18080' \
go run ./cmd/gopherspass-server
```

3. Проверьте доступность server binary:

```bash
curl http://127.0.0.1:18080/healthz
go run ./cmd/gopherspass-server help
go run . help
go run . version
```

Если `127.0.0.1:18080` уже занят, выберите любой свободный локальный адрес и используйте его последовательно в `GOPHERSPASS_SERVER_ADDR` и `curl`.

4. Запустите автоматизированные acceptance checks:

```bash
make build
./bin/gopherspass version
./bin/gopherspass-server version
./bin/gopherspass-smoke help
make smoke
go test ./...
go test ./... -cover
```

`make build` собирает три бинарника в `bin/`:
- `./bin/gopherspass`
- `./bin/gopherspass-server`
- `./bin/gopherspass-smoke`

### Полный ручной CLI smoke flow

Текущий CLI работает только с `https://` base URL. Репозиторий не содержит готовый reverse proxy или TLS-обертку для локального E2E smoke flow.

Если у вас уже есть внешний HTTPS endpoint поверх локального server binary:
- используйте его в `--server`
- для self-signed сертификата добавьте `--insecure` и `GOPHERSPASS_ALLOW_INSECURE_TLS=1`
- выполняйте `register`, `login`, `list`, `get`, `add`, `update`, `delete`, `logout` уже против этого HTTPS URL

## Команда версии

### `gopherspass version`

Печатает:
- версию клиента
- дату сборки

Пример вывода:

```text
version: dev
build_date: 2026-03-24T10:00:00Z
```

## Команды аутентификации

### `gopherspass register --server <url> --username <name>`

Поведение:
- запрашивает мастер-пароль, если он не передан через безопасный ввод
- отправляет запрос регистрации на сервер
- не создает локальный долгоживущий vault автоматически

Успешный вывод:

```text
user registered
```

### `gopherspass login --server <url> --username <name>`

Поведение:
- безопасно запрашивает мастер-пароль
- аутентифицируется на сервере
- сохраняет токен сессии локально в один файл `gopherspass/session.json` внутри пользовательского config directory
- при новом успешном логине локальная сессия перезаписывается

Успешный вывод:

```text
login successful
```

### `gopherspass logout`

Поведение:
- инвалидирует текущую сессию на сервере, если это возможно
- удаляет локальный токен сессии
- без `--server` использует URL из активной локальной сессии
- c `--server` допускает только same-origin override, совпадающий с сервером активной сессии
- удаляет локальную сессию только после успешного `204 No Content`

Успешный вывод:

```text
logout successful
```

## Команды для элементов

### `gopherspass list`

Поведение:
- запрашивает список элементов текущего пользователя
- печатает только безопасную сводку

Пример текстового вывода:

```text
ID        TYPE            VERSION   UPDATED_AT
itm_1     login_password  3         2026-03-23T12:00:00Z
itm_2     text            1         2026-03-23T12:05:00Z
```

Пример JSON-вывода:

```json
{
  "items": [
    {
      "id": "itm_1",
      "type": "login_password",
      "version": 3,
      "updated_at": "2026-03-23T12:00:00Z"
    }
  ]
}
```

### `gopherspass get --id <id>`

Поведение:
- получает зашифрованный элемент с сервера
- при необходимости запрашивает мастер-пароль
- расшифровывает элемент локально
- печатает расшифрованные поля

Пример для `login_password`:

```text
type: login_password
title: github
login: alice@example.com
password: secret
meta: 2FA enabled
version: 3
updated_at: 2026-03-23T12:00:00Z
```

### `gopherspass add login-password --title <title> --login <login> --password <password> --meta <text>`

Создает запись login/password.

### `gopherspass add text --title <title> --content <text> --meta <text>`

Создает текстовую заметку.

### `gopherspass add card --title <title> --number <pan> --holder <name> --expiry <mm/yy> --cvv <cvv> --meta <text>`

Создает запись банковской карты.

### `gopherspass add file --title <title> --path <file> --meta <text>`

Создает бинарный элемент из содержимого файла.

Поведение для всех add-команд:
- при необходимости запрашивает отсутствующие чувствительные значения
- строит plaintext payload локально
- шифрует payload до отправки
- при успехе печатает `id` и `version` созданной записи

Пример успешного вывода:

```text
item created
id: itm_123
version: 1
```

### `gopherspass update --id <id> [type-specific flags]`

Поведение:
- получает или требует актуальную версию записи
- обновляет plaintext payload локально
- повторно шифрует и отправляет envelope
- завершается ошибкой при конфликте версий

Пример:

```text
item updated
id: itm_123
version: 4
```

Вывод при конфликте:

```text
update failed: version conflict
```

### `gopherspass delete --id <id> --version <version>`

Поведение:
- отправляет запрос удаления
- требует актуальную `version`, чтобы сервер мог применить optimistic concurrency check
- подтверждает успешное удаление

Пример вывода:

```text
item deleted
```

## Семантика payload по типам

### `login-password`

Поля:
- `title`
- `login`
- `password`
- `meta`

### `text`

Поля:
- `title`
- `content`
- `meta`

### `card`

Поля:
- `title`
- `number`
- `holder`
- `expiry`
- `cvv`
- `meta`

### `file`

Поля:
- `title`
- `filename`
- `data`
- `meta`

Примечания:
- `filename` выводится из пути переданного файла
- содержимое файла кодируется и затем шифруется как часть payload

## Коды выхода

Рекомендуемые значения:
- `0`: успех
- `1`: общая ошибка
- `2`: неверные аргументы
- `3`: ошибка аутентификации
- `4`: ошибка расшифровки
- `5`: конфликт версий

## Правила вывода

### Текстовый вывод

Используется по умолчанию для интерактивной работы человека.

### JSON-вывод

Используется через `--output json` для скриптов и автоматизации.

Правила:
- ошибки тоже должны быть структурированными
- plaintext секрета выводится только тогда, когда команда явно запрашивает расшифрованное содержимое

## Правила ввода чувствительных данных

- мастер-пароль должен вводиться без echo в терминале
- секреты не должны обязательно передаваться в явных флагах, если можно безопасно запросить их интерактивно
- если флаги для секретов допускаются ради автоматизации, их tradeoff по безопасности нужно документировать

## Локальное хранение сессии

CLI хранит:
- токен сессии
- URL сервера

CLI не хранит:
- мастер-пароль
- расшифрованные элементы в MVP

Рекомендуемое место хранения:
- пользовательский config directory ОС

Рекомендуемые права:
- только владелец, где платформа это поддерживает

## Сообщения об ошибках

Ошибки должны быть короткими и практичными.

Примеры:
- `authentication failed`
- `session expired`
- `item not found`
- `decryption failed`
- `version conflict`
- `invalid server response`

## Сводка команд MVP

- `gopherspass version`
- `gopherspass register --server <url> --username <name>`
- `gopherspass login --server <url> --username <name>`
- `gopherspass logout`
- `gopherspass list`
- `gopherspass get --id <id>`
- `gopherspass add login-password ...`
- `gopherspass add text ...`
- `gopherspass add card ...`
- `gopherspass add file ...`
- `gopherspass update --id <id> ...`
- `gopherspass delete --id <id> --version <version>`

## Явные ограничения MVP

CLI пока не включает:
- интерактивный TUI
- генерацию OTP
- локальный offline vault
- bulk import/export
- поиск по локальному расшифрованному кэшу
