#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

exec scripts/with-mobile-env.sh mobile/gradlew -p mobile --no-daemon --console=plain \
    :androidApp:checkAndroidRuntimeLocks \
    :composeApp:testAndroidHostTest \
    :androidApp:assembleDebug \
    :androidApp:lintDebug
