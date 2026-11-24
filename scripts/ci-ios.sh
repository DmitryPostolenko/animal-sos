#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

device=${ANIMAL_SOS_IOS_SIMULATOR:-}
if [[ -z "$device" ]]; then
    device=$(xcrun simctl list devices available --json | python3 -c '
import json
import sys

runtime = "com.apple.CoreSimulator.SimRuntime.iOS-27-2"
devices = json.load(sys.stdin)["devices"].get(runtime, [])
for device in devices:
    if device["name"] == "iPhone 18 Pro":
        print(device["udid"])
        break
else:
    sys.exit("iPhone 18 Pro with iOS 27.2 is unavailable; set ANIMAL_SOS_IOS_SIMULATOR to an installed iOS simulator UDID.")
')
fi

scripts/with-mobile-env.sh xcodebuild \
    -project mobile/iosApp/iosApp.xcodeproj \
    -scheme AnimalSOS -configuration Debug \
    -destination 'generic/platform=iOS Simulator' \
    -derivedDataPath .local/ios-ci-build \
    -onlyUsePackageVersionsFromResolvedFile \
    CODE_SIGNING_ALLOWED=NO -quiet build

exec scripts/with-mobile-env.sh mobile/gradlew -p mobile --no-daemon --console=plain \
    :composeApp:iosSimulatorArm64Test --device "$device"
