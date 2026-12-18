#!/system/bin/sh
date
echo '--- routes'
ip route show table all | grep default | head -5
echo '--- wifi'
dumpsys wifi | grep -i 'Wi-Fi is' | head -2
echo '--- dns'
getprop net.dns1
echo '--- curl verbose google'
curl -v --max-time 15 https://www.google.com/generate_204 2>&1 | head -25
echo '--- curl code github'
curl -s -o /dev/null -w 'code=%{http_code}\n' --max-time 15 https://raw.githubusercontent.com/MetaCubeX/mihomo/Meta/docs/config.yaml
echo '--- log tail'
tail -5 /data/adb/mihomo-ebpf/data/logs/mihomo.log
