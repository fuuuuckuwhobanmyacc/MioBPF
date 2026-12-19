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
# 新格式："<v4_iface>|<v6_iface>"，空的一侧表示该地址族没有已验证的规则。
# 旧版本的单网卡标记（不含 '|'）仍按“v4/v6 都在这张网卡上”兼容解析。
# status 输出：active（两族都有规则）/ partial（只有一族）/ inactive。
MODE="${1:-status}"
MODDIR="${MIHOMO_MODULE_DIR:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"
CONF="$DATA/config/dns-guard.conf"
MARK="$RT/dns-guard.applied"

get_up() {
  ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}'
}

get_up6() {
  ip -6 route get 2606:4700:4700::1111 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}'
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

# load_mark sets mk_raw, mk4 and mk6 from $MARK (empty when there is no mark).
load_mark() {
  mk_raw=""; mk4=""; mk6=""
  [ -f "$MARK" ] || return 0
  mk_raw="$(tr -d '\r\n' < "$MARK" 2>/dev/null)"
  [ -n "$mk_raw" ] || return 0
  case "$mk_raw" in
    # NOTE: mksh treats an unquoted '|' in a ${var%%pattern} pattern as
    # alternation, so the separator must stay escaped here.
    *"|"*) mk4="${mk_raw%%\|*}"; mk6="${mk_raw#*\|}" ;;
    *) mk4="$mk_raw"; mk6="$mk_raw" ;;
  esac
}

rule_present() { # $1=tool $2=iface $3=proto $4=port
  rp_tool="$1"; rp_ifc="$2"; rp_proto="$3"; rp_port="$4"
  [ -n "$rp_ifc" ] || return 1
  command -v "$rp_tool" >/dev/null 2>&1 || return 1
  if [ "$rp_proto" = "tcp" ]; then
    "$rp_tool" -w -C OUTPUT -o "$rp_ifc" -p tcp --dport "$rp_port" -j REJECT --reject-with tcp-reset 2>/dev/null
  else
    "$rp_tool" -w -C OUTPUT -o "$rp_ifc" -p udp --dport "$rp_port" -j REJECT 2>/dev/null
  fi
}

del_rule_set() { # $1=tool $2=iface $3=proto $4=port
  dr_tool="$1"; dr_ifc="$2"; dr_proto="$3"; dr_port="$4"
  command -v "$dr_tool" >/dev/null 2>&1 || return 0
  dr_n=0
  while [ "$dr_n" -lt 8 ]; do
    if [ "$dr_proto" = "tcp" ]; then
      "$dr_tool" -w -D OUTPUT -o "$dr_ifc" -p tcp --dport "$dr_port" -j REJECT --reject-with tcp-reset 2>/dev/null || break
    else
      "$dr_tool" -w -D OUTPUT -o "$dr_ifc" -p udp --dport "$dr_port" -j REJECT 2>/dev/null || break
    fi
    dr_n=$((dr_n + 1))
  done
}

tool_usable() { # $1=tool: can we actually query its OUTPUT chain right now?
  command -v "$1" >/dev/null 2>&1 || return 1
  "$1" -w -S OUTPUT >/dev/null 2>&1
}

# clear_iface_rules removes every guard rule for one interface and verifies the
# result. It returns 0 only when the tool is usable and no matching rule remains.
clear_iface_rules() { # $1=tool $2=iface
  ci_tool="$1"; ci_ifc="$2"
  [ -n "$ci_ifc" ] || return 0
  if ! tool_usable "$ci_tool"; then
    echo "dns-guard: $ci_tool unavailable; cannot verify removal on $ci_ifc" >&2
    return 1
  fi
  for ci_p in tcp udp; do
    del_rule_set "$ci_tool" "$ci_ifc" "$ci_p" 853
    del_rule_set "$ci_tool" "$ci_ifc" "$ci_p" 53
  done
  for ci_p in tcp udp; do
    if rule_present "$ci_tool" "$ci_ifc" "$ci_p" 853 || rule_present "$ci_tool" "$ci_ifc" "$ci_p" 53; then
      return 1
    fi
  done
  return 0
}

add_rule_set() { # $1=tool $2=iface $3=proto $4=port
  ar_tool="$1"; ar_ifc="$2"; ar_proto="$3"; ar_port="$4"
  [ -n "$ar_ifc" ] || return 1
  command -v "$ar_tool" >/dev/null 2>&1 || return 1
  rule_present "$ar_tool" "$ar_ifc" "$ar_proto" "$ar_port" && return 0
  if [ "$ar_proto" = "tcp" ]; then
    "$ar_tool" -w -I OUTPUT -o "$ar_ifc" -p tcp --dport "$ar_port" -j REJECT --reject-with tcp-reset 2>/dev/null || return 1
  else
    "$ar_tool" -w -I OUTPUT -o "$ar_ifc" -p udp --dport "$ar_port" -j REJECT 2>/dev/null || return 1
  fi
  # Report success only after the rule can be found again.
  rule_present "$ar_tool" "$ar_ifc" "$ar_proto" "$ar_port"
}

disable_guard() {
  dg_rc=0
  load_mark
  if [ -n "$mk4" ]; then
    clear_iface_rules iptables "$mk4" || dg_rc=1
  fi
  if [ -n "$mk6" ]; then
    clear_iface_rules ip6tables "$mk6" || dg_rc=1
  fi
  if [ -f "$MARK" ]; then
    if [ "$dg_rc" -eq 0 ]; then
      rm -f "$MARK"
    else
      echo "dns-guard: could not verify removal of all rules; keeping $MARK" >&2
    fi
  fi
  return "$dg_rc"
}

enable_guard() {
  read_conf || { echo "dns-guard: disabled (no config/dns-guard.conf)"; return 0; }
  if [ "$CONF_ENABLE" != "1" ]; then
    echo "dns-guard: disabled (enable!=true)"
    disable_guard
    return $?
  fi
  if [ "$CONF_DOT" != "1" ] && [ "$CONF_DNS53" != "1" ]; then
    disable_guard
    dg_rc=$?
    echo "dns-guard: disabled (no block option enabled)"
    return "$dg_rc"
  fi
  up4="$(get_up)"
  up6="$(get_up6)"
  if [ -z "$up4" ] && [ -z "$up6" ]; then echo "dns-guard: no default upstream interface, skip"; return 1; fi
  if ! command -v iptables >/dev/null 2>&1 && ! command -v ip6tables >/dev/null 2>&1; then
    echo "dns-guard: iptables/ip6tables not found, skip"; return 1
  fi

  load_mark
  old4="$mk4"; old6="$mk6"

  # Drop records for an interface that is no longer this family's upstream.
  # If removal cannot be verified, keep the old record and do not add rules to
  # the new interface for that family (the old rules must stay reachable by
  # `disable`; we can only track one interface per family).
  if [ -n "$old4" ] && [ "$old4" != "$up4" ]; then
    if clear_iface_rules iptables "$old4"; then
      old4=""
    fi
  fi
  if [ -n "$old6" ] && [ "$old6" != "$up6" ]; then
    if clear_iface_rules ip6tables "$old6"; then
      old6=""
    fi
  fi

  want4=0; want6=0
  if [ -n "$up4" ]; then
    [ "$CONF_DOT" = "1" ] && want4=$((want4 + 2))
    [ "$CONF_DNS53" = "1" ] && want4=$((want4 + 2))
  fi
  if [ -n "$up6" ]; then
    [ "$CONF_DOT" = "1" ] && want6=$((want6 + 2))
    [ "$CONF_DNS53" = "1" ] && want6=$((want6 + 2))
  fi

  ok4=0; ok6=0
  # Skip a family whose old rules live on a different interface we failed to clean.
  if [ -n "$up4" ] && { [ -z "$old4" ] || [ "$old4" = "$up4" ]; }; then
    for p in tcp udp; do
      if [ "$CONF_DOT" = "1" ]; then add_rule_set iptables "$up4" "$p" 853 && ok4=$((ok4 + 1)); fi
      if [ "$CONF_DNS53" = "1" ]; then add_rule_set iptables "$up4" "$p" 53 && ok4=$((ok4 + 1)); fi
    done
  fi
  if [ -n "$up6" ] && { [ -z "$old6" ] || [ "$old6" = "$up6" ]; }; then
    for p in tcp udp; do
      if [ "$CONF_DOT" = "1" ]; then add_rule_set ip6tables "$up6" "$p" 853 && ok6=$((ok6 + 1)); fi
      if [ "$CONF_DNS53" = "1" ]; then add_rule_set ip6tables "$up6" "$p" 53 && ok6=$((ok6 + 1)); fi
    done
  fi

  # Record only families that have verified rules now. If an old record on the
  # same interface could not be re-verified this round (or cleanup failed), keep
  # the old record so `disable` can still find those rules.
  final4=""
  if [ "$ok4" -gt 0 ]; then
    final4="$up4"
  elif [ -n "$old4" ]; then
    final4="$old4"
  fi
  final6=""
  if [ "$ok6" -gt 0 ]; then
    final6="$up6"
  elif [ -n "$old6" ]; then
    final6="$old6"
  fi

  if [ -n "$final4" ] || [ -n "$final6" ]; then
    if ! printf '%s|%s\n' "$final4" "$final6" > "$MARK" 2>/dev/null; then
      echo "dns-guard: cannot write $MARK"
      return 1
    fi
  else
    rm -f "$MARK"
  fi

  failures=0
  [ "$ok4" -lt "$want4" ] && failures=1
  [ "$ok6" -lt "$want6" ] && failures=1
  # Leftover old-interface records that could not be cleaned are failures too.
  [ -n "$old4" ] && [ "$old4" != "$up4" ] && failures=1
  [ -n "$old6" ] && [ "$old6" != "$up6" ] && failures=1
  if [ "$failures" -ne 0 ]; then
    echo "dns-guard: partial failure (dot=$CONF_DOT dns53=$CONF_DNS53 v4=$ok4/$want4 v6=$ok6/$want6 mark=${final4:-none}|${final6:-none})"
    return 1
  fi
  echo "dns-guard: enabled on upstream v4=${up4:-none} v6=${up6:-none} (dot=$CONF_DOT dns53=$CONF_DNS53 rules=$((ok4 + ok6)))"
  return 0
}

case "$MODE" in
  enable) enable_guard ;;
  disable)
    if disable_guard; then
      echo "dns-guard: disabled"
    else
      echo "dns-guard: disable incomplete"
      exit 1
    fi
    ;;
  status)
    if [ -f "$MARK" ]; then
      load_mark
      if [ -z "$mk4" ] && [ -z "$mk6" ]; then
        echo "dns-guard: inactive"
      elif [ -n "$mk4" ] && [ -n "$mk6" ]; then
        echo "dns-guard: active v4=$mk4 v6=$mk6"
      else
        echo "dns-guard: partial v4=${mk4:-none} v6=${mk6:-none}"
      fi
    else
      echo "dns-guard: inactive"
    fi
    ;;
  *) echo "usage: dns-guard.sh enable|disable|status"; exit 2 ;;
esac
