#!/system/bin/sh
grep -a '08:48:55' /data/adb/mihomo-ebpf/data/logs/mihomo.log | grep -E 'Start initial|cgroup active'
