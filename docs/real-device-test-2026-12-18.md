# MioBPF 真机测试报告（v1.0.1，2026-12-18）

## 1. 测试环境

| 项 | 值 |
|---|---|
| 设备 | vivo V2217A（PD2217），arm64-v8a |
| 系统 | Android 16（SDK 36），构建 `compiler261117233415` |
| 内核 | `5.10.246-gki-g02b2e21da816`（aarch64 GKI，clang 12.0.5） |
| Root | KernelSU（`su` 上下文 `u:r:ksu:s0`），SELinux Enforcing |
| 网络 | Wi-Fi `wlan0`（IPv4 内网 + IPv6 默认路由），无 SIM 数据依赖 |
| 同机环境 | 已安装并运行 NetProxy v8.6.2（sing-box，eBPF backend，占用 `127.0.0.1:9090/9091`）及若干其它模块 |
| 测试包 | `dist/MioBPF-v1.0.1.zip`（SHA-256 `b71a289c…6d9c`，27,265,709 字节） |
| 核心 | liuran001/mihomo `alpha-smart-319c9cd-ebpf`（ELF SHA-256 `d4057220…cc19`） |

**同机冲突处理**：NetProxy 与 MioBPF 都使用 `127.0.0.1:9090` 且均通过 eBPF 接管流量，不能同时运行。测试期间用 `netproxyctl service stop` 停止 NetProxy；测试结束后已恢复 NetProxy 运行，并将 MioBPF 置 `disable`（保留数据）。

**测试前环境调整**：Android 私人 DNS 原值为未设置（默认自动），测试期间设为“关闭”（`off`）以避免 DoT 853 绕过 53 劫持；测试结束后恢复为 `opportunistic`（自动）。

---

## 2. 结论总览

| 类别 | 结果 | 说明 |
|---|---|---|
| 模块安装（customize.sh） | 通过 | 识别 KernelSU；权限、持久目录、随机 secret 正常 |
| 覆盖升级（v1.0.0 → v1.0.1） | 通过 | 配置/订阅/规则 SHA-256 前后一致，自定义 marker 保留 |
| `ksud module install` + 重启生效 | 通过 | `modules_update` 合并成功，重启后 v1.0.1 自启 |
| 开机自启 / 不卡开机 | 通过 | 3 次重启均正常 `sys.boot_completed=1`，`service.sh` 自动拉起核心 |
| `merge`（arm64 核心 `-t`） | 通过 | `validated: true`，运行时配置正确注入 exclude-uid |
| eBPF 入站（local / cgroup） | 通过 | `/ebpf` 6 个 cgroup 程序已加载；`mode=local`、`data_plane=cgroup`、`ipv6=true` |
| DNS 劫持（fake-ip） | 通过 | 系统解析 `www.google.com → 198.18.0.7`；DoH 经代理节点成功 |
| TCP / UDP 透明代理 | 通过 | 透明 curl `www.google.com` 204；`api.country.is` 返回节点国家 JP/SG；UDP NTP 走代理 |
| `cn_ip` 旁路 | 通过 | 直连 CN IP（`223.5.5.5`、百度）未进入 mihomo 连接日志，直连 200 |
| IPv6 直连 | 通过 | `ping6 2400:3200::1` 正常（42.7 ms） |
| 真实订阅导入 / 测速 / Smart | 通过 | 25 节点 Clash YAML；节点 433 ms；Smart 自动选路（SG/JP） |
| 订阅更新回退 / 失败保留旧文件 | 通过 | 失效节点回退 SMART + 告警；HTML 失败时旧文件不变、流量不中断 |
| 订阅 disable / enable | 通过 | Smart 占位 REJECT 自动恢复/移除，热重载成功 |
| 规则更新 / 失败保留 | 通过 | 非法 `.mrs` 拒绝；合法文件热重载成功 |
| 分应用策略（多用户 UID 解析） | 通过 | `com.tencent.mm → uid 10375`，whitelist include-uid 注入并热重载；默认排除 1001 |
| 节点预选（preselect）+ reload | 通过 | 非法节点报错；`PROXY → SMART` 持久化并在重启后保持 |
| 核心更新 / 回滚 | 通过 | 非法 ELF 拒绝；同版合法 arm64 核心备份→重启→健康检查通过；rollback 通过 |
| 诊断包脱敏 | 通过 | bundle 内无 48 位 secret、无订阅 URL、无节点 UUID、无订阅域名 |
| `dns-guard.sh`（可选） | 修复后通过 | 发现并修复配置解析 bug；v4/v6 853 REJECT 规则添加/清理正常 |
| `stop` 清理 / 重启恢复 | 通过 | 进程退出、端口关闭、直连恢复；重启核心后流量恢复 |
| 巡检自动重启 | 通过 | `kill -9` 核心后检测到退出并在约 5 秒后重启（pid 变化），流量恢复 |
| `uninstall.sh` | 通过 | 停服，移除 `/dev/mihomo-ebpf`，保留 `/data/adb/mihomo-ebpf` |
| shared / hybrid 热点共享 | **未覆盖** | 仅验证 local 模式下 `shared status=disabled` / `shared sync` 无操作 |
| VoLTE / VoNR / IMS 真实通话 | **未覆盖** | 仅确认 `com.android.phone`、`providers.telephony` → UID 1001 注入 `exclude-uid` |
| bpftool 列举残留 | **未覆盖** | 设备无 `bpftool`；通过进程/端口/流量与内核自动分离语义间接验证 |
| 不同版本新核心更新 | **未覆盖** | `core update` 用同版本 arm64 核心副本验证了完整流程 |

---

## 3. 关键实测记录

### 3.1 安装、升级与启动

- 手动解压 + `MODPATH=… sh customize.sh` 输出：`- 运行环境: KernelSU`、`- 持久数据目录: /data/adb/mihomo-ebpf（覆盖升级不会清空）`，退出 0。
- 升级前/后 SHA-256 对比（完全一致）：
  - `config/base.yaml` `9e015fdc…eb69`
  - `config/proxy-groups.yaml` `3f68a925…225e`
  - `subscriptions/meta.json` `f7e4e29e…349e`
  - `rules/cn_ip.mrs` `aa4ca144…eab7`；`rules/cn_domain.mrs` `0b8c7c4d…b7c6`
  - 额外写入的 `config/upgrade-marker.test` 在升级后仍存在。
- `ksud module install /data/local/tmp/MioBPF-v1.0.1.zip`：KernelSU 输出 `Installing to /data/adb/modules_update/mihomo-ebpf`、`Running module installer`；重启后 `modules_update` 合并到 `/data/adb/modules/mihomo-ebpf`，`version=v1.0.1`，数据保留。
- 重启后 `service.sh` 由 KernelSU busybox sh 拉起：`service.log` 记录 `core started pid=8233`，核心进程 SELinux 上下文 `u:r:ksu:s0`。
- 禁用标记 `touch /data/adb/modules/mihomo-ebpf/disable` 后重启：核心不自启，`/dev/mihomo-ebpf` 不存在。

### 3.2 eBPF 入站与流量

核心启动日志（节选）：

```
[EBPF] cgroup active: mode=local, network=tcp,udp, cgroup=/sys/fs/cgroup, ipv6=true,
  listeners=[tcp4=0.0.0.0:37391, tcp6=[::]:37391, udp4=0.0.0.0:37391, udp6=[::]:37391],
  self_bypass=userspace_socket_cookie, process_tracking=userspace,
  local_uid_include=[], local_uid_exclude=[1001]
```

- 启动时出现两条非致命提示：
  1. 接管了先前其它程序独占的 cgroup hooks（CGroupInet4Connect / UDP4 Sendmsg/Recvmsg / Inet6Connect / UDP6 Sendmsg/Recvmsg），停止时归还；
  2. 内核缺少可选 helper `bpf_ktime_get_coarse_ns`，自动使用精确时间 helper 的 fallback 路径。
- `GET /ebpf`：inbound id=1，`mode=local`，`local_data_plane=cgroup`，`shared_data_plane=packet_rewrite`；程序 `sb_ebpf_urcv4/conn4/conn6/udp4/urcv6/udp6`（type 18），map 中 `sb_cg_bypass4`（LPM trie，4134 项，来自 `bypass-rule-set: cn_ip`）正常配置。
- 透明流量（root shell 直接 `curl`，无 proxy 参数）：
  - `https://www.google.com/generate_204` → `204`，日志 `[TCP] 127.0.0.1:40056 --> www.google.com:443 match Match using PROXY[🇯🇵日本•移联01]`；
  - `https://api.country.is` → `"country":"JP"`（切 SMART 后为 `"country":"SG"`）；
  - `https://www.wikipedia.org` → `200`，日志 `using PROXY[🇬🇧英国•移联01]`；
  - UDP：启动后系统 NTP `[UDP] 127.0.0.1:46024 --> 0.pool.ntp.org:123 match Match using PROXY[🇰🇷韩国•移联01]`。
- DNS 劫持：`ping -c1 www.google.com` 输出 `PING www.google.com (198.18.0.7)`（fake-ip 段）；`ping www.baidu.com` 解析到真实 IP 并 36 ms 直连；DoH 连接日志 `mihomo --> dns.google:443 using PROXY[节点]`。
- `cn_ip` 旁路：`curl http://223.5.5.5/` 与 `curl https://www.baidu.com` 在 `mihomo.log` 中没有任何连接记录（在 eBPF 层直接旁路），延迟分别为 42 ms / ~200 ms。
- 非 root 应用流量也被接管：重启后日志中可见系统/应用访问 `raw.githubusercontent.com`、`lsposed.zip`、`furkank.net` 等均经 `PROXY[节点]` 出站。

### 3.3 订阅、Smart、分应用、规则

- 设备直接访问订阅源被网络阻断（`Get https://***: EOF`，脱敏输出），改用主机抓取 Clash YAML 后经 `adb reverse tcp:18080` 由主机本地 HTTP 提供给设备，完成真机端到端验证。
- `sub add demo http://127.0.0.1:18080/… --interval 12 --header "User-Agent: ClashMeta/1.0" --header "X-Test: 1"` → `ok:true`、`hot_reloaded:true`、`node_count:25`；输出与 `sub list` 中 source/header 均为 `***`；`meta.json` 权限 `0600`。
- `delay proxy "🇯🇵日本•移联01"` → `delay_ms:433`，自动回退到 `providers/proxies/demo/<name>/healthcheck`（`provider: "demo"`）；直接访问 `/proxies/<节点>/delay` 对 provider 节点返回 404，回退逻辑在真机有效。
- `delay group SMART` → 返回 20 个节点延迟（420–1952 ms）；Smart 选定节点后流量正常。
- `sub update` 场景：
  - 服务端移除当前 `default-selected` 节点 → 返回 `warnings: group PROXY: default-selected "🇯🇵日本•移联01" no longer exists; fell back to "SMART"`，配置已改写为 SMART，`hot_reloaded:true`；
  - 服务端返回 HTML → `code: validation_failed`，provider SHA-256 前后一致（`439ff6ff…5f1d`）、节点数仍为 24、`meta.json` 记录 `last_status:"error"` / `last_error`，期间 `www.google.com` 仍返回 204；
  - 恢复源后 `sub update demo` → `node_count:25`、`hot_reloaded:true`。
- `sub disable demo` → `use: []` 且 SMART 组恢复 `proxies: [REJECT]`（校验通过），`hot_reloaded:true`；`sub enable demo` → provider 注入恢复，`hot_reloaded:true`，流量 204。
- `rules update cn_ip --url …`：损坏文件 → `validation_failed`（`rule set file is too small to be a valid .mrs`），旧 SHA 不变；合法 `.mrs` → `hot_reloaded:true`，SHA 不变、流量正常。
- `apps list`：`pm list packages -U --user 0` 真机格式解析成功（`com.tencent.mm uid:10375`，共 490 个包）；`apps set 0:com.tencent.mm proxy` → `mode: whitelist, include_uid:[10375], exclude_uid:[1001]`，`hot_reloaded:true`；`apps remove` 恢复 `blacklist`。
- `nodes preselect PROXY no-such-node` → `not_found`；`nodes preselect PROXY SMART` → `ok:true`，`reload` → `hot_reloaded:true`，API `/proxies/PROXY` 的 `now` 为 `SMART`；重启后 `config/proxy-groups.yaml` 中 `default-selected: SMART` 保持生效。

### 3.4 核心更新、诊断、启停与卸载

- `core status`：核心版本 `Mihomo Meta alpha-smart-319c9cd-ebpf android arm64 with go1.26.12 …`，SHA 与 pin 一致。
- `core update /data/local/tmp/badcore.bin` → `validation_failed`（`core binary is too small to be an ELF executable`），旧核心不变。
- `core update /data/local/tmp/newcore.bin`（定版核心 ELF 副本）→ 备份 `bin/mihomo.bak`，重启后健康检查通过（pid 32111、`reachable:true`），`www.google.com` 204；`core rollback` → 再次重启（pid 32179、`reachable:true`），流量 204。
- `diagnose` 生成 `diagnose-20261217T195230Z.json`（40,623 字节，16 个文件快照），红字审计：包内不包含 48 位 secret、订阅 URL、节点 UUID 及订阅域名；`config/custom.yaml`、provider、规则文件按类型省略/脱敏，缺失文件标记 `missing`。
- `stop`：返回 `stopped:true`，无 `mihomo` 进程、9090/37391 端口关闭，`status` 为 `running:false/reachable:false`；停服后 `curl https://www.baidu.com` 200、`https://www.gstatic.com/generate_204` 204；`tc qdisc show dev wlan0` 无新增 `clsact`。再次 `start` 后 `reachable:true`，google 204。
- 巡检：`kill -9` 核心后，`service.log` 记录 `core exited unexpectedly; restart attempt 1/3 in 5s`，随后 `core restarted pid=16802`，`status` reachable，google 204。
- `uninstall.sh`：退出 0；无 mihomo 进程；`/dev/mihomo-ebpf` 已移除；`/data/adb/mihomo-ebpf`（约 795 KB，含配置与订阅元数据）保留；`mihomoctl cleanup` 返回 `supported:true`、`pins_removed:[]`、`tc_failures:[]`；直连百度 200。

---

## 4. 真机测试发现的问题与修复（v1.0.1）

**问题**：`module/dns-guard.sh` 的 `read_conf()` 使用 `while IFS='=' read -r k v; do … done < "$CONF"`。当配置文件最后一行的条件测试为假时（例如默认示例中的 `block_dns53=false`，其 `[ "$v" = "true" ] && CONF_DNS53=1` 返回 1），`while` 循环的退出状态为 1，导致 `read_conf` 返回 1，`enable_guard` 误判“无配置文件”：

```
dns-guard: disabled (no config/dns-guard.conf)   # 配置文件实际存在且内容正确
```

**修复**：在 `done < "$CONF"` 后增加 `return 0`（文件成功读取即视为解析成功）。v1.0.1 真机复测：

```
dns-guard: enabled on upstream wlan0 (dot=1 dns53=0)
-A OUTPUT -o wlan0 -p udp -m udp --dport 853 -j REJECT --reject-with icmp-port-unreachable
-A OUTPUT -o wlan0 -p tcp -m tcp --dport 853 -j REJECT --reject-with tcp-reset
# ip6tables 同样生成 icmp6-port-unreachable / tcp-reset 规则
dns-guard: disabled        # 清理后 v4/v6 匹配规则数均为 0
```

---

## 5. 观察与限制

1. **订阅信息节点**：测试用真实订阅包含“剩余流量 / 套餐到期 / 距离下次重置”三个伪装成 vless 的信息节点，Smart 组在部分请求中选中了 `套餐到期：2027-01-14` 且可正常连通。这是订阅数据本身的问题，建议在订阅源过滤或后续为 `sub add` 增加忽略规则；本次未改代码。
2. **probe 的 cgroup2 状态**：`/sys/fs/cgroup/cgroup.controllers` 在该 Android 16 GKI 设备上为空，`mihomoctl probe` 将 `cgroup2` 标为 `warn`；但 `local.data-plane: cgroup` 实际 attach 与接管均正常（日志与 `/ebpf` 已验证）。
3. **无 bpftool**：设备无 `bpftool`，无法直接枚举 cgroup prog/map/link；通过进程退出、端口关闭、直连恢复、重启后无异常接管日志间接确认清理，且核心实现不 pin BPF 对象、使用 bpf_link 随进程关闭自动分离。
4. **热点共享 / IMS 通话 / 不同版本核心更新 / 定量 DNS 泄露抓包**：本次真机未覆盖，保持 README 行为说明，后续可在需要时补充。
5. **与 NetProxy 共存**：两者端口与 eBPF 接管冲突，必须二选一运行。测试后设备已恢复原 NetProxy 运行状态；MioBPF 处于已安装但 `disable` 状态。

---

## 6. 设备最终状态

- NetProxy v8.6.2：已恢复运行（`service start`，`active_backend=ebpf`，选路 `吹雪云/🇯🇵日本•移联01`，ebpf 状态 `ready`）。其本身未设置开机自启（`module/auto_start` 关闭，属原有配置）。
- MioBPF v1.0.1：`/data/adb/modules/mihomo-ebpf` 保留，`/data/adb/modules/mihomo-ebpf/disable` 存在（下次重启不自启）；`/data/adb/mihomo-ebpf` 数据保留（含测试导入的 `demo` 订阅元数据，权限 0600）。
- 注意：`demo` 订阅的 `source` 是测试期临时的 `http://127.0.0.1:18080/…`（通过 `adb reverse` 临时提供的主机 HTTP 服务），其节点快照（25 个）已缓存在 `subscriptions/providers/demo.yaml`，可直接用于选路；后续正式使用建议 `mihomoctl sub remove demo` 后用真实订阅 URL 重新 `sub add`，不要依赖当前的 `sub update demo`。
- 切换使用 MioBPF：

```sh
# 停 NetProxy 并禁用其开机自启，启用 MioBPF 并启动（均需 root）
/data/adb/modules/netproxy/netproxyctl service stop
touch /data/adb/modules/netproxy/disable
rm -f /data/adb/modules/mihomo-ebpf/disable
/data/adb/modules/mihomo-ebpf/bin/mihomoctl start
# 若需彻底清理 MioBPF：MIHOMO_UNINSTALL_PURGE=1 sh /data/adb/modules/mihomo-ebpf/uninstall.sh
```
