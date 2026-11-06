# Animal SOS — декомпозиция MVP и порядок разработки

Дата: 2026-11-06.
Статус: декомпозиция MVP; подготовка репозитория разрешена 2026-11-06, разработка и проверки продукта ещё не начаты.
Источник требований: [Animal_SOS_MVP_TZ.md](../Animal_SOS_MVP_TZ.md), версия 1.0.
Все пути ниже — планируемые файлы, если явно не указано обратное. Наличие пути в плане не означает, что файл или функция уже существуют.

## 1. Исходное состояние и текущая подготовка

На момент первоначального изучения каталог содержал только Animal_SOS_MVP_TZ.md. На тот момент локального Git-репозитория, исходников, AGENTS.md, ADR, CI и работающих команд запуска не было. Визуальный референс из §14.3 не приложен. Проверены содержимое каталога и весь документ; сборки, устройства, SDK, credentials и интеграции пока не проверены.

После поручения владельца от 2026-11-06 создан приватный GitHub-репозиторий и начат документационный bootstrap. Актуальное состояние — в [docs/progress.md](progress.md). Полный аудит среды ASOS-001 остаётся следующим шагом.

Стек принимаем из ТЗ: KMP + Compose Multiplatform, Ktor, Room KMP; MapLibre/MapTiler; Go/Gin; PostgreSQL/PostGIS, pgx/sqlc; Go worker с PostgreSQL outbox; private R2; FCM/APNs; React/TypeScript/Vite; Docker Compose/Caddy. Один модульный монолит, одна БД, API и worker — отдельные процессы при необходимости.

Источник ТЗ пока остаётся в корне. При подготовке репозитория не создавать вторую расходящуюся копию в docs/spec; перемещение возможно отдельно с обновлением ссылок.

## 2. Границы результата

- **M0, закрытый рабочий пилот:** полный цикл SOS, помощники, координация, уведомления, фотографии, модерация, админка, удаление данных и проверенное восстановление. Оплата выключена.
- **M1, публичный выпуск с разовой поддержкой:** M0 плюс реальные sandbox-проверки StoreKit/Play, ledger и завершение транзакций, дополнительные store/release gates.
- **M1-G, ежемесячная поддержка:** отдельное продуктовое решение и допуск; вне обязательного пути M0/M1, flag OFF.

Неизменяемые ограничения: SOS и координация бесплатны; платёж не меняет права и приоритет; нет целевых сборов; у кейса один основной ответственный; сервер управляет доступом и переходами; точные данные и фото закрыты; отсутствие GPS/фото/адреса не запрещает валидный SOS; нет гарантии выезда или спасения; завершение имеет конкретный результат.

## 3. Порядок поставки

| Этап | Задачи | Наблюдаемый результат |
|---|---|---|
| P0 | ASOS-001–006 | Приложение запускается на Android/iOS; карта, ручной пин и сохраняемый черновик; проверены нативные интеграции либо документированы конкретные блокеры |
| P1 | ASOS-007–011 | Локальный монорепозиторий, API-контракт, auth, staff MFA, migrations и CI |
| P2 | ASOS-012–016 | Черновик → вход → один реальный кейс в БД → безопасная карта/список/карточка; дубли и уточнения |
| P3 | ASOS-017–021 | Проверка помощника → атомарное принятие → приватная связь → результат; release и блокировки |
| P4 | ASOS-022–024 | Внутренние уведомления и push, повторные попытки, отсутствие отклика и операторская очередь |
| P5 | ASOS-025–027 | Закрытые фотографии, обработка, жалобы и действующая модерация |
| P6 | ASOS-028–029 | Удаление данных, законченные мобильные сценарии, accessibility и проверка на устройствах |
| P7 | ASOS-030–031 | Разовая поддержка и восстановление обработки покупок |
| P8 | ASOS-032–035 | Эксплуатационная проверка и два отдельных допуска: M0 и M1 |
| Отдельно | ASOS-036 | Подписка, только после отдельного допуска |

**Первый рабочий результат:** ASOS-001–004 — на Android и iOS выбрать место вручную, заполнить минимальный SOS-черновик, закрыть приложение, снова открыть и увидеть сохранённые данные. Отказ GPS и карты проверяется отдельно. Это локальный черновик, ещё не опубликованный SOS.

**Первый сценарий с backend:** ASOS-012–015 — гость сохраняет черновик, проходит email-вход через локальный Mailpit, публикует кейс без фото, видит его карточку; повтор после потери ответа возвращает тот же case ID.

**Первый полный цикл координации:** P3 + P4 — проверенный помощник получает доступную ему заявку, один выигрывает конкурентное принятие, участники общаются, фиксируется результат; отдельно демонстрируется отсутствие кандидатов/отклика. Пилот разрешён только после остальных требований M0.

### Зависимости, которые нельзя откладывать

1. Public/private DTO, полевой доступ и безопасный геопоиск создаются до публичной выдачи кейсов.
2. Таблицы событий и outbox, запись в одной транзакции нужны в ASOS-013/018/019. P4 реализует обработку и доставку уже сохранённых событий.
3. Аудит, scope региона и проверки служебных ролей входят в P1. Админские экраны добавляются вместе с соответствующей функцией.
4. Блокировка пары и отзыв доступа входят в P3; полная очередь жалоб и медиа-модерация — в P5.
5. i18n, базовые UI tokens, обработка ошибок и lifecycle закладываются с первого мобильного экрана. P6 завершает и проверяет их.
6. Удаляемость приватных данных учитывается в каждой миграции. Полный cleanup — P6, доказательство восстановления с журналом удалений — P8.
7. P7 не блокирует закрытый M0. Проверка оплаты начинается как небольшой spike в P0, чтобы рано выявить ограничения.
8. Контракты и миграции меняет один владелец задачи. По умолчанию задачи выполняются последовательно с учётом зависимостей; этот план не запускает параллельных агентов.

## 4. Задачи P0 — начать здесь

### ASOS-001 — Подготовить проект и проверить среду

- Требования: §2.3, §11, §18; AC-35. Зависимости: нет.
- Результат: минимальные рабочие соглашения и реестр доступного окружения, без продуктовой реализации.
- Файлы: AGENTS.md, README.md, .gitignore, docs/progress.md, docs/compatibility.md, docs/test-evidence/p0-environment.md.
- Проверить фактические версии macOS/Xcode/SDK/JDK/Gradle/Go/Node/Docker, наличие симуляторов/эмуляторов и доступных устройств; не считать установленный SDK доказательством рабочей сборки. Локальный Git и private remote уже создаются отдельным разрешённым bootstrap; не создавать их повторно. Production и store publication не входят.
- Готово: записаны результаты проверок, неизвестное отделено от отсутствующего; AGENTS.md ссылается на ТЗ и DoD. Следующая задача — ASOS-002.
- Внешние данные: наличие Apple team, Firebase, MapTiler и store console отмечается как проверено/не проверено/недоступно; секреты в документы не помещаются.

### ASOS-002 — Совместимая KMP-основа на двух платформах

- Требования: §2.3, §14.1, P0; AC-35. Зависит от: ASOS-001.
- Файлы: mobile/settings.gradle.kts, mobile/build.gradle.kts, mobile/gradle/libs.versions.toml, mobile/gradlew, mobile/gradlew.bat, mobile/gradle/wrapper/gradle-wrapper.properties, mobile/composeApp/build.gradle.kts, mobile/composeApp/src/commonMain/kotlin/animalsos/App.kt, mobile/iosApp/iosApp.xcodeproj/project.pbxproj, docs/compatibility.md.
- Контракт: shared UI/state и тонкие платформенные адаптеры. Утвердить Kotlin/Compose/Ktor/Room/KSP/MapLibre/AGP/Gradle/JDK/Xcode как проверяемую матрицу; стабильные версии, без latest. Временные dev identifiers не выдавать за утверждённые store IDs.
- Проверка: реальные Gradle/Xcode targets обнаружить и записать после генерации проекта; Android build/run, iOS simulator build/run, по возможности device build/run. Зафиксировать различия между simulator, device build и запуском на физическом устройстве.
- Готово: один shared экран запускается на обеих платформах; сохранены окружение, команды и ограничения. Непроверенную платформу не помечать pass.

### ASOS-003 — Карта, ручная точка и отказ провайдера

- Требования: INV-07, FR-REPORT-01/02, §7; AC-02/03. Зависит от: ASOS-002.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt, mobile/composeApp/src/commonMain/kotlin/animalsos/location/LocationProvider.kt, mobile/composeApp/src/commonMain/kotlin/animalsos/report/LocationPicker.kt; соответствующие adapters в androidMain/iosMain; docs/test-evidence/p0-map.md.
- Контракт: SDK-типы остаются за AnimalMap; lat/lon именованные; выбранную точку подтверждает пользователь. MapTiler client key отдельно от server credentials.
- Проверка: карта/атрибуция, жесты, ручной pin, отказ GPS, ошибки/недоступность тайлов, ввод валидных координат без карты; Android и iOS.
- Готово: координаты можно выбрать и подтвердить без GPS; сбой карты оставляет работающий ручной путь и понятную ошибку.
- Блокер реальной интеграции: MapTiler dev key и разрешённое окружение. Локальный fixture проверяет UI, но не закрывает provider gate. При несовместимости — ADR о native MapLibre adapter до массовой реализации UI.

### ASOS-004 — Room-черновик с восстановлением

- Требования: §4.2, §9.4, §14.2; AC-01/02/03 частично. Зависит от: ASOS-002, ASOS-003.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/drafts/Draft.kt, DraftRepository.kt, DraftDatabase.kt, DraftDao.kt в том же каталоге; platform database builders; mobile/composeApp/schemas/; platform backup configuration.
- Данные: client_request_id, поля формы, подтверждение точки, observed_at, локальное состояние/время активности; никаких session tokens в Room. Очистка по logout/ручному удалению и TTL; исключение приватного черновика из cloud backup.
- Проверка: убийство процесса и перезапуск, offline, смена экрана, повторное открытие, изменение аккаунта/точки, старое наблюдение; тесты DAO и UI state.
- Готово: поля и client_request_id сохраняются; незавершённая отправка не отображается как публикация. Полный AC-01 подтверждается после ASOS-015.

### ASOS-005 — Native push proof

- Требования: §6, §14.1, P0; AC-16/17/35 частично. Зависит от: ASOS-002.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/push/PushRegistration.kt, platform push adapters, mobile/docs/platform-adapters.md, docs/test-evidence/p0-push.md.
- Контракт: permission, получение/обновление token, безопасный payload, обработка перехода; backend registration/delivery — ASOS-023.
- Проверка: Android и iOS, foreground/background/cold start, отказ разрешения. Реальный FCM/APNs proof требует конфигурации проектов, signing и тестовых устройств.
- Готово: подтверждена реальная native интеграция либо записан точный blocker и перечень непроверенных сценариев. Dev adapter не считается доказательством push.
- Внешние push на реальные устройства выполняются только при отдельном разрешении владельца, как требует §18.1; в текущую задачу анализа они не входят.

### ASOS-006 — StoreKit/Play Billing proof

- Требования: §10, P0; AC-29/30/32/35 частично. Зависит от: ASOS-002.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/support/SupportBilling.kt, platform billing adapters, docs/test-evidence/p0-billing.md.
- Контракт: catalog, pending/cancelled/verified/failed, unfinished transaction recovery; production flags OFF. Никакой зависимости rescue-модулей от покупки.
- Проверка: локальная StoreKit testing configuration отдельно от App Store sandbox; Play test track/license tester отдельно от unit fake. Отметить реальные доступы/товары/устройства, необходимые для каждого.
- Готово: минимальная интеграция доказана либо оформлен blocker. Финальный ledger/finish/consume — P7. Отсутствие billing credentials не блокирует M0.
- Не входит: реальные списания, публикация приложения, создание платных аккаунтов или включение monthly support.

**Gate P0:** карта и Room проверены на обеих платформах до массовой реализации UI. Для native push/billing у каждого сценария есть evidence либо конкретный blocker. При блокере продолжается независимая backend/contract работа; P0 и соответствующий release gate не объявляются полностью пройденными.

## 5. Задачи P1 — основа

### ASOS-007 — Локальный backend, БД, worker и admin shell

- Требования: §11, §16. Зависит от: ASOS-001.
- Файлы: backend/go.mod, backend/cmd/api/main.go, backend/cmd/worker/main.go, backend/internal/platform/{config,db,http,logging}/, backend/db/migrations/0001_extensions_regions.sql, backend/sqlc.yaml, infra/compose.dev.yaml, .env.example, Makefile, admin/package.json, admin/src/main.tsx.
- Данные: PostGIS и базовая схема service_regions; dev seed только DEMO. API/worker/config/health/readiness, Mailpit, явно именованные dev adapters; admin пока без закрытых данных.
- Проверка: локальный запуск/остановка, health, доступ к PostGIS, миграция чистой БД, отказ отсутствующей обязательной production-конфигурации.
- Готово: воспроизводимый dev start; проверены первые реальные make targets. Версии образов и пакетов закреплены.

### ASOS-008 — OpenAPI, права и правила конфликтов

- Требования: INV-08/10, §3, §12–13; AC-06/21/22/26/34/36. Зависит от: ASOS-007.
- Файлы: contracts/openapi.yaml, contracts/examples/, docs/adr/0001-api-and-access.md, docs/adr/0002-idempotency-and-refresh.md.
- Контракт: схемы и routes из приложения A, public/preaccept/participant/staff projections, field visibility, If-Match, idempotency, error codes, cursors, enum fallback, staff session/CSRF/MFA.
- Проверка: schema validation и положительные/отрицательные contract examples; запрещённые приватные поля не проходят public schema.
- Готово: endpoint и DTO описываются до соответствующего handler; определены replay после отзыва прав и refresh retry. Это не требование реализовать все endpoints сразу.

### ASOS-009 — Email auth и мобильная сессия

- Требования: §9.1, §14.1; AC-01/26. Зависит от: ASOS-002, ASOS-004, ASOS-008.
- Файлы: backend/internal/identity/, backend/db/migrations/0002_identity.sql, backend/db/queries/identity.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/auth/, SecureSessionStore platform adapters.
- Контракт: challenge/verify/refresh/logout, logout-all, GET/PATCH me; HMAC OTP, rate limits, rotating opaque tokens, reuse detection и безопасный retry; Terms/Privacy versions.
- Проверка: expiry, попытки/повторная отправка, neutral response, replay/races refresh, блокировка аккаунта, сохранение черновика через login; секреты не появляются в логах.
- Готово: реальный локальный код из Mailpit создаёт сессию; токены только в защищённом platform storage; self-role/verification escalation исключена.

### ASOS-010 — Staff MFA, региональные права и аудит

- Требования: §3, §9.1–2, §15; AC-26/34. Зависит от: ASOS-009.
- Файлы: backend/cmd/admin-bootstrap/main.go, backend/internal/admin/, backend/internal/identity/staff_sessions.go, backend/db/migrations/0003_staff_audit.sql, admin/src/auth/, admin/src/audit/.
- Контракт: admin auth/MFA routes из приложения A; HttpOnly Secure SameSite cookies, CSRF, step-up, role assignment, regional scope; исходные права не назначаются через public API.
- Проверка: bootstrap с владельцем указанного email, MFA enrollment/verification, logout, CSRF, чужой регион, revoked role, безопасный audit.
- Готово: staff shell работает через защищённую сессию, без permanent bootstrap bypass. Реальный initial admin email нужен перед созданием служебной учётки вне тестовой среды.

### ASOS-011 — Воспроизводимые проверки и CI

- Требования: §16.6, §17. Зависит от: ASOS-002, ASOS-008.
- Файлы: .github/workflows/ci.yml, Makefile, backend/tests/{integration,contract}/, admin тестовая конфигурация, mobile test configuration.
- Проверки: Go unit/integration с настоящим PostGIS, OpenAPI, migrations, sqlc drift, lint/format, dependency/secret scan, common tests и Android build, admin typecheck/build/tests; iOS на macOS runner при доступности.
- Готово: команды действительно запускаются локально; CI файл не считается успешным CI run без запуска. Недоступный iOS runner явно отражён.

## 6. Задачи P2 — опубликованный SOS

### ASOS-012 — Регионы, геоданные и справочные контакты

- Требования: §1.4, §7, §15; FR-REPORT-02, AC-02/03/22. Зависит от: ASOS-010, ASOS-011.
- Файлы: backend/internal/geo/, backend/db/migrations/0004_regional_contacts.sql, backend/db/queries/geo.sql, admin/src/regions/, admin/src/contacts/.
- Контракт: config/regions/regional-contacts/geo search/reverse и staff CRUD; PostGIS geography, named lat/lon, public-point policy, ограничение пилотной зоны.
- Проверка: перестановка lon/lat, границы полигона/радиуса, неизвестный регион, выключенная зона, geocoder timeout, просроченные контакты.
- Готово: место валидируется без geocoder; outside-region сохраняет черновик, публикация запрещена; контакты DEMO не выдаются за проверенные.

### ASOS-013 — Core case, идемпотентность и transactional outbox

- Требования: INV-05/07/08, FR-REPORT-01–05, §12–13; AC-04/05/06. Зависит от: ASOS-012.
- Файлы: backend/internal/cases/create.go, backend/db/migrations/0005_cases_idempotency_outbox.sql, backend/db/queries/cases.sql, backend/tests/integration/case_creation_test.go.
- Данные: cases, case_locations, case_private_details, case_events, idempotency_records, outbox_jobs. UNIQUE(author_id, client_request_id); case + event + outbox в одном pgx.Tx.
- Контракт: POST cases без photo IDs; 201 после commit. Один HTTP-key с другим телом — conflict; тот же client_request_id с изменённой первоначальной командой — явно определённый conflict, не скрытый update.
- Проверка: timeout после commit, конкурентный повтор, истёкший HTTP-idempotency при старом draft ID, rollback, без фото, неверное время.
- Готово: один кейс и одно логическое событие публикации; failure фото/email/push не участвует в core transaction.

### ASOS-014 — Безопасная выдача, карта и обновление

- Требования: INV-10, §3, §7, §13; AC-21/22/36. Зависит от: ASOS-013.
- Файлы: backend/internal/cases/{queries,projections,update}.go, backend/db/queries/case_search.sql, backend/tests/integration/case_access_test.go.
- Контракт: cases/me-cases/detail/events/PATCH; public bbox/radius/sort/clusters используют public point; private no-store; versioned updates.
- Проверка: matrix доступа, IDOR, bbox probing, limit/zoom_in_required, pagination ties, stale version, private idempotency replay после отзыва.
- Готово: public ответ не содержит имён, свободного текста, фото, точной точки/дистанции; авторское изменение точки добавляет event и версию.

### ASOS-015 — Сквозная мобильная публикация

- Требования: US-01/03, §4.8, §14; AC-01–06/21/22. Зависит от: ASOS-014.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/{report,cases,nearby}/, API client и Room draft mapping, common/platform tests.
- Контракт: draft → login → core create → подтверждённая карточка, карта/список, мои заявки; consistent client_request_id, submitting/retry_needed и безопасный cache.
- Проверка: полный Android/iOS flow без GPS и фото, недоступная карта, потерянный ответ, kill/restart, outside-region; retry не создаёт дубль.
- Готово: first backend milestone из §3 воспроизводится с локальным API и БД. Уведомления пока не выдаются за доставленные.

### ASOS-016 — Дубли, follow и дополнительные наблюдения

- Требования: US-02, §3.2, §12; AC-24/21/22. Зависит от: ASOS-015.
- Файлы: backend/internal/cases/duplicates.go, backend/db/migrations/0006_follows_observations.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/cases/DuplicateSuggestion.kt.
- Контракт: possible-duplicates/follow/observations; кандидаты для пользователя только по public projection; private_note без расширения прав.
- Проверка: это другой случай → отдельная публикация; follow не открывает чужой чат/координаты/медиа; отписка и idempotent повтор.
- Готово: эвристика не объединяет кейсы автоматически. Staff merge и terminal history завершаются в ASOS-019.

## 7. Задачи P3 — помощники и координация

### ASOS-017 — Профиль помощника и ручная проверка

- Требования: US-04, §3, §6; AC-08/26. Зависит от: ASOS-014.
- Файлы: backend/internal/responders/, backend/db/migrations/0007_responders.sql, admin/src/responders/, mobile/composeApp/src/commonMain/kotlin/animalsos/responders/.
- Контракт: application/profile/responder-cases, staff review; verification отдельно от capabilities, organization и availability; отсутствие фонового tracking.
- Проверка: нельзя подтвердить себя, reviewer ограничен регионом, wildlife требует компетенций, pause не отнимает уже взятый кейс.
- Готово: заявка помощника проходит реальное staff-решение и получает подходящую preaccept-проекцию.

### ASOS-018 — Конкурентное claim/release

- Требования: INV-08/09, US-05, §13.4; AC-07–10/21. Зависит от: ASOS-017, ASOS-013.
- Файлы: backend/internal/cases/{claim,release}.go, backend/db/migrations/0008_assignments.sql, backend/tests/integration/claim_race_test.go, мобильные действия карточки.
- Контракт: eligibility повторно проверяется в согласованной транзакции; unique active assignment; case/event/outbox едины. Release отзывает доступ и увеличивает dispatch_generation.
- Проверка: 20 реальных конкурирующих транзакций, claim своего кейса, неподходящий/заблокированный помощник, роль изменена во время гонки, timeout/retry, private replay после release.
- Готово: один success, остальные conflict без приватных данных; история назначений сохранена; UI показывает серверный результат.

### ASOS-019 — Переходы, результаты и операторская координация

- Требования: INV-05/06/11, §5; AC-11/12/36. Зависит от: ASOS-018, ASOS-016.
- Файлы: backend/internal/cases/{transitions,events,outcomes}.go, backend/internal/admin/cases.go, admin/src/cases/, mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseTimeline.kt.
- Контракт: progress/complete/cancel/reopen-request/events; staff assign/release/reopen/merge. Expected version, reason, outcome_note и audit обязательны где применимо.
- Проверка: таблица допустимых переходов, повтор progress, закрытие снимает назначение, handover не становится «спасён», автор не перезаписывает результат ответственного.
- Готово: цельный цикл open → accepted → in_progress → completed, причины отказа/отмены, ограниченный post-close summary; merge не сливает приватные чаты.

### ASOS-020 — Приватный текстовый чат

- Требования: §3, §13, §14.2; AC-21/25. Зависит от: ASOS-019.
- Файлы: backend/internal/messaging/, backend/db/migrations/0009_messages.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/messaging/.
- Контракт: GET/POST messages, client_message_id, cursor(sent_at,id), foreground polling, plain text, outbox без тела чата.
- Проверка: повтор после timeout, одинаковые timestamps, смена назначения, закрытие/background, forbidden, staff read только по обоснованной задаче с аудитом.
- Готово: одно сообщение на повтор команды; бывший ответственный не читает и не отправляет; локальный message draft не уходит после отзыва доступа.

### ASOS-021 — Блокировка пары и отзыв доступа

- Требования: §8.5, §9.2; AC-23/21. Зависит от: ASOS-020.
- Файлы: backend/internal/moderation/blocks.go, backend/db/migrations/0010_blocks.sql, backend/tests/integration/block_assignment_test.go, мобильное действие блокировки.
- Контракт: POST/DELETE blocks; активное назначение снимается атомарно, кейс возвращается в open, operator event и новая dispatch generation сохраняются.
- Проверка: гонки block/claim/message, отложенная доставка заблокированного сообщения, idempotency, старые media/session rights.
- Готово: прямая связь прекращена; SOS остаётся доступен для альтернативной помощи. Unblock сам по себе не возвращает старое назначение.

## 8. Задачи P4 — доставка и отсутствие отклика

### ASOS-022 — Worker, внутренний inbox и повторная обработка

- Требования: §6.3; AC-15/17. Зависит от: ASOS-019, ASOS-011.
- Файлы: backend/internal/notifications/, backend/internal/platform/jobs/, backend/db/migrations/0011_notifications.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/notifications/.
- Контракт: leases, SKIP LOCKED, backoff/jitter, dedup, dead-letter; notifications сохраняются независимо от push; GET notifications/read.
- Проверка: kill после lease и после side effect, lease expiry, duplicate job, stale dispatch generation, отмена/закрытие до обработки.
- Готово: inbox не теряется и не дублируется; внешние вызовы вне DB-lock; описана at-least-once семантика.

### ASOS-023 — Device registry, FCM/APNs и deep links

- Требования: §6.2–3, §14; AC-16/17/35. Зависит от: ASOS-005, ASOS-022, ASOS-021.
- Файлы: backend/internal/notifications/{devices,fcm,delivery}.go, backend/db/migrations/0012_devices.sql, mobile platform push adapters и deep-link router.
- Контракт: POST/DELETE devices, token refresh/unbind on logout, безопасный payload, TTL по типу события, eligibility перед отправкой.
- Проверка: foreground/background/cold start на обеих платформах, поздний push, revoked token, denied permission, чужая/удалённая карточка.
- Готово: deep link получает актуальные данные; provider accepted не отображается как прочтение/выезд. Реальные отправки — только в разрешённом тестовом контуре.

### ASOS-024 — No-response flow и служебные очереди

- Требования: US-06, §6, §15; AC-13/14. Зависит от: ASOS-023, ASOS-017.
- Файлы: backend/internal/notifications/escalation.go, backend/db/migrations/0013_operator_tasks.sql, admin/src/{queues,jobs,contacts}/, карточка response_state.
- Контракт: no-candidates/no-response отдельно от case status; конфигурируемые 15/60 минут; контакты, stale jobs и ручной requeue.
- Проверка: fake clock + real DB для дедлайнов, кейс уже принят, нет квалифицированных кандидатов, pause, истёкший контакт, повтор задания.
- Готово: оператор видит проблему, автор получает честный статус и справку; радиус/компетенции сами не расширяются.

## 9. Задачи P5 — фотографии и модерация

### ASOS-025 — Private upload и проверенная производная

- Требования: §8.1–3, §12; AC-18–20. Зависит от: ASOS-022, ASOS-010.
- Файлы: backend/internal/media/{uploads,processor,storage}.go, backend/db/migrations/0014_media.sql, backend/tests/integration/media_pipeline_test.go, infra/media-worker.Dockerfile.
- Сначала малый libvips/build spike с fixtures; затем upload session → private quarantine → idempotent complete → immutable final. Ограничения формата/байтов/пикселей/ресурсов, EXIF stripping после orientation.
- Проверка: повреждённые файлы, неверный magic, превышение лимитов, overwrite quarantine после complete, чужой upload, удаление аккаунта/кейса во время обработки.
- Готово: ошибка медиа не меняет core SOS; проверенный final не подменяется; raw удаляется по TTL. R2 proof отдельно от локального S3-compatible/fake adapter.

### ASOS-026 — Авторизованный доступ и мобильный media viewer

- Требования: INV-10, §3, §8.4; AC-21/34. Зависит от: ASOS-025, ASOS-018, ASOS-021.
- Файлы: backend/internal/media/access.go, mobile/composeApp/src/commonMain/kotlin/animalsos/media/, platform PhotoPicker/Camera adapters.
- Контракт: media access/delete, short GET до 60 секунд, extreme/staff stream с auth, explicit reveal; HEIC → JPEG/PNG до upload; no public original/cache.
- Проверка: preaccept eligibility, revoked assignment, чужой регион, hidden/deleted media, expired URL, cache clear, фото permissions на Android/iOS.
- Готово: публичная карта всегда без фотографий; restricted content за непрозрачной заглушкой; TTL уже выданной ссылки честно учитывается.

### ASOS-027 — Жалобы, модераторские решения и queue UI

- Требования: §8.5, §15; AC-23/24/34. Зависит от: ASOS-026, ASOS-020, ASOS-021.
- Файлы: backend/internal/moderation/{reports,decisions}.go, backend/db/migrations/0015_reports.sql, admin/src/moderation/, мобильная форма жалобы.
- Контракт: reports на case/media/message/user; staff hide/restrict/remove/warn/suspend, reason/audit и безопасный ответ заявителю; обращение по ошибочному решению.
- Проверка: одна жалоба не закрывает кейс; отсутствие regional access, CSRF/step-up, корректная координация после account suspension.
- Готово: оператор может обработать нарушение и сохранить возможность помощи; решения и доступ к raw content аудируются.

## 10. Задачи P6 — готовность мобильного M0

### ASOS-028 — Удаление аккаунта и retention

- Требования: §9.3–4, §14.2; AC-27/28 частично. Зависит от: ASOS-027, ASOS-024.
- Файлы: backend/internal/identity/deletion.go, backend/internal/platform/retention/, backend/db/migrations/0016_deletion.sql, mobile account-deletion flow, admin/src/deletion/, admin/src/public/AccountDeletionPage.tsx.
- Контракт: fresh-auth deletion, публичная веб-страница запроса через собственную авторизацию; немедленно отозвать сессии/tokens, снять назначение, оператору — безопасная задача; cleanup и отдельный журнал удаления/отзывов для restore.
- Проверка: активный собственный/взятый кейс, повтор, поздний media worker, исходящие jobs, event payload, логирование, TTL, исключения ledger.
- Готово: удаление не требует закрыть кейс или написать в поддержку; job и сроки наблюдаемы. Полный restore evidence — ASOS-032.

### ASOS-029 — Полный мобильный цикл и доступность

- Требования: §4.8, §14; AC-01–28 по соответствующим сценариям, AC-32 при OFF, AC-33/35/36. Зависит от: ASOS-028, ASOS-015, ASOS-016.
- Файлы: shared navigation/design/resources, common/platform UI tests, docs/test-evidence/m0-device-scenarios.md.
- Результат: все M0-экраны, en resources и bg для предполагаемого пилота; состояния loading/empty/error/offline/conflict/access-revoked; font scaling, VoiceOver/TalkBack, lifecycle polling, stale cache, privacy/terms ссылки.
- Проверка: реальные Android/iOS сценарии, permissions, accessibility, рестарт, network failures; переводы и тексты политики не выдавать за утверждённые.
- Готово: комплект экранов §14.4 для M0 работает с API; оплаты при OFF нет; итоговый checklist связывает AC с evidence, а не только screenshot.

## 11. Задачи P7 — разовая поддержка

### ASOS-030 — Серверная проверка покупки и ledger

- Требования: INV-01–04, §10.3; AC-30/31. Зависит от: ASOS-006, ASOS-009, ASOS-008.
- Файлы: backend/internal/support/, backend/db/migrations/0017_support.sql, backend/tests/integration/support_ledger_test.go.
- Контракт: support config/transactions, store proof, evidence_status, UNIQUE(store, transaction_ref); никакого client amount/success как доказательства.
- Проверка: forged/replayed proof, store unavailable, duplicate callbacks, невалидное окружение/product ID; отрицательный тест отсутствия влияния на rescue.
- Готово: верифицированные записи отделены от client_reported; обработка purchase не зависит от необязательной аналитики.

### ASOS-031 — Checkout, recovery и sandbox acceptance

- Требования: §10; AC-29–32/35. Зависит от: ASOS-030, ASOS-015.
- Файлы: mobile/composeApp/src/commonMain/kotlin/animalsos/support/, native billing adapters, docs/test-evidence/store-sandbox.md.
- Контракт: localized store price, consumable tiers, pending/cancelled/failed/success, unfinished transaction startup recovery; finish/consume только после корректной обработки.
- Проверка: sandbox Android/iOS, restart после store success до backend ответа/finish, потеря сети, повтор callbacks, недоступный каталог, monthly OFF.
- Готово: повторная разовая покупка работает без двойного ledger/ложного успеха; sandbox не объявлен store approval; M0 доступен при полностью выключенной оплате.

## 12. Задачи P8 — эксплуатация и допуски

### ASOS-032 — Окружение, backup и настоящий restore drill

- Требования: §16; AC-28/35. Зависит от: ASOS-028, ASOS-024, ASOS-011.
- Файлы: infra/compose.prod.yaml, infra/Caddyfile, infra/scripts/{backup,restore,migrate}/, docs/runbooks/, docs/test-evidence/restore-drill.md.
- Результат: TLS/config/secrets, readiness/resource limits, safe logs/metrics, зашифрованный независимый backup, стратегия R2 objects, журнал удалений/отзывов вне восстанавливаемого старого snapshot.
- Проверка: восстановить из реального тестового backup в изолированное окружение; применить журнал, держать исходящие email/push выключенными до проверки; измерить RPO/RTO.
- Готово: удалённые данные/права не воскресают; подтверждены RPO ≤24 ч и RTO ≤4 ч на тестовом окружении либо явно записано отклонение. Развёртывание production требует отдельного разрешения.

### ASOS-033 — Нагрузка, отказы и эксплуатационные ограничения

- Требования: §16.3–6, §17. Зависит от: ASOS-032, ASOS-029.
- Файлы: backend/tests/load/, docs/test-evidence/performance.md, docs/runbooks/provider-failure.md, docs/runbooks/key-rotation.md.
- Проверка: профиль 10k/1k cases, 500 responders, 50 active clients, 10 write RPS; reads p95 <700 ms, create/claim <1 s, внутренний lag p95 <10 s. Проверить фактическое окружение, polling, external-provider failures, budget flags, DB/worker recovery.
- Готово: измерения и ограничения воспроизводимы; privacy/claim корректность сохраняется под нагрузкой; стоимость не объявлена заранее гарантированной.

### ASOS-034 — Приёмка закрытого пилота M0

- Требования: §19.1; все M0 AC, включая AC-35. Зависит от: ASOS-033.
- Файлы: docs/release/m0-checklist.md, docs/progress.md, docs/test-evidence/m0-acceptance.md.
- Проверка: реальная сеть помощников/оператор, границы/часы/контакты, рабочий email/FCM/R2/MapTiler, device E2E, moderation/deletion/restore, отсутствие DEMO и bypass в сборке.
- Готово: каждый gate имеет evidence/ответственного; незакрытый gate оставляет пилот не допущенным. Оплата OFF разрешена.
- Не входит: отправка приглашений, настоящих SOS или уведомлений, публикация и production deploy без отдельного поручения владельца.

### ASOS-035 — Приёмка M1 и пакет для публикации

- Требования: §19.2; AC-29–32 плюс M0. Зависит от: ASOS-034, ASOS-031.
- Файлы: docs/release/m1-checklist.md, docs/release/store-metadata.md, docs/release/privacy-inventory.md.
- Проверка: sandbox evidence, policy/UGC/Terms и data disclosures, публичная deletion page, identifiers/assets/rights, актуальные target SDK/Xcode, review roles, monthly flag, owner approval.
- Готово: подготовлен проверяемый release package; непроверенные store/legal/device пункты явно открыты. Отправка/публикация — отдельное действие по разрешению, не автоматический результат плана.

### ASOS-036 — Условная ежемесячная поддержка

- Требования: M1-G, §10.4. Зависит от: ASOS-035 и отдельного решения владельца.
- Файлы: отдельный ADR продукта, расширение contracts/openapi.yaml и support adapters/ledger, docs/test-evidence/subscriptions.md.
- До реализации: согласовать ценность предложения, условия сторов и жизненный цикл; затем restore, auto-renew/cancel/grace/hold/expire/refund, verified server events и защита от повторной подписки.
- Готово: отдельный gate пройден на обеих платформах. До этого monthly OFF; задача не увеличивает обязательный объём M0/M1.

## 13. Уточнения до соответствующих задач

Это не блокеры начала P0. Ответы на них не подменяются разрешениями или утверждениями о готовности интеграций.

| Вопрос | Когда закрыть | Как поступать до решения |
|---|---|---|
| Может ли помощник в paused вручную принять новую заявку? В §6 явно описано влияние pause на рекомендации, а полный canClaim контракт не выделен | ASOS-008/017, до реализации claim | Разделить notification eligibility и authorization; записать выбранное поведение в ADR |
| Что делать с активным назначением при suspension проверки/компетенции помощника? | ASOS-008/018/027 | Отдельно описать отзыв новых прав и передачу действующей координации; не оставить «зависшую» ответственность |
| Перенос автором точки принятого кейса за пределы текущего региона/компетенции | ASOS-008/014/019 | Определить необходимость операторского решения и переоценки доступа; не сохранить прежний доступ случайно |
| Возможные дубли: 300 м при public grid около 500 м | ASOS-008/016 | Пользовательская выдача и её пороги только по public point; принятую потерю точности эвристики записать, staff exact search отдельно под аудитом |
| Реальные accounts/keys/devices/store IDs | По мере ASOS-003/005/006/025/031 | Назвать отсутствующий ввод и точный незакрытый test; independent dev adapter work продолжается |
| Пилот, оператор, сеть помощников, проверенные контакты, документы, бренд | До ASOS-034/035 | Использовать DEMO и defaults ТЗ; не считать Бургас или публичные контакты утверждёнными |

## 14. Проверка и доказательства

После документационного bootstrap по-прежнему отсутствуют Makefile, Gradle wrapper, Xcode project, Go module и CI. Команды сборки этого проекта не запускались и не придуманы для отчёта.

В ASOS-007/011 создать и реально проверить предусмотренные ТЗ targets: make dev-up, make db-migrate, make test-backend, make test-integration, make lint, make contract-check, make admin-check. Это **будущие команды**, пока они не существуют. Mobile команды фиксируются после ASOS-002 по фактическим Gradle targets и Xcode scheme.

Для каждой задачи сохранять в docs/test-evidence/: дату, commit/состояние файлов, окружение, команду, результат, ограничения. Device evidence отдельно от build; sandbox отдельно от store approval; fake adapter отдельно от provider proof. Не повторять успешно пройденную проверку неизменённого поведения без причины.

Для критичных сценариев тест должен ловить отсутствие поведения: concurrent claim, idempotency, приватные проекции, worker crash/recovery, медиа-подмена, отзыв прав/удаление и purchase recovery. Основной интеграционный слой использует настоящий PostgreSQL/PostGIS.

### Трассировка критериев приёмки

| AC | Основные задачи доказательства |
|---|---|
| AC-01 | ASOS-004, ASOS-009, ASOS-015 |
| AC-02, AC-03 | ASOS-003, ASOS-012, ASOS-015 |
| AC-04, AC-05, AC-06 | ASOS-013, ASOS-015 |
| AC-07, AC-08, AC-09, AC-10 | ASOS-017, ASOS-018 |
| AC-11, AC-12 | ASOS-019 |
| AC-13, AC-14 | ASOS-024 |
| AC-15 | ASOS-022 |
| AC-16, AC-17 | ASOS-005, ASOS-022, ASOS-023 |
| AC-18, AC-19, AC-20 | ASOS-025 |
| AC-21 | ASOS-014, ASOS-018, ASOS-020, ASOS-026 |
| AC-22 | ASOS-012, ASOS-014, ASOS-016 |
| AC-23 | ASOS-021, ASOS-027 |
| AC-24 | ASOS-016, ASOS-019 |
| AC-25 | ASOS-020 |
| AC-26 | ASOS-009, ASOS-010, ASOS-017 |
| AC-27 | ASOS-028 |
| AC-28 | ASOS-032 |
| AC-29, AC-30, AC-31 | ASOS-006, ASOS-030, ASOS-031 |
| AC-32 | ASOS-029 при OFF; ASOS-031 для M1 |
| AC-33 | ASOS-029 |
| AC-34 | ASOS-010, ASOS-026, ASOS-027 |
| AC-35 | ASOS-001–006, ASOS-023, ASOS-025, ASOS-031, ASOS-034/035 |
| AC-36 | ASOS-014, ASOS-019 |

## Приложение A. Предлагаемый контракт для ASOS-008

Это схема для планирования, не готовый OpenAPI и не реализованные routes. Префикс всех API routes — /api/v1. До реализации каждого endpoint в contracts/openapi.yaml добавляются точные required/nullable, ограничения, ошибки, request/response examples и auth. Поля и enum из ТЗ имеют приоритет; предлагаемые ниже дополнительные имена закрепляются в ASOS-008.

Общие типы: Id = UUID; Instant = UTC ISO 8601; Point = {lat:number[-90,90], lon:number[-180,180]}; Cursor = непрозрачная строка без приватных полей. Page<T> = {items:T[], next_cursor:Cursor|null}; list default 30/max 100, геопоиск отдельно до 500 элементов с zoom_in_required. Входные client IDs не назначают права. Response DTO не совпадают с DB structs.

Общие команды: Versioned = If-Match/expected_version; Idempotent = Idempotency-Key с hash тела и current-access проверкой replay; StaffAction = {reason:string} + Versioned для изменяемого кейса. Reason и free text приватны по умолчанию. Error = {error:{code,message_key,request_id,field_errors:[{field,code}],retry_after_seconds:number|null}}. Успех удаления/выхода может быть 204 без DTO.

### A1. Основные DTO

| DTO / команда | Поля и границы доступа |
|---|---|
| PublicConfig | flags, public limits, enabled regions, terms_version, privacy_version; никаких keys/server secrets |
| ServiceRegion | id, name, polygon, enabled, timezone, operator_hours, locale; public policy subset |
| RegionalContact | id, region_id, category/capability, organization/name, phone/URL, hours, verified_at, expires_at; отображать просроченность |
| GeoSearchRequest / GeoReverseRequest | query + region/locale, либо Point; ограничения частоты/длины и цели обработки |
| GeocodeResult | provider reference, display label, Point, accuracy если известна; private request/response не логировать |
| EmailChallengeRequest / EmailChallenge | email, locale → challenge_id, expires_at, resend_after; neutral response |
| EmailVerifyRequest | challenge_id, code, terms_version, privacy_version; сведения о показанных документах фиксируются сервером |
| MobileSession / RefreshRequest | opaque access_token, refresh_token, expiries; refresh request с отдельным retry key; tokens только мобильному auth endpoint |
| Me / UpdateMe | id, display_name, locale, account state, безопасные признаки ролей; update только разрешённые display_name/locale/contact поля, без role/verification |
| PublicCase | id, animal_type, situation, public status, observed_at/updated_at, public point|null, public_area; без свободного текста, фото, private event/sequence, точной дистанции |
| PreacceptCase | PublicCase + разрешённые structured observations/urgency, приблизительная дистанция по public point, права доступных действий; media descriptor только через отдельный access request |
| ParticipantCase | case id/version, status/response state, observations, exact location, private details, active assignment и contact только по consent; current-access на каждый запрос |
| ClosedCaseSummary | безопасный краткий outcome/history, без новых exact/media/chat grants; отдельный срок read-only доступа бывшего ответственного |
| CreateCase | client_request_id, animal_type, situation, observations, urgency, observed_at, location{lat,lon,source,accuracy_m?}, private_landmark?, description?, reporter_is_nearby; без media IDs |
| UpdateCase | Versioned + разрешённые авторские fields; меняемое подмножество зависит от состояния; coordinates → event |
| ClaimCase / ReleaseCase | Versioned + Idempotent; claim не принимает responder_id, release требует reason; ответ — текущая разрешённая карточка |
| ProgressCase | Versioned + Idempotent + event type из разрешённого набора; повтор не плодит историю |
| CompleteCase / CancelCase | Versioned + Idempotent + outcome/outcome_note либо cancel_reason/note; правила ролей из §5 |
| ReopenRequest | reason и оспариваемый результат/наблюдение; не непосредственная смена status |
| CaseEvent | id, type, actor label только при праве, created_at, разрешённый payload; private reference не выходит в public projection |
| Follow / Observation | case id; observation: structured facts, observed_at, private_note?; ответ не добавляет participant rights |
| ResponderApplication / ResponderProfile | имя/organization, contact для проверки, area_center/radius, animal types, capabilities requested, availability; approved capabilities только в read response |
| CaseMessage / SendMessage | id, sender, sent_at, plain_text; команда client_message_id/plain_text; только текущим участникам, staff по основанию |
| DeviceRegistration / Device | device_id, platform, provider_token, locale → id/state; связь только с текущим пользователем |
| Notification | id, event/type, безопасный case reference/payload, created_at/read_at; без точной точки, фото, телефона и текста сообщения |
| UploadRequest / UploadSession | заявленные type/size → id, short PUT URL, required headers, expires_at, limits; quota/ownership до выдачи |
| CompleteUpload / MediaState | idempotent команда завершения → media id, processing_state, sensitivity, moderation_state; raw/final bucket keys не клиентские идентификаторы |
| MediaAccess | short GET descriptor либо authenticated stream descriptor, expires_at, content type; решение зависит от текущего права/состояния, no-store |
| ReportRequest / ReportReceipt | target type/id, reason, private explanation → id/status; content другого участника не возвращать |
| BlockRequest / BlockResult | blocked_user_id → block state и разрешённое состояние затронутого кейса, без чужих данных |
| DeletionRequest / DeletionStatus | fresh auth proof, confirmation → request id/status, requested_at, раскрытые сроки/исключения; staff summary без raw content |
| SupportConfig | enabled flags, platform product IDs; localized checkout prices берутся из магазина |
| SupportTransactionRequest / SupportTransaction | store, product_id, signed proof/purchase token → id, evidence_status, processing state; amount не принимается как доверенное доказательство |

### A2. Admin routes и DTO

Везде staff auth, server-side role/region policy и безопасный audit. Изменения защищены CSRF; критичные действия требуют свежего MFA. Объектный scope проверяется независимо от region_id в запросе. Staff не получает универсальный публичный CRUD над таблицами.

| Route | Request / response |
|---|---|
| POST /admin/auth/email/challenge | EmailChallengeRequest → EmailChallenge; одинаковая внешняя форма для неизвестного/неслужебного адреса |
| POST /admin/auth/email/verify | EmailVerifyRequest → StaffLoginState{mfa_required,enrollment_required}; только короткая preauth cookie, без полного staff-доступа |
| POST /admin/auth/mfa/enroll; POST /admin/auth/mfa/verify | свежая preauth/enrollment session; enrollment → TOTP setup secret/recovery material, одноразово и no-store; verify{code} → StaffSession{user,role,regions,expires_at,csrf_token}, cookie |
| POST /admin/auth/step-up; POST /admin/auth/logout; GET /admin/me | свежий фактор → expiry step-up; logout 204; me → StaffSession без reusable secrets |
| GET /admin/cases; GET /admin/cases/{id} | фильтры region/status/urgent/unassigned/stale/cursor → Page<StaffCaseSummary>; detail → StaffCase, private данные только при необходимости с audit |
| POST /admin/cases/{id}/assign | StaffAction + responder_id → ParticipantCase/StaffCase; server eligibility и один active assignment |
| POST /admin/cases/{id}/release, /progress, /complete, /cancel, /reopen | StaffAction + соответствующая команда lifecycle → актуальный StaffCase; те же domain invariants |
| POST /admin/cases/{id}/merge | StaffAction + target_case_id + expected versions обоих кейсов → MergeResult{source,target}; исходный cancelled/duplicate, чаты не сливаются |
| GET /admin/responders; GET /admin/responders/{id}; POST /admin/responders/{id}/review | очередь → Page<ResponderReviewItem>; review{outcome,approved_capabilities,reason} → ResponderProfile + ReviewRecord{id,reviewer,time,reason} |
| GET /admin/reports; GET /admin/reports/{id}; POST /admin/reports/{id}/decision | очередь → Page<ReportSummary>; detail по scope; decision{action,reason,target} → ReportDecision{id,status,action,actor,time} |
| GET /admin/media; POST /admin/media/{id}/access; POST /admin/media/{id}/decision | очередь restricted/pending → Page<MediaReviewItem> без bytes/URLs; access{reason} → MediaAccess; decision{moderation_state,sensitivity,reason} → MediaState |
| POST /admin/cases/{id}/moderation; POST /admin/messages/{id}/moderation | StaffAction + visibility/moderation action → разрешённый case/message status; raw text не в audit |
| GET /admin/users/{id}; POST /admin/users/{id}/status; POST /admin/users/{id}/deletion-request | UserAdminView с минимальными контактами; status{status,reason}/deletion{reason,fresh_auth} → результат и coordination task; destructive действия с явным подтверждением |
| GET/POST /admin/contacts; PATCH/DELETE /admin/contacts/{id} | ContactInput{region,category,name,phone/URL,hours,verified_at,expires_at,reason} → RegionalContact/204 |
| GET /admin/jobs; POST /admin/jobs/{id}/requeue | Page<JobSummary>{id,kind,state,attempts,due,last_safe_error}; requeue{reason} → JobSummary; без raw payload |
| GET /admin/operator-tasks; POST /admin/operator-tasks/{id}/resolve | Page<OperatorTask>{id,type,case_id,created_at,due,state}; resolve{reason} → state; это не закрытие кейса |
| GET /admin/deletion-jobs | Page<DeletionStatus>; аудит по scope, без возврата удалённых полей |
| GET /admin/audit | cursor/actor/action/region/target filters → Page<AuditEvent>{id,actor,action,target,region,reason,request_id,time}; без PII |
| GET/POST /admin/regions; PATCH /admin/regions/{id}; PATCH /admin/config | admin-only RegionInput/ConfigPatch с reason → безопасная конфигурация; secrets не редактируются этим API |
| POST /admin/staff/{user_id}/roles; DELETE /admin/staff/{user_id}/roles/{role_id} | admin + свежий MFA; StaffRoleInput{role,region_id,reason} → StaffRole{id,user,role,region,assigned_at}; нельзя повысить себя через moderator endpoint |

StaffCaseSummary содержит безопасные поля очереди и техническое состояние; StaffCase расширяет ParticipantCase только разрешёнными moderation/coordination данными. StaffLoginState и незавершённый MFA не дают доступа к admin routes. Доступ к чату/контактам/extreme media требует основания и отдельного audit event даже при наличии staff роли. API для публичной web deletion страницы использует пользовательскую reauthentication, а не staff cookies.

## Приложение B. Основание для стартового spike

Официальные страницы просмотрены 06.11.2026; они подтверждают необходимость проверки, но не рабочую совместимость конкретной сборки:

- [MapLibre Compose](https://maplibre.org/maplibre-compose/) поддерживает Android/iOS и предупреждает о нестабильном API. Поэтому AnimalMap — отдельная граница, версии закрепляются.
- [Room KMP setup](https://developer.android.com/kotlin/multiplatform/room) требует платформенных database builders и настройки KSP targets; текущий пример содержит alpha dependency. Версию из примера нельзя автоматически принять за выбранный стабильный стек.
- [Compose compatibility](https://kotlinlang.org/docs/multiplatform/compose-compatibility-and-versioning.html) связывает совместимость с Kotlin/Gradle/AGP/Xcode. Список версий из документации не заменяет Android/iOS build и device evidence.

Оценку сроков по календарю следует уточнить после ASOS-001–006: пока неизвестны рабочая матрица SDK, доступы и физические устройства. Номера задач — декомпозиция, не обещание «одна задача за один день».

**Следующая разработческая задача: ASOS-001, затем ASOS-002–004.** Текущий результат — изученное ТЗ, этот план и отдельный документационный bootstrap; продуктовый код и инфраструктура ещё не создавались.
