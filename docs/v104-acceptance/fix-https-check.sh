#!/system/bin/sh
# Fetch a public YAML over HTTPS and show whether it looks like a subscription.
URL="$1"
OUT=/data/local/tmp/sample-sub.yaml
curl -s --max-time 30 -o "$OUT" "$URL"
echo "bytes: $(wc -c < "$OUT")"
echo "proxies line:"
grep -n '^proxies:' "$OUT" | head -2
echo "head:"
sed -n '1,40p' "$OUT"
