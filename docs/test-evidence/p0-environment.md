# P0 environment inventory — 2026-11-06

Scope: ASOS-001, read-only inventory. Выполнено агентом Terra medium с чистым
контекстом, проверено root по выводам и документационному diff.
Ничего не устанавливалось, пользовательские устройства/контейнеры не перезапускались.

| Компонент | Наблюдение | Граница результата |
|---|---|---|
| macOS / CPU | 26.7.2, build 25G332, arm64 | Inventory |
| Xcode | 27.2, build 27B52 | Только Xcode.app в /Applications |
| iPhoneOS / Simulator SDK | 27.2 / 27.2 | Compatibility не доказана |
| Simulator runtimes | iOS 26.4, 26.5, 27.0, 27.2 | Devices были Shutdown |
| Android platforms | 36, 36.1 | SDK platform 37 отсутствует |
| Android Build Tools | 35.0.0, 36.0.0, 36.1.0, 37.0.0 | Не заменяют SDK platform |
| Android emulator / adb | 37.2.13.0 / 37.0.1 | 7 AVD; 1 connected emulator, state=device |
| Физические устройства | Не обнаружены через adb; iOS physical не проверялся | Нет physical-device evidence |
| Temurin JDK | 17.0.20.1+1, arm64 | Установлен, stack build не выполнялся |
| Android Studio JBR | 25.0.4 | Установлен, stack build не выполнялся |
| Gradle | В PATH отсутствует; wrapper cache 9.5.0/9.6.0 | Cache не доказывает рабочую матрицу |
| Go | 1.27.1 darwin/arm64 | Version command |
| Node / npm | 26.8.2 / 11.19.1 | Version command |
| pnpm / yarn | pnpm 11.25.0 (app fallback); yarn не в PATH | Не выбран package manager |
| Docker | CLI 29.8.2; OrbStack daemon socket недоступен | Настроенный daemon недоступен; P0 mobile не блокирует |

## Команды и excerpts

Каждая из следующих команд завершилась с exit 0:

~~~sh
sw_vers
uname -m
xcode-select -p
xcodebuild -version
xcrun --sdk iphoneos --show-sdk-version
xcrun --sdk iphonesimulator --show-sdk-version
xcrun simctl list runtimes
xcrun simctl list devices available
/usr/bin/java -version
/usr/libexec/java_home -V
ls -1 "$HOME/Library/Android/sdk/platforms"
ls -1 "$HOME/Library/Android/sdk/build-tools"
go version
node --version
npm --version
docker --version
~~~

Excerpts: Xcode 27.2 / Build version 27B52; SDK 27.2; Temurin-17.0.20.1+1;
platform directories android-36 и android-36.1.
emulator -version/-list-avds и adb version/devices подтвердили инвентарь выше.
Device identifiers и персональные AVD names намеренно не записываются.

docker info: daemon недоступен, отсутствует OrbStack socket. Ошибка повторена
вне sandbox; Docker Desktop/OrbStack не запускался. Xcode temporary-cache ошибки
в sandbox устранены повтором безопасных read-only команд с escalation.

## Пути окружения

Android SDK: $HOME/Library/Android/sdk.
JDK 17: /Library/Java/JavaVirtualMachines/temurin-17.jdk/Contents/Home.
Xcode developer directory: /Applications/Xcode.app/Contents/Developer.
JAVA_HOME/ANDROID_HOME/ANDROID_SDK_ROOT не заданы; выбирать явно для команд
проекта, не менять глобальные настройки.

## Внешний ввод

Владелец подтвердил: пока без внешних ключей. MapTiler, Firebase/APNs,
Apple team/signing и StoreKit/Play sandbox для Animal SOS не подтверждены.
Credentials других проектов не читались и не копировались.

## Что не проверено

KMP build/run, Room/native map, physical devices, минимальные OS,
FCM/APNs delivery, store sandbox, backend/admin/DB. Inventory не закрывает
соответствующие P0/M0/M1 gates.
