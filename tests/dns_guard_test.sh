#!/system/bin/sh
# Isolated regression tests for module/dns-guard.sh. Uses fake ip/iptables/
# ip6tables shims so no real firewall or network is touched. Covers the mksh
# '|' escape in ${mk_raw%%\|*}, mark parsing, and the enable/disable boundary
# rules (partial failure records only successful families; disable keeps the
# mark when rule removal cannot be verified).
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

# make_case <name> <mark-content> <fail-tool: none|iptables|ip6tables> <leak:0|1>
# All test knobs are baked into the generated shims (no cross-process env).
make_case() {
  name="$1"; mark="$2"; fail_tool="${3:-none}"; leak="${4:-0}"
  CASE="$CASES/$name"
  BIN="$CASE/bin"; MODULE="$CASE/module"
  DATA="$CASE/data"; RT="$CASE/runtime"
  mkdir -p "$BIN" "$MODULE" "$DATA/config" "$DATA/data/logs" "$RT"
  cp "$GUARD" "$MODULE/dns-guard.sh"

  cat > "$BIN/ip" <<EOF
#!$SHELL_BIN
if [ "\${1:-}" = "-6" ]; then
  echo "2606:4700::1111 via fe80::1 dev wlan0"
else
  echo "1.1.1.1 via 192.168.1.1 dev wlan0"
fi
EOF

  # Per-family shim: -S usability probe, -I insert, -D delete, -C presence.
  # Exact line matching is done in shell because toybox grep lacks -x/-F.
  make_tool() {
    tool="$1"; fail_here="$2"; leak_here="$3"; path="$4"
    cat > "$path" <<EOF
#!$SHELL_BIN
TOOL_NAME="$tool"
STATE="$CASE/rules.$tool.state"
FAIL_HERE="$fail_here"
LEAK="$leak_here"
op=""
for a in "\$@"; do
  case "\$a" in -C|-I|-D|-S) op="\$a" ;; esac
done
key=""
for a in "\$@"; do
  case "\$a" in -C|-I|-D) ;; *) key="\$key \$a" ;; esac
done
key="\${key# }"
case "\$op" in
  -S) [ "\$TOOL_NAME" = "\$FAIL_HERE" ] && exit 1; exit 0 ;;
  -C) [ "\$LEAK" = "1" ] && exit 0
      found=1
      while IFS= read -r _line; do
        [ "\$_line" = "\$key" ] && { found=0; break; }
      done < "\$STATE" 2>/dev/null || true
      exit \$found ;;
  -I) [ "\$TOOL_NAME" = "\$FAIL_HERE" ] && exit 1
      printf '%s\n' "\$key" >> "\$STATE"; exit 0 ;;
  -D) if [ -f "\$STATE" ]; then
        : > "\$STATE.new"
        while IFS= read -r _line; do
          [ "\$_line" = "\$key" ] || printf '%s\n' "\$_line" >> "\$STATE.new"
        done < "\$STATE"
        mv "\$STATE.new" "\$STATE" 2>/dev/null || true
      fi; exit 0 ;;
esac
exit 0
EOF
  }
  f4=none; f6=none
  case "$fail_tool" in
    iptables) f4=iptables ;;
    ip6tables) f6=ip6tables ;;
  esac
  make_tool iptables "$f4" "$leak" "$BIN/iptables"
  make_tool ip6tables "$f6" "$leak" "$BIN/ip6tables"
  chmod 0755 "$BIN/ip" "$BIN/iptables" "$BIN/ip6tables"

  printf 'enable=true\nblock_dot=true\nblock_dns53=false\n' > "$DATA/config/dns-guard.conf"
  : > "$CASE/rules.iptables.state"
  : > "$CASE/rules.ip6tables.state"
  if [ -n "$mark" ]; then printf '%s\n' "$mark" > "$RT/dns-guard.applied"; fi
}

run_guard() { # <name> <mode...>
  CASE="$CASES/$1"; shift
  PATH="$CASE/bin:$PATH" MIHOMO_MODULE_DIR="$CASE/module" MIHOMO_DATA_DIR="$CASE/data" \
    MIHOMO_RUNTIME_DIR="$CASE/runtime" \
    "$SHELL_BIN" "$CASE/module/dns-guard.sh" "$@" >"$CASE/out" 2>"$CASE/err"
}

# Case 1: legacy single-iface mark (no '|') -> active.
make_case legacy "rmnet_data0"
run_guard legacy status
if grep -q 'active' "$CASES/legacy/out"; then ok "legacy mark (no pipe) parsed as active"; else bad "legacy status: $(cat "$CASES/legacy/out")"; fi

# Case 2: dual mark 'v4|v6' -> active (mksh escaped pipe).
make_case dual "rmnet_data0|rmnet_data1"
run_guard dual status
if grep -q 'active' "$CASES/dual/out"; then ok "dual mark split correctly (mksh pipe escape)"; else bad "dual status: $(cat "$CASES/dual/out")"; fi

# Case 3: partial 'v4|' -> partial.
make_case partial "rmnet_data0|"
run_guard partial status
if grep -q 'partial' "$CASES/partial/out"; then ok "partial mark reported partial"; else bad "partial status: $(cat "$CASES/partial/out")"; fi

# Case 4: both families present -> active.
make_case bothsides "rmnet_data4|rmnet_data5"
run_guard bothsides status
if grep -q 'active' "$CASES/bothsides/out"; then ok "both-family mark active"; else bad "both-sides status: $(cat "$CASES/bothsides/out")"; fi

# Case 5: ip6tables unusable -> only v4 recorded, rc != 0.
make_case partial_enable "" ip6tables 0
set +e
run_guard partial_enable enable
rc=$?
set -e
mark="$(cat "$CASES/partial_enable/runtime/dns-guard.applied" 2>/dev/null || echo '')"
if [ "$rc" -ne 0 ] && [ "$mark" = "wlan0|" ]; then
  ok "partial enable recorded only v4 (mark='$mark', rc=$rc)"
else
  bad "partial enable rc=$rc mark='$mark' (want rc!=0,'wlan0|') out=$(cat "$CASES/partial_enable/out")"
fi

# Case 6: rule leak on disable -> mark kept, rc != 0.
make_case leak_disable "wlan0|wlan0" none 1
set +e
run_guard leak_disable disable
rc=$?
set -e
if [ "$rc" -ne 0 ] && [ -s "$CASES/leak_disable/runtime/dns-guard.applied" ]; then
  ok "disable kept the mark when verification failed (rc=$rc)"
else
  bad "disable rc=$rc mark_exists=$([ -s "$CASES/leak_disable/runtime/dns-guard.applied" ] && echo yes || echo no) out=$(cat "$CASES/leak_disable/out")"
fi

echo "dns-guard tests: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
