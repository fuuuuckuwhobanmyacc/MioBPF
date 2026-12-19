#!/usr/bin/env bash
# build.sh — 构建 mihomoctl (linux/arm64)、组装 Magisk/KernelSU/APatch 模块并打包 zip
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

# ---- locate Go ----
GO="${GO_BIN:-}"
if [ -z "$GO" ]; then
  if command -v go >/dev/null 2>&1; then
    GO="$(command -v go)"
  elif [ -x "D:/AgentTools/_toolchain/go1.27.0/go/bin/go.exe" ]; then
    export GOROOT="D:/AgentTools/_toolchain/go1.27.0/go"
    GO="D:/AgentTools/_toolchain/go1.27.0/go/bin/go.exe"
  elif [ -x "D:/AgentTools/_toolchain/go/bin/go.exe" ]; then
    export GOROOT="D:/AgentTools/_toolchain/go"
    GO="D:/AgentTools/_toolchain/go/bin/go.exe"
  else
    echo "ERROR: Go toolchain not found (set GO_BIN)" >&2
    exit 1
  fi
fi
if [ -z "${GOMODCACHE:-}" ] && [ -d "D:/AgentTools/_toolchain/gomodcache" ]; then
  export GOMODCACHE="D:/AgentTools/_toolchain/gomodcache"
  export GOCACHE="${GOCACHE:-D:/AgentTools/_toolchain/gocache}"
  export GOFLAGS="-mod=mod"
  export GOPROXY="${GOPROXY:-off}"
fi

# module/module.prop is the single version source for module + controller.
VERSION="$(sed -n 's/^version=//p' module/module.prop | head -1 | tr -d '\r\n ')"
VERSION_CODE="$(sed -n 's/^versionCode=//p' module/module.prop | head -1 | tr -d '\r\n ')"
if [ -z "$VERSION" ] || [ -z "$VERSION_CODE" ]; then
  echo "ERROR: failed to read version/versionCode from module/module.prop" >&2
  exit 1
fi
MODULE_VERSION_NAME="${VERSION#v}"

# ---- bundled controller APK ----
CONTROLLER_VERSION="$MODULE_VERSION_NAME"
CONTROLLER_VERSION_CODE="$VERSION_CODE"
CONTROLLER_APK="${CONTROLLER_APK:-dist/MioBPF-Controller-v${CONTROLLER_VERSION}.apk}"
if [ ! -f "$CONTROLLER_APK" ]; then
  echo "ERROR: bundled controller APK not found: $CONTROLLER_APK" >&2
  echo "Run 'bash build-controller.sh' first, or set CONTROLLER_APK=/path/to/controller.apk" >&2
  exit 1
fi

# Verify the APK's real manifest version matches module/module.prop so a stale
# build can never be bundled under a newer version.txt.
AAPT_BIN="${AAPT2:-}"
if [ -z "$AAPT_BIN" ]; then
  for c in aapt2 aapt; do
    if command -v "$c" >/dev/null 2>&1; then AAPT_BIN="$(command -v "$c")"; break; fi
  done
fi
if [ -z "$AAPT_BIN" ]; then
  for sdk in "${ANDROID_SDK_ROOT:-}" "${ANDROID_HOME:-}" "D:/AgentTools/_toolchain/android-sdk"; do
    [ -n "$sdk" ] || continue
    for c in "$sdk"/build-tools/*/aapt2.exe "$sdk"/build-tools/*/aapt2 "$sdk"/build-tools/*/aapt.exe "$sdk"/build-tools/*/aapt; do
      if [ -f "$c" ]; then AAPT_BIN="$c"; break 2; fi
    done
  done
fi
if [ -n "$AAPT_BIN" ]; then
  BADGING="$("$AAPT_BIN" dump badging "$CONTROLLER_APK" 2>/dev/null || true)"
  APK_VERSION_CODE="$(printf '%s\n' "$BADGING" | sed -n "s/^package:.*versionCode='\([0-9]*\)'.*/\1/p" | head -1)"
  APK_VERSION_NAME="$(printf '%s\n' "$BADGING" | sed -n "s/^package:.*versionName='\([^']*\)'.*/\1/p" | head -1)"
  if [ "$APK_VERSION_CODE" != "$CONTROLLER_VERSION_CODE" ] || [ "$APK_VERSION_NAME" != "$CONTROLLER_VERSION" ]; then
    echo "ERROR: $CONTROLLER_APK reports versionName=${APK_VERSION_NAME:-?} versionCode=${APK_VERSION_CODE:-?}, expected ${CONTROLLER_VERSION} / ${CONTROLLER_VERSION_CODE}" >&2
    echo "Rebuild the controller with 'bash build-controller.sh' first." >&2
    exit 1
  fi
else
  echo "WARN: aapt2/aapt not found; cannot verify bundled APK version against module/module.prop" >&2
fi

echo "==> building mihomoctl for linux/arm64 (module $VERSION, versionCode $VERSION_CODE)"
echo "==> bundling controller v${CONTROLLER_VERSION} (versionCode ${CONTROLLER_VERSION_CODE}) from $CONTROLLER_APK"
mkdir -p build/host dist
rm -f build/mihomoctl-arm64
(
  cd mihomoctl
  CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO" build -trimpath -ldflags "-s -w" \
    -o "$ROOT/build/mihomoctl-arm64" .
)

# Host build of the CLI (for local/unit tests, not shipped in the module zip).
HOST_OS="$("$GO" env GOOS 2>/dev/null || echo unknown)"
HOST_EXT=""
if [ "$HOST_OS" = "windows" ]; then HOST_EXT=".exe"; fi
(
  cd mihomoctl
  "$GO" build -o "$ROOT/build/host/mihomoctl${HOST_EXT}" .
)

# ---- assemble module tree ----
echo "==> assembling module"
rm -rf build/module
mkdir -p build/module/bin
cp -r module/. build/module/
rm -rf build/module/bin
mkdir -p build/module/bin
if [ ! -f "module/bin/mihomo" ]; then
  echo "ERROR: module/bin/mihomo (pinned liuran001/mihomo arm64 -ebpf binary) is missing" >&2
  exit 1
fi
cp module/bin/mihomo build/module/bin/mihomo
cp build/mihomoctl-arm64 build/module/bin/mihomoctl
chmod 0755 build/module/bin/mihomo build/module/bin/mihomoctl \
           build/module/customize.sh build/module/service.sh build/module/uninstall.sh \
           build/module/dns-guard.sh

mkdir -p build/module/controller
cp "$CONTROLLER_APK" build/module/controller/MioBPF-Controller.apk
printf 'package=com.miobpf.manager\nversionName=%s\nversionCode=%s\nsource=%s\n' \
  "$CONTROLLER_VERSION" "$CONTROLLER_VERSION_CODE" "$(basename "$CONTROLLER_APK")" \
  > build/module/controller/version.txt
chmod 0644 build/module/controller/MioBPF-Controller.apk build/module/controller/version.txt

# ---- zip ----
ZIP="dist/MioBPF-${VERSION}.zip"
echo "==> packaging $ZIP"
rm -f "$ZIP"
python - "$ZIP" <<'PY'
import os, sys, zipfile, stat
out = sys.argv[1]
root = 'build/module'
with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED, compresslevel=6) as z:
    for base, dirs, files in os.walk(root):
        dirs.sort(); files.sort()
        for name in files:
            full = os.path.join(base, name)
            arc = os.path.relpath(full, root).replace(os.sep, '/')
            st = os.stat(full)
            zi = zipfile.ZipInfo(arc)
            zi.date_time = (2026, 12, 18, 0, 0, 0)
            zi.compress_type = zipfile.ZIP_DEFLATED
            mode = 0o755 if (arc.startswith('bin/') or arc.endswith('.sh')) else 0o644
            zi.external_attr = ((0o100000 | mode) & 0xFFFF) << 16
            with open(full, 'rb') as f:
                z.writestr(zi, f.read())
print('zip entries written:', out)
PY

echo "==> artifact:"
ls -la "$ZIP" build/mihomoctl-arm64 build/module/controller/MioBPF-Controller.apk
sha256sum "$ZIP" build/mihomoctl-arm64 module/bin/mihomo "$CONTROLLER_APK"
