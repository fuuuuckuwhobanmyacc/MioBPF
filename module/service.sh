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
LOG_MAX_BYTES=4194304
LOG_KEEP=3

# Rotate the active service log before/after a write. Active + .1 + .2 are the
# only generations retained; exceeding the hard cap never leaves an oversized
# live file for the next append.
rotate_log() {
  mkdir "$LOG.rotate.lock" 2>/dev/null || return 0
  [ -f "$LOG" ] || { rmdir "$LOG.rotate.lock" 2>/dev/null; return 0; }
  size="$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')"
  case "$size" in ''|*[!0-9]*) rmdir "$LOG.rotate.lock" 2>/dev/null; return 0;; esac
  [ "$size" -lt "$LOG_MAX_BYTES" ] && { rmdir "$LOG.rotate.lock" 2>/dev/null; return 0; }
  if [ "$LOG_KEEP" -le 1 ]; then
    : > "$LOG"
    rmdir "$LOG.rotate.lock" 2>/dev/null
    return 0
  fi
  i=$((LOG_KEEP - 1))
  rm -f "$LOG.$i" 2>/dev/null
  i=$((LOG_KEEP - 2))
  while [ "$i" -ge 1 ]; do
    [ -f "$LOG.$i" ] && mv -f "$LOG.$i" "$LOG.$((i + 1))" 2>/dev/null
    i=$((i - 1))
  done
  mv -f "$LOG" "$LOG.1" 2>/dev/null
  : > "$LOG"
  chmod 600 "$LOG" 2>/dev/null
  rmdir "$LOG.rotate.lock" 2>/dev/null
  return 0
}
log() {
  rotate_log
  echo "$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null) $*" >> "$LOG"
  rotate_log
}
run_logged() {
  rotate_log
  "$@" >> "$LOG" 2>&1
  rc=$?
  rotate_log
  return "$rc"
}

# ---- cgroup isolation (task #020, v3 stage 2) -------------------------------
# The mihomo core runs in an exclusive sub-cgroup so its self-bypass
# socket-cookie mechanism activates (the core's own upstream connections stay
# out of the interception hook — no redirect loop). mihomoctl processes (daemon,
# CLI, rules-watch helpers) run in a separate bypass cgroup. Best-effort: when
# the cgroup v2 hierarchy is unavailable the system keeps working exactly as
# before (the core falls back to userspace socket registration).
CGROUP_ROOT="/sys/fs/cgroup/miobpf"
setup_cgroups() {
  mkdir -p "$CGROUP_ROOT/core" "$CGROUP_ROOT/bypass" 2>/dev/null || return 1
  [ -w "$CGROUP_ROOT/core/cgroup.procs" ] && [ -w "$CGROUP_ROOT/bypass/cgroup.procs" ] || return 1
  return 0
}

# PID-reuse-safe liveness check for the watch locks below. kill -0 alone cannot
# tell the original watcher from an unrelated process that inherited its PID
# after the watcher exited. On Linux the identity is confirmed via
# /proc/<pid>/cmdline (must mention mihomoctl or service.sh); when the probe is
# unavailable (no /proc, unreadable) the check falls back to kill -0 only, so a
# live watcher is never mistaken for a reused PID.
pid_alive_watch() {
  pid="$1"
  [ -n "$pid" ] || return 1
  kill -0 "$pid" 2>/dev/null || return 1
  cl="$(tr '\0' ' ' < "/proc/$pid/cmdline" 2>/dev/null)"
  [ -n "$cl" ] || return 0
  case "$cl" in
    *mihomoctl*|*service.sh*) return 0 ;;
    *) return 1 ;;
  esac
}

# ---- always-on control daemon --------------------------------------------
# The root daemon is independent of autostart: it must stay available even
# when autostart=off so the App can start/stop the core without root.
# A detached supervisor keeps it alive with capped exponential backoff.
DAEMON_WATCH_LOCK="$RT/daemon-watch.lock"
DAEMON_PID_FILE="$RT/daemon.pid"

# Fast-failure circuit breaker for the supervisor: a daemon that exits in under
# DAEMON_FAST_FAIL_SECS counts as a fast failure; DAEMON_MAX_FAST_FAILS
# consecutive fast failures stop the restart loop and leave a marker file so the
# broken daemon cannot loop forever (battery drain / log spam). Any run that
# survives DAEMON_FAST_FAIL_SECS is stable and resets the counter. The marker
# is cleared when a new supervisor session starts (next service.sh run, e.g.
# after a reboot), so a fresh boot always gets a fresh attempt.
DAEMON_FAST_FAIL_SECS=10
DAEMON_MAX_FAST_FAILS=5
DAEMON_CIRCUIT_FILE="$RT/daemon-circuit-open"

daemon_supervisor() {
  (
    trap '' HUP
    backoff=1
    fast_fails=0
    rm -f "$DAEMON_CIRCUIT_FILE" 2>/dev/null
    while true; do
      start_ts=$(date +%s 2>/dev/null)
      case "$start_ts" in ''|*[!0-9]*) start_ts="" ;; esac
      "$CTL" daemon run >> "$LOG" 2>&1 &
      dpid=$!
      echo "$dpid" > "$DAEMON_PID_FILE" 2>/dev/null
      wait "$dpid"
      rc=$?
      rm -f "$DAEMON_PID_FILE" 2>/dev/null
      end_ts=$(date +%s 2>/dev/null)
      case "$end_ts" in ''|*[!0-9]*) end_ts="" ;; esac
      if [ -n "$start_ts" ] && [ -n "$end_ts" ]; then
        ran=$((end_ts - start_ts))
        if [ "$ran" -lt "$DAEMON_FAST_FAIL_SECS" ]; then
          fast_fails=$((fast_fails + 1))
          log "daemon fast failure $fast_fails/$DAEMON_MAX_FAST_FAILS: exited rc=$rc after ${ran}s"
          if [ "$fast_fails" -ge "$DAEMON_MAX_FAST_FAILS" ]; then
            log "CIRCUIT OPEN: daemon exited within ${DAEMON_FAST_FAIL_SECS}s $fast_fails times; stopping restarts"
            : > "$DAEMON_CIRCUIT_FILE"
            exit 1
          fi
        else
          # Stable run: reset the fast-failure counter.
          if [ "$fast_fails" -ne 0 ]; then
            log "daemon stable for ${ran}s; resetting fast-failure counter"
          fi
          fast_fails=0
        fi
      fi
      log "daemon exited rc=$rc; restarting in ${backoff}s"
      sleep "$backoff"
      if [ "$backoff" -lt 30 ]; then
        backoff=$((backoff * 2))
        [ "$backoff" -gt 30 ] && backoff=30
      fi
    done
  ) </dev/null >/dev/null 2>&1 &
  echo "$!" > "$DAEMON_WATCH_LOCK/pid" 2>/dev/null
}

ensure_daemon() {
  [ -x "$CTL" ] || return 0
  mkdir -p "$RT" 2>/dev/null
  if mkdir "$DAEMON_WATCH_LOCK" 2>/dev/null; then
    daemon_supervisor
    return 0
  fi
  old_pid="$(cat "$DAEMON_WATCH_LOCK/pid" 2>/dev/null | tr -d '\r\n ')"
  if pid_alive_watch "$old_pid"; then
    return 0
  fi
  # Owner gone or PID reused by an unrelated process: reclaim the lock.
  rm -rf "$DAEMON_WATCH_LOCK" 2>/dev/null
  if mkdir "$DAEMON_WATCH_LOCK" 2>/dev/null; then
    daemon_supervisor
  fi
  return 0
}

# Must happen before the autostart.conf check below: off only means "do not
# start the core", never "do not run the daemon".
# Early best-effort cgroup setup: if cgroup v2 is already mounted (common on
# manual re-runs), the daemon gets placed at startup; otherwise the retry after
# the cgroup2 wait below covers it (dispatched requests also retry placement).
setup_cgroups 2>/dev/null
ensure_daemon

# --rules-watch: lightweight scheduler spawned by `mihomoctl start/restart`
# (running or already_running). Single instance (atomic mkdir lock); exits as
# soon as the core stops; reads the next-attempt epoch file in shell so the CLI
# is only spawned when due. Each tick it also reconciles downstream tethering
# interfaces (`shared sync`) because hotspot/USB interfaces may appear after the
# core started (and the boot-only main loop may not be running when autostart is
# off). Never starts/restarts the core itself.
if [ "${1:-}" = "--rules-watch" ]; then
  mkdir -p "$RT" "$DATA/data/logs" 2>/dev/null
  WATCH_LOCK="$RT/rules-watch.lock"
  if ! mkdir "$WATCH_LOCK" 2>/dev/null; then
    old_pid="$(cat "$WATCH_LOCK/pid" 2>/dev/null | tr -d '\r\n ')"
    if pid_alive_watch "$old_pid"; then
      exit 0
    fi
    # Owner gone or PID reused by an unrelated process: reclaim the lock.
    rm -rf "$WATCH_LOCK" 2>/dev/null
    mkdir "$WATCH_LOCK" 2>/dev/null || exit 0
  fi
  echo "$$" > "$WATCH_LOCK/pid" 2>/dev/null
  watch_cleanup() { rm -rf "$WATCH_LOCK" 2>/dev/null; }
  trap 'watch_cleanup' EXIT
  trap 'watch_cleanup; exit 0' HUP INT TERM
  if [ ! -x "$CTL" ]; then
    log "rules-watch: mihomoctl not executable: $CTL"
    exit 1
  fi
  log "rules-watch started pid=$$"
  while true; do
    pid="$(cat "$RT/mihomo.pid" 2>/dev/null | tr -d '\r\n ')"
    if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
      log "rules-watch: core stopped; exiting"
      exit 0
    fi
    conf="$(cat "$DATA/config/rules-auto-update.conf" 2>/dev/null | tr 'A-Z' 'a-z' | tr -d '\r\n ')"
    if [ "$conf" != "off" ]; then
      next="$(cat "$DATA/data/rules-auto-update.next" 2>/dev/null | tr -d '\r\n ')"
      now="$(date +%s 2>/dev/null)"
      case "$next" in ''|*[!0-9]*) next="" ;; esac
      case "$now" in ''|*[!0-9]*) now="" ;; esac
      if [ -z "$next" ]; then
        "$CTL" rules update --if-due >/dev/null 2>&1 || true
      elif [ -n "$now" ] && [ "$now" -ge "$next" ]; then
        "$CTL" rules update --if-due >/dev/null 2>&1 || true
      fi
    fi
    # Subscription auto refresh: the schedule is per-subscription auto_update +
    # update_interval_hours in subscriptions/meta.json; Go computes due state and
    # owns failure backoff. data/sub-auto-update.next is a small epoch gate
    # (0 = no auto subscriptions) so the shell only spawns the CLI at due time.
    sub_next="$(cat "$DATA/data/sub-auto-update.next" 2>/dev/null | tr -d '\r\n ')"
    case "$sub_next" in ''|*[!0-9]*) sub_next="" ;; esac
    sub_now="$(date +%s 2>/dev/null)"
    case "$sub_now" in ''|*[!0-9]*) sub_now="" ;; esac
    if [ -z "$sub_next" ]; then
      "$CTL" sub update --if-due >/dev/null 2>&1 || true
    elif [ "$sub_next" != "0" ] && [ -n "$sub_now" ] && [ "$sub_now" -ge "$sub_next" ]; then
      "$CTL" sub update --if-due >/dev/null 2>&1 || true
    fi
    # Always reconcile: mihomoctl itself checks the eBPF listener mode (fast
    # no-op for local; no YAML text parsing here) and rebuilds/reloads only when
    # a detected downstream interface is missing from the runtime config.
    "$CTL" shared sync >/dev/null 2>&1 || true
    # Refresh the +.3gppnetwork.org nameserver-policy when the mobile/IMS PDN
    # changes. The CLI skips empty/timeout lookups, no-ops unchanged lists and
    # only rewrites the runtime when the selected DNS or interface changed.
    "$CTL" system-dns sync >/dev/null 2>&1 || true
    sleep 15
  done
fi

# initPending 重试（customize.sh 的 init 失败标记方案）：customize.sh 在
# mihomoctl init 失败时向 module.prop 写入 initPending=true；本脚本每次开机
# （完整运行）检测到标记后重试 init，成功后清除标记。--rules-watch 分支已在
# 上方退出，不会走到这里；autostart=off 时也会执行（init 与自启动无关）。
if grep -q '^initPending=true' "$MODDIR/module.prop" 2>/dev/null; then
  if [ -x "$CTL" ]; then
    if run_logged "$CTL" init; then
      grep -v '^initPending=true' "$MODDIR/module.prop" > "$MODDIR/module.prop.tmp" 2>/dev/null
      if [ -s "$MODDIR/module.prop.tmp" ]; then
        mv -f "$MODDIR/module.prop.tmp" "$MODDIR/module.prop" 2>/dev/null
        chmod 644 "$MODDIR/module.prop" 2>/dev/null
      else
        rm -f "$MODDIR/module.prop.tmp" 2>/dev/null
      fi
      log "initPending: deferred init succeeded; marker cleared"
    else
      log "initPending: deferred init failed; marker kept for next boot"
    fi
  else
    log "initPending: mihomoctl not executable; marker kept"
  fi
fi

# 0) 开机自启动开关（由 App / `mihomoctl autostart on` 写入；文件缺失或非 on 时默认关闭）
AUTOSTART_FILE="$DATA/config/autostart.conf"
AUTOSTART="off"
if [ -f "$AUTOSTART_FILE" ]; then
  AUTOSTART="$(cat "$AUTOSTART_FILE" 2>/dev/null | tr 'A-Z' 'a-z' | tr -d '\r\n ')"
fi
if [ "$AUTOSTART" != "on" ]; then
  log "autostart disabled (config/autostart.conf=${AUTOSTART:-missing}); leaving core stopped"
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

# 2b) cgroup 隔离结构（task #020）：此时 cgroup v2 已就绪，重试创建并记录结果。
# 核心经 __core-launch 放入 core 独占子 cgroup；mihomoctl 进程放入 bypass 旁路 cgroup。
if setup_cgroups; then
  log "cgroup isolation ready: $CGROUP_ROOT (core=exclusive, mihomoctl=bypass)"
else
  log "cgroup isolation unavailable; core/mihomoctl run without isolation cgroups"
fi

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
  if run_logged "$CTL" start; then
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
[ -x "$MODDIR/dns-guard.sh" ] && run_logged "$MODDIR/dns-guard.sh" enable
consecutive=0
last_pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
started_at=$(date +%s 2>/dev/null)
[ -z "$started_at" ] && started_at=0

# Oplus / ColorOS netd per-UID socket limit maps (pinned). Present only on
# ColorOS/OxygenOS/realmeUI kernels; on every other device all checks below are
# three cheap `[ -e ]` tests and no extra process is spawned.
OPLUS_WLAN_MAP=/sys/fs/bpf/map_oplus-netd_app_wlan_socket_uid_limit_map
OPLUS_QCOM_MAP=/sys/fs/bpf/map_oplus-netd_app_qcom_socket_uid_limit_map
OPLUS_MTK_MAP=/sys/fs/bpf/map_oplus-netd_app_mtk_socket_uid_limit_map
oplus_maps_present() {
  [ -e "$OPLUS_WLAN_MAP" ] || [ -e "$OPLUS_QCOM_MAP" ] || [ -e "$OPLUS_MTK_MAP" ]
}
# First time the maps are seen, poll at 5s for 5 minutes (boot window), then 15s.
oplus_fast_until=0

# 4) 巡检循环：异常退出有限次退避重启；运行中定期同步 shared 下联网卡
while true; do
  sleep_sec=15
  if oplus_maps_present; then
    now_ts=$(date +%s 2>/dev/null)
    if [ -n "$now_ts" ]; then
      [ "$oplus_fast_until" -eq 0 ] && oplus_fast_until=$((now_ts + 300))
      [ "$now_ts" -lt "$oplus_fast_until" ] && sleep_sec=5
    fi
  fi
  sleep "$sleep_sec"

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
    if run_logged "$CTL" start; then
      last_pid=$(cat "$RT/mihomo.pid" 2>/dev/null)
      started_at=$(date +%s 2>/dev/null)
      [ -z "$started_at" ] && started_at=0
      log "core restarted pid=$last_pid"
      [ -x "$MODDIR/dns-guard.sh" ] && run_logged "$MODDIR/dns-guard.sh" enable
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
  run_logged "$CTL" shared sync

  # ColorOS / Oplus：清除 netd 对 Google 全家桶的 UID 联网限制（其他机型下不 spawn）
  if oplus_maps_present; then
    run_logged "$CTL" oplus-gms clear
  fi
done
