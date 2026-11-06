# Progress

Дата: 2026-11-06.

## Текущее состояние

Private repository: https://github.com/DmitryPostolenko/animal-sos
ASOS-001/002: аудит среды и KMP foundation реализованы и проверены.
Один shared экран запускается на Android/iOS; это ещё не работающая SOS-служба.

## Выполнено

- ТЗ изучено; ASOS-001–036 декомпозированы и связаны с AC.
- Private GitHub и workflow адаптированы из PrioPick.
- Завершены bootstrap, аудит среды, Android/iOS hosts и Gradle wrapper.
- Android API36 emulator, iOS26.4 simulator: build/run PASS.
- Unsigned iOS device build PASS; EN/BG resource rendering проверено.
- Исправлены выявленные native startup/architecture ошибки.

## Следующий шаг

ASOS-003: AnimalMap, ручная точка и отказ карты; затем ASOS-004: Room draft.
По указанию владельца работаем без внешних ключей. Локальный map fixture не
закрывает MapTiler provider gate. Push/billing proofs требуют отдельных evidence.

## Проверки и ограничения

[Foundation evidence](test-evidence/p0-foundation.md), [матрица](compatibility.md).
Физические устройства, Android API28/iOS16 runtime, release signing, store/provider
acceptance не проверены. Backend, карта, Room, native push/billing и CI отсутствуют.
Визуальный референс assets/design/reference.jpg не предоставлен.
Продуктовые вопросы перед claim — §13 implementation-plan; P0 они не блокируют.

Завершённые планы: docs/plans/completed/001-project-foundation.md,
docs/plans/completed/002-p0-environment.md,
docs/plans/completed/003-kmp-foundation.md.
