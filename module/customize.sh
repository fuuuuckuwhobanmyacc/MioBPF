#!/system/bin/sh
# customize.sh — Magisk / KernelSU / APatch 安装脚本
# 职责：架构校验、权限设置、首次初始化持久目录（缺失才从 defaults 复制，覆盖升级不覆盖用户数据）
SKIPUNZIP=0

MODDIR="${MODPATH:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"

ui_print() { echo "$1"; }
abort() { ui_print "! $1"; exit 1; }

# init 失败标记（见下方第 4 节）：写入 module.prop 的一行 initPending=true。
# 模块管理器只读取已知键（id/name/version/...），未知键被忽略，因此追加该行安全。
# service.sh 每次开机检测到标记后重试 mihomoctl init，成功后清除。
mark_init_pending() {
  PROP="$MODDIR/module.prop"
  [ -f "$PROP" ] || return 0
  grep -v '^initPending=' "$PROP" > "$PROP.tmp" 2>/dev/null
  if [ -s "$PROP.tmp" ]; then
    mv -f "$PROP.tmp" "$PROP" 2>/dev/null
    chmod 644 "$PROP" 2>/dev/null
  else
    rm -f "$PROP.tmp" 2>/dev/null
  fi
  echo "initPending=true" >> "$PROP" 2>/dev/null
}

# 1) 架构校验：仅 arm64-v8a
ARCH="${ARCH:-$(getprop ro.product.cpu.abi 2>/dev/null)}"
case "$ARCH" in
  arm64*|aarch64*) ;;
  *) abort "不支持的架构: ${ARCH:-unknown}（仅支持 arm64-v8a）" ;;
esac

# 2) 运行环境探测
ROOT_IMPL="unknown"
if [ -n "${MAGISK_VER:-}" ] || [ -d /data/adb/magisk ]; then
  ROOT_IMPL="Magisk"
elif [ -n "${KSU:-}" ] || [ -d /data/adb/ksu ]; then
  ROOT_IMPL="KernelSU"
elif [ -n "${APATCH:-}" ] || [ -d /data/adb/ap ]; then
  ROOT_IMPL="APatch"
else
  ui_print "! 未检测到 Magisk / KernelSU / APatch 环境，继续安装（需要 root 才能运行）"
fi
ui_print "- 运行环境: $ROOT_IMPL"

# 3) 设置权限
chmod 0755 "$MODDIR/bin/mihomo" 2>/dev/null
chmod 0755 "$MODDIR/bin/mihomoctl" 2>/dev/null
chmod 0755 "$MODDIR/customize.sh" "$MODDIR/service.sh" "$MODDIR/uninstall.sh" "$MODDIR/dns-guard.sh" 2>/dev/null
# 模块不再提供 WebUI；清理覆盖升级时可能残留的旧静态页。
rm -rf "$MODDIR/webroot"

# 3.5) 控制器 App 安装/升级（随模块内置；失败不阻断模块安装）
CONTROLLER_APK="$MODDIR/controller/MioBPF-Controller.apk"
CONTROLLER_META="$MODDIR/controller/version.txt"
CONTROLLER_PKG="com.miobpf.manager"
if [ -f "$CONTROLLER_APK" ]; then
  NEW_VC=""
  NEW_NAME=""
  if [ -f "$CONTROLLER_META" ]; then
    NEW_VC="$(sed -n 's/^versionCode=//p' "$CONTROLLER_META" 2>/dev/null | head -1 | tr -d '\r\n ')"
    NEW_NAME="$(sed -n 's/^versionName=//p' "$CONTROLLER_META" 2>/dev/null | head -1 | tr -d '\r\n ')"
  fi

  PM_BIN="$(command -v pm 2>/dev/null || true)"
  if [ -z "$PM_BIN" ] && [ -x /system/bin/pm ]; then
    PM_BIN="/system/bin/pm"
  fi

  if [ -z "$PM_BIN" ]; then
    ui_print "! 未找到 pm，跳过控制器自动安装；可手动安装 $CONTROLLER_APK"
  else
    CUR_VC="$("$PM_BIN" dump "$CONTROLLER_PKG" 2>/dev/null | sed -n 's/.*versionCode=\([0-9][0-9]*\).*/\1/p' | head -1)"
    [ -z "$CUR_VC" ] && CUR_VC="$(dumpsys package "$CONTROLLER_PKG" 2>/dev/null | sed -n 's/.*versionCode=\([0-9][0-9]*\).*/\1/p' | head -1)"

    if [ -n "$CUR_VC" ] && [ -n "$NEW_VC" ] && [ "$CUR_VC" -ge "$NEW_VC" ] 2>/dev/null; then
      ui_print "- 控制器 App 已是 v${NEW_NAME:-$NEW_VC}（code $NEW_VC），跳过安装"
    else
      ui_print "- 安装内置控制器 App v${NEW_NAME:-unknown}（code ${NEW_VC:-unknown}）"
      # 不加 -g：控制器仅声明安装期权限（INTERNET / ACCESS_NETWORK_STATE /
      # QUERY_ALL_PACKAGES），没有运行时（危险）权限，无需自动授予全部权限。
      "$PM_BIN" install -r "$CONTROLLER_APK" >/dev/null 2>&1
      if [ $? -eq 0 ]; then
        ui_print "- 控制器 App 安装完成"
      else
        ui_print "! 控制器 App 安装失败：请检查签名冲突，或手动安装 $CONTROLLER_APK"
      fi
    fi
  fi
fi

# 4) 初始化持久目录（由 mihomoctl init 完成：只在文件缺失时复制 defaults，
#    替换 __SECRET__ / __DATA_DIR__ 占位符，生成持久随机 secret；已有配置/订阅/日志绝不覆盖）
export MIHOMO_MODULE_DIR="$MODDIR"
export MIHOMO_DATA_DIR="$DATA"
export MIHOMO_RUNTIME_DIR="$RT"

mkdir -p "$DATA/config" "$DATA/subscriptions/providers" "$DATA/rules" "$DATA/cache" \
         "$DATA/data/logs" "$DATA/data/smart" "$DATA/data/geo" "$DATA/runtime" "$RT" 2>/dev/null
chmod 700 "$DATA/config" "$DATA/subscriptions" "$RT" 2>/dev/null

INSTALL_LOG="$DATA/data/logs/install.log"
if [ -x "$MODDIR/bin/mihomoctl" ]; then
  # Keep init's own exit code: redirect stderr to the install log with >>,
  # never pipe through tee (mksh has no pipefail, the pipe would mask $?).
  INSTALL_VER="$(grep '^version=' "$MODDIR/module.prop" 2>/dev/null | head -1 | cut -d= -f2-)"
  printf '\n=== install %s @ %s ===\n' "${INSTALL_VER:-unknown}" "$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null)" >>"$INSTALL_LOG" 2>/dev/null || true
  "$MODDIR/bin/mihomoctl" init >>"$INSTALL_LOG" 2>&1
  RC=$?
  if [ $RC -ne 0 ]; then
    # init 失败：明确报错并写 initPending 标记，由 service.sh 开机重试；不 abort。
    # 评估（为何不用 abort）：init 对持久数据（/data/adb/mihomo-ebpf）做迁移/重建
    # 且无法回滚；覆盖升级时 abort 会让模块管理器保留旧版模块二进制，而持久数据
    # 可能已被失败的 init 向前迁移——旧二进制面对新格式数据存在版本错配风险；
    # 且磁盘满、用户配置校验失败等瞬时/可修复故障会阻断后续所有升级。标记方案：
    # 安装照常完成（新二进制+已迁移数据版本一致），失败信息写入 install.log 并
    # 在上方明确提示，下次开机 service.sh 自动重试 init，成功后清除标记。
    ui_print "! mihomoctl init 返回非零($RC)；详见 $INSTALL_LOG，或手动执行 mihomoctl init"
    ui_print "! 已写入 initPending 标记：下次开机 service.sh 将自动重试 init"
    mark_init_pending
  fi
else
  ui_print "! 未找到可执行的 bin/mihomoctl，跳过首次初始化"
fi
chmod 600 "$DATA/config/base.yaml" 2>/dev/null

# 5) 任务 #047：直连旁路地区选择（安装期）。
#    优先级：MIHOMO_BYPASS_REGION 预置 > 音量键选择（getevent 读 /dev/input，
#    不依赖 TTY；音量+/音量- 循环切换预置地区，窗口超时未按键则默认 cn）>
#    TTY 交互（read，无音量键设备时回落）> 默认 cn。只下载/落盘所选地区
#    （cn 为内置默认，无需下载）。音量键窗口时长可用 MIHOMO_REGION_PICK_SECS 覆盖。
REGION_PRESETS="cn ru ir mm tm by pk"

# 返回第一个上报音量键的输入设备路径；无则非零退出。
find_volume_dev() {
  for e in /dev/input/event*; do
    [ -r "$e" ] || continue
    if getevent -i "$e" 2>/dev/null | grep -q "KEY_VOLUMEUP"; then
      echo "$e"
      return 0
    fi
  done
  return 1
}

# 在 $secs 窗口内监听音量键事件：音量+ 向后、音量- 向前循环预置列表；
# 窗口结束（超时）提交当前选择；全程未按键 → cn（默认）。仅输出所选地区码。
pick_region_volume() {
  dev="$1"
  secs="${MIHOMO_REGION_PICK_SECS:-10}"
  tmp="${MIHOMO_TMPDIR:-/data/local/tmp}/mihomo-region-events.$$"
  timeout "$secs" getevent -ql "$dev" >"$tmp" 2>/dev/null &
  gpid=$!
  wait "$gpid" 2>/dev/null
  ups=$(grep -c "KEY_VOLUMEUP" "$tmp" 2>/dev/null)
  downs=$(grep -c "KEY_VOLUMEDOWN" "$tmp" 2>/dev/null)
  rm -f "$tmp" 2>/dev/null
  case "$ups" in ''|*[!0-9]*) ups=0 ;; esac
  case "$downs" in ''|*[!0-9]*) downs=0 ;; esac
  n=0
  for r in $REGION_PRESETS; do n=$((n+1)); done
  delta=$(( (ups - downs) % n ))
  [ "$delta" -lt 0 ] && delta=$(( delta + n ))
  i=0
  for r in $REGION_PRESETS; do
    if [ "$i" -eq "$delta" ]; then echo "$r"; return 0; fi
    i=$(( i + 1 ))
  done
  echo "cn"
}

if [ -x "$MODDIR/bin/mihomoctl" ]; then
  REGION="${MIHOMO_BYPASS_REGION:-}"
  if [ -z "$REGION" ]; then
    VDEV="$(find_volume_dev 2>/dev/null || true)"
    if [ -n "$VDEV" ] && command -v getevent >/dev/null 2>&1 && command -v timeout >/dev/null 2>&1; then
      ui_print "- 音量键选择直连地区（${MIHOMO_REGION_PICK_SECS:-10}s 内按 音量+/音量- 切换，超时默认 cn）:"
      ui_print "  $REGION_PRESETS"
      REGION="$(pick_region_volume "$VDEV")"
      ui_print "- 地区选择（音量键）: ${REGION}"
    elif [ -t 0 ]; then
      ui_print "- 选择直连旁路地区（默认 cn）:"
      ui_print "  1) cn  2) ru  3) ir  4) mm  5) tm  6) by  7) pk"
      CHOSEN=""
      if read -r -t 15 CHOSEN; then
        case "$CHOSEN" in
          1|cn) REGION="cn" ;; 2|ru) REGION="ru" ;; 3|ir) REGION="ir" ;;
          4|mm) REGION="mm" ;; 5|tm) REGION="tm" ;; 6|by) REGION="by" ;; 7|pk) REGION="pk" ;;
        esac
      fi
    fi
  fi
  [ -z "$REGION" ] && REGION="cn"
  case "$REGION" in cn|ru|ir|mm|tm|by|pk) ;; *) REGION="cn" ;; esac
  if [ "$REGION" != "cn" ]; then
    ui_print "- 设置旁路地区: $REGION（下载规则集）"
    "$MODDIR/bin/mihomoctl" rules region set "$REGION" >>"$INSTALL_LOG" 2>&1 ||
      ui_print "! 地区 $REGION 设置失败，保持默认 cn（详见 $INSTALL_LOG）"
  else
    ui_print "- 旁路地区: cn（默认，规则集已内置）"
  fi
  printf 'region=%s @ %s\n' "$REGION" "$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null)" >>"$INSTALL_LOG" 2>/dev/null || true
fi

ui_print "- 持久数据目录: $DATA（覆盖升级不会清空）"
ui_print "- 安装完成：重启后模块会等待 sys.boot_completed 与 cgroup2 就绪再拉起核心"
