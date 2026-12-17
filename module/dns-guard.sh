#!/system/bin/sh
# dns-guard.sh — 可选的物理出口 DNS 防漏守卫（默认关闭）
#
# 说明：eBPF 入站已在被接管 UID 上劫持 53 端口（dns-mode: hijack）；但 DoT (TCP 853)
# 无法被劫持，若系统/应用启用私人 DNS，会绕过 53 端口劫持造成泄露。本脚本可选地在
# 默认上游（物理出口）接口上 REJECT 853（DoT）；亦提供可选的 53 兜底阻断。
#
# 启用方式：创建 /data/adb/mihomo-ebpf/config/dns-guard.conf，内容：
#   enable=true
#   block_dot=true     # 阻断上游接口 853（默认 true）
#   block_dns53=false  # 阻断上游接口 53（可选；会同时阻断被 bypass 的应用/IMS 的直连 DNS，慎用）
# 然后重启模块或执行：sh <模块目录>/dns-guard.sh enable
#
# 状态标记保存在瞬态目录：/dev/mihomo-ebpf/dns-guard.applied
MODE="${1:-status}"
MODDIR="${MIHOMO_MODULE_DIR:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"
CONF="$DATA/config/dns-guard.conf"
MARK="$RT/dns-guard.applied"

get_up() {
  ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}'
}

read_conf() {
  CONF_ENABLE=0; CONF_DOT=1; CONF_DNS53=0
  [ -f "$CONF" ] || return 1
  while IFS='=' read -r k v; do
    k="$(echo "$k" | tr -d ' \r')"
    v="$(echo "$v" | sed 's/#.*//' | tr -d ' \r')"
    case "$k" in
      enable) [ "$v" = "true" ] && CONF_ENABLE=1 ;;
      block_dot) [ "$v" = "false" ] && CONF_DOT=0 ;;
      block_dns53) [ "$v" = "true" ] && CONF_DNS53=1 ;;
    esac
  done < "$CONF"
  # Last config line may leave a failed `[ ... ] && ...` test as the loop's
  # exit status; always report success once the file was read.
  return 0
}

del_rule_set() { # $1=tool $2=iface $3=proto $4=port
  tool="$1"; ifc="$2"; proto="$3"; port="$4"
  command -v "$tool" >/dev/null 2>&1 || return 0
  n=0
  while [ "$n" -lt 8 ]; do
    if [ "$proto" = "tcp" ]; then
      "$tool" -w -D OUTPUT -o "$ifc" -p tcp --dport "$port" -j REJECT --reject-with tcp-reset 2>/dev/null || break
    else
      "$tool" -w -D OUTPUT -o "$ifc" -p udp --dport "$port" -j REJECT 2>/dev/null || break
    fi
    n=$((n + 1))
  done
}

add_rule_set() { # $1=tool $2=iface $3=proto $4=port
  tool="$1"; ifc="$2"; proto="$3"; port="$4"
  command -v "$tool" >/dev/null 2>&1 || return 0
  if [ "$proto" = "tcp" ]; then
    "$tool" -w -C OUTPUT -o "$ifc" -p tcp --dport "$port" -j REJECT --reject-with tcp-reset 2>/dev/null || \
    "$tool" -w -I OUTPUT -o "$ifc" -p tcp --dport "$port" -j REJECT --reject-with tcp-reset 2>/dev/null
  else
    "$tool" -w -C OUTPUT -o "$ifc" -p udp --dport "$port" -j REJECT 2>/dev/null || \
    "$tool" -w -I OUTPUT -o "$ifc" -p udp --dport "$port" -j REJECT 2>/dev/null
  fi
}

disable_guard() {
  if [ -f "$MARK" ]; then
    old="$(cat "$MARK" 2>/dev/null)"
    if [ -n "$old" ]; then
      for t in iptables ip6tables; do
        for p in tcp udp; do
          del_rule_set "$t" "$old" "$p" 853
          del_rule_set "$t" "$old" "$p" 53
        done
      done
    fi
    rm -f "$MARK"
  fi
}

enable_guard() {
  read_conf || { echo "dns-guard: disabled (no config/dns-guard.conf)"; return 0; }
  [ "$CONF_ENABLE" = "1" ] || { echo "dns-guard: disabled (enable!=true)"; disable_guard; return 0; }
  up="$(get_up)"
  if [ -z "$up" ]; then echo "dns-guard: no default upstream interface, skip"; return 1; fi
  if ! command -v iptables >/dev/null 2>&1; then echo "dns-guard: iptables not found, skip"; return 1; fi
  # Drop stale rules for a previous upstream interface.
  if [ -f "$MARK" ]; then
    old="$(cat "$MARK" 2>/dev/null)"
    if [ -n "$old" ] && [ "$old" != "$up" ]; then
      for t in iptables ip6tables; do for p in tcp udp; do
        del_rule_set "$t" "$old" "$p" 853; del_rule_set "$t" "$old" "$p" 53
      done; done
    fi
  fi
  if [ "$CONF_DOT" = "1" ]; then
    for t in iptables ip6tables; do for p in tcp udp; do add_rule_set "$t" "$up" "$p" 853; done; done
  fi
  if [ "$CONF_DNS53" = "1" ]; then
    for t in iptables ip6tables; do for p in tcp udp; do add_rule_set "$t" "$up" "$p" 53; done; done
  fi
  echo "$up" > "$MARK"
  echo "dns-guard: enabled on upstream $up (dot=$CONF_DOT dns53=$CONF_DNS53)"
  return 0
}

case "$MODE" in
  enable) enable_guard ;;
  disable) disable_guard; echo "dns-guard: disabled" ;;
  status)
    if [ -f "$MARK" ]; then echo "dns-guard: active iface=$(cat "$MARK" 2>/dev/null)"; else echo "dns-guard: inactive"; fi
    ;;
  *) echo "usage: dns-guard.sh enable|disable|status"; exit 2 ;;
esac
