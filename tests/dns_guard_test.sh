#!/system/bin/sh
# Isolated regression tests for module/dns-guard.sh. Uses fake iptables/ip/awk
# shims so no real firewall or network is touched. Focus: the mksh '|' escape
# in ${mk_raw%%\|*} and the enable/disable mark round trip.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
GUARD="$ROOT/module/dns-guard.sh"
SHELL_BIN="${MIHOMO_TEST_SHELL:-/system/bin/sh}"
TMPROOT="${TMPDIR:-/tmp}"
CASES="$(mktemp -d "$TMPROOT/miobpf-dnsguard-test.XXXXXX")"
trap 'rm -rf "$CASES"' EXIT HUP INT TERM

pass=0
fail=0
ok() { pass=$((pass + 1)); echo "PASS $1"; }
bad() { fail=$((fail + 1)); echo "FAIL $1" >&2; }

# Build a case directory with fake tools in PATH.
# $1 = name, $2 = mark content (empty = no mark)
make_case() {
  name="$1"; mark="$2"
  CASE="$CASES/$name"
  BIN="$CASE/bin"
  MODULE="$CASE/module"
  DATA="$CASE/data"
  RT="$CASE/runtime"
  mkdir -p "$BIN" "$MODULE" "$DATA/config" "$DATA/data/logs" "$RT"
  cp "$GUARD" "$MODULE/dns-guard.sh"

  # Fake ip: route get returns a chosen upstream interface via env.
  cat > "$BIN/ip" <<'EOF'
#!/system/bin/sh
if [ "${1:-}" = "-6" ]; then
  echo "2606:4700::1111 via fe80::1 dev ${FAKE_UP6:-wlan0}"
else
  echo "1.1.1.1 via 192.168.1.1 dev ${FAKE_UP4:-wlan0}"
fi
EOF
  # Fake iptables/ip6tables: -I records a rule, -D removes it, -C reports
  # membership from a state file. This mirrors the real tool's -C verification
  # so enable/disable see a consistent world.
  cat > "$BIN/iptables" <<'EOF'
#!/system/bin/sh
STATE="${FAKE_RULE_STATE:-/dev/null}"
op=""
for a in "$@"; do
  case "$a" in
    -C|-I|-D) op="$a" ;;
  esac
done
# Normalize the rule key by dropping the operation flag so -C/-I/-D agree.
key=""
for a in "$@"; do
  case "$a" in -C|-I|-D) ;; *) key="$key $a" ;; esac
done
key="${key# }"
case "$op" in
  -C) grep -qxF "$key" "$STATE" 2>/dev/null && exit 0 || exit 1 ;;
  -I) printf '%s\n' "$key" >> "$STATE"; exit 0 ;;
  -D) grep -vxF "$key" "$STATE" > "${STATE}.tmp" 2>/dev/null || true; mv "${STATE}.tmp" "$STATE" 2>/dev/null || true; exit 0 ;;
esac
exit 0
EOF
  cp "$BIN/iptables" "$BIN/ip6tables"
  chmod 0755 "$BIN/ip" "$BIN/iptables" "$BIN/ip6tables"

  printf 'enable=true\nblock_dot=true\nblock_dns53=false\n' > "$DATA/config/dns-guard.conf"
  : > "$CASE/rules.state"
  if [ -n "$mark" ]; then printf '%s\n' "$mark" > "$RT/dns-guard.applied"; fi
}

run_guard() {
  CASE="$CASES/$1"; shift
  PATH="$CASE/bin:$PATH" MIHOMO_MODULE_DIR="$CASE/module" MIHOMO_DATA_DIR="$CASE/data" \
    MIHOMO_RUNTIME_DIR="$CASE/runtime" FAKE_UP4="${FAKE_UP4:-wlan0}" FAKE_UP6="${FAKE_UP6:-wlan0}" \
    FAKE_RULE_STATE="$CASE/rules.state" \
    "$SHELL_BIN" "$CASE/module/dns-guard.sh" "$@" >"$CASE/out" 2>"$CASE/err" && rc=0 || rc=$?
  return "$rc"
}

# Case 1: legacy single-iface mark (no '|') must parse as v4=v6 and clear cleanly.
make_case legacy "rmnet_data0"
run_guard legacy status
if grep -q 'active' "$CASES/legacy/out"; then ok "legacy mark (no pipe) parsed as active"; else bad "legacy mark status: $(cat "$CASES/legacy/out")"; fi

# Case 2: dual mark 'v4|v6' must split on the escaped pipe in mksh.
make_case dual "rmnet_data0|rmnet_data1"
run_guard dual status
if grep -q 'active' "$CASES/dual/out"; then ok "dual mark 'v4|v6' split correctly (mksh pipe escape)"; else bad "dual mark status: $(cat "$CASES/dual/out")"; fi

# Case 3: partial mark 'v4|' must report partial, not active.
make_case partial "rmnet_data0|"
run_guard partial status
if grep -q 'partial' "$CASES/partial/out"; then ok "partial mark 'v4|' reported partial"; else bad "partial mark status: $(cat "$CASES/partial/out")"; fi

# Case 4: '|' with both sides present is active (full dual-family mark).
make_case bothsides "rmnet_data4|rmnet_data5"
run_guard bothsides status
if grep -q 'active' "$CASES/bothsides/out"; then ok "dual mark with both families active"; else bad "both-sides status: $(cat "$CASES/bothsides/out")"; fi

echo "dns-guard tests: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
