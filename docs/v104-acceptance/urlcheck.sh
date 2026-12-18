#!/system/bin/sh
# usage: urlcheck.sh <url>
# Prints response metadata and whether the body is Clash/Mihomo YAML with proxies.
u="$1"
hdr=/data/local/tmp/urlcheck-headers.txt
body=/data/local/tmp/urlcheck-body.bin
code=$(curl -sS -D "$hdr" -o "$body" -w '%{http_code}' --max-time 40 "$u")
echo "http=$code bytes=$(wc -c < "$body")"
grep -i '^content-type:' "$hdr" | tr -d '\r'
grep -i '^profile-title:' "$hdr" | tr -d '\r'
grep -i '^subscription-userinfo:' "$hdr" | tr -d '\r'
head -c 60 "$body" | tr -d '\r\n'; echo
if grep -q '^proxies:' "$body"; then echo 'has_proxies_yaml=yes'; else echo 'has_proxies_yaml=no'; fi
