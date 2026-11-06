# Стек и совместимость

Технологии задаёт §2 ТЗ. Mobile manifests фиксируют выбранные версии;
docs/compatibility.md содержит статус проверки и ограничения.

## Mobile

Kotlin/Compose Multiplatform, Ktor, kotlinx.serialization, Coroutines/Flow,
Room KMP, MapLibre Compose/MapTiler. Android API 28+ и iOS 16+ — цели ТЗ,
которые надо подтвердить по итогам P0.

Foundation использует Kotlin 2.4.21, Compose Multiplatform 1.12.2, AGP 9.3.1
и Gradle 9.5; локальный helper выбирает JDK 25 и Android SDK (локально доступен JBR 25). Сборки и
совместимость будущих Room/MapLibre интеграций требуют отдельной проверки.
Отдельный Android host описан в ADR-0001.

Проверять Kotlin/Compose/KSP/Room/MapLibre/AGP/Gradle/JDK/Xcode совместно.
Не переносить матрицу PrioPick: у него другая БД и native integrations.
Стабильные pinned versions; alpha/beta/RC — только с ADR и планом замены.
Native map fallback рассматривается внутри AnimalMap.

SDK добавляется в самый узкий source set. commonMain не импортирует Java-only
или platform API. Swift/Android host связывает SDK, shared logic остаётся Kotlin.

## Backend и admin

Go/Gin, PostgreSQL/PostGIS, pgx/sqlc. Go version и database images pin после
проверки toolchain. Worker использует PostgreSQL outbox.
React/TypeScript/Vite и выбранный package manager с lockfile.

## Внешние системы

Private R2; FCM/APNs; SMTP/Mailpit; MapTiler; StoreKit 2/Play Billing.
Каждая интеграция имеет явно названный dev adapter и отдельный real proof.
Это не повод считать отсутствующие credentials успешной проверкой.

## Новая зависимость

В плане указать назначение, модуль/source set, affected platforms, альтернативу,
privacy/licensing/size consequences и проверку.
Не совмещать широкое обновление toolchain с unrelated продуктовой задачей.
