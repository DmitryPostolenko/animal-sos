# Безопасность и приватность

Следовать INV-08/09/10 и §3, §8, §9, §10 ТЗ.

## Секреты и данные

Не коммитить/логировать credentials, OTP, session/purchase tokens, service-account
keys, signed URLs, raw photos, EXIF/GPS, точные точки, тексты чата или контакты.
Fixtures синтетические и помечены DEMO. Логи содержат безопасные technical IDs.

Client MapTiler/Firebase config не является server credential, но его добавление
в Git требует явной проверки состава и предназначения. Начальный ignore
консервативен; при интеграции обновить правило обоснованно. Server keys никогда
не попадают в mobile/admin bundle. Dev/staging/prod разделены.

## Авторизация

OTP с HMAC, expiry/limits и нейтральным ответом. Opaque sessions, rotating refresh,
retry/reuse semantics, secure storage. Сервер проверяет актуальный account state,
роль, region scope и объектный доступ. Client PATCH не назначает права.
Staff: MFA, cookies, CSRF, audit и fresh authentication для критичных действий.

## Приватные проекции

Public ответ не содержит private text, exact point, фото, телефон или точную
дистанцию. Геофильтры и clusters не используют exact point публично.
Private responses no-store. Текущий доступ проверяется при каждом обращении
и при idempotency replay; историческое участие не даёт бессрочных прав.

## Media и UGC

Private quarantine → проверки содержимого/лимитов → immutable processed object.
Presigned upload не доказательство файла. EXIF удаляется после нормализации
ориентации. Worker повторно проверяет deletion/block перед финализацией.
Обычный short GET живёт до своего TTL; extreme/staff stream авторизуется.
Жалобы и блокировки не должны молча прекращать координацию.

## Удаление и backup

Session/device revoke немедленно; active assignment и operator handoff атомарны.
Retention и cleanup включают events/media/outbox и локальный cache.
Restore применяет актуальный deletion/revocation journal; исходящие сообщения
выключены до проверки. DB backup не восстанавливает удалённые R2 objects.

## Покупки и раскрытия

Покупка не меняет visibility/urgency/assignment/eligibility.
Client success не доказательство выручки. Pending/cancelled не success.
Public disclosures соответствуют реальным SDK и данным, legal defaults ТЗ
не выдаются за утверждённую политику. Monthly OFF до отдельного gate.
