# Матрица совместимости

Статус: окружение проверено в ASOS-001; матрица библиотек ещё не выбрана и не собрана.
Inventory: [P0 environment](test-evidence/p0-environment.md). Выбор и build proof — ASOS-002.

| Компонент | Выбранная версия | Evidence |
|---|---|---|
| Kotlin / Compose | Не выбрана | Нет build/run |
| Ktor / serialization / Coroutines | Не выбрана | Нет integration |
| Room / SQLite / KSP | Не выбрана | Нет native draft proof |
| MapLibre Compose / native SDK | Не выбрана | Нет map proof |
| Gradle / AGP / JDK | Не выбрана | JDK 17.0.20.1/JBR25.0.4; cached Gradle9.5/9.6, build не выполнен |
| Xcode / iOS SDK | Не выбрана | Установлен Xcode27.2/SDK27.2; build/run не выполнен |
| Android SDK | Не выбрана | Platform36/36.1; build/run не выполнен |
| Go / Gin / pgx / sqlc | Не выбрана | Go1.27.1 установлен; backend отсутствует |
| PostgreSQL / PostGIS | Не выбрана | DB отсутствует |
| Node / TypeScript / Vite | Не выбрана | Node26.8.2 установлен; admin отсутствует |

Android API 28+ и iOS 16+ — целевые минимумы из ТЗ, не результат проверки.
Версии PrioPick не считаются подходящими автоматически.

Для выбранной матрицы записать официальные источники, версии manifests/lockfiles,
команды, платформы, результаты и ограничения. Не использовать latest.
