# Матрица совместимости

Состояние ASOS-002: Android/iOS simulator build и запуск, unsigned iOS device build
выполнены; evidence — в
[P0 foundation](test-evidence/p0-foundation.md). [Inventory](test-evidence/p0-environment.md)
сохраняет снимок до установки дополнительных инструментов.

| Компонент | Версия / решение | Evidence |
|---|---|---|
| Kotlin / Compose | 2.4.21 / 1.12.2 | Shared UI собран для Android/iOS simulator |
| Gradle / AGP / JDK | 9.5.0 / 9.3.1 / JBR25.0.4 | Wrapper checksum; Android build PASS, JVM bytecode17 |
| Android SDK | compile37.0 / target36 / min28 | Platform37.0 rev2 установлен; API36 emulator run PASS |
| Xcode / iOS SDK | 27.2 / 27.2; deployment16 | Simulator build/run iOS26.4 PASS; unsigned device build PASS |
| Ktor / serialization / Coroutines | Кандидаты 3.6.1 / 1.11.0 / 1.11.0 | Ещё не подключены напрямую |
| Room / SQLite / KSP | Кандидаты 2.8.5 / 2.7.1 / 2.3.13 | ASOS-004, интеграции пока нет |
| MapLibre Compose | Кандидат 0.20.0 | ASOS-003, map proof пока нет |
| Go / Gin / pgx / sqlc | Не выбрана | Go1.27.1 установлен; backend отсутствует |
| PostgreSQL / PostGIS | Не выбрана | DB отсутствует |
| Node / TypeScript / Vite | Не выбрана | Node26.8.2 установлен; admin отсутствует |

Исполняемые версии — в mobile/gradle/libs.versions.toml и wrapper properties.
Топология и первичные источники: [ADR0001](adr/0001-mobile-foundation.md).
Kotlin официально перечисляет Xcode26.4; установленный27.2 проверяется локально,
не объявляется поддерживаемым upstream. iOS simulator — только arm64.
Android API28 и iOS16 остаются целевыми минимумами, без runtime proof.
Версии будущих интеграций станут принятыми только после соответствующего spike.
