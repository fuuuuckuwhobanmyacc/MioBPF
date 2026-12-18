#!/system/bin/sh
# Isolated regression tests for module/uninstall.sh. Never points at the live
# module data: every case uses temporary paths via the script's test overrides.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
UNINSTALL="$ROOT/module/uninstall.sh"
SHELL_BIN="${MIHOMO_TEST_SHELL:-/system/bin/sh}"
TMPROOT="${TMPDIR:-/tmp}"
CASES="$(mktemp -d "$TMPROOT/miobpf-uninstall-test.XXXXXX")"
trap 'rm -rf "$CASES"' EXIT HUP INT TERM

pass=0
fail=0
ok() { pass=$((pass + 1)); echo "PASS $1"; }
bad() { fail=$((fail + 1)); echo "FAIL $1" >&2; }

# make_case <name> <data-basename>
make_case() {
  name="$1"
  data_base="$2"
  CASE="$CASES/$name"
  MODULE="$CASE/module"
  DATA="$CASE/$data_base"
  RUNTIME="$CASE/runtime"
  CALL_LOG="$CASE/calls.log"
  mkdir -p "$MODULE/bin" "$DATA/config" "$DATA/subscriptions/providers" "$DATA/data/logs" "$DATA/runtime" "$RUNTIME"
  cp "$UNINSTALL" "$MODULE/uninstall.sh"
  printf '#!%s\n' "$SHELL_BIN" > "$MODULE/bin/mihomoctl"
  cat >> "$MODULE/bin/mihomoctl" <<'EOF'
printf 'mihomoctl %s\n' "$*" >> "$MIHOMO_TEST_LOG"
if [ "$1" = "stop" ] || [ "$1" = "cleanup" ]; then
  [ -f "$MIHOMO_DATA_DIR/subscriptions/meta.json" ] || printf 'DATA_GONE_EARLY %s\n' "$1" >> "$MIHOMO_TEST_LOG"
fi
exit 0
EOF
  printf '#!%s\n' "$SHELL_BIN" > "$MODULE/dns-guard.sh"
  cat >> "$MODULE/dns-guard.sh" <<'EOF'
printf 'dns-guard %s\n' "$*" >> "$MIHOMO_TEST_LOG"
exit 0
EOF
  chmod 0755 "$MODULE/bin/mihomoctl" "$MODULE/dns-guard.sh"
  printf 'secret: old-install\n' > "$DATA/config/base.yaml"
  printf '{"subscriptions":{"old":{}}}\n' > "$DATA/subscriptions/meta.json"
  printf 'old subscription\n' > "$DATA/subscriptions/providers/old.yaml"
  printf 'old log\n' > "$DATA/data/logs/mihomoctl.log"
  printf 'old runtime\n' > "$DATA/runtime/config.yaml"
  printf '12345\n' > "$RUNTIME/mihomo.pid"
  printf 'stopped\n' > "$RUNTIME/stopped"
}

run_uninstall() {
  if [ "${1:-}" = "keep" ]; then
    MIHOMO_MODULE_DIR="$MODULE" MIHOMO_DATA_DIR="$DATA" MIHOMO_RUNTIME_DIR="$RUNTIME" \
      MIHOMO_TEST_LOG="$CALL_LOG" MIHOMO_UNINSTALL_KEEP_DATA=1 \
      "$SHELL_BIN" "$MODULE/uninstall.sh" >"$CASE/stdout" 2>"$CASE/stderr"
    rc=$?
  else
    MIHOMO_MODULE_DIR="$MODULE" MIHOMO_DATA_DIR="$DATA" MIHOMO_RUNTIME_DIR="$RUNTIME" \
      MIHOMO_TEST_LOG="$CALL_LOG" \
      "$SHELL_BIN" "$MODULE/uninstall.sh" >"$CASE/stdout" 2>"$CASE/stderr"
    rc=$?
  fi
  return "$rc"
}

expect_calls() {
  expected="$(printf 'dns-guard disable\nmihomoctl stop\nmihomoctl cleanup')"
  actual="$(cat "$CALL_LOG")"
  [ "$actual" = "$expected" ] || return 1
}

# Default uninstall: stop, cleanup, then remove runtime and all persistent data.
make_case default mihomo-ebpf
run_uninstall || true
if [ "$rc" -eq 0 ] && [ ! -e "$DATA" ] && [ ! -e "$RUNTIME" ] && expect_calls; then
  ok "default uninstall removes both runtime and persistent data after stop/cleanup"
else
  bad "default uninstall rc=$rc data_exists=$([ -e "$DATA" ] && echo yes || echo no) runtime_exists=$([ -e "$RUNTIME" ] && echo yes || echo no)"
fi

# Explicit opt-out for debugging keeps only persistent data and still removes runtime.
make_case keep mihomo-ebpf
if run_uninstall keep && [ "$rc" -eq 0 ] && [ -f "$DATA/subscriptions/meta.json" ] && [ ! -e "$RUNTIME" ] && expect_calls; then
  ok "explicit KEEP_DATA keeps persistent data but removes runtime"
else
  bad "keep-data case rc=$rc"
fi

# Guard against a bad override: refuse destructive removal while still stopping
# the core and clearing runtime state.
make_case unsafe not-the-data-directory
if run_uninstall; then
  bad "unsafe override unexpectedly exited zero"
else
  rc=$?
  if [ "$rc" -ne 0 ] && [ -f "$DATA/config/base.yaml" ] && [ ! -e "$RUNTIME" ] && expect_calls; then
    ok "unexpected data override is refused without deleting its contents"
  else
    bad "unsafe override guard rc=$rc"
  fi
fi

# An absent data directory is already clean and must not make uninstall fail.
make_case absent mihomo-ebpf
rm -rf "$DATA"
run_uninstall
if [ "$rc" -eq 0 ] && [ ! -e "$DATA" ] && [ ! -e "$RUNTIME" ]; then
  ok "uninstall is idempotent when persistent data is already absent"
else
  bad "absent-data uninstall rc=$rc"
fi

echo "RESULT pass=$pass fail=$fail"
[ "$fail" -eq 0 ]
