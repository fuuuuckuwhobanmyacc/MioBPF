#!/system/bin/sh
# Print the currently selected member of the PROXY group through the local API.
S=$(sed -n 's/^secret:[[:space:]]*//p' /data/adb/mihomo-ebpf/config/base.yaml | tr -d '"' | head -1)
curl -s --max-time 15 -H "Authorization: Bearer $S" http://127.0.0.1:9090/proxies/PROXY | sed 's/,"all":\[[^]]*\]//'
echo
