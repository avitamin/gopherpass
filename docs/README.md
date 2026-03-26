# Документация Gopherspass

Основной язык документации — русский.

Документация разделена по слоям:
- `adr/` — долговечные архитектурные решения
- `architecture/` — стабильные обзорные и проектные документы
- `contracts/` — человекочитаемые контракты для разработчиков и AI-агентов
- `runbooks/` — пошаговые процедуры для разработки и эксплуатации
- `reviews/` — датированные review-артефакты, не являющиеся текущим source of truth
- `ai/` — планы и промпты только для AI-агентов

Что считается source of truth:
- SQL-схема: `migrations/*.sql`
- HTTP request/response формы: `internal/domain` и `internal/server/http_test.go`
- CLI-команды, флаги и ошибки: `internal/client`, `internal/client/*_test.go`, `gopherspass help`
- Server runtime env vars: `cmd/gopherspass-server/main.go`, `gopherspass-server help`, `Makefile`
- Архитектурные решения: `docs/adr/`

Правила управления документацией:
- Не дублировать runtime truth в нескольких местах без необходимости.
- Если меняется CLI/API/schema/runtime behavior, документация обновляется в той же задаче.
- `reviews/` содержат только point-in-time артефакты и должны явно говорить, что они исторические.
- `ai/` остаётся в репозитории, но не является пользовательской или продуктовой документацией.
- Документы уровня `architecture/` должны следовать реальным границам Go-пакетов, а не выдуманным слоям.

Рекомендуемый маршрут чтения:
- Сначала [`overview.md`](/home/avi/GoProjects/gopherspass/docs/architecture/overview.md)
- Затем [`package-boundaries.md`](/home/avi/GoProjects/gopherspass/docs/architecture/package-boundaries.md)
- Затем контракты в `contracts/`
- Затем runbooks

