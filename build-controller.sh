#!/usr/bin/env bash
# Build the MioBPF controller APK (Kotlin + Compose + Miuix 0.9.4).
# Usage: bash build-controller.sh
# Required env (explicit -> PATH -> fail fast):
#   JAVA_HOME (or java on PATH), GRADLE_BIN (or gradle on PATH),
#   ANDROID_SDK_ROOT (or ANDROID_HOME); optional: GRADLE_USER_HOME, APP_VERSION.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
APP_VERSION="${APP_VERSION:-$(sed -n 's/^version=//p' "$ROOT/module/module.prop" | head -1 | tr -d '\r\n' | sed 's/^v//')}"
if [ -z "$APP_VERSION" ]; then
  echo "ERROR: failed to read version from module/module.prop" >&2
  exit 1
fi

# JAVA_HOME: env wins; otherwise derive from java on PATH. No guessed directories.
if [ -z "${JAVA_HOME:-}" ]; then
  if command -v java >/dev/null 2>&1; then
    JAVA_BIN="$(command -v java)"
    JAVA_HOME="$(CDPATH= cd -- "$(dirname "$JAVA_BIN")/.." && pwd)"
    export JAVA_HOME
  else
    echo "ERROR: JAVA_HOME not set and java not found on PATH (set JAVA_HOME)" >&2
    exit 1
  fi
fi
if [ ! -x "${JAVA_HOME}/bin/java" ] && [ ! -f "${JAVA_HOME}/bin/java.exe" ]; then
  echo "ERROR: JAVA_HOME/bin/java is not executable: ${JAVA_HOME}/bin/java" >&2
  exit 1
fi

# GRADLE_BIN: env wins; otherwise use gradle on PATH.
GRADLE_BIN="${GRADLE_BIN:-}"
if [ -z "$GRADLE_BIN" ]; then
  if command -v gradle >/dev/null 2>&1; then GRADLE_BIN="$(command -v gradle)"; else echo "ERROR: gradle not found (set GRADLE_BIN or add gradle to PATH)" >&2; exit 1; fi
fi
if [ ! -f "$GRADLE_BIN" ] && [ ! -x "$GRADLE_BIN" ]; then
  echo "ERROR: GRADLE_BIN is not executable: $GRADLE_BIN" >&2
  exit 1
fi

# SDK must be explicit; no machine-specific fallback.
SDK="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-}}"
if [ -z "$SDK" ] || [ ! -d "$SDK" ]; then
  echo "ERROR: Android SDK not found (set ANDROID_SDK_ROOT or ANDROID_HOME to an existing SDK directory)" >&2
  exit 1
fi
if [ -n "${GRADLE_USER_HOME:-}" ]; then export GRADLE_USER_HOME; fi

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
