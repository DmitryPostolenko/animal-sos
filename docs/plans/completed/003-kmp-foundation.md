# ExecPlan: ASOS-002 — KMP foundation

Status: Completed
Created: 2026-11-06 / Agent
Task: ASOS-002

## Purpose / Big Picture

Минимальное настоящее Android/iOS приложение с одним shared Compose экраном.
Сохранить проверяемую матрицу и воспроизводимые команды build/run до карты и Room.

## Non-Goals / Out of Scope

Нет backend, публикации SOS, карт, БД, покупок, push или production signing.
Версии Room/MapLibre/Ktor пока кандидаты для следующих задач, не integration pass.
Не принимать новые лицензии автоматически, не изменять соседние проекты.

## Progress

- [x] (2026-11-06) ASOS-001 merged; текущая среда и отсутствие keys известны.
- [x] (2026-11-06) Проверены официальные compatibility и topology sources.
- [x] (2026-11-06) Созданы Gradle wrapper/catalog, shared UI, Android и iOS hosts.
- [x] (2026-11-06) Android/iOS simulator build/run и EN/BG screen inspection PASS; unsigned iOS device build PASS.
- [x] (2026-11-06) Evidence и ограничения записаны; independent review не нашёл actionable defects.

## Surprises & Discoveries

Xcode27.2 новее опубликованной Kotlin compatibility строки26.4.
Для CMP1.12.2 нужен compileSdk37. В каталоге точное имя platforms;android-37.0;
пакет установлен, explicit minorApiLevel=0 указывает на него.
Наличие Build Tools37 не заменяет Android SDK Platform37.

## Decision Log

- Decision: primary candidate Kotlin2.4.21, CMP1.12.2, AGP9.3.1, Gradle9.5.0,
  JBR25, compileSdk37/target36/min28; iOS deployment16.
  Rationale: stable versions и путь к MapLibre0.20 без legacy iOS SPM bridge.
  Date/Author: 2026-11-06 / Agent.
- Decision: отдельный androidApp host плюс composeApp KMP library.
  Rationale: официальный Android-KMP plugin не заменяет application plugin.
  Date/Author: 2026-11-06 / Agent.
- Decision: dev.animalsos.spike — локальный development identifier.
  Rationale: не регистрировать и не выдавать за утверждённый store ID.
  Date/Author: 2026-11-06 / Agent.

## Outcomes & Retrospective

Android assembleDebug: PASS. Первый Xcode build собрал native framework,
но generic simulator запрашивал x86_64, уже не поддерживаемый Compose1.12.
Проект ограничен arm64 (Apple Silicon simulator и device); повторная сборка PASS.
Runtime обнаружил обязательный CADisableMinimumFrameDurationOnPhone; после
исправления plist обе iOS сборки и видимый simulator run PASS. Android также PASS.
Подробности и неподтверждённые минимумы/physical devices — в evidence.

## Context and Orientation

Источник: ТЗ §2.3/14/18, ASOS-002, AC-35.
На входе дерево docs-only; реализация добавила mobile/ и scripts/.
Branch feat/kmp-foundation.
Изолированный агент владеет mobile/iosApp и iOS Kotlin entry, root — Gradle/Android/shared UI/docs.
Другой агент может подготовить scripts/with-mobile-env.sh без запуска сборок.
Git и сборки выполняет root.

## Architecture

mobile/androidApp — application shell.
mobile/composeApp — shared UI/domain/data и native framework ComposeApp.
mobile/iosApp — UIKit host; SwiftUI/Figma translation не требуется.
Shared composable App() без сетевых side effects.
i18n resources с первого экрана; platform source sets реализуют native entry.

## Plan of Work

Создать platform hosts и выбранную Gradle topology. Добавить только используемые
dependencies. Проверить SDK installation без автоматического согласия на новую
лицензию. Build/run выполнять root, фиксируя команды и actual device/runtime.

## Concrete Steps

Созданы mobile/settings.gradle.kts, build.gradle.kts, catalog/wrapper,
androidApp/composeApp source sets, UIKit host/project и scripts/with-mobile-env.sh.
Выполненные команды и конфигурации устройств:
docs/test-evidence/p0-foundation.md. SDK37.0 установлен; новые лицензии не принимались.
Android assembleDebug и Xcode simulator/device build: exit0.
Выделенные emulator/simulator показали общий экран на EN/BG.

## Validation and Acceptance

На Android и iOS виден один shared экран Animal SOS. Нет ложного действия отправки.
Записаны build exit codes и screenshots/inspection, точные toolchain/runtime.
iOS16 runtime и physical devices остаются отдельным not-run если недоступны.
Root проверил агентские изменения; independent review кода и evidence без actionable findings.
Git staged diff check PASS; конкретный commit и GitHub gates фиксируются в PR.

## Risks and Mitigations

Xcode27 вне опубликованной матрицы: выполнить реальный build, сохранить warning,
не объявлять официальную поддержку. При compile blocker исследовать точную причину.
Ключи отсутствуют, SDK с credentials не инициализируются.
Не останавливать чужой emulator/не очищать его приложения.

## Idempotence and Recovery

Gradle clean не обязателен; не удалять глобальные caches. Устанавливается отдельный
dev package. Созданный тестовый iOS simulator можно остановить после проверки.
Никаких force pushes или очистки несвязанных файлов.

## Interfaces and Dependencies

Kotlin2.4.21, CMP1.12.2, AGP9.3.1, Gradle9.5.0; runtime JBR25.
androidx.activity:activity-compose1.13.0; Compose Foundation/resources.
Room/KSP/MapLibre/Ktor задокументированы как кандидаты, подключаются при использовании.

## Artifacts and Notes

ADR: docs/adr/0001-mobile-foundation.md.
Evidence: docs/test-evidence/p0-foundation.md после исполнения.
Официальные источники фиксируются в ADR/compatibility.
