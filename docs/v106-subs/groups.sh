#!/system/bin/sh
# Print the live PROXY and SMART controller groups (no secrets in output).
S=$(sed -n 's/^secret:[[:space:]]*//p' /data/adb/mihomo-ebpf/config/base.yaml | tr -d '"' | head -1)
for g in PROXY SMART; do
  echo "== $g"
  curl -s --max-time 15 -H "Authorization: Bearer $S" "http://127.0.0.1:9090/proxies/$g"
  echo
done
