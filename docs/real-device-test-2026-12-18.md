# MioBPF 真机测试报告（v1.0.1，2026-12-18）

> 历史记录：本文中的“卸载后保留持久数据”是 v1.0.1 当时的行为。当前版本的 `uninstall.sh` 在真正卸载时默认同步清除 `/data/adb/mihomo-ebpf/`；直接刷入覆盖升级仍保留数据。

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
| shared / hybrid 热点共享 | **通过** | v1.0.10/v1.0.11：`shared mode local/shared/both` 切换正确、运行中 hybrid 热重载成功、日志同时出现 `cgroup active` 与 `TC active (local_data_plane=cgroup, shared_data_plane=packet_rewrite)`、`wlan1` 上挂载 `sb_share_in/out`；热点/USB 客户端经代理访问互联网由用户手动验证可用 |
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
4. **热点共享**：已在 v1.0.10/v1.0.11 真机验证内核层（cgroup + shared packet_rewrite 共存、TC filter 挂载、hybrid 热重载），热点/USB 客户端经代理访问互联网由用户手动验证可用（2026-12-18）。**IMS 通话 / 不同版本核心更新 / 定量 DNS 泄露抓包**本次真机未覆盖，保持 README 行为说明，后续可在需要时补充。
5. **与 NetProxy 共存**：两者端口与 eBPF 接管冲突，必须二选一运行。测试后设备已恢复原 NetProxy 运行状态；MioBPF 处于已安装但 `disable` 状态。

---

## 6. 设备状态（v1.0.1 首轮测试结束时，最终状态见第 7 节）

- NetProxy v8.6.2：已恢复运行（`service start`，`active_backend=ebpf`，选路 `订阅 B/🇯🇵日本•移联01`，ebpf 状态 `ready`）。其本身未设置开机自启（`module/auto_start` 关闭，属原有配置）。
- MioBPF v1.0.1：`/data/adb/modules/mihomo-ebpf` 保留，`/data/adb/modules/mihomo-ebpf/disable` 存在（下次重启不自启）；`/data/adb/mihomo-ebpf` 数据保留（含测试导入的 `demo` 订阅元数据，权限 0600）。
- 注意：`demo` 订阅的 `source` 是测试期临时的 `http://127.0.0.1:18080/…`（通过 `adb reverse` 临时提供的主机 HTTP 服务），其节点快照（25 个）已缓存在 `subscriptions/providers/demo.yaml`，可直接用于选路；后续正式使用建议 `mihomoctl sub remove demo` 后用真实订阅 URL 重新 `sub add`，不要依赖当前的 `sub update demo`。
- 切换使用 MioBPF：

```sh
# 停 NetProxy 并禁用其开机自启，启用 MioBPF 并启动（均需 root）
/data/adb/modules/netproxy/netproxyctl service stop
touch /data/adb/modules/netproxy/disable
rm -f /data/adb/modules/mihomo-ebpf/disable
/data/adb/modules/mihomo-ebpf/bin/mihomoctl start
# 历史 v1.0.1 的彻底清理方式；当前版本真正卸载默认清理，不再需要 MIHOMO_UNINSTALL_PURGE=1
```


---

## 7. 追加：v1.0.2 与控制器 App 真机验证（2026-12-18 04:37–04:50）

### 7.1 模块 v1.0.2（`dist/MioBPF-v1.0.2.zip`，SHA-256 `8cc8ca0e…d137`）

- **覆盖升级**：在保留 `/data/adb/mihomo-ebpf` 的前提下覆盖模块目录并执行 `customize.sh`（`version=v1.0.2`），原订阅数据与配置保留，核心正常启动（pid 15903，`reachable:true`）。
- **`mihomoctl mode`**：
  - `mode` → `{"mode":"rule","running":true,"source":"…/config/base.yaml"}`；
  - `mode global` → `changed:true, validated:true, hot_reloaded:true, previous:"rule"`；`mode rule` 切回同样成功。热重载后 2–5 秒内 fake-ip 缓存重新映射，首个 `curl` 可能失败一次，随后恢复 204（App 中切换同理）。
- **订阅留空自动命名**：
  - `sub add --url http://127.0.0.1:18080/sub_disp.yaml`（仅 `Content-Disposition: filename*=UTF-8''…`）→ `auto_named:true`，订阅名自动为 `备用机场`，25 节点，`hot_reloaded:true`，中文 provider 名通过 mihomo `-t` 与热重载；测试后已移除。
  - App 对话框名称留空添加 `http://127.0.0.1:18080/sub_auto.yaml`（响应头 `Profile-Title: base64:5ZC56Zuq5LqR`（订阅 B）、`Subscription-Userinfo: upload=2000000000; download=20000000000; total=50000000000; expire=1799910981`、`Content-Disposition: backup.yaml`）→ 自动命名 `订阅 B`（Profile-Title 优先于文件名），`profile_title:"订阅 B"`、`node_count:25`，`hot_reloaded:true`；`sub list` 中 URL 仍为 `http://***`、header 不泄露；`meta.json` 0600。
  - `sub current` → `name:"订阅 B", used:22000000000, total:50000000000, remaining:28000000000, expire:1799910981, selection:"only_enabled"`。
- 测试结束后 `demo` 旧订阅已移除，当前仅保留 `订阅 B`（25 节点，源为测试期临时 `http://127.0.0.1:18080/sub_auto.yaml`）。

### 7.2 控制器 App（`dist/MioBPF-Controller-v1.0.0.apk`，`com.miobpf.manager` v1.0.0）

- 安装：`adb install -r` 成功（uid 10324）；启动后 KernelSU 授权可用，`su -c mihomoctl` 路径全部正常。
- **仪表盘**（截图 `docs/screenshots/controller-dashboard.png`）：服务开关 + 运行时长/实时速率折线、CPU 占用 0.1%（pid 15903）、内存占用 0.8%（86.68 MB）、内网 IP 192.168.1.8、累计流量、当前订阅卡（订阅 B/使用中/已用 20.49 GB / 46.57 GB / 44.0% 进度条/到期 2027-01-14（剩 27 天）/更新于 2026-12-18 04:38/更新订阅）、出站模式（规则/全局/直连，App 内切到全局与直连并切回规则均写入成功）、当前节点 `SMART（自动选路）`。
- **节点**（截图 `controller-nodes.png`）：`PROXY (25)` / `SMART (25)` 标签；SMART、DIRECT 特殊卡；25 个节点双列卡片，延迟 390–1120 ms 绿/橙分级；顶部测速刷新(`delay group SMART`)自动执行；当前选中卡青色描边，点击节点执行持久化 + 运行态切换。
- **订阅**（截图 `controller-subscriptions.png`）：卡片显示使用中、已用/总量、到期、更新时间与节点数；新增对话框名称留空 + 提示文本工作正常（自动取名见 7.1）。
- **设置**：分应用代理（黑名单模式提示、默认策略条目、添加策略 → 应用选择器列出 200+ 已安装应用，搜索框正常；已通过 CLI/真机验证 `apps set 0:com.tencent.mm proxy` 热重载）；规则集（cn_domain 520.39 KB / cn_ip 24.13 KB 有效、更新按钮）；运行环境探测（内核/Root/cgroup2 WARN/BPF/TC/SELinux/私人 DNS off/wlan1 路由/arm64）；核心管理（运行状态、版本、SHA `d4057220d977`、固定版本 ✓、备份核心、URL 更新、回滚按钮）；日志（核心/服务切换，等宽字体实时日志）；主题（浅色/深色/跟随系统）；关于（控制器 1.0.0、模块 v1.0.2、核心版本、GitHub 按钮）。
- **主题修复**：真机切换浅色后发现状态栏图标仍为白色（按系统而非 App 主题计算），已在 `MainActivity` 用 `SideEffect` 按当前主题设置 `isAppearanceLightStatusBars/NavigationBars` 修复并复测（浅色下图标变深、切回跟随系统恢复）。
- **页面返回修复**：从设置二级页返回时原先回到仪表盘（Pager 状态随 MainPager 重建丢失），改为 `rememberSaveable` 保存主 Tab 并在 MainPager 以 `initialPage` 恢复；复测 Apps → 返回落在设置页。
- **SMART 占位修复**：分叉版 `/proxies/SMART` 的 `now` 为 `Smart - Select`，`/proxies/PROXY` 为 `SMART`；`MihomoApi.selectedNode()` 识别 SMART / `Smart - Select` 占位并统一归一为 `SMART`，仪表盘显示 `SMART（自动选路）`，避免“当前节点”显示英文占位串。
- **状态栏磁贴**（截图 `controller-quick-settings.png`）：
  - `cmd statusbar add-tile com.miobpf.manager/.service.MioBpfTileService` 成功，磁贴在快捷设置底部显示 M 图标；
  - 磁贴 `onStartListening` 能读取模块状态（停止时日志 `running=false pid=0 confirmed=false → INACTIVE`）；
  - 真实触摸点按磁贴可停止/启动核心（停止后核心 pid=0；再次点按后核心 pid=15903、`reachable:true`；用户亦手动点按确认可用）；
  - `cmd statusbar click-tile` 在该 vivo ROM 上不会触发 `onClick`（系统命令限制，非 App 问题）；
  - 磁贴对 UNAVAILABLE 状态（未授权/模块缺失）不响应点击，避免误操作。
- 单测：`controller` 模块 8 个 JVM 单测通过（格式化/到期天数/磁贴状态映射/中文 shell 引用）。

### 7.3 设备最终状态（覆盖第 6 节）

- MioBPF v1.0.2：**启用运行中**（pid 15903，`reachable:true`），无 disable 标记；离线规则与 `订阅 B` 订阅保留。
- 私人 DNS：`off`（从自动改为关闭后需开关一次 Wi-Fi 才立即生效，否则出现 DoT 绕过导致 fake-ip 未生效、默认 `curl` 走 IPv6 失败；开关 Wi-Fi 后 `ping www.google.com → 198.18.0.16`、`curl` 204）。
- NetProxy：服务停止，`/data/adb/modules/netproxy/disable` 存在（其 `netproxyctl` 守护进程仍在后台，不占用 9090；重启后不会自启）。
- 控制器 App：`com.miobpf.manager` v1.0.0 已安装，主题恢复“跟随系统”，磁贴已添加；数据目录中 `订阅 B` 的源为测试期临时地址（`sub update` 会失败但保留旧数据，正式使用需重新添加可达订阅地址）。


---

## 8. 追加：控制器 v1.0.1 修复真机验证（2026-12-18 05:00–05:06）

- **版本**：`com.miobpf.manager` v1.0.1（versionCode 2），`dist/MioBPF-Controller-v1.0.1.apk`（12,747,421 字节，SHA-256 `72197c28966803a82aec6bef016fec5a47b835481ae5df7fdad1189d8f84d01e`）；覆盖安装成功。
- **问题 1：节点页双选中框**
  - 现象：PROXY 组持久化选择为 SMART 时，`NodesScreen` 的选中判定在 SMART 卡（`defaultSelected=="SMART"`）与运行态实际节点（`defaultSelected=="SMART" && nodeHint==该节点`）上同时成立，出现两个青色描边框；用户从 SMART 点到具体节点后可复现。
  - 修复：`NodesScreen` 为 PROXY 标签计算单一 `proxySelectedKey`（组 `default-selected` 非空时以它为准，为 SMART 时只高亮 SMART；为空才回退运行态 `nodeHint`）；SMART 标签页才按运行态实际节点高亮；`AppViewModel.selectNode` 切换后重新执行 `nodes list` 更新 `state.nodes`，使 `default-selected` 立即一致。
  - 真机复测：PROXY 选择 香港•移联01 → 仅该卡描边（`SMART` 无框）；点 SMART → 仅 SMART 描边（无具体节点框，`default-selected: SMART`）；点 香港•移联01 → 仅该节点描边（`default-selected` 同步为香港节点，`running:true/reachable:true`）。截图更新为 `docs/screenshots/controller-nodes.png`。
- **问题 2：出站模式选择样式**
  - 修复：移除自绘居中 `OverlayDialog`（按钮列表 + 文本 `✓`），改用 NetProxy 原版所用 Miuix 0.9.4 `OverlayDropdownPreference`（标题 + 当前值 + 下拉弹层，Miuix 默认配色与选中对勾，不再自定义颜色）；“当前节点”行同时改为同风格的 `ArrowPreference`。`DashboardScreen` 删除 `ModeDialog`/`modeLabel` 与无用导入。
  - 真机复测：点击“出站模式”弹出下拉（`docs/screenshots/controller-outbound-mode.png`）；点选 `全局` → `mihomoctl mode` 返回 `global`，点选 `直连` → `direct`，点选 `规则` → `rule` 并保持；热重载后 `curl https://www.google.com/generate_204` 返回 204。测试结束模式为 `rule`，PROXY 恢复为用户原先选择的 香港•移联01，核心运行中（pid 15903，`reachable:true`）。
- **复位说明**：测试中临时把 `PROXY` 切到 SMART 验证双框修复，随后点回 香港•移联01；`default-selected` 最终与用户原状态一致；MioBPF v1.0.2 运行、私人 DNS off、NetProxy 停用+disable 状态未变。


---

## 9. 追加：模块 v1.0.3 + 控制器 v1.0.2 真机验证（2026-12-18 05:15–05:30）

- **版本**：模块 `v1.0.3`（`dist/MioBPF-v1.0.3.zip`，27,281,718 字节，SHA-256 `68e37cdfc7bd03a0488cfa6b6640487b15f2e5517497bc36055e0e4a8f7457cb`）；控制器 `com.miobpf.manager` v1.0.2（versionCode 3，`dist/MioBPF-Controller-v1.0.2.apk`，12,747,825 字节，SHA-256 `4fcd23c6ed8c8ca7179c2ac5e1543e93df9aa4b5c7b1003c0176cb2ef53e1dfb`）。模块目录覆盖升级后配置/订阅保留，核心启动成功（pid 28117，`reachable:true`）。
- **切换节点耗时（根因与修复）**：
  - 根因：`mihomoctl nodes preselect` 每次调用 `configx.Build`，其中执行 `mihomo -t -d ... -f ...` 全量校验，真机单次约 1.25s；App 需等 preselect 返回后再调 API 切换，用户感知明显卡顿。
  - 修复：新增 `configx.BuildFast`（已校验成员存在后仅做 YAML `default-selected` 字段补丁 → 合并/提交 runtime、nodes-index、revisions，跳过 `mihomo -t`）；preselect 返回 `validated:false, fast_patched:true`。仍保留事务快照回滚、revision 检查与原子提交，runtime 配置同步更新，下次启动/重载沿用持久化选择。
  - 实测（设备 shell `date +%s%3N`）：`nodes preselect` 1252ms/1225ms → **130ms / 193ms**；`nodes list` 33–56ms、`mode` 34–44ms、`status` 47–54ms；App 内点击节点到 `config/proxy-groups.yaml` 的 `default-selected` 落盘 **212ms**（同时 API PUT 即时切换）。
- **节点页双选中框回归**：再次确认 PROXY 仅 香港•移联01 一张卡描边；快速 preselect 后 App 重新加载 nodes-index，选中态即时一致。
- **单节点测速**：`NodeCard` 延迟数字/`测速` 标签可点击（嵌套 clickable，不触发选中）；点 日本•移联01 延迟（原 441ms）→ 变 463ms 且不切换；点未测过的 日本•电信02 的「测速」→ 显示 629ms；PROXY `default-selected` 保持 香港•移联01。单次 `delay proxy` CLI 约 592ms（含网络 RTT）。
- **仪表盘**：删除「当前订阅」卡后页面完整显示（服务状态/速率折线、CPU/内存、内网 IP/累计流量、出站模式、当前节点 `香港•移联01`），顶栏无刷新图标；AppViewModel 不再每 15 秒执行 `sub current`。
- **右上角控件**：对照 NetProxy 原版清理——仪表盘无刷新；节点右上为文字按钮「测速」；订阅右上仅 `+`（单订阅不显示全部更新，多订阅列表顶部显示「更新全部」）；分应用代理与核心管理无顶栏操作；规则集列表顶部「更新全部」（>1 时）+ 每卡「更新」；运行环境底部「重新探测」；日志标签行「核心日志 / 服务日志 / 刷新」。截图归档于 `docs/screenshots/`（dashboard/nodes/subscriptions/settings/apps/rules/probe/core/logs/outbound-mode）。
- **最终设备状态**：模块 v1.0.3、控制器 v1.0.2 覆盖安装并运行；核心 pid 28117、`reachable:true`；`PROXY default-selected = 香港•移联01`（API `now` 同为该节点）；出站模式 `rule`；`curl https://www.google.com/generate_204` 返回 204；私人 DNS off；NetProxy 停用并 `disable`。

---

## 10. 追加：Google Play 下载修复与 IMS/SIM 回归（2026-12-18 06:30–07:25）

- **最终配置**：保留 `data-plane: cgroup`、`dns-mode: hijack`、`bypass-rule-set: [cn_ip]`；`rules.yaml` 增加 8 条 Google Play 调度/CDN 显式 PROXY 规则（`xn--ngstr-lra8j.com`、`googleapis.cn`、`gvt0-3.com`、`googleusercontent.com`、`googleapis.com`）；`dns.yaml` 增加 6 个 Play 域名的代理 DoH `nameserver-policy`，并排在 `rule-set:cn_domain` 之前；`fake-ip-filter` 不加入 `cn_domain`。
- **Play 根因**：`liuran001/mihomo` 的 `withFakeIP` 在启用 `bypass-rule-set` 时会先解析真实 IP 并按 bypass 集合判断；若 Play 调度/CDN 域名解析到国内 GGC IP（例如 `58.63.233.67`、`113.108.239.131`），连接会在 eBPF 层绕过规则直连，而这些节点不可达。修复没有移除 bypass，而是让上述域名先经代理 DoH 解析到海外地址并由显式规则接管。
- **Play 验证**：
  - 更早的“清空 bypass”方案已在节点 `🇺🇸美国•移联01` 下、清缓存后完整安装 `com.facebook.aura`（2026-12-18 07:11:41），证明问题定位与修复方向有效。
  - 恢复 `bypass-rule-set: [cn_ip]` 并应用上述规则/DNS 例外后，同一节点下完整下载并安装 `com.facebook.katana`（约 112.9 MB，07:18:24 `INSTALLED`）。核心日志中 `services.googleapis.cn`、`play-fe.googleapis.com`、`*.xn--ngstr-lra8j.com` 均命中显式规则并走 `PROXY`；`services.googleapis.cn` 解析到 `142.251.23.110` 等海外 IP，未再出现新的 `CANNOT_CONNECT`。该测试确认了最终保留 bypass 的方案可行。
- **IMS/SIM 回归**：用户在同一最终配置下实测真实 VoLTE 通话可正常听到声音、短信可接收；测试期间 Phone1 `IN_SERVICE`，IMS network 101 connected，最新 `mIsImsRegistered='true'`（`mMccmnc=46001`）。这与“保留 cgroup + bypass 以降低 IMS/SIM 风险”的决策一致。
- **rules update 行为**：本轮还修改了 `mihomoctl rules update`。`cn_ip.mrs` 被 `bypass-rule-set` 引用，更新后会重启核心以刷新 BPF map；`cn_domain.mrs` 等普通规则集仍热重载；更新前写 `.mrs.bak`，失败还原并尝试拉起旧核心；停服时只替换文件。该行为已由新增 Go 单测及主机集成测试覆盖；设备上的旧 `mihomoctl` 尚未替换，因此真机端尚未执行新重启路径。
- **代码/测试结果**：`module/defaults/rules.yaml`、`module/defaults/dns.yaml`、`mihomoctl/internal/rulesx/*`、`mihomoctl/internal/cmd/*`、`tests/integration.sh` 与文档已更新。Go 单测通过；主机集成测试（同提交 Windows eBPF 核心，`PYTHONUTF8=1`）**75 PASS / 0 FAIL**。
- **限制与后续**：上述验证基于 v1.0.3 运行配置，Play 完整下载使用固定 `🇺🇸美国•移联01`；随后设备已按用户要求把 PROXY 切回 `🇯🇵日本•移联01`，`/dns/query` 对 `services.googleapis.cn` 返回 `142.251.23.110`、`play-fe.googleapis.com` 返回 `142.251.15x.7`，尚未用日本节点重复完整 APK 下载。模块版本已升到 `v1.0.4` 并构建 `dist/MioBPF-v1.0.4.zip`（选项 B 的旧配置幂等迁移也在该版本中）；v1.0.4 尚未刷入真机，新 `rules update` 重启路径、旧配置迁移与日本节点完整 Play 下载仍待刷入后验收。详见 `README.md` 与 `docs/handover.md` 第 10 节。
