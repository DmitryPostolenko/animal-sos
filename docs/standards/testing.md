# Проверки и evidence

## Сейчас

Для документов выполнять git diff --check, проверять локальные Markdown-ссылки,
task IDs/dependencies/AC coverage и diff на секреты. Минимальный общий экран
не имеет unit tests; build и device evidence фиксируются отдельно. Отсутствие
проверки не является успешной проверкой продукта.

## Проверки поведения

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

Команды foundation из корня репозитория; их наличие не означает успешную сборку:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath .local/ios-build CODE_SIGNING_ALLOWED=NO build
```

Результаты и ограничения записываются в docs/test-evidence/p0-foundation.md.
Backend Makefile targets и CI создаются в P1; команды из PrioPick не использовать.

## Доказательства

В docs/test-evidence/ сохранять короткий отчёт: дата, head/working tree,
OS/toolchain/device, команда, итог, наблюдаемое поведение, ограничения.
Не хранить реальные пользовательские данные или токены.

Build, simulator run, physical-device run, provider proof, sandbox и store approval
отмечаются раздельно. Reuse результата допустим для неизменённого кода/окружения;
повтор нужен после релевантной правки, сбоя или незакрытого сомнения.
