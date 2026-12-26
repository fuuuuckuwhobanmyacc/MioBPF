#!/usr/bin/env bash
# Host-side integration test for mihomoctl using a real same-commit mihomo binary
# for `-t` validation and optional runtime API tests.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

CTL="${MIHOMOCTL:-}"
if [ -z "$CTL" ]; then
  if [ -f build/host/mihomoctl.exe ]; then CTL="build/host/mihomoctl.exe"; else CTL="build/host/mihomoctl"; fi
fi
if [ ! -f "$CTL" ]; then
  echo "ERROR: mihomoctl host binary not found: $CTL (run build.sh first)" >&2
  exit 1
fi
CORE="${MIHOMO_TEST_CORE:-}"
if [ -z "$CORE" ] || [ ! -f "$CORE" ]; then
  echo "ERROR: set MIHOMO_TEST_CORE to a runnable same-commit mihomo binary" >&2
  exit 1
fi
PORT="${TEST_PORT:-18765}"

IT="$ROOT/build/it"
rm -rf "$IT"
mkdir -p "$IT/module" "$IT/pm"
cp -r module/defaults "$IT/module/"
cat > "$IT/pm/user-0.txt" <<'EOF'
package:com.android.phone uid:1001
package:com.android.providers.telephony uid:1001
package:com.tencent.mm uid:10123
package:com.example.reader uid:10456
EOF
cat > "$IT/pm/user-10.txt" <<'EOF'
package:com.android.phone uid:1001
package:com.tencent.mm uid:1010123
package:com.example.reader uid:1010456
EOF

export MIHOMO_DEV_ROOT="$(cd "$IT" && pwd)"
export MIHOMO_CORE_BIN="$(cd "$(dirname "$CORE")" && pwd)/$(basename "$CORE")"
export MIHOMO_PM_DIR="$(cd "$IT/pm" && pwd)"
# Task #023: captured /proc tree for the low-AID snapshot comm scan (same
# host-test hook pattern as MIHOMO_PM_DIR). PID 4242 runs as uid 1001 (low
# platform AID); PID 5678 runs as uid 10123 (above the platform bound).
mkdir -p "$IT/proc/4242" "$IT/proc/5678"
printf 'Name:\tsystem_server\nUid:\t1001\t1001\t1001\t1001\n' > "$IT/proc/4242/status"
printf 'system_server\n' > "$IT/proc/4242/comm"
printf 'Uid:\t10123\t10123\t10123\t10123\n' > "$IT/proc/5678/status"
printf 'mm\n' > "$IT/proc/5678/comm"
export MIHOMO_PROC_DIR="$IT/proc"
DATA="$MIHOMO_DEV_ROOT/data"

python tests/http_server.py "$PORT" > "$IT/http.log" 2>&1 &
SERVER_PID=$!
cleanup() { kill "$SERVER_PID" 2>/dev/null; wait "$SERVER_PID" 2>/dev/null; }
trap cleanup EXIT
for i in $(seq 1 40); do
  if curl --noproxy '*' -s -o /dev/null "http://127.0.0.1:$PORT/empty.yaml"; then break; fi
  sleep 0.2
done

PASS=0; FAIL=0; LAST_RC=0
ok() { PASS=$((PASS+1)); echo "  PASS  $1"; }
bad() { FAIL=$((FAIL+1)); echo "  FAIL  $1"; sed -n '1,25p' "$IT/out.json" 2>/dev/null; }
run() { shift 0; local name="$1"; shift; "$CTL" "$@" > "$IT/out.json" 2> "$IT/err.log"; LAST_RC=$?; return 0; }
assert_ok() { if [ "$LAST_RC" -eq 0 ]; then ok "$1"; else bad "$1 (rc=$LAST_RC)"; fi; }
assert_fail() { if [ "$LAST_RC" -ne 0 ]; then ok "$1"; else bad "$1 (expected failure)"; fi; }
assert_py() {
  local name="$1" code="$2"
  if python -c "$code" "$IT/out.json" "$DATA" "$IT" "$PORT" 2>"$IT/assert.err"; then
    ok "$name"
  else
    echo "--- assert error:"; cat "$IT/assert.err"; bad "$name"
  fi
}

# recomp_mrs SOURCE BASENAME LEVEL: recompress a valid .mrs at a different zstd
# level (identical decoded payload, different bytes) and echo the fixture's
# file name; the fixture server serves it at /rules/rec/<name> for
# `rules update --url http://...`. Local file:// rule sources are allowlisted
# to user storage dirs (#011), so integration fixtures use the HTTP surface.
# Dependency: requires Python 3.14+ (uses the stdlib `compression.zstd` module).
recomp_mrs() {
  python - "$1" "$IT" "$2" "$3" <<'PY'
import compression.zstd as z, sys, os
data = open(sys.argv[1], "rb").read()
payload = z.decompress(data)
dst = os.path.join(sys.argv[2], sys.argv[3])
with open(dst, "wb") as f:
    f.write(z.compress(payload, level=int(sys.argv[4])))
print(sys.argv[3])
PY
}

echo "== 1. init =="
run init init; assert_ok "init succeeds"
assert_py "init created config + offline rules" '
import sys,os,json,re
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["secret_generated"]
data=sys.argv[2]
for f in ["config/base.yaml","config/inbound.yaml","config/dns.yaml","config/proxy-groups.yaml","config/rules.yaml","config/app-policy.conf","rules/cn_ip.mrs","rules/cn_domain.mrs"]:
    assert os.path.exists(os.path.join(data,f)), f
base=open(os.path.join(data,"config/base.yaml"),encoding="utf-8").read()
assert "__SECRET__" not in base and "__DATA_DIR__" not in base
m=re.search(r"secret:\s*\"([0-9a-f]+)\"", base)
assert m and len(m.group(1))==48
'
SECRET="$(python -c "import re,sys;print(re.search(r'secret:\s*\"([0-9a-f]+)\"',open(sys.argv[1],encoding='utf-8').read()).group(1))" "$DATA/config/base.yaml")"
BASE1="$(sha256sum "$DATA/config/base.yaml" | cut -d' ' -f1)"
echo "0:com.example.reader bypass" > "$DATA/config/app-policy.conf"
run init2 init; assert_ok "second init succeeds"
assert_py "init preserves existing user config" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] and not d["secret_generated"]
assert "config/base.yaml" in d["preserved"]
'
[ "$BASE1" = "$(sha256sum "$DATA/config/base.yaml" | cut -d' ' -f1)" ] && ok "base.yaml unchanged by re-init" || bad "base.yaml changed by re-init"
cp "$IT/module/defaults/app-policy.conf" "$DATA/config/app-policy.conf"

echo "== 2. merge =="
run merge merge; assert_ok "merge succeeds with mihomo -t"
assert_py "runtime config valid and policy injected" '
import sys,json,os
d=json.load(open(sys.argv[1])); assert d["ok"] and d["validated"]
data=sys.argv[2]
rt=open(os.path.join(data,"runtime/config.yaml"),encoding="utf-8").read()
assert "ipv6: true" in rt and "store-selected: false" in rt
assert "type: ebpf" in rt and "mode: local" in rt
assert "cn_ip" in rt and "dns-mode: hijack" in rt
assert "exclude-uid:" in rt and "- 1001" in rt
assert "enhanced-mode: redir-host" in rt and "fake-ip-range" not in rt
assert os.path.exists(os.path.join(data,"cache/nodes-index.json"))
'
assert_py "default config carries Play exceptions and keeps cn_ip bypass" '
import sys,os
data=sys.argv[2]
rt=open(os.path.join(data,"runtime/config.yaml"),encoding="utf-8").read()
inbound=open(os.path.join(data,"config/inbound.yaml"),encoding="utf-8").read()
assert "bypass-rule-set: [cn_ip]" in inbound
assert "data-plane: cgroup" in inbound and "dns-mode: hijack" in inbound
cn_domain_pos=rt.index("RULE-SET,cn_domain,DIRECT")
for domain in ["xn--ngstr-lra8j.com","googleapis.cn","gvt0.com","gvt1.com","gvt2.com","gvt3.com","googleusercontent.com","googleapis.com"]:
    rule="DOMAIN-SUFFIX,"+domain+",PROXY"
    pos=rt.index(rule)
    assert pos < cn_domain_pos, rule
cn_domain_policy_pos=rt.index("rule-set:cn_domain:")
for domain in ["xn--ngstr-lra8j.com","googleapis.cn","googleapis.com","gvt1.com","gvt2.com","gvt3.com"]:
    key="+."+domain
    pos=rt.index(key)
    assert pos < cn_domain_policy_pos, key
assert "- rule-set:cn_domain" not in rt
'

echo "== 3. subscription add / decoupled nodes / preselect =="
printf 'X-Test: tok-value\n' > "$IT/headers.txt"
chmod 600 "$IT/headers.txt"
run subadd sub add --url "http://127.0.0.1:$PORT/sub.yaml?v=flip" --name demo --update-mode auto --update-interval-hours 12 --headers-file "$IT/headers.txt"
assert_ok "sub add (remote, 0600 headers file) succeeds"
assert_py "sub add redacts URL and never prints header values; new schema fields present" '
import sys,json,os
raw=open(sys.argv[1],encoding="utf-8").read()+open(sys.argv[3]+"/err.log",encoding="utf-8").read()
d=json.loads(open(sys.argv[1],encoding="utf-8").read())
s=d["subscription"]
assert d["ok"] and s["node_count"]==3 and s["userinfo"]["total"]==1073741824
assert s["source_type"]=="remote" and s["url"]=="http://***"
assert s["update_mode"]=="auto" and s["last_update_mode"]=="direct" and s["update_interval_hours"]==12
assert s["last_status"]=="ok" and s["last_error"]=="" and s["headers_file"].endswith("demo.json")
assert ("127.0.0.1:"+sys.argv[4]) not in raw and "tok-value" not in raw
meta=json.load(open(os.path.join(sys.argv[2],"subscriptions","meta.json"),encoding="utf-8"))
assert meta["schema"]==2 and "enabled" not in meta["subscriptions"]["demo"] and "history" not in json.dumps(meta)
'
[ -f "$DATA/subscriptions/providers/demo.yaml" ] && ok "provider file written" || bad "provider file missing"
case "$OSTYPE" in
  cygwin*|msys*|mingw*)
    # Windows has no POSIX permission bits; mihomoctl explicitly exempts the
    # 0600 headers-file input check on Windows (cmd/subcmd.go), and os.Chmod
    # only affects the read-only attribute there. No faithful stat can report
    # 600, so the mode assertion is POSIX-only.
    echo "  SKIP  managed headers file 0600 (Windows: no POSIX permission bits)"
    ;;
  *)
    HD_MODE="$(stat -c %a "$DATA/subscriptions/headers/demo.json" 2>/dev/null || true)"
    [ "$HD_MODE" = "600" ] && ok "managed headers file is 0600" || bad "managed headers file mode is $HD_MODE"
    ;;
esac
run sublist sub list; assert_ok "sub list succeeds"
assert_py "sub list redacts url and has no legacy enabled" '
import sys,json
raw=open(sys.argv[1],encoding="utf-8").read(); d=json.loads(raw)
s=d["subscriptions"][0]
assert s["url"]=="http://***" and "enabled" not in s
assert ("127.0.0.1:"+sys.argv[4]) not in raw and "tok-value" not in raw
'
run subget sub get demo; assert_ok "sub get succeeds"
assert_py "sub get exposes editable URL and private headers for editor prefill; list stays redacted" '
import sys,json
d=json.load(open(sys.argv[1])); s=d["subscription"]
assert s["url"].startswith("http://127.0.0.1:") and s["update_mode"]=="auto"
assert s["headers"]=={"X-Test":"tok-value"}
'
run nodes1 nodes list; assert_ok "nodes list (stopped core)"
assert_py "nodes-index uses prefixed effective names and per-subscription Smart groups" '
import sys,json
d=json.load(open(sys.argv[1])); groups={g["name"]:g for g in d["groups"]}
assert "PROXY" in groups and "Smart · demo" in groups and "SMART" not in groups
for name in ["DIRECT","Smart · demo","[demo] 节点A","[demo] 节点B","[demo] 节点C"]:
    assert name in groups["PROXY"]["members"], (name,groups["PROXY"]["members"])
assert d["nodes"]["[demo] 节点A"]["provider"]=="demo"
assert d["nodes"]["[demo] 节点A"]["display_name"]=="节点A"
assert "Smart · demo" in groups["PROXY"]["members"] and any(m.startswith("[demo] ") for m in groups["PROXY"]["members"])
g=groups["Smart · demo"]
assert g["type"]=="smart" and any("[demo] 节点A"==m for m in g["members"])
'
cp "$DATA/runtime/config.yaml" "$IT/runtime-before-presel.yaml"
run presel nodes preselect PROXY "[demo] 节点A"; assert_ok "nodes preselect PROXY prefixed node"
assert_py "preselect only patches proxy-groups yaml + index, not runtime" '
import sys,os,re,json,hashlib
data=sys.argv[2]; it=sys.argv[3]
a=open(it+"/runtime-before-presel.yaml","rb").read(); b=open(data+"/runtime/config.yaml","rb").read()
assert a==b, "runtime changed during preselect"
s=open(os.path.join(data,"config/proxy-groups.yaml"),encoding="utf-8").read()
assert re.search(r"default-selected:\s*[\x27\"]?\[demo\] 节点A", s), s
assert "# 代理组" in s
idx=json.load(open(os.path.join(data,"cache/nodes-index.json"),encoding="utf-8"))
pg=[g for g in idx["groups"] if g["name"]=="PROXY"][0]
assert pg["default_selected"]=="[demo] 节点A"
'
run presel_bad nodes preselect PROXY "不存在节点"; assert_fail "preselect rejects unknown node"
run presel_smart nodes preselect "Smart · demo" "[demo] 节点A"; assert_fail "preselect rejects non-select group"

echo "== 4. subscription update fallback & failure isolation =="
run subupd sub update demo --mode direct; assert_ok "sub update v2 with one-shot --mode direct succeeds"
assert_py "missing selected node falls back to first Smart; one-shot mode not persisted" '
import sys,json,os
d=json.load(open(sys.argv[1])); r=d["result"]
assert d["ok"] and r["ok"] and r["node_count"]==2 and r["last_update_mode"]=="direct", r
meta=json.load(open(os.path.join(sys.argv[2],"subscriptions/meta.json"),encoding="utf-8"))
st=meta["subscriptions"]["demo"]
assert st["update_mode"]=="auto" and st["last_update_mode"]=="direct"
assert st["last_status"]=="ok" and st["last_error"]=="" and st["node_count"]==2
assert "history" not in json.dumps(meta)
s=open(os.path.join(sys.argv[2],"config/proxy-groups.yaml"),encoding="utf-8").read()
assert "default-selected: Smart · demo" in s, s
prov=open(os.path.join(sys.argv[2],"subscriptions/providers/demo.yaml"),encoding="utf-8").read()
assert "节点A" not in prov
'
run addflaky sub add --url "http://127.0.0.1:$PORT/flaky.yaml" --name flaky --update-mode direct; assert_ok "sub add flaky fixture"
FLAKY_SHA="$(sha256sum "$DATA/subscriptions/providers/flaky.yaml" | cut -d' ' -f1)"
run updflaky sub update flaky; assert_fail "sub update rejects HTML error page"
assert_py "failed update records last_error and keeps old provider" '
import sys,json,os
data=sys.argv[2]
prov=open(os.path.join(data,"subscriptions/providers/flaky.yaml"),encoding="utf-8").read()
assert "节点A" in prov
meta=json.load(open(os.path.join(data,"subscriptions/meta.json"),encoding="utf-8"))
st=meta["subscriptions"]["flaky"]
assert st["last_status"]=="error" and "HTML" in st["last_error"] and st["update_mode"]=="direct"
'
[ "$FLAKY_SHA" = "$(sha256sum "$DATA/subscriptions/providers/flaky.yaml" | cut -d' ' -f1)" ] && ok "provider file bytes unchanged after failed update" || bad "provider file changed after failed update"
run dis sub disable flaky; assert_fail "legacy sub disable is rejected"
run use sub use flaky; assert_fail "legacy sub use is rejected"
run editurl sub edit flaky --url "http://127.0.0.1:$PORT/empty.yaml"; assert_ok "sub edit url succeeds"
assert_py "changing url keeps provider cache and nodes index until update" '
import sys,json,os
data=sys.argv[2]
idx=json.load(open(os.path.join(data,"cache/nodes-index.json"),encoding="utf-8"))
assert "[flaky] 节点A" in idx["nodes"]
'
# pass expected hash through env-free argv by comparing in shell instead
[ "$FLAKY_SHA" = "$(sha256sum "$DATA/subscriptions/providers/flaky.yaml" | cut -d' ' -f1)" ] && ok "edit url did not rewrite provider bytes" || bad "edit url changed provider bytes"
run rename sub edit demo --name demo2; assert_ok "renaming selected subscription succeeds"
assert_py "rename atomically updates provider files, Smart group refs, index and default-selected" '
import sys,json,os
data=sys.argv[2]
assert not os.path.exists(os.path.join(data,"subscriptions/providers/demo.yaml"))
assert os.path.exists(os.path.join(data,"subscriptions/providers/demo2.yaml"))
assert os.path.exists(os.path.join(data,"subscriptions/headers/demo2.json"))
rt=open(os.path.join(data,"runtime/config.yaml"),encoding="utf-8").read()
assert "Smart · demo2" in rt and "additional-prefix: \x27[demo2] \x27" in rt
idx=json.load(open(os.path.join(data,"cache/nodes-index.json"),encoding="utf-8"))
assert "[demo2] 节点B" in idx["nodes"] and "[demo] 节点B" not in idx["nodes"]
assert [g for g in idx["groups"] if g["name"]=="PROXY"][0]["default_selected"]=="Smart · demo2"
'
run rename_back sub edit demo2 --name demo; assert_ok "rename back to demo for later tests"
run rem sub remove flaky; assert_ok "sub remove flaky"
assert_py "remove deletes provider file and meta entry" '
import sys,os,json
data=sys.argv[2]
assert not os.path.exists(os.path.join(data,"subscriptions/providers/flaky.yaml"))
meta=json.load(open(os.path.join(data,"subscriptions/meta.json"),encoding="utf-8"))
assert "flaky" not in meta["subscriptions"] and "history" not in json.dumps(meta)
'
echo "== 5. rules update =="
OLD_RULE_SHA="$(sha256sum "$DATA/rules/cn_ip.mrs" | cut -d' ' -f1)"
run rulebad rules update cn_ip --url "http://127.0.0.1:$PORT/rules/bad.mrs"; assert_fail "rules update rejects HTML/bad mrs"
[ "$OLD_RULE_SHA" = "$(sha256sum "$DATA/rules/cn_ip.mrs" | cut -d' ' -f1)" ] && ok "old rule preserved after bad update" || bad "rule changed after bad update"
# Identical bytes: applyDownloaded short-circuits (no write, no .bak, no reload).
GOOD_SHA="$(sha256sum "$IT/module/defaults/cn_ip.mrs" | cut -d' ' -f1)"
run ruleok rules update cn_ip --url "http://127.0.0.1:$PORT/rules/valid-copy.mrs" --sha256 "$GOOD_SHA"; assert_ok "rules update with matching sha256 succeeds"
assert_py "identical bytes short-circuit: unchanged=true and no .bak written" '
import sys,json,os
r=json.load(open(sys.argv[1]))["result"]
assert r["ok"] and r.get("unchanged") is True, r
assert not os.path.exists(os.path.join(sys.argv[2],"rules","cn_ip.mrs.bak")), ".bak written on unchanged update"
'
# Byte-different but valid .mrs (recompressed zstd frame, identical decoded
# payload): a real update that must back the old bytes up to .bak and publish
# the new file. The fixture avoids the unchanged-bytes short-circuit.
REC_IP_NAME="$(recomp_mrs "$IT/module/defaults/cn_ip.mrs" rules-rec-ip.mrs 10)"
REC_IP_SHA="$(sha256sum "$IT/$REC_IP_NAME" | cut -d' ' -f1)"
run rulediff rules update cn_ip --url "http://127.0.0.1:$PORT/rules/rec/$REC_IP_NAME" --sha256 "$REC_IP_SHA"; assert_ok "rules update with byte-different valid mrs succeeds"
[ -f "$DATA/rules/cn_ip.mrs.bak" ] && ok "byte-different rule update created cn_ip.mrs.bak" || bad "byte-different rule update did not create cn_ip.mrs.bak"
[ "$OLD_RULE_SHA" = "$(sha256sum "$DATA/rules/cn_ip.mrs.bak" | cut -d' ' -f1)" ] && ok "cn_ip.mrs.bak holds the previous rule bytes" || bad "cn_ip.mrs.bak does not hold the previous bytes"
[ "$REC_IP_SHA" = "$(sha256sum "$DATA/rules/cn_ip.mrs" | cut -d' ' -f1)" ] && ok "rule file updated to the new bytes" || bad "rule file not updated to the new bytes"
# #011: local rule sources are allowlisted to user storage dirs; a file://
# source outside them is rejected before any filesystem access.
run ruledeny rules update cn_ip --url "file:///data/local/tmp/evil.mrs"; assert_fail "rules update rejects file:// rule source outside user storage"
assert_py "allowlist rejection carries path_not_allowed code" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] is False and d["error"]["code"]=="path_not_allowed", d
'
[ "$REC_IP_SHA" = "$(sha256sum "$DATA/rules/cn_ip.mrs" | cut -d' ' -f1)" ] && ok "rejected rule source left the rule file untouched" || bad "rejected rule source modified the rule file"
run rulelist rules list; assert_ok "rules list succeeds"
assert_py "rules list reports valid mrs" '
import sys,json
d=json.load(open(sys.argv[1])); f=[x for x in d["files"] if x["name"]=="cn_ip"][0]
assert f["valid"] and f["sha256"]
'

echo "== 6. apps multi-user policy =="
run appset apps set "10:com.example.reader" proxy; assert_ok "apps set 10:com.example.reader proxy"
assert_py "whitelist include-uid injected for user 10 UID" '
import sys,json,os
d=json.load(open(sys.argv[1])); p=d["app_policy"]
assert p["mode"]=="whitelist" and 1010456 in p["include_uid"] and 1001 in p["exclude_uid"]
rt=open(os.path.join(sys.argv[2],"runtime/config.yaml"),encoding="utf-8").read()
assert "include-uid:" in rt and "- 1010456" in rt and "- 1001" in rt
'
run apprm apps remove "10:com.example.reader"; assert_ok "apps remove"
assert_py "removing last proxy empties the policy (off, no includes)" '
import sys,json
p=json.load(open(sys.argv[1]))["app_policy"]
# Task #022b: the schema-2 default seed no longer carries the legacy telephony
# bypass rows (they are superseded by the automatic boundary), so an empty
# policy infers "off" instead of "blacklist"; the runtime exclude set is
# identical either way (critical set + package-name boundary).
assert p["mode"]=="off" and not p.get("include_uid")
'

echo "== 7. diagnose redaction & corrupt omission =="
printf '{broken json' > "$DATA/cache/nodes-index.json"
run diag diagnose; assert_ok "diagnose succeeds"
assert_py "diagnose omits corrupt JSON with reason and redacts tokens/URLs" '
import sys,json
d=json.load(open(sys.argv[1])); assert d["ok"] and d["redacted"]
b=json.load(open(d["bundle_path"],encoding="utf-8"))
f=[x for x in b["files"] if x["label"]=="cache/nodes-index.json"][0]
assert f["status"]=="corrupt" and not f.get("content") and f.get("reason"), f
raw=open(d["bundle_path"],encoding="utf-8").read()
assert "tok-value" not in raw and ("127.0.0.1:"+sys.argv[4]) not in raw
'
if SECRET="$SECRET" python - "$IT" <<'PY2'
import json,sys,os
it=sys.argv[1]; secret=os.environ["SECRET"]
b=json.load(open(os.path.join(it,"out.json"),encoding="utf-8"))
raw=open(b["bundle_path"],encoding="utf-8").read()
assert secret not in raw, "secret leaked in diagnose bundle"
PY2
then ok "real secret absent from diagnose bundle"; else bad "real secret leaked in diagnose bundle"; fi
run merge_rebuild merge; assert_ok "merge rebuilds corrupt nodes-index"

echo "== 8. probe / shared / status (stopped core) =="
run probe probe; assert_ok "probe succeeds"
assert_py "probe reports honest statuses" '
import sys,json
d=json.load(open(sys.argv[1])); r=d["result"]
for k in ["kernel","root","cgroup2","bpffs","tc","selinux","private_dns_mode","default_route"]:
    assert r[k]["status"] in ("ok","missing","warn","unknown","unsupported"), (k,r[k])
'
run sharedst shared status; assert_ok "shared status succeeds"
assert_py "shared disabled in local mode" '
import sys,json
s=json.load(open(sys.argv[1]))["shared"]; assert s["mode"]=="local" and s["state"]=="disabled"
'
run st status; assert_ok "status succeeds"
assert_py "status reports stopped & configured" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["configured"]["runtime_present"] and d["effective"]["running"] is False and d["shared"]["state"]=="disabled"
'

echo "== 9. core status (read-only) =="
run corebad core update "$IT/notelf.bin"; assert_fail "core update is removed"
assert_py "core update is a usage error" '
import sys,json
assert json.load(open(sys.argv[1]))["error"]["code"]=="usage"
'
run corerollback core rollback; assert_fail "core rollback is removed"
assert_py "core rollback is a usage error" '
import sys,json
assert json.load(open(sys.argv[1]))["error"]["code"]=="usage"
'
run corestat core status; assert_ok "core status succeeds"
assert_py "core status reports pinned metadata" '
import sys,json
s=json.load(open(sys.argv[1]))["status"]
assert s["pinned_version"]=="v1.19.35-baka.1" and s["pinned_sha256"].startswith("a05434f3")
assert s["pinned_commit"]=="4174f46363aa5b91d3d2162d7ab935891f76ea90"
assert "backup_present" not in s and "meta" not in s
assert s["running"] is False
'

echo "== 10. running-core API tests =="
run start start --timeout 8; assert_ok "start core (same-commit build)"
run st2 status; assert_ok "status while running"
assert_py "status sees core reachable" '
import sys,json
d=json.load(open(sys.argv[1])); e=d["effective"]
assert e["running"] and e["reachable"], e
'
run subupd2 sub update demo; assert_ok "sub update while running"
assert_py "running sub update hot-reloads provider" '
import sys,json
r=json.load(open(sys.argv[1]))["result"]
assert r["ok"] and r.get("hot_reloaded") is True, r
'
RUN_PID1="$(cat "$MIHOMO_DEV_ROOT/runtime/mihomo.pid")"
CFG_RULES_SHA="$(sha256sum "$DATA/config/rules.yaml" | cut -d' ' -f1)"
CFG_DNS_SHA="$(sha256sum "$DATA/config/dns.yaml" | cut -d' ' -f1)"
printf 'sentinel: keep\n' > "$DATA/config/custom.yaml"
CFG_CUSTOM_SHA="$(sha256sum "$DATA/config/custom.yaml" | cut -d' ' -f1)"

# Byte-different valid cn_ip fixture (recompressed, identical payload) so this
# is a real change (not the unchanged short-circuit) and triggers a provider
# hot reload with async bpf sync.
REC_IPB_NAME="$(recomp_mrs "$IT/module/defaults/cn_ip.mrs" rules-rec-ip-b.mrs 1)"
run ruleok2 rules update cn_ip --url "http://127.0.0.1:$PORT/rules/rec/$REC_IPB_NAME"; assert_ok "rules update cn_ip while running succeeds"
assert_py "running cn_ip update reports provider hot reload with async bpf sync" '
import sys,json
r=json.load(open(sys.argv[1]))["result"]
assert r["ok"] and r.get("hot_reloaded") is True and r.get("provider_updated") is True, r
assert r.get("bpf_sync") == "async" and not r.get("restarted"), r
'
RUN_PID2="$(cat "$MIHOMO_DEV_ROOT/runtime/mihomo.pid")"
[ "$RUN_PID1" = "$RUN_PID2" ] && ok "core pid unchanged after cn_ip bypass provider hot reload" || bad "core restarted after cn_ip bypass provider hot reload"

run st_ip status; assert_ok "status after cn_ip hot reload"
assert_py "core reachable after cn_ip hot reload" '
import sys,json
e=json.load(open(sys.argv[1]))["effective"]
assert e["running"] and e["reachable"], e
'

# Byte-different valid cn_domain fixture (recompressed, identical payload) so
# this is a real change and triggers a provider hot reload without restart.
REC_DOM_NAME="$(recomp_mrs "$IT/module/defaults/cn_domain.mrs" rules-rec-dom.mrs 10)"
run ruleok3 rules update cn_domain --url "http://127.0.0.1:$PORT/rules/rec/$REC_DOM_NAME"; assert_ok "rules update cn_domain while running succeeds"
assert_py "running cn_domain update hot-reloads without restart" '
import sys,json
r=json.load(open(sys.argv[1]))["result"]
assert r["ok"] and r.get("hot_reloaded") is True and r.get("provider_updated") is True, r
assert not r.get("bpf_sync") and not r.get("restarted"), r
'
RUN_PID3="$(cat "$MIHOMO_DEV_ROOT/runtime/mihomo.pid")"
[ "$RUN_PID2" = "$RUN_PID3" ] && ok "core pid unchanged after cn_domain hot reload" || bad "core restarted on cn_domain hot reload"
[ "$CFG_RULES_SHA" = "$(sha256sum "$DATA/config/rules.yaml" | cut -d' ' -f1)" ] && ok "config/rules.yaml unchanged by rules update" || bad "config/rules.yaml changed by rules update"
[ "$CFG_DNS_SHA" = "$(sha256sum "$DATA/config/dns.yaml" | cut -d' ' -f1)" ] && ok "config/dns.yaml unchanged by rules update" || bad "config/dns.yaml changed by rules update"
[ "$CFG_CUSTOM_SHA" = "$(sha256sum "$DATA/config/custom.yaml" | cut -d' ' -f1)" ] && ok "config/custom.yaml unchanged by rules update" || bad "config/custom.yaml changed by rules update"

run sop stop; assert_ok "stop core"
run st3 status; assert_ok "status after stop"
assert_py "core stopped and unreachable" '
import sys,json
e=json.load(open(sys.argv[1]))["effective"]; assert not e["running"] and not e["reachable"]
'
# merge-on-start: every stopped-core start rebuilds runtime/config.yaml from
# config/*.yaml before launching (proc.startLocked -> configx.Build + Commit).
# A corrupted runtime config is repaired here; the bad bytes are preserved in
# config.yaml.bak. The rollback branch only triggers when the core still fails
# to start AFTER a successful merge, which this scenario cannot reach.
printf 'broken: [unclosed\n' > "$DATA/runtime/config.yaml"
run rb start --timeout 6; assert_ok "start repairs broken runtime config via merge-on-start"
assert_py "merge-on-start republishes merged config, keeps broken bytes in .bak, no rollback" '
import sys,json,os
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["started"] is True and d["running"] is True, d
assert d.get("rolled_back") is not True, d
data=sys.argv[2]
rt=open(os.path.join(data,"runtime","config.yaml"),encoding="utf-8").read()
assert "Generated by mihomoctl merge" in rt and "broken: [unclosed" not in rt, "runtime config not re-merged"
bak=open(os.path.join(data,"runtime","config.yaml.bak"),encoding="utf-8").read()
assert "broken: [unclosed" in bak, ".bak does not hold the broken bytes"
'
run stop2 stop; assert_ok "stop after merge-on-start repair"

# Task #021 (v3 stage 3): the protection circuit breaker. Core stopped here,
# so the trip/reset commits are deterministic (no hot reload); the running-core
# apply path is verified on the device. __breaker-check is the hidden one-shot
# evaluation+trip entry (Run-level, not in the daemon exec allowlist).
echo "== 11. circuit breaker (task #021) =="
run brst0 breaker status; assert_ok "breaker status (closed)"
assert_py "breaker closed by default" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["tripped"] is False and d["locked"] is False, d
assert d["feed"]["events"] == 0, d
'
run brinj breaker inject dns-timeout --count 24; assert_ok "breaker inject dns-timeout x24"
assert_py "inject recorded 24 sim events" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["injected"]==24 and d["signal"]=="dns_timeout" and d["source"]=="sim", d
'
run brbad breaker inject bogus-signal; assert_fail "breaker inject rejects unknown signal"
run brchk1 __breaker-check; assert_ok "breaker check trips on dns storm"
assert_py "trip: dns_timeout reason, fallback committed, snapshot breaker_reason" '
import sys,json,os
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["triggered"] is True and d["reason"]=="dns_timeout", d
r=d["trip_result"]
assert r["ok"] and r["tripped"] is True and r.get("already_tripped") is not True, r
data=sys.argv[2]
st=json.load(open(os.path.join(data,"cache","circuit-breaker.json")))
assert st["tripped"] is True and st["reason"]=="dns_timeout" and st.get("cooldown_until"), st
assert st["evidence"]["dns_timeout"]["count"]>=8, st
snap=json.load(open(os.path.join(data,"cache","app-policy-snapshot.json")))
assert snap["breaker_reason"]=="circuit_breaker", snap
uids=[e["uid"] for e in snap["effective_excludes"] if e["kind"]=="uid" and e["layer"]=="circuit_breaker"]
assert 0 in uids, "uid 0 fallback entry missing"
ranges=[e["range"] for e in snap["effective_excludes"] if e["kind"]=="range" and e["layer"]=="circuit_breaker"]
assert "0:9999" in ranges, "0:9999 fallback entry missing"
rt=open(os.path.join(data,"runtime","config.yaml"),encoding="utf-8").read()
assert "0:9999" in rt, "runtime config missing the fallback range"
'
GEN_TRIP="$(python -c "import json,sys;print(json.load(open(sys.argv[1]))['generation'])" "$DATA/cache/app-policy-snapshot.json")"
run brst1 breaker status; assert_ok "breaker status shows tripped+locked"
assert_py "tripped state locked inside the 10-minute cooldown" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["tripped"] is True and d["locked"] is True and d["reason"]=="dns_timeout", d
assert d.get("cooldown_remaining_sec",0) > 0, d
assert d["feed"]["recent_by_signal"].get("dns_timeout",0) >= 8, d
'
run brstat status; assert_ok "status after trip"
assert_py "status exposes circuit_breaker and snapshot breaker_reason" '
import sys,json
d=json.load(open(sys.argv[1]))
c=d["configured"]
cb=c["circuit_breaker"]
assert cb["tripped"] is True and cb["locked"] is True and cb["reason"]=="dns_timeout", cb
ap=c["app_policy"]
assert ap["breaker_reason"]=="circuit_breaker", ap
'
# Only triggers once: a second storm inside the cooldown must not commit again.
run brinj2 breaker inject dns-timeout --count 12; assert_ok "inject second storm inside cooldown"
run brchk2 __breaker-check; assert_ok "breaker check while tripped does not re-trip"
assert_py "second check reports already-tripped, no trip_result commit fields" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["triggered"] is True and d["tripped_before"] is True, d
r=d.get("trip_result")
assert r is None or r.get("already_tripped") is True, d
'
GEN_STORM2="$(python -c "import json,sys;print(json.load(open(sys.argv[1]))['generation'])" "$DATA/cache/app-policy-snapshot.json")"
[ "$GEN_TRIP" = "$GEN_STORM2" ] && ok "generation unchanged: no second commit while tripped" || bad "generation changed while tripped ($GEN_TRIP -> $GEN_STORM2)"
# Manual reset: clear the breaker, restore the critical set, keep trip history.
run brreset breaker reset; assert_ok "breaker reset restores critical set"
assert_py "reset cleared breaker+feed, restored critical excludes, kept trip history" '
import sys,json,os
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["reset"] is True and d["tripped_before"] is True, d
data=sys.argv[2]
st=json.load(open(os.path.join(data,"cache","circuit-breaker.json")))
assert st["tripped"] is False and st.get("reset_at"), st
assert len(st.get("trips",[]))>=1, "trip history must be kept for diagnostics"
assert not os.path.exists(os.path.join(data,"cache","breaker-events.jsonl")), "feed must be cleared"
snap=json.load(open(os.path.join(data,"cache","app-policy-snapshot.json")))
assert not snap.get("breaker_reason"), snap
uids=[e["uid"] for e in snap["effective_excludes"] if e["kind"]=="uid"]
assert 0 not in uids, "uid 0 must be gone after reset"
ranges=[e["range"] for e in snap["effective_excludes"] if e["kind"]=="range"]
assert "0:9999" not in ranges, "0:9999 must be gone after reset"
assert any(e["layer"]=="critical_aid" for e in snap["effective_excludes"]), "critical set must remain"
rt=open(os.path.join(data,"runtime","config.yaml"),encoding="utf-8").read()
assert "0:9999" not in rt, "runtime config must not carry the fallback range"
'
GEN_RESET="$(python -c "import json,sys;print(json.load(open(sys.argv[1]))['generation'])" "$DATA/cache/app-policy-snapshot.json")"
[ "$GEN_TRIP" != "$GEN_RESET" ] && ok "reset committed (generation bumped)" || bad "reset did not commit ($GEN_TRIP -> $GEN_RESET)"
run brst2 breaker status; assert_ok "breaker status closed after reset"
assert_py "closed after reset with reset_at recorded" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["tripped"] is False and d["locked"] is False and d["reset_at"], d
'
run brreset2 breaker reset; assert_ok "breaker reset on closed breaker is a no-op"
assert_py "no-op reset changes nothing" '
import sys,json
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["reset"] is False and d["tripped_before"] is False, d
'
run brstat2 status; assert_ok "status after reset"
assert_py "status shows closed breaker, no breaker_reason" '
import sys,json
d=json.load(open(sys.argv[1]))
c=d["configured"]
cb=c["circuit_breaker"]
assert cb["tripped"] is False and cb["locked"] is False, cb
ap=c["app_policy"]
assert not ap.get("breaker_reason"), ap
'

echo "== 12. app-policy schema migration (task #022b) =="
# 12.1 Legacy schema-1 file: user per-app choices + superseded exclusion rows.
cat > "$DATA/config/app-policy.conf" <<'EOF'
# legacy policy (schema 1: no version directive)
0:com.example.reader proxy
0:com.android.phone bypass
0:com.android.providers.telephony bypass
0:com.miobpf.manager bypass
10:com.example.reader bypass
EOF
run mig1 merge; assert_ok "merge migrates schema-1 app-policy.conf"
assert_py "migration keeps user entries, drops superseded rows, records evidence" '
import sys,json,os
data=sys.argv[2]
txt=open(os.path.join(data,"config","app-policy.conf"),encoding="utf-8").read()
assert "# app-policy-schema: 2" in txt, txt
assert "0:com.example.reader proxy" in txt and "10:com.example.reader bypass" in txt
assert "com.android.phone" not in txt and "com.miobpf.manager" not in txt, txt
rec=json.load(open(os.path.join(data,"cache","app-policy-migration.json"),encoding="utf-8"))
assert rec["from_schema"]==1 and rec["to_schema"]==2 and rec["migrated_at"], rec
assert "0:com.android.phone bypass" in rec["dropped_entries"], rec
assert "0:com.miobpf.manager bypass" in rec["dropped_entries"], rec
assert rec["kept_entries"]==2, rec
'
run migst status; assert_ok "status after migration"
assert_py "status exposes app_policy_migration record" '
import sys,json
d=json.load(open(sys.argv[1]))
m=d["configured"]["app_policy_migration"]
assert m["from_schema"]==1 and m["to_schema"]==2, m
assert m["dropped_entries"] and m["migrated_at"], m
'
assert_py "runtime excludes stay correct after migration" '
import sys,json,os
data=sys.argv[2]
snap=json.load(open(os.path.join(data,"cache","app-policy-snapshot.json"),encoding="utf-8"))
uids=[e["uid"] for e in snap["effective_excludes"] if e["kind"]=="uid"]
assert 1001 in uids, uids
pkgs=snap.get("exclude_packages",[])
assert "com.miobpf.manager" in pkgs and "com.android.phone" in pkgs, pkgs
'
# 12.2 Idempotent second merge: schema-2 file and record stay byte-identical.
POL_SHA1="$(sha256sum "$DATA/config/app-policy.conf" | cut -d' ' -f1)"
REC_SHA1="$(sha256sum "$DATA/cache/app-policy-migration.json" | cut -d' ' -f1)"
run mig2 merge; assert_ok "second merge is a no-op for schema 2"
POL_SHA2="$(sha256sum "$DATA/config/app-policy.conf" | cut -d' ' -f1)"
REC_SHA2="$(sha256sum "$DATA/cache/app-policy-migration.json" | cut -d' ' -f1)"
[ "$POL_SHA1" = "$POL_SHA2" ] && ok "migrated policy bytes stable across re-merge" || bad "policy bytes changed on re-merge"
[ "$REC_SHA1" = "$REC_SHA2" ] && ok "migration record not rewritten (idempotent)" || bad "record rewritten on re-merge"
# 12.3 Future schema: rejected with an explicit error, file and record untouched.
cat > "$DATA/config/app-policy.conf" <<'EOF'
# app-policy-schema: 3
0:com.example.reader proxy
EOF
REC_SHA3="$(sha256sum "$DATA/cache/app-policy-migration.json" | cut -d' ' -f1)"
run mig3 merge; assert_fail "merge rejects future app-policy schema"
assert_py "rejection is explicit and the file is untouched" '
import sys,json,os
d=json.load(open(sys.argv[1]))
assert not d["ok"] and d["error"]["code"]=="validation_failed", d
msg=d["error"]["message"]
assert "app-policy-schema 3" in msg and "not supported" in msg, msg
data=sys.argv[2]
txt=open(os.path.join(data,"config","app-policy.conf"),encoding="utf-8").read()
assert txt.startswith("# app-policy-schema: 3"), txt
'
REC_SHA4="$(sha256sum "$DATA/cache/app-policy-migration.json" | cut -d' ' -f1)"
[ "$REC_SHA3" = "$REC_SHA4" ] && ok "rejected migration left the record untouched" || bad "record changed on rejection"
# 12.4 Restore the schema-2 default seed; merge works again.
cp "$IT/module/defaults/app-policy.conf" "$DATA/config/app-policy.conf"
run mig4 merge; assert_ok "merge works again with the schema-2 default seed"
assert_py "default seed is schema 2 and builds" '
import sys,json,os
data=sys.argv[2]
txt=open(os.path.join(data,"config","app-policy.conf"),encoding="utf-8").read()
assert "# app-policy-schema: 2" in txt, txt
d=json.load(open(sys.argv[1]))
assert d["ok"] and d["app_policy"]["mode"]=="off", d
'

echo "== 13. low AID diagnostic snapshot (task #023) =="
run diag diagnose; assert_ok "diagnose succeeds with low-AID snapshot"
assert_py "low_aid_snapshot.json written locally with complete fields" '
import sys,json,os
d=json.load(open(sys.argv[1])); ref=d["low_aid_snapshot"]
assert d["ok"] and ref["status"]=="ok" and ref["path"], ref
snap=json.load(open(ref["path"],encoding="utf-8"))
assert snap["status"]=="ok" and snap["generated_at"] and snap["definition"], snap
assert "10000" in snap["definition"], snap["definition"]
dev=snap["device"]
for k in ("brand","rom","kernel"):
    assert dev[k]["status"] in ("ok","missing"), (k,dev[k])
    if dev[k]["status"]=="missing": assert dev[k].get("reason"), (k,dev[k])
uids=[e["uid"] for e in snap["low_aids"]]
assert 1001 in uids, uids
assert 10123 not in uids and 10456 not in uids, uids
e=[x for x in snap["low_aids"] if x["uid"]==1001][0]
assert "com.android.phone" in e["pkgs"] and "com.android.providers.telephony" in e["pkgs"], e
assert e["comms"]==["system_server"], e
assert not e.get("pkg_missing_reason") and not e.get("comm_missing_reason"), e
'
assert_py "low-AID snapshot stays local and redacts fixture secret" '
import sys,json,os
d=json.load(open(sys.argv[1])); ref=d["low_aid_snapshot"]
raw=open(ref["path"],encoding="utf-8").read()
assert "tok-value" not in raw, "fixture secret leaked into low-AID snapshot"
logs=os.path.join(sys.argv[2],"data","logs")
assert "low_aid_snapshot.json" in os.listdir(logs), os.listdir(logs)
'

echo
echo "RESULT: PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
