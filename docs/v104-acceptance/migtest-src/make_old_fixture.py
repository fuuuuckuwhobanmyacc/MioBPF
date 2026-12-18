# Build a v1.0.3-style old config by stripping the Play exceptions from the
# current (v1.0.4) rules.yaml / dns.yaml. Used only for the isolated init
# migration acceptance test on the device.
import io
import re
import sys

src = sys.argv[1]

rules_path = src + r"\rules-v1.0.3-模拟.yaml"
dns_path = src + r"\dns-v1.0.3-模拟.yaml"

play_rules = {
    "xn--ngstr-lra8j.com",
    "googleapis.cn",
    "gvt0.com",
    "gvt1.com",
    "gvt2.com",
    "gvt3.com",
    "googleusercontent.com",
    "googleapis.com",
}
rule_comments = {
    "  # Google Play download / front-end: force proxy before CN domain/IP rules.",
    "  # xn--ngstr-lra8j.com is the actual Play Store CDN host; googleapis.cn is",
    "  # the China Play front-end domain that must not be captured by cn_domain.",
}
play_dns_keys = [
    "+.xn--ngstr-lra8j.com",
    "+.googleapis.cn",
    "+.googleapis.com",
    "+.gvt1.com",
    "+.gvt2.com",
    "+.gvt3.com",
]
dns_comments = {
    "  # Play Store 的下载 CDN 与前端域名显式走代理 DoH，避免被 cn_domain 或国内",
    "  # DNS 解析到国内 GGC；这些 domain-policy 必须排在 rule-set:cn_domain 之前，",
    "  # 否则 mihomo 会先命中 cn_domain 并返回国内 DoH 的结果。",
}

# rules
lines = io.open(rules_path, encoding="utf-8").read().splitlines(keepends=True)
out = []
removed_rules = 0
for line in lines:
    s = line.rstrip("\r\n")
    if s in rule_comments:
        continue
    m = re.match(r"^  - DOMAIN-SUFFIX,([^,]+),PROXY$", s)
    if m and m.group(1) in play_rules:
        removed_rules += 1
        continue
    out.append(line)
io.open(rules_path, "w", encoding="utf-8", newline="").write("".join(out))
print("rules removed:", removed_rules)

# dns: drop the 3-line comment block and each play nameserver-policy block
lines = io.open(dns_path, encoding="utf-8").read().splitlines(keepends=True)
out = []
i = 0
removed_dns = 0
while i < len(lines):
    s = lines[i].rstrip("\r\n")
    if s in dns_comments:
        i += 1
        continue
    key = None
    for k in play_dns_keys:
        if s == '    "%s":' % k:
            key = k
            break
    if key is not None:
        j = i + 1
        # skip the two server list lines belonging to this key
        while j < len(lines) and lines[j].startswith("      - https://"):
            j += 1
        removed_dns += 1
        i = j
        continue
    out.append(lines[i])
    i += 1
io.open(dns_path, "w", encoding="utf-8", newline="").write("".join(out))
print("dns blocks removed:", removed_dns)
