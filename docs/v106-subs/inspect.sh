#!/system/bin/sh
DATA=/data/adb/mihomo-ebpf
CTL=/data/adb/modules/mihomo-ebpf/bin/mihomoctl
echo '== date'
date
echo '== effective state'
cat /dev/mihomo-ebpf/effective-state.json 2>/dev/null
echo
echo '== service log tail'
tail -15 "$DATA/data/logs/service.log"
echo '== core starts log'
grep -a 'core started' "$DATA/data/logs/service.log" | tail -5
echo '== mihomo start lines'
grep -a -E 'Start initial provider|Start initial configuration|cgroup active' "$DATA/data/logs/mihomo.log" | tail -12
echo '== pid'
cat /dev/mihomo-ebpf/mihomo.pid 2>/dev/null
echo
echo '== autostart'
"$CTL" autostart
