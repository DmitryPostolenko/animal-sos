# Матрица совместимости

Статус: не выбрана и не проверена. Обновить в ASOS-001/002.

| Компонент | Выбранная версия | Evidence |
|---|---|---|
| Kotlin / Compose | Не выбрана | Нет build/run |
| Ktor / serialization / Coroutines | Не выбрана | Нет integration |
| Room / SQLite / KSP | Не выбрана | Нет native draft proof |
| MapLibre Compose / native SDK | Не выбрана | Нет map proof |
| Gradle / AGP / JDK | Не выбрана | Аудит среды не выполнен |
| Xcode / iOS SDK | Не выбрана | iOS build/run не выполнен |
| Android SDK | Не выбрана | Android build/run не выполнен |
| Go / Gin / pgx / sqlc | Не выбрана | Backend отсутствует |
| PostgreSQL / PostGIS | Не выбрана | DB отсутствует |
| Node / TypeScript / Vite | Не выбрана | Admin отсутствует |

Android API 28+ и iOS 16+ — целевые минимумы из ТЗ, не результат проверки.
Версии PrioPick не считаются подходящими автоматически.

Для выбранной матрицы записать официальные источники, версии manifests/lockfiles,
команды, платформы, результаты и ограничения. Не использовать latest.
