# Стандарты Animal SOS

Читать перед изменениями; затем только относящиеся к задаче документы.
Структура маршрутизации адаптирована из PrioPick. Animal SOS имеет собственный
backend, сетевые права, Room и добровольную поддержку без платных rescue-функций.

## Маршрутизация

| Изменение | Читать |
|---|---|
| Любое | этот файл, AGENTS.md при отсутствии в контексте |
| Продукт, scope, acceptance | Animal_SOS_MVP_TZ.md, docs/implementation-plan.md |
| Workflow, Git, skills | agent-workflow.md, .agent/PLANS.md |
| Архитектура, placement, API/БД | architecture.md |
| KMP, Go, зависимости, native SDK | stack.md |
| Auth, privacy, media, payments, удаления | security.md |
| Проверки, evidence, CI | testing.md |

## Текущее и целевое дерево

Сейчас существуют ТЗ, планы, стандарты и GitHub metadata. Исходники не созданы.

Целевые области из ТЗ: mobile/, backend/, admin/, contracts/, infra/.
Точная Gradle-топология определяется P0, а не копированием PrioPick.
docs/compatibility.md показывает, какие версии действительно проверены.
docs/progress.md определяет следующий шаг.

## Правила

- Сервер — источник прав, назначений и переходов.
- Public/private проекции и public-point поиск реализуются до публичной карты.
- State + event + outbox пишутся одной транзакцией.
- Mobile UI получает immutable state, отправляет actions, не вызывает SDK/БД.
- commonMain использует только multiplatform-safe API.
- Миграции, OpenAPI и клиенты меняются согласованно.
- Один кейс — один основной ответственный; платёж не влияет на rescue.
- Изменение архитектуры обновляет стандарты/ADR в том же PR.
- Не переносить версии, package IDs, SQLDelight, Premium-логику или настройки
  production из донорского проекта без отдельного решения.

## Definition of Done

Изменение завершено в заявленном scope, проверено подходящим способом и описано
с конкретными ограничениями. Unknown/not-run не являются pass.
