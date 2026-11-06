# P0 environment inventory — 2026-11-06

Scope: ASOS-001, read-only inventory. A Terra medium agent with clean context
performed the inventory. Root checked the output and documentation diff.
No tools were installed and no user devices or containers were restarted.

| Component | Observation | Limit |
|---|---|---|
| macOS / CPU | 26.7.2, build 25G332, arm64 | Inventory |
| Xcode | 27.2, build 27B52 | Only Xcode.app found in /Applications |
| iPhoneOS / Simulator SDK | 27.2 / 27.2 | Compatibility unproven |
| Simulator runtimes | iOS 26.4, 26.5, 27.0, 27.2 | Devices were Shut Down |
| Android platforms | 36, 36.1 | SDK platform 37 absent |
| Android Build Tools | 35.0.0, 36.0.0, 36.1.0, 37.0.0 | Do not replace the SDK platform |
| Android emulator / adb | 37.2.13.0 / 37.0.1 | 7 AVDs; 1 connected emulator, state=device |
| Physical devices | adb found none; physical iOS devices were not checked | No physical device evidence |
| Temurin JDK | 17.0.20.1+1, arm64 | Installed; no stack build run |
| Android Studio JBR | 25.0.4 | Installed; no stack build run |
| Gradle | Not in PATH; wrapper cache 9.5.0/9.6.0 | Cache does not prove a working matrix |
| Go | 1.27.1 darwin/arm64 | Version command |
| Node / npm | 26.8.2 / 11.19.1 | Version command |
| pnpm / yarn | pnpm 11.25.0 (app fallback); yarn not in PATH | Package manager not selected |
| Docker | CLI 29.8.2; OrbStack daemon socket unavailable | Configured daemon unavailable; does not block mobile P0 |

## Commands and excerpts

Each of the following commands exited with code 0:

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
platform directories android-36 and android-36.1.
emulator -version/-list-avds and adb version/devices confirmed the inventory above.
Device identifiers and personal AVD names are intentionally omitted.

docker info: daemon unavailable; OrbStack socket absent. The error was reproduced
outside the sandbox. Docker Desktop and OrbStack were not started. Xcode
temporary-cache errors in the sandbox cleared when safe read-only commands
were retried with escalation.

## Environment paths

Android SDK: $HOME/Library/Android/sdk.
JDK 17: /Library/Java/JavaVirtualMachines/temurin-17.jdk/Contents/Home.
Xcode developer directory: /Applications/Xcode.app/Contents/Developer.
JAVA_HOME, ANDROID_HOME and ANDROID_SDK_ROOT were unset. Select them explicitly
for project commands and leave global settings alone.

## External input

The owner confirmed that work should proceed without external keys for now.
MapTiler, Firebase/APNs, Apple team/signing and StoreKit/Play sandbox for
Animal SOS were not confirmed. Credentials from other projects were not read or copied.

## Checks not run

KMP build/run, Room/native map, physical devices, minimum OS versions,
FCM/APNs delivery, store sandbox, backend/admin/database. The inventory does not
satisfy the corresponding P0/M0/M1 gates.
