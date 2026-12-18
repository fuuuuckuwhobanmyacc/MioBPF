#!/system/bin/sh
DATA=/data/adb/mihomo-ebpf
echo '== runtime providers'
for n in 订阅 A 订阅 B 订阅 C; do
  if grep -q "subscriptions/providers/$n.yaml" "$DATA/runtime/config.yaml"; then
    echo "runtime_provider_$n=yes"
  else
    echo "runtime_provider_$n=no"
  fi
done
echo '== source use/default'
grep -n -E 'default-selected:|use:' "$DATA/config/proxy-groups.yaml"
echo '== source provider paths'
grep -o '/data/adb/mihomo-ebpf/subscriptions/providers/[^"}]*\.yaml' "$DATA/config/proxy-groups.yaml" | sort -u
echo '== meta enabled'
/data/adb/modules/mihomo-ebpf/bin/mihomoctl sub list | grep -E '"name"|"enabled"'
