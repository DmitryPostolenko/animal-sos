# Архитектура и размещение

## Backend

Модульный монолит Go/Gin; API и worker могут работать разными процессами.
Модули: identity, cases, responders, geo, media, messaging, notifications,
moderation, support, admin. Общая infrastructure в internal/platform.

Handler разбирает запрос и вызывает use-case. Use-case проверяет текущие права,
бизнес-правила и транзакционные границы. Persistence использует pgx/sqlc;
HTTP DTO и DB rows не становятся domain API автоматически.
DI — явные конструкторы, без универсальных repository/framework слоёв.

Один pgx.Tx охватывает case/assignment/event/outbox. Worker lease/retry и внешние
вызовы отделены; внешняя доставка at-least-once. History не заменяет current
state и не превращает приложение в event-sourcing систему.

## Геоданные и права

PostGIS geography(Point,4326), GiST, lon/lat в SQL и именованные lat/lon в JSON.
Public bbox/radius/clustering/sort используют только public projection.
Exact point, private text, contact, chat и media выдаются по текущему праву.
Release/block/deletion прекращают новые private grants.
Idempotency replay повторно проверяет доступ.

## Mobile

Целевая область mobile/composeApp содержит common UI/domain/data и platform
source sets; mobile/iosApp — native host. Конкретная Android shell/Gradle
топология фиксируется после compatibility spike через ADR при изменении ТЗ.

Направление зависимостей:
- UI → presentation → domain/core;
- data adapters → domain/core;
- bootstrap связывает реализации;
- platform source sets реализуют common interfaces.

Domain не импортирует Compose, Room, Ktor, SDK карты или billing.
UI отображает immutable state и отправляет actions.
Presentation управляет lifecycle, loading/error/conflict/offline.
Data выполняет I/O и преобразует DTO/Room entities в domain models.

AnimalMap изолирует MapLibre; отдельные interfaces для location, photos,
secure sessions, push, external navigation и billing.
Токены не в Room. Чужая exact location и private media не сохраняются на диск
по умолчанию; собственные drafts исключаются из cloud backup.

## Admin и контракт

React/TypeScript/Vite SPA, same-origin API, staff cookies/MFA/CSRF.
Region scope и reason/audit проверяет backend, UI не назначает полномочия.
Публичная страница удаления использует пользовательскую авторизацию.

contracts/openapi.yaml создаётся до соответствующих handlers и описывает
auth, projections, enum, errors, limits, idempotency, versioning и pagination.
Сейчас этот файл ещё не существует. Его разработка — ASOS-008.

## Изменения

Миграции и constraints вводятся вместе с use-case/tests.
Billing не зависит от cases/eligibility и не меняет rescue-права.
Не добавлять Redis, Kafka, Kubernetes, Supabase или RevenueCat ради удобства.
