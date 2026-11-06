# Animal SOS

Animal SOS помогает сообщить о животном в беде, найти подходящего проверенного
помощника и зафиксировать результат обработки заявки.

## Текущее состояние

Подготовлены ТЗ, декомпозиция и правила разработки. В ASOS-002 создана
основа Android/iOS с общим статическим экраном; сборка и запуск проверены. Backend, карта,
Room, push, платежи и CI ещё не реализованы. Это не работающая экстренная служба.

- [Техническое задание](Animal_SOS_MVP_TZ.md)
- [План из 36 задач](docs/implementation-plan.md)
- [Текущий прогресс](docs/progress.md)
- [Стандарты разработки](docs/standards/index.md)
- [Правила ExecPlan](.agent/PLANS.md)
- [Матрица совместимости](docs/compatibility.md)

## Поставка

M0 — закрытый рабочий пилот с SOS, координацией, модерацией и удалением данных.
M1 добавляет разовую поддержку через магазины. Ежемесячная поддержка выключена
до отдельного продуктового и store gate.

Первый технический результат: Android/iOS-приложение с ручным выбором точки
и Room-черновиком, переживающим перезапуск.

## Планируемый стек

Kotlin Multiplatform / Compose Multiplatform, Room, Ktor, MapLibre/MapTiler;
Go/Gin, PostgreSQL/PostGIS, pgx/sqlc, worker/outbox; private R2, FCM/APNs;
React/TypeScript/Vite; Docker Compose/Caddy.

Текущие mobile manifests и команды сборки описаны в [стандартах проверок](docs/standards/testing.md); результаты и ограничения — в [матрице совместимости](docs/compatibility.md). Physical device и store acceptance остаются отдельными проверками.

## Вклад в проект

Читать AGENTS.md и routed standards, работать в отдельной ветке, проверять
изменение и открывать PR по шаблону. Структура workflow адаптирована из PrioPick;
его исходники, продуктовые правила, SDK-конфигурации и секреты не переносились.
