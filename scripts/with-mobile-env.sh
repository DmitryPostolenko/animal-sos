#!/bin/bash
# Select a project-local JDK and Android SDK for one command.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
catalog="$root/mobile/gradle/libs.versions.toml"
if [[ ! -f "$catalog" ]] || ! awk '
    /^\[versions\][[:space:]]*$/ { in_versions=1; next }
    /^\[/ { in_versions=0 }
    in_versions && /^[[:space:]]*jdk[[:space:]]*=[[:space:]]*["\047]25["\047][[:space:]]*(#.*)?$/ { found=1 }
    END { exit !found }
' "$catalog"; then
    echo "Expected jdk = \"25\" in [versions] of $catalog" >&2
    exit 1
fi

valid_java() {
    local version
    [[ -x "$1/bin/java" ]] || return 1
    version=$("$1/bin/java" -version 2>&1) || return 1
    [[ "$version" =~ version[[:space:]]\"25([.\"+_-]) ]]
}
valid_sdk() { [[ -d "$1/platforms" ]]; }

java_home=""
if [[ -n "${ANIMAL_SOS_JAVA_HOME:-}" ]]; then
    valid_java "$ANIMAL_SOS_JAVA_HOME" || { echo "ANIMAL_SOS_JAVA_HOME must point to JDK 25" >&2; exit 1; }
    java_home=$ANIMAL_SOS_JAVA_HOME
elif [[ -n "${JAVA_HOME:-}" ]] && valid_java "$JAVA_HOME"; then
    java_home=$JAVA_HOME
elif valid_java '/Applications/Android Studio.app/Contents/jbr/Contents/Home'; then
    java_home='/Applications/Android Studio.app/Contents/jbr/Contents/Home'
elif [[ -x /usr/libexec/java_home ]]; then
    candidate=$(/usr/libexec/java_home -v 25 2>/dev/null || true)
    if [[ -n "$candidate" ]] && valid_java "$candidate"; then java_home=$candidate; fi
fi
[[ -n "$java_home" ]] || { echo "JDK 25 not found; set ANIMAL_SOS_JAVA_HOME" >&2; exit 1; }

sdk_home=""
if [[ -n "${ANIMAL_SOS_ANDROID_SDK:-}" ]]; then
    valid_sdk "$ANIMAL_SOS_ANDROID_SDK" || { echo "ANIMAL_SOS_ANDROID_SDK must point to an Android SDK" >&2; exit 1; }
    sdk_home=$ANIMAL_SOS_ANDROID_SDK
elif [[ -n "${ANDROID_HOME:-}" ]] && valid_sdk "$ANDROID_HOME"; then
    sdk_home=$ANDROID_HOME
elif valid_sdk "$HOME/Library/Android/sdk"; then
    sdk_home="$HOME/Library/Android/sdk"
fi
[[ -n "$sdk_home" ]] || { echo "Android SDK not found; set ANIMAL_SOS_ANDROID_SDK" >&2; exit 1; }

export JAVA_HOME="$java_home" ANDROID_HOME="$sdk_home" ANDROID_SDK_ROOT="$sdk_home"
export PATH="$JAVA_HOME/bin:$PATH"
if [[ "${1:-}" == "--check" && $# -eq 1 ]]; then
    printf 'JAVA_HOME=%s\nANDROID_HOME=%s\n' "$JAVA_HOME" "$ANDROID_HOME"
    "$JAVA_HOME/bin/java" -version 2>&1
    exit 0
fi
[[ $# -gt 0 ]] || { echo "Usage: $0 --check | command [args...]" >&2; exit 2; }
exec "$@"
