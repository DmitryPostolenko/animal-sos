# Проверки и evidence

## Сейчас

Изменения только документационные. Выполнять git diff --check, проверять локальные
Markdown-ссылки, task IDs/dependencies/AC coverage и diff на секреты.
Product unit/build/device/integration tests пока отсутствуют; их отсутствие
не является успешной проверкой продукта.

## После появления кода

| Изменение | Проверка |
|---|---|
| Go domain/permissions | unit + отрицательные сценарии |
| SQL/transactions/geo | integration с настоящим PostgreSQL/PostGIS |
| API/DTO | OpenAPI/handler/client contract и privacy filtering |
| Mobile state/draft | common tests + Room/native persistence по изменению |
| Map/push/photos/auth adapters | Android/iOS platform/device scenarios |
| Покупки | lifecycle tests + реальные store sandbox scenarios |
| Admin | typecheck/build, access/CSRF flows, UI по поведению |
| Infrastructure | config, provider failures, backup/restore drill |

Критичные gates: 20 concurrent claims → один success; потерянный ответ → один
case/message; private replay после revoke не раскрывает данные; worker crash
не теряет inbox; upload overwrite не меняет final; deletion не воскресает после
late worker/restore; payment не меняет rescue.

## Команды

Makefile/Gradle/Xcode targets появляются с ASOS-002/007/011 и фиксируются здесь
после реального запуска. До этого не использовать команды из PrioPick.
CI pipeline создаётся в P1 по §16.6 ТЗ; GitHub Actions пока не настроены.

## Доказательства

В docs/test-evidence/ сохранять короткий отчёт: дата, head/working tree,
OS/toolchain/device, команда, итог, наблюдаемое поведение, ограничения.
Не хранить реальные пользовательские данные или токены.

Build, simulator run, physical-device run, provider proof, sandbox и store approval
отмечаются раздельно. Reuse результата допустим для неизменённого кода/окружения;
повтор нужен после релевантной правки, сбоя или незакрытого сомнения.
