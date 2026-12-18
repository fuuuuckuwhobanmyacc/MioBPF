#!/system/bin/sh
# Post-upgrade DNS acceptance: query Play domains through the local mihomo API.
S=$(sed -n 's/^secret:[[:space:]]*//p' /data/adb/mihomo-ebpf/config/base.yaml | tr -d '"' | head -1)
for n in services.googleapis.cn play-fe.googleapis.com xn--ngstr-lra8j.com; do
  echo "== $n"
  curl -s --max-time 20 -H "Authorization: Bearer $S" \
    "http://127.0.0.1:9090/dns/query?name=$n&type=A"
  echo
done
