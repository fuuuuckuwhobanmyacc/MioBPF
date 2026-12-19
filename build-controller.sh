#!/usr/bin/env bash
# Build the MioBPF controller APK (Kotlin + Compose + Miuix 0.9.4).
# Usage: bash build-controller.sh
# Optional env overrides: JAVA_HOME, GRADLE_BIN, GRADLE_USER_HOME, ANDROID_SDK_ROOT, APP_VERSION
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
APP_VERSION="${APP_VERSION:-$(sed -n 's/^version=//p' "$ROOT/module/module.prop" | head -1 | tr -d '\r\n' | sed 's/^v//')}"
if [ -z "$APP_VERSION" ]; then
  echo "ERROR: failed to read version from module/module.prop" >&2
  exit 1
fi

first_dir() { for d in "$@"; do [ -d "$d" ] && { echo "$d"; return 0; }; done; return 1; }

if [ -z "${JAVA_HOME:-}" ]; then
  JAVA_HOME="$(first_dir "D:/AgentTools/jdk-17.0.2" "D:/AgentTools/_toolchain/jdk25/jdk-25.0.5.0.2+1" /usr/lib/jvm/java-17-openjdk-amd64 || true)"
  export JAVA_HOME
fi
GRADLE_BIN="${GRADLE_BIN:-}"
if [ -z "${GRADLE_BIN}" ]; then
  for g in "D:/AgentTools/_toolchain/gradle-9.9.1/bin/gradle" "D:/AgentTools/_toolchain/gradle-9.8.0/bin/gradle"; do
    [ -f "$g" ] && { GRADLE_BIN="$g"; break; }
  done
fi
if [ -z "${GRADLE_BIN}" ] || [ ! -f "${GRADLE_BIN}" ]; then
  if command -v gradle >/dev/null 2>&1; then GRADLE_BIN="$(command -v gradle)"; else echo "gradle not found (set GRADLE_BIN)" >&2; exit 1; fi
fi
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-D:/AgentTools/gradle-home}"

SDK="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-D:/AgentTools/_toolchain/android-sdk}}"
LOCAL_PROPS="$ROOT/controller/local.properties"
if [ ! -f "$LOCAL_PROPS" ]; then
  echo "sdk.dir=${SDK//\\//\\\\}" > "$LOCAL_PROPS"
fi

echo "==> building controller ($APP_VERSION) with $GRADLE_BIN"
"$GRADLE_BIN" --offline --console=plain -p "$ROOT/controller" assembleRelease

SRC="$ROOT/controller/app/build/outputs/apk/release/app-release.apk"
OUT="$ROOT/dist/MioBPF-Controller-v${APP_VERSION}.apk"
mkdir -p "$ROOT/dist"
cp "$SRC" "$OUT"
echo "==> artifact: $OUT"
ls -la "$OUT"
sha256sum "$OUT"
