#!/system/bin/sh
DATA=/data/adb/mihomo-ebpf
echo '== runtime providers'
for n in 免流云机场 吹雪云 水牛云; do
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
