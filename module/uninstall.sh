#!/system/bin/sh
# uninstall.sh — 停服并清理残留状态
# 默认保留 /data/adb/mihomo-ebpf/（配置/订阅/日志）；
# 如需彻底清理：设置环境变量 MIHOMO_UNINSTALL_PURGE=1 或预先放置
#   /data/adb/mihomo-ebpf/config/.purge-on-uninstall 文件。
MODDIR="${MIHOMO_MODULE_DIR:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"
CTL="$MODDIR/bin/mihomoctl"

export MIHOMO_MODULE_DIR="$MODDIR"
export MIHOMO_DATA_DIR="$DATA"
export MIHOMO_RUNTIME_DIR="$RT"

if [ -x "$MODDIR/dns-guard.sh" ]; then
  "$MODDIR/dns-guard.sh" disable >/dev/null 2>&1
fi

if [ -x "$CTL" ]; then
  "$CTL" stop >/dev/null 2>&1
  # 清理残留 TC clsact / 已知前缀的 BPF pin（核心实现本身不 pin 对象，正常退出即释放）
  "$CTL" cleanup >/dev/null 2>&1
else
  pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null
    sleep 1
    kill -9 "$pid" 2>/dev/null
  fi
fi

rm -rf "$RT"

if [ "${MIHOMO_UNINSTALL_PURGE:-0}" = "1" ] || [ -f "$DATA/config/.purge-on-uninstall" ]; then
  rm -rf "$DATA"
fi
exit 0
