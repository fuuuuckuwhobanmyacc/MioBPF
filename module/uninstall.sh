#!/system/bin/sh
# uninstall.sh — 真正卸载：停服、清理运行态，然后删除全部持久数据
#
# 覆盖升级只执行 customize.sh，不会执行本脚本，因此已有配置、订阅和日志会保留。
# 真正卸载后不保留旧订阅：再安装时由 customize.sh 重新初始化一个全新的数据目录。
# 仅供开发调试：设置 MIHOMO_UNINSTALL_KEEP_DATA=1 可在卸载时保留持久数据。
MODDIR="${MIHOMO_MODULE_DIR:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"
CTL="$MODDIR/bin/mihomoctl"
DATA="${DATA%/}"
MODDIR="${MODDIR%/}"

export MIHOMO_MODULE_DIR="$MODDIR"
export MIHOMO_DATA_DIR="$DATA"
export MIHOMO_RUNTIME_DIR="$RT"

# Stop the daemon supervisor first (otherwise it would respawn the daemon),
# then the daemon itself. Older installs have neither pid file: no-op.
if [ -d "$RT/daemon-watch.lock" ]; then
  spid=$(cat "$RT/daemon-watch.lock/pid" 2>/dev/null | tr -d '\r\n ')
  if [ -n "$spid" ]; then
    kill "$spid" 2>/dev/null
  fi
fi
dpid=$(cat "$RT/daemon.pid" 2>/dev/null | tr -d '\r\n ')
if [ -n "$dpid" ]; then
  kill "$dpid" 2>/dev/null
  sleep 1
  kill -9 "$dpid" 2>/dev/null
fi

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

case "$RT" in ""|"/"|"/dev"|"/data"|"/data/adb") echo "uninstall: refusing unsafe runtime path: $RT" >&2; exit 1;; */mihomo-ebpf) ;; *) echo "uninstall: refusing unexpected runtime path: $RT" >&2; exit 1;; esac
rm -rf "$RT"

if [ "${MIHOMO_UNINSTALL_KEEP_DATA:-0}" = "1" ]; then
  echo "uninstall: keeping persistent data (MIHOMO_UNINSTALL_KEEP_DATA=1)" >&2
  exit 0
fi

# MIHOMO_DATA_DIR is also an explicit test override. Refuse to act on a
# malformed or dangerously broad path before issuing the destructive rm.
case "$DATA" in
  ""|"/"|"/data"|"/data/adb"|"/data/adb/modules"|"/data/adb/modules/mihomo-ebpf"|"/dev"|"/dev/mihomo-ebpf")
    echo "uninstall: refusing unsafe persistent-data path: $DATA" >&2
    exit 1
    ;;
  /*/mihomo-ebpf) ;;
  *)
    echo "uninstall: refusing unexpected persistent-data path: $DATA" >&2
    exit 1
    ;;
esac
case "$DATA" in
  *"/../"*|*"/./"*|*"//"*)
    echo "uninstall: refusing non-canonical persistent-data path: $DATA" >&2
    exit 1
    ;;
esac
if [ "$DATA" = "$MODDIR" ]; then
  echo "uninstall: refusing to purge the module directory: $DATA" >&2
  exit 1
fi

rm -rf "$DATA"
if [ -e "$DATA" ] || [ -L "$DATA" ]; then
  echo "uninstall: failed to remove persistent data: $DATA" >&2
  exit 1
fi
exit 0
