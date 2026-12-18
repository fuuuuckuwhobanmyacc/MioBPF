#!/system/bin/sh
# customize.sh — Magisk / KernelSU / APatch 安装脚本
# 职责：架构校验、权限设置、首次初始化持久目录（缺失才从 defaults 复制，覆盖升级不覆盖用户数据）
SKIPUNZIP=0

MODDIR="${MODPATH:-${0%/*}}"
DATA="${MIHOMO_DATA_DIR:-/data/adb/mihomo-ebpf}"
RT="${MIHOMO_RUNTIME_DIR:-/dev/mihomo-ebpf}"

ui_print() { echo "$1"; }
abort() { ui_print "! $1"; exit 1; }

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

# 4) 初始化持久目录（由 mihomoctl init 完成：只在文件缺失时复制 defaults，
#    替换 __SECRET__ / __DATA_DIR__ 占位符，生成持久随机 secret；已有配置/订阅/日志绝不覆盖）
export MIHOMO_MODULE_DIR="$MODDIR"
export MIHOMO_DATA_DIR="$DATA"
export MIHOMO_RUNTIME_DIR="$RT"

mkdir -p "$DATA/config" "$DATA/subscriptions/providers" "$DATA/rules" "$DATA/cache" \
         "$DATA/data/logs" "$DATA/data/smart" "$DATA/data/geo" "$DATA/runtime" "$RT" 2>/dev/null
chmod 700 "$DATA/config" "$DATA/subscriptions" "$RT" 2>/dev/null

if [ -x "$MODDIR/bin/mihomoctl" ]; then
  "$MODDIR/bin/mihomoctl" init >/dev/null 2>&1
  if [ $? -ne 0 ]; then
    ui_print "! mihomoctl init 返回非零；请检查二进制权限/架构，或手动执行 mihomoctl init"
  fi
else
  ui_print "! 未找到可执行的 bin/mihomoctl，跳过首次初始化"
fi
chmod 600 "$DATA/config/base.yaml" 2>/dev/null

ui_print "- 持久数据目录: $DATA（覆盖升级不会清空）"
ui_print "- 安装完成：重启后模块会等待 sys.boot_completed 与 cgroup2 就绪再拉起核心"
