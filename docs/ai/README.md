# AI-only артефакты

Каталог `docs/ai/` хранится в репозитории для Codex и других AI-агентов.

Что здесь лежит:
- `plans/` — планы исполнения, orchestration status, task decomposition
- `prompts/` — рабочие промпты и чеклисты для агентного исполнения

Ограничения:
- `docs/ai/` не является source of truth для продукта, API, схемы БД или CLI.
- Любой AI-артефакт должен ссылаться на стабильные документы из `docs/adr/`, `docs/architecture/`, `docs/contracts/` и `docs/runbooks/`.
- Если stable doc переносится или переименовывается, ссылки в `docs/ai/` нужно обновлять синхронно.

