#!/system/bin/sh
# service.sh — 开机延迟拉起 + 有限次退避重启 + 熔断 + 共享下联网卡同步
# 不在开机早期抢占：等待 sys.boot_completed=1 与 cgroup2 就绪后再启动核心。
MODDIR="${MIHOMO_MODULE_DIR:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"
CTL="$MODDIR/bin/mihomoctl"
LOG="$DATA/data/logs/service.log"

export MIHOMO_MODULE_DIR="$MODDIR"
export MIHOMO_DATA_DIR="$DATA"
export MIHOMO_RUNTIME_DIR="$RT"

mkdir -p "$DATA/data/logs" "$RT" 2>/dev/null
log() { echo "$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null) $*" >> "$LOG"; }

# 0) 开机自启动开关（由 App / `mihomoctl autostart off` 写入；文件缺失时默认开启）
AUTOSTART_FILE="$DATA/config/autostart.conf"
AUTOSTART="on"
if [ -f "$AUTOSTART_FILE" ]; then
  AUTOSTART="$(cat "$AUTOSTART_FILE" 2>/dev/null | tr -d '\r\n')"
fi
if [ "$AUTOSTART" = "off" ]; then
  log "autostart disabled by config/autostart.conf; leaving core stopped"
  exit 0
fi

# 1) 等待系统启动完成（最多 180 秒）
i=0
while [ "$(getprop sys.boot_completed 2>/dev/null)" != "1" ]; do
  i=$((i + 1))
  if [ "$i" -ge 180 ]; then
    log "boot_completed timeout after 180s; giving up without starting core"
    exit 0
  fi
  sleep 1
done

# 2) 等待 cgroup2 就绪（最多 60 秒）
i=0
while [ ! -f /sys/fs/cgroup/cgroup.controllers ]; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then
    log "cgroup2 not ready at /sys/fs/cgroup/cgroup.controllers; giving up"
    exit 0
  fi
  sleep 1
done

# 让 netd / 网络接口稳定后再接管
sleep 3
rm -f "$RT/circuit-open"

if [ ! -x "$CTL" ]; then
  log "mihomoctl not executable: $CTL"
  exit 1
fi

# 3) 初次启动：最多 3 次退避重试，超限熔断避免无限重启耗电或锁死网络
fail=0
while true; do
  if "$CTL" start >> "$LOG" 2>&1; then
    break
  fi
  fail=$((fail + 1))
  if [ "$fail" -gt 3 ]; then
    log "CIRCUIT OPEN: core failed to start $fail times; stopping restart attempts"
    : > "$RT/circuit-open"
    exit 1
  fi
  if [ "$fail" -eq 1 ]; then delay=5; elif [ "$fail" -eq 2 ]; then delay=15; else delay=30; fi
  log "start failed (attempt $fail); backing off ${delay}s"
  sleep "$delay"
done

log "core started pid=$(cat "$RT/mihomo.pid" 2>/dev/null)"
# 可选物理出口 DNS 防漏守卫（默认关闭；仅在 config/dns-guard.conf 存在且 enable=true 时生效）
[ -x "$MODDIR/dns-guard.sh" ] && "$MODDIR/dns-guard.sh" enable >> "$LOG" 2>&1
consecutive=0
last_pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
started_at=$(date +%s 2>/dev/null)
[ -z "$started_at" ] && started_at=0

# 4) 巡检循环：异常退出有限次退避重启；运行中定期同步 shared 下联网卡
while true; do
  sleep 15

  if [ -f "$RT/stopped" ]; then
    log "stop requested via mihomoctl stop; service loop exiting"
    exit 0
  fi
  if [ -f "$RT/circuit-open" ]; then
    log "circuit-open marker present; service loop exiting"
    exit 0
  fi

  pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
  if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
    consecutive=$((consecutive + 1))
    if [ "$consecutive" -gt 3 ]; then
      log "CIRCUIT OPEN: core exited unexpectedly $consecutive times; stopping restart attempts"
      : > "$RT/circuit-open"
      exit 1
    fi
    if [ "$consecutive" -eq 1 ]; then delay=5; elif [ "$consecutive" -eq 2 ]; then delay=15; else delay=30; fi
    log "core exited unexpectedly; restart attempt $consecutive/3 in ${delay}s"
    sleep "$delay"
    if "$CTL" start >> "$LOG" 2>&1; then
      last_pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
      started_at=$(date +%s 2>/dev/null)
      [ -z "$started_at" ] && started_at=0
      log "core restarted pid=$last_pid"
      [ -x "$MODDIR/dns-guard.sh" ] && "$MODDIR/dns-guard.sh" enable >> "$LOG" 2>&1
    else
      log "restart attempt $consecutive failed"
    fi
    continue
  fi

  # 连续稳定运行 5 分钟后清零异常计数
  now=$(date +%s 2>/dev/null)
  if [ -n "$now" ] && [ "$started_at" != "0" ] && [ $((now - started_at)) -gt 300 ]; then
    if [ "$consecutive" -ne 0 ]; then
      log "core stable for >300s; resetting failure counter"
    fi
    consecutive=0
  fi

  # 热点 / USB 共享：动态发现新的下联网卡并追加（local 模式下为空操作；不会启动核心）
  "$CTL" shared sync >> "$LOG" 2>&1
done
