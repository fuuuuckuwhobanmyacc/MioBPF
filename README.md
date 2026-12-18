# MioBPF — mihomo eBPF Magisk / KernelSU / APatch 模块

**MioBPF** 是面向已 Root Android（arm64-v8a）的独立 mihomo eBPF 透明代理模块，按《mihomo eBPF Magisk/KernelSU 模块开发规格书》实现。模块显示名为 `MioBPF`；Magisk 模块 id 与持久数据路径仍保持 `mihomo-ebpf`（`/data/adb/modules/mihomo-ebpf/`、`/data/adb/mihomo-ebpf/`），以兼容既有安装、覆盖升级与规格书目录约定。

## 交付物

| 路径 | 说明 |
|---|---|
| `dist/MioBPF-v1.0.11.zip` | 可刷入模块包（Magisk / KernelSU / APatch），含固定核心、CLI、默认配置、离线规则集与内置控制器 APK（v1.0.11：修复状态栏磁贴闪烁；代理范围三选项移入设置页；保留 `cgroup + hijack + cn_ip` 旁路、Play 修复、订阅单选与延迟优化） |
| `dist/MioBPF-Controller-v1.0.6.apk` | Android 控制器 App（NetProxy 同款 Miuix 界面：仪表盘/节点/订阅/设置 + 状态栏磁贴；代理范围位于设置页；见 `docs/controller.md`；同时已内置于模块包） |
| `controller/` | 控制器 App 源码（Kotlin + Jetpack Compose + Miuix 0.9.4，纯离线可构建） |
| `module/` | 模块源目录（`module.prop`、`defaults/`、`bin/mihomo`） |
| `mihomoctl/` | Go 控制 CLI 源码（`gopkg.in/yaml.v3` Node API、单元测试） |
| `tests/integration.sh` + `tests/http_server.py` | 主机侧端到端集成测试（使用同提交真实 mihomo 做 `-t` 校验） |
| `build.sh` | 构建 `mihomoctl`（linux/arm64）、组装模块、内置控制器 APK、打包 `dist/MioBPF-v<version>.zip` |
| `docs/real-device-test-2026-12-18.md` | 真机（vivo V2217A / Android 16 / KernelSU，内核 5.10 GKI）实测报告：模块与控制器通过项、修复的问题、未覆盖项 |
| `docs/controller.md` | 控制器 App 使用说明（页面功能、磁贴、留空取名、构建、限制）与 `docs/screenshots/` 真机截图 |
| `build-controller.sh` | 构建控制器 APK 并输出到 `dist/MioBPF-Controller-v1.0.6.apk`；随后 `build.sh` 会将其内置到模块包 |
| `build/host/mihomoctl(.exe)`、`build/mihomoctl-arm64` | 本机构建产物（模块包内已含 arm64 CLI） |

关键哈希（本次构建）：

- `dist/MioBPF-v1.0.11.zip`：`b1261b4a3b461c381e31c7f68614e39f93903e75aec107ba9551b372a4bf1b08`（39,719,223 字节）
- `dist/MioBPF-Controller-v1.0.6.apk`：`1b3d5f8ea49f4ceed72eee38c24ed34b347912bec2ed53db36ba700b6cf334c2`（12,749,969 字节）
- `module/bin/mihomo`（固定核心）：`d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`
- `build/mihomoctl-arm64`：`4c267502224a458cdf2ee5a8d881e6cd3753d8a9121a4826022b9c5213a1ea5d`
- 离线规则：`cn_ip.mrs` `aa4ca144d92cb78fe57d5dec51a18968e09513cbd56e525cb994808ab272eab7`；`cn_domain.mrs` `0b8c7c4d9773471991dd65737fdb16f3bf1baf2512c8b764d4c235318f01b7c6`

---

## 阶段 0 核实结论（以定版二进制与对应提交源码为准，非猜测）

### 固定核心

| 项 | 值 |
|---|---|
| 仓库 / 分支 | `liuran001/mihomo` @ `Alpha`（定版提交 `319c9cd033d54082e13a4e715ba4448e9f336470`） |
| 资产 | `mihomo-android-arm64-v8-alpha-smart-319c9cd-ebpf.gz`（23,760,293 字节，解压后 70,166,808 字节） |
| 下载源 | GitHub Release `Prerelease-Alpha`（下载前用 `github-fastest.sh` 测速，本次经 `gh-proxy.com` 镜像） |
| 校验 | gz SHA-256 `4f24540986e98caed23b4df1e31125345bc3066d00a4f7a1ebb748d433c90113`；解压后 ELF SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`；ELF 头 `e_machine=0xB7 (AArch64)`，64-bit LE |
| 版本标识 | `alpha-smart-319c9cd-ebpf`（`mihomo -v` 输出含 `Mihomo Meta alpha-smart-319c9cd-ebpf`） |
| 备注 | 官方 MetaCubeX 主线及官方 Smart / sing-box 正式包不支持 `type: ebpf`，禁止混用 |

### `type: ebpf` listener 精确 YAML 字段（按定版源码 `listener/config/ebpf.go`、`docs/ebpf-inbound.md` 核实）

```yaml
listeners:
  - name: <str>
    type: ebpf
    mode: local | shared | hybrid        # 缺省 local；与 local.enable/shared.enable 互斥
    network: [tcp, udp]                   # 缺省 tcp+udp
    udp-timeout: 300                      # 秒，下限 5
    tc-priority: 1                        # 缺省 1
    bypass-rule-set: [cn_ip]              # 顶层：所有角色旁路；仅 behavior: ipcidr 生效
    bypass-tun-direct: true               # 缺省 true
    fakeip-icmp: off | reply              # 缺省 off
    local:
      enable: true                        # 或 mode: local/hybrid；高层键与 mode 二选一
      data-plane: cgroup | tc             # 缺省 cgroup
      cgroup-path: /sys/fs/cgroup         # 仅 cgroup，绝对路径；空=自动
      dns-mode: hijack | respect_policy | off   # respect_bypass 为 respect_policy 别名
      ipv6: true                          # 缺省 true
      bypass-private-address: true        # 缺省 true
      bypass-rule-set: []                 # 仅 local 追加旁路
      bypass-exclude: []                  # 强制接管（优先于旁路）CIDR
      include-uid: [10123]                # uint32 列表
      include-uid-range: ["10000:19999"]  # "start:end"
      exclude-uid: [1001]
      exclude-uid-range: []
      include-android-user: [0]           # 仅 Android
      include-package: []                 # 仅 Android（源码确认原生支持）
      exclude-package: []                 # 仅 Android（源码确认原生支持）
      bypass-port: []
      bypass-port-range: []
    shared:
      enable: true
      data-plane: packet_rewrite | socket_assign   # 缺省 packet_rewrite
      dns-mode: hijack | respect_policy | off
      interface: [swlan0, ap0]            # 必填且非空（shared/hybrid 启用时）
      allow-default-upstream: false
      ipv6: true
      bypass-private-address: true
      bypass-rule-set: []
      bypass-exclude: []
      include-source-cidr: []
      exclude-source-cidr: []
      include-mac-address: []
      exclude-mac-address: []
      bypass-port: []
      bypass-port-range: []
```

**UID / package 过滤结论**：该版本原生支持 `local.include-package` / `exclude-package` / `include-android-user`，但仅 Android 且由核心在启动时解析一次；多用户（user 10 等）与分身应用需要显式 UID 控制。模块因此以 `config/app-policy.conf`（`<user-id>:<package> <mode>`）为唯一事实源，由 `mihomoctl merge` 按 `pm list packages -U --user <id>`（回退 `/data/system/packages.list` 与系统包内置映射）解析为 `local.include-uid` / `exclude-uid` 注入运行时配置；其中 UID 规则 = `userId * 100000 + appId`。多用户行为已用模拟包管理器数据在主机侧验证。

**Smart 组字段核实**（`adapter/outboundgroup/parser.go` + `smart.go` + `selector.go`）：`type: smart` 支持 `url`、`interval`、`lazy`、`prefer-udp`、`penalize-unstable`、`empty-fallback`、`uselightgbm`、`collectdata`、`prefer-asn`、`sample-rate`、`policy-priority` 等；`default-selected` 仅属于 `type: select` 组（`SelectorOption`）。`lgbm-url` / `lgbm-auto-update` / `lgbm-update-interval` 位于配置顶层，`smart-collector-size` 位于 `profile` 下。

**最小配置校验**：手写完整最小配置（含 `type: ebpf`、fake-ip DNS、Smart/Select 组、`rule-providers` 指向离线 `.mrs`）通过同提交二进制的 `mihomo -t`（本机为 Windows amd64 同提交 `-ebpf` 构建；arm64 ELF 另经文件头与 SHA-256 校验）。**注意**：主机非 Android，无法执行 arm64 二进制与真实 eBPF attach；真机验收项见文末清单。

---

## 架构与目录

模块严格隔离三层目录：

1. **模块目录** `/data/adb/modules/mihomo-ebpf/`（刷入覆盖升级可整体替换）
   `module.prop`、`customize.sh`、`service.sh`、`uninstall.sh`、`dns-guard.sh`（可选）、`bin/mihomo`、`bin/mihomoctl`、`defaults/`。
2. **持久数据目录** `/data/adb/mihomo-ebpf/`（覆盖升级不触碰）
   - `config/*.yaml`：唯一事实源（base / inbound / dns / proxy-groups / rules / 可选 custom）
   - `config/app-policy.conf`：分应用策略
   - `subscriptions/meta.json`（仅元数据，0600）与 `subscriptions/providers/<name>.yaml`（原生 Clash YAML）
   - `rules/*.mrs`、可选 `rules/sources.json`
   - `cache/nodes-index.json`（可删除重建）、`cache/revisions.json`（字段级 revision 乐观锁）
   - `data/logs/`、`data/smart/`、`data/geo/`、`data/core-meta.json`
   - `runtime/config.yaml`（合并校验后生成，禁止手改）与 `runtime/config.yaml.bak`（上一份成功配置，启动失败自动回滚）
3. **瞬态状态目录** `/dev/mihomo-ebpf/`（重启清空）：`mihomo.pid`、`service.lock`、`effective-state.json`、`tx.journal`、`stopped`、`circuit-open`、`dns-guard.applied`。

核心设计约束落实：

- 原生 YAML 为唯一事实源，不引入中间 JSON 配置模型；`mihomoctl` 用 `yaml.v3` Node API 做字段级 Patch，保留注释、键顺序与高级字段。
- 每次 Patch 前校验 `cache/revisions.json` 中的内容哈希；冲突时拒绝覆盖并提示先执行 `mihomoctl merge` 重载基线。
- 所有外部调用显式传绝对路径：`mihomo -d /data/adb/mihomo-ebpf -f /data/adb/mihomo-ebpf/runtime/config.yaml`。
- 停服静默：`merge`、`nodes preselect`、`sub` 配置变更、`rules update`、`core update` 在核心停止时绝不自动拉起（`core update` 按规格会重启以做健康检查）。
- 升级迁移：覆盖升级保留已有 `config/*.yaml`；`mihomoctl init` 仅对旧配置缺失的 Play 规则/DNS 例外做幂等补写，不覆盖已有字段（v1.0.4，见下）。
- 空闲/离线启动：内置 `cn_ip.mrs` / `cn_domain.mrs`，默认关闭 `prefer-asn` 与 `uselightgbm`。
- 代理范围三档（v1.0.10，v1.0.11 起入口在设置页）：`mihomoctl shared mode [local|shared|both]` / App 设置页下拉。`local` 为本机 cgroup，`shared` 为下联 `packet_rewrite`，`both` 对应 eBPF `hybrid`；切换会重建 eBPF listener，现有连接可能中断。热点客户端代理已手动验证可用。
- 诚实状态：`probe` 探测不到的一律 `unknown`；`shared` 无下游网卡报 `pending`；`diagnose` 对损坏 JSON/YAML 省略原文并注明原因。

### 默认配置要点

- `base.yaml`：`ipv6: true`、`external-controller: 127.0.0.1:9090`、首次安装生成的 48 位十六进制随机持久 `secret`、`profile.store-selected: false`。
- `inbound.yaml`：单一 `type: ebpf`（`mode: local`、`bypass-rule-set: [cn_ip]`、`local.data-plane: cgroup`、`dns-mode: hijack`、`ipv6: true`、`bypass-private-address: true`）；不叠加 TUN。保留 `bypass-rule-set: [cn_ip]` 以沿用 IMS/SIM 稳定基线；Google Play 调度/CDN 域名通过 DNS 与规则例外走海外代理（见“排障”）。
- `dns.yaml`：`enhanced-mode: fake-ip`、`dns.ipv6: false`；`default-nameserver` 与 `proxy-server-nameserver` 为国内 IP 直连 DNS（防循环）；`nameserver` 为经 `#PROXY` 的海外 DoH；`nameserver-policy` 中 Google Play 调度/CDN 域名（`xn--ngstr-lra8j.com`、`googleapis.cn`、`googleapis.com`、`gvt1-3.com`）排在 `rule-set:cn_domain` 之前并指定代理 DoH，后者仍走国内 DoH；`fake-ip-filter` 保留局域网/时钟/连通性检测等真实解析，不包含 `cn_domain`。
- `proxy-groups.yaml`：`PROXY`（`type: select`，候选 `SMART`、`DIRECT` 及 `sub add` 注入的订阅节点 `use`）；`SMART`（`type: smart`、`url`、`interval: 300`、`lazy`、`prefer-udp`、`penalize-unstable`、`empty-fallback: REJECT`、`uselightgbm: false`、`collectdata: false`）。**首次安装无订阅时 `PROXY` 默认 `DIRECT` 且 `SMART` 带 `REJECT` 占位项**（避免未配置节点就断网或静默直连）；首次 `sub add` 自动移除 `REJECT` 占位。添加订阅后可执行 `mihomoctl nodes preselect PROXY SMART` 切到 Smart 自动选择，或预选具体节点。
- `rules.yaml`：`rule-providers.cn_ip/cn_domain` 使用 `type: file` 和 `__DATA_DIR__/rules/*.mrs`（安装时替换为绝对路径）；Google Play 的 8 条显式 PROXY 规则（`xn--ngstr-lra8j.com`、`googleapis.cn`、`gvt0-3.com`、`googleusercontent.com`、`googleapis.com`）位于 `RULE-SET,cn_domain,DIRECT` 之前；私网/IPv6 本地保留段直连；`RULE-SET,cn_ip,DIRECT,no-resolve`；`MATCH,PROXY`。
- `app-policy.conf`：默认 `0:com.android.phone bypass`、`0:com.android.providers.telephony bypass`（保障 IMS/VoLTE/VoNR/SIM 国内 IPv6 注册直连放行）。

---

## 安装与使用

### 刷入

1. 确认设备 arm64-v8a 且已 Root（Magisk / KernelSU / APatch）。
2. 刷入 `dist/MioBPF-v1.0.11.zip` 并重启。模块已内置控制器 v1.0.6：安装/升级模块时会按 versionCode 自动安装或升级 `com.miobpf.manager`；若已有同版本或更高版本则跳过，失败不会阻断模块安装。
3. 打开 **MioBPF** 并在 KernelSU/Magisk 中允许一次 Root；设置页“代理”分组可像“出站模式”一样选择代理范围：仅本机网络 / 仅热点与共享网络 / 本机网络与共享网络。如需手动安装同版本 APK，可执行 `adb install -r dist/MioBPF-Controller-v1.0.6.apk`。
4. 查看 `/data/adb/mihomo-ebpf/data/logs/service.log` 与 `mihomo.log`。
5. **Android 设置 → 网络 → 私人 DNS（Private DNS）设为“关闭”**（不要选“自动”，否则 DoT 853 会绕过 53 端口劫持）；从“自动”改为“关闭”后建议开关一次 Wi-Fi，让解析器立即生效。
6. CLI 入口：`/data/adb/modules/mihomo-ebpf/bin/mihomoctl`（建议 `alias mihomoctl=/data/adb/modules/mihomo-ebpf/bin/mihomoctl`；以下命令均在 root shell 执行）。
7. **同机冲突**：NetProxy 等同样占用 `127.0.0.1:9090` 或使用 eBPF 接管的模块不能同时运行；切换前停止并禁用对方模块。

### 常用命令

```sh
mihomoctl status                    # configured + effective；shared 无热点显示 pending
mihomoctl mode [rule|global|direct] # 查看/切换出站模式（改 config/base.yaml，运行中热重载）
mihomoctl probe                     # uname/cgroup2/bpffs/tc/getenforce/private_dns_mode/默认路由
mihomoctl merge                     # 合并 config/*.yaml → mihomo -t → 原子写 runtime/config.yaml
mihomoctl reload                    # merge 后 PUT /configs 热重载
mihomoctl start|stop|restart
mihomoctl diagnose                  # 脱敏诊断包（默认写到 data/data/logs/diagnose-*.json）
mihomoctl core status|update [url|path] [--sha256 HEX]|rollback

# 停服节点浏览与预选（不启动核心）
mihomoctl nodes list [--group PROXY]
mihomoctl nodes preselect PROXY "香港 01"     # 改写 proxy-groups.yaml 的 default-selected
mihomoctl nodes preselect PROXY SMART       # 切到 Smart 自动选择

# 订阅（本地 type: file 路线）
mihomoctl sub add demo "https://example.com/sub?token=..." --interval 12 --header "User-Agent: ClashMeta/1.0"
mihomoctl sub add --url "https://example.com/sub?token=..." --interval 12   # 名称留空：Profile-Title → 文件名 → 域名 → “订阅”
mihomoctl sub add --url "https://example.com/sub?token=..." --name "自定义名称"  # 支持中文名称（禁止 \ / : * ? " < > |）
mihomoctl sub list                           # URL / header 值脱敏，含 profile_title / userinfo / node_count
mihomoctl sub current [--node <节点>]         # 仪表盘“当前订阅”：usage/到期/剩余 + 归属选择
mihomoctl sub update demo | all              # 拉取→校验→原子替换→失效节点回退→运行中 PUT 热重载
mihomoctl sub enable|disable|remove demo

# 规则
mihomoctl rules list
mihomoctl rules update cn_ip|cn_domain|all [--url URL] [--sha256 HEX]
#   普通规则集热重载；被 bypass-rule-set 引用的 cn_ip 会重启核心以刷新 BPF map；
#   成功/失败都保留 rules/<name>.mrs.bak，失败自动还原并尝试拉起旧核心

# 运行态 API
mihomoctl delay proxy "节点名" --url https://www.gstatic.com/generate_204 --timeout 5000
mihomoctl delay group SMART
mihomoctl smart weights SMART
mihomoctl smart flush

# 分应用（白/黑名单）
mihomoctl apps list
mihomoctl apps set 0:com.tencent.mm proxy
mihomoctl apps set 0:com.android.phone bypass
mihomoctl apps remove 0:com.tencent.mm
mihomoctl apps sync

# 热点/USB 共享（shared 模式）
mihomoctl shared status
mihomoctl shared sync            # 动态探测下联网卡并追加到 shared.interface（禁止硬编码 wlan0）
```

所有命令向 stdout 输出 JSON（`{"ok":true,...}` / `{"ok":false,"error":{"code","message"}}`），日志与诊断走 stderr。环境变量 `MIHOMO_DEV_ROOT` / `MIHOMO_MODULE_DIR` / `MIHOMO_DATA_DIR` / `MIHOMO_RUNTIME_DIR` / `MIHOMO_CORE_BIN` 可覆盖路径用于主机侧测试。

### 订阅 / 规则更新的事务与安全

- 先下载/读取到临时文件并校验（YAML 可解析、`proxies` 非空、节点名唯一/有 type；`.mrs` 校验 zstd magic 与最小长度），任何失败都保留旧文件、旧索引、旧 runtime。
- 失败时在 `subscriptions/meta.json` 记录 `last_status: error` 与脱敏后的 `last_error`。
- 变更订阅后重建 `nodes-index.json`；若某个 `select` 组 `default-selected` 失效，回退到组内首项并输出告警（禁用/移除订阅同样处理）。
- 运行中：`sub update` 调 `PUT /providers/proxies/<name>` 热重载（失败则回滚文件与索引）；`rules update` 对被 `bypass-rule-set` 引用的规则集（当前为 `cn_ip`）默认重启核心以同步内核 BPF map，普通规则集仍调 `PUT /providers/rules/<name>` 热重载；新增/删除/启停订阅与 `apps` 变更调 `PUT /configs` 热重载。
- 规则更新先备份旧文件为 `rules/<name>.mrs.bak` 再原子替换；重启或热重载失败时还原 `.mrs.bak` 并（重启路径）重新拉起核心，错误会出现在命令结果的 `error` 中。更新过程不修改 `config/rules.yaml`、`config/dns.yaml`、`config/custom.yaml`。停服时只替换本地规则文件，不会自动拉起核心。
- 自定义 Header 由 Go HTTP 客户端在进程内直接发送，**不会出现在任何命令行参数或临时 headers 文件中**；`meta.json` 权限 0600，所有 `sub list` / 诊断输出中 URL 为 `scheme://***`、Header 值为 `***`。
- 核心更新：下载/读取 → 识别 gzip → 校验 arm64 ELF 头 →（可选）SHA-256 → 用新二进制对当前 `runtime/config.yaml` 执行 `mihomo -t` → 备份旧核心到 `bin/mihomo.bak` → 原子替换 → 重启健康检查；失败自动恢复 `bin/mihomo.bak` 与 `core-meta.json` 并重启旧核心。

### 分应用策略语义（`config/app-policy.conf`）

每行 `<user-id>:<package> <proxy|bypass>`：

- 存在任意 `proxy` 行 → **白名单模式**：仅 `proxy` 列表中的 UID 被接管，其余默认直连；`bypass` 始终放行（用于剔除）。
- 无 `proxy` 行 → **黑名单模式**：除 `bypass` 外全部接管。
- UID = `user-id * 100000 + appId`；解析来源优先 `pm list packages -U --user <id>`，回退 `/data/system/packages.list` 与系统包内置映射；无法解析的包记入 `unresolved` 告警并跳过。
- 变更通过 `apps set/remove` 原子写入并 `merge` 校验；运行中会 `PUT /configs` 热重载。

### 热点 / USB 共享（阶段 3，默认关闭；热点客户端已手动验证可用）

将 `config/inbound.yaml` 中 `mode` 改为 `shared` 或 `hybrid`，并取消 `shared:` 段注释（`interface` 填常见下游候选如 `[swlan0, ap0, rndis0, ncm0, usb0]`，**不要写 wlan0**）。`service.sh` 每 15 秒调用 `mihomoctl shared sync`：探测默认上游之外的候选下游网卡，发现新名字自动追加到 `shared.interface`、重新校验并热重载；未检测到下游时报 `pending`，不会修改配置也不会重启核心。`shared.data-plane` 默认 `packet_rewrite`，可选 `socket_assign`。App 用户可更简单地用「设置 → 代理 → 代理范围」切换为「仅热点与共享网络」或「本机网络与共享网络」。**热点/USB 客户端经代理访问互联网已手动验证可用。**

### 可选：物理出口 DNS 防漏守卫（默认关闭）

`module/dns-guard.sh` 可在默认上游接口上 REJECT DoT 853（可选同时阻断 53 兜底）。创建 `/data/adb/mihomo-ebpf/config/dns-guard.conf`：

```
enable=true
block_dot=true      # 阻断上游接口 TCP/UDP 853
block_dns53=false   # 可选：阻断上游接口 53（可能影响 bypass 应用/IMS 的直连 DNS，慎用）
```

`service.sh` 启动/重启核心后自动调用 `dns-guard.sh enable`；`uninstall.sh` 调用 `disable` 清理规则。未创建该文件时脚本为空操作。

### 可选：Smart 进阶参数（LightGBM / ASN）

在 `base.yaml` 顶层加入 `lgbm-url`、`lgbm-auto-update: true`、`lgbm-update-interval: 24`，在 `profile` 下加入 `smart-collector-size`，把 `SMART` 组改为 `uselightgbm: true`、`collectdata: true`；`prefer-asn: true` 需在 `data/geo/` 放置 ASN mmdb 并在 `geox-url.asn` 配置来源。默认全部关闭，保证离线/低耗启动。

### 排障：Google Play 下载与 bypass 规则集更新

- 默认保留 `bypass-rule-set: [cn_ip]`；Google Play 的调度/CDN 域名必须继续由显式规则和海外 DNS 策略处理，否则可能解析到国内不可达 GGC IP：
  - `*.xn--ngstr-lra8j.com`、`services.googleapis.cn`、`play-fe.googleapis.com` 在核心日志中应命中 `PROXY`；
  - `config/dns.yaml` 中的 Google Play `nameserver-policy` 必须位于 `rule-set:cn_domain` 之前。
- 若再次出现 `CANNOT_CONNECT (8)` 或 APK 0 字节：先确认 `PROXY` 选中了非“送中”的海外节点（`profile.store-selected:false` 时核心重启/重载会回到 `proxy-groups.yaml` 的 `default-selected`），并核实 `services.googleapis.cn`、`play-fe.googleapis.com`、`*.xn--ngstr-lra8j.com` 的 DNS 与规则命中。
- `liuran001/mihomo` 的 `withFakeIP` 在启用 `bypass-rule-set` 时会先解析真实 IP 并按旁路集合判断。若 Google 再次下发不可达的国内 GGC IP，可临时清空 `bypass-rule-set` 作为对照（会改变 DNS 行为），验证后恢复；不要把清空后的配置留作默认值。
- 规则集更新：`cn_ip` 被 `bypass-rule-set` 引用，更新 `cn_ip.mrs` 会重启核心（预期行为）以刷新内核 BPF map；`cn_domain.mrs` 等普通规则集热重载且不中断连接。更新前会备份 `<name>.mrs.bak`；重启失败会还原备份并尝试拉起旧核心。

---

## 构建与测试

```bash
bash build-controller.sh # 构建控制器 App（Gradle 9.9.1 离线），生成 dist/MioBPF-Controller-v1.0.6.apk
VERSION_CODE=20261223 bash build.sh  # 构建 CLI、内置控制器、生成 dist/MioBPF-v1.0.11.zip
```

- 控制器单测：`JAVA_HOME=D:/AgentTools/jdk-17.0.2 GRADLE_USER_HOME=D:/AgentTools/gradle-home D:/AgentTools/_toolchain/gradle-9.9.1/bin/gradle --offline -p controller :app:testDebugUnitTest`（格式化/到期天数/磁贴状态映射/shell 引用）。

- 构建环境：Go 1.22+（本次使用 Go 1.27.0，纯 Go、`CGO_ENABLED=0`）。`build.sh` 会优先使用 `GO_BIN`、PATH 中的 `go`，或 `D:/AgentTools/_toolchain` 下的工具链；`versionCode` 由构建自动生成为 `YYYYMMDD`，`version` 手动维护。
- 内置控制器：`build.sh` 会从 `controller/app/build.gradle.kts` 读取 `versionName` / `versionCode`，默认打包 `dist/MioBPF-Controller-v<versionName>.apk`；需要指定其它 APK 时用 `CONTROLLER_APK=/path/to.apk bash build.sh`。模块内路径为 `controller/MioBPF-Controller.apk` 与 `controller/version.txt`，安装由 `module/customize.sh` 完成；升级模块不会卸载已安装的控制器 App。
- 单元测试：`cd mihomoctl && go test ./...`（覆盖 YAML 注释保留 Patch、脱敏、多用户 app-policy、mrs/ELF 校验、订阅校验、路由解析、参数解析；新增默认 Play 规则/DNS 策略、`rules update` 的 bypass 规则集重启/普通规则集热重载/`.bak` 回滚、旧配置 Play 例外幂等迁移等测试）。
- 端到端集成测试（2026-12-18 Play 修复后 **75 PASS / 0 FAIL**；Windows/Git Bash 下建议设置 `PYTHONUTF8=1`）：

```bash
MIHOMO_TEST_CORE=/path/to/mihomo-windows-amd64-ebpf.exe \
MIHOMOCTL=build/host/mihomoctl.exe \
bash tests/integration.sh
```

测试使用真实同提交 `mihomo -t` 校验，覆盖：初始化/重入保留、merge、默认 Play 规则/DNS 策略与 `cn_ip` 旁路保留、远端订阅（自定义 Header、`Subscription-Userinfo`、脱敏）、节点索引与停服预选、更新失效回退、失败保留旧文件、规则更新 `.bak`、更新 `cn_ip` 触发重启 / `cn_domain` 热重载、更新不修改 `config/rules.yaml` / `dns.yaml` / `custom.yaml`、多用户分应用、诊断脱敏与损坏文件省略、probe/status/shared、非法核心拒绝、运行态热重载、stop 以及启动失败回滚 `.bak`。

---

## 安全红线落实对照

| 红线 | 实现 |
|---|---|
| 绝对路径 | `proc.go` 始终以 `-d <DataDir> -f <DataDir>/runtime/config.yaml` 启动；规则/provider 在 `defaults` 中用 `__DATA_DIR__` 替换为绝对路径 |
| 停服静默 | 除 `core update/rollback` 外，任何在停服时执行的配置/订阅/规则/预选操作都不会拉起核心；热重载仅在 `IsRunning` 为真时调用 API |
| 脱敏 | `internal/redact` 统一处理 URL、Bearer、secret/password/token/uuid/headers 等；诊断包对损坏 JSON/YAML 省略内容并写 `reason`；有测试断言 secret 不出现在 bundle |
| 分应用多用户 | `app-policy.conf` 按 `<user-id>:<package> <mode>` 保存；解析 `userId*100000+appId`，支持 user 10 等多用户 |
| 诚实状态 | `probe` 未探测到一律 `unknown`；`shared` 无下游报 `pending`；运行态获取失败记录 `api_error` 而非伪造正常 |
| 离线启动 | 模块内置双栈 `cn_ip.mrs` 与 `cn_domain.mrs`，默认关闭 `prefer-asn`/`uselightgbm`/`collectdata` |

## 真机测试结果（2026-12-18，v1.0.1）

已在 vivo V2217A（Android 16 / SDK 36 / 内核 5.10.246 GKI / arm64-v8a / KernelSU / SELinux Enforcing）上完成真机测试，详见 `docs/real-device-test-2026-12-18.md`。摘要：

- **安装/升级/启动**：`customize.sh` 识别 KernelSU；覆盖升级 v1.0.0→v1.0.1 后配置、订阅、规则 SHA-256 完全一致；`ksud module install` 正式安装并重启生效；连续重启未卡开机，`service.sh` 由 KernelSU 自动拉起核心（`u:r:ksu:s0`），核心被 `kill -9` 后巡检约 5 秒自动重启恢复。
- **eBPF 与流量**：`/ebpf` 显示 `mode=local`、`local_data_plane=cgroup`，6 个 cgroup 程序已挂载；fake-ip（`www.google.com → 198.18.0.7`）与 UDP 接管（NTP）生效；`su -c curl` 经透明代理出站成功（`www.google.com` 204、`api.country.is` 显示节点国家 JP/SG、wikipedia 经英国节点 200），CN IP 在 eBPF 层旁路直连。
- **订阅/规则/分应用/预选**：真实 25 节点 Clash 订阅导入（自定义 Header、脱敏、热重载）、节点测速 433ms、Smart 自动选路、订阅更新失效节点回退、失败保留旧文件、disable/enable、规则热更新、`apps` 解析 `com.tencent.mm` UID 10375 并热重载、`preselect PROXY SMART` 重启后保持，全部通过。
- **核心/诊断/内置脚本**：`core update`（同版 arm64 核心副本）备份并重启健康检查通过、`core rollback` 通过、非法核心拒绝；`diagnose` 40KB 诊断包确认无 secret / 订阅 URL / 节点 UUID / 域名；`uninstall.sh` 停服并清理 `/dev/mihomo-ebpf` 且保留 `/data/adb/mihomo-ebpf`。
- **真机测试发现并修复的问题**：`module/dns-guard.sh` 的 `read_conf()` 在最后一行配置项测试为假（如 `block_dns53=false`）时返回非零，导致启用时误报“无配置文件”。v1.0.1 已修复，真机实测 `iptables`/`ip6tables` 在 `wlan0` 的 OUTPUT 添加 tcp/udp 853 REJECT，`disable` 后规则 0 残留。
- **同机冲突提示**：NetProxy 等同样占用 `127.0.0.1:9090` 或使用 cgroup/TC 接管的模块不能与 MioBPF 同时运行；测试结束后已恢复设备原 NetProxy 运行、MioBPF 置 `disable` 保留数据。
- **尚未在真机覆盖**：热点/USB 共享（shared/hybrid 实际热点）、不同版本 arm64 核心更新、`bpftool` 级别残留列举（设备无 bpftool）。

---

### v1.0.2 + 控制器 App 真机验证（2026-12-18 04:37–04:50）

- **模块升级**：覆盖升级到 v1.0.2，`吹雪云` 订阅与节点保留；`mihomoctl mode global` / `mode rule` 均 `validated:true`、`hot_reloaded:true`，真机流量正常（热重载后约 2–5 秒内 fake-ip 缓存刷新，期间首包可能失败一次）。
- **订阅自动取名 / 当前订阅**：App 对话框留空名称添加测试源（返回 `Profile-Title: base64:5ZC56Zuq5LqR` + `Subscription-Userinfo` + `Content-Disposition`），自动命名为 `吹雪云`、`profile_title=吹雪云`、25 节点并热重载；`mihomoctl sub add --url …/sub_disp.yaml`（仅 Content-Disposition）自动命名 `备用机场`；`mihomoctl sub current` 返回 `used=22000000000 / total=50000000000 / remaining=28000000000 / expire=1799910981`。
- **控制器 App（v1.0.0，`com.miobpf.manager`）**：真机安装并授予 Root；仪表盘显示 服务状态/实时速率折线/CPU 0.1%/内存 0.8%（86.68 MB）/内网 IP/累计流量/**当前订阅卡（吹雪云 · 已用 20.49 GB / 46.57 GB · 44.0% 进度条 · 到期 2027-01-14 剩 27 天 · 更新于 2026-12-18 04:38 · 更新订阅按钮）**/出站模式（规则·全局·直连，实测 UI 切换成功）/当前节点 `SMART（自动选路）`。
- **页面**：节点（PROXY/SMART 标签、双列节点卡、延迟绿/橙分级、SMART/DIRECT 特殊卡、点击选中持久化并即时切换）、订阅（卡片/添加对话框/自动命名/用量）、设置（分应用代理 + 应用选择器、规则集、运行环境探测、核心管理、日志、主题浅色/深色/跟随系统、诊断包、关于）均在真机打开验证，无崩溃。
- **状态栏磁贴**：`cmd statusbar add-tile` 添加成功；磁贴随状态显示 ACTIVE/INACTIVE（服务停止时显示 `false`，启动后可达为 `true`）；实体点按可停止/启动核心（用户与自动化各验证一次，核心 pid 变化 `15903` 正常）；`cmd statusbar click-tile` 在该 ROM 不触发点击，属系统限制。
- **主题**：浅色/深色切换正常；修复了强制浅色时状态栏图标仍为白色的问题（按 App 主题设置 `isAppearanceLightStatusBars/NavigationBars`）。
- **设备最终状态**：MioBPF v1.0.2 启用运行（pid 15903、`reachable:true`），私人 DNS 关闭，`吹雪云`（25 节点快照，源为测试期临时本地地址）为当前订阅；NetProxy 服务已停止且模块置 `disable`；控制器 App 与磁贴已安装。
- **注意**：App「更新订阅」对当前测试源会失败（临时地址）；正式使用请删除后以可达的真实订阅地址重新添加，节点快照与当前配置不受影响。

---

### 控制器 v1.0.1 修复（2026-12-18 05:00–05:06）

- **节点双描边**：从 SMART 切到具体节点后，PROXY 的选中态把“持久化选择 SMART”和“运行态实际节点”同时判为选中，出现两张青色描边卡；现在 PROXY 仅按组内持久化选择唯一高亮（选择 SMART 时只高亮 SMART 卡，自动选中的具体节点不在 PROXY 标签高亮），并在切换后重新加载 `nodes list` 使 `default-selected` 即时同步。真机验证：SMART → 仅 SMART 描边 → 点 香港•移联01 → 仅该节点描边（配置同步 `default-selected`）。
- **出站模式下拉**：仪表盘的“出站模式”由居中按钮弹窗（带 ✓ 文本）改为 NetProxy 原版 Miuix `OverlayDropdownPreference` 下拉菜单（默认主题配色，选中项带对勾），当前节点行改用 `ArrowPreference`；真机点选 规则/全局/直连 均正确写入 `config/base.yaml`、热重载生效，测试后恢复“规则”，`curl` 204。
- 控制器版本 `1.0.1`（versionCode 2），`dist/MioBPF-Controller-v1.0.2.apk`；截图更新 `docs/screenshots/controller-nodes.png`、新增 `docs/screenshots/controller-outbound-mode.png`。

---

### 控制器 v1.0.2 + 模块 v1.0.3（2026-12-18 05:15–05:30）

- **仪表盘精简**：移除「当前订阅」卡片及 `AppViewModel` 中每 15 秒的 `sub current` 轮询；订阅用量仍在「订阅」页完整显示。移除仪表盘顶栏圆形刷新按钮（状态本就 2 秒轮询）。
- **切换节点延迟原因与优化**：`mihomoctl nodes preselect` 原先每次调用 `configx.Build`，会启动 `mihomo -t` 全量校验（真机约 1.25s），随后 App 才调 API 切换。新增 `configx.BuildFast`（已校验节点成员关系后仅做字段级 YAML 补丁、重建并原子提交 runtime 与 nodes-index，跳过 `-t`）；真机 `nodes preselect` 从 **1252ms → 130–193ms**，App 内点选节点到 `config/default-selected` 落盘 **212ms**（同时 API 即时切换）。`validated` 字段在快速路径返回 `false`，并附 `fast_patched:true`。
- **单节点测速**：节点卡底部延迟数字/「测速」标签变为可点击区域（嵌套 clickable，不触发卡片选中），点击执行 `delay proxy <节点>`，仅更新该节点延迟（测速中显示「测速中…」，超时显示红色「超时」）。真机验证：日本•移联01 441→463ms、日本•电信02 测速→629ms，PROXY 选中仍为 香港•移联01 不变。
- **右上角控件清理**：对照 NetProxy 原版——仪表盘无刷新；节点改为文字按钮「测速」（非刷新图标）；订阅页仅保留 `+`，多于 1 个订阅时列表顶部显示「更新全部」；分应用/核心管理无顶栏刷新；规则集「更新全部」移至卡片列表上方（>1 时）；运行环境底部「重新探测」；日志页标签行内联「刷新」；设置首页原本无操作。
- 版本：模块 `v1.0.3`、控制器 `v1.0.2`（versionCode 3）；真机覆盖升级并验证运行正常（核心 pid 28117，`reachable:true`，`curl generate_204` 204），最终 PROXY 选择为 香港•移联01、模式 `rule`、私人 DNS off、NetProxy 停用并 disable。

---

### 模块 v1.0.4：Google Play 修复、规则更新分级重载与旧配置迁移（2026-12-18）

- **产物**：`dist/MioBPF-v1.0.4.zip`（27,291,995 字节，SHA-256 `f4a8006d592ebc44c49770821b55339b7c1b44bc689f127e1439eb91a1471a05`）；`module.prop` 的 `version=v1.0.4`；已构建，尚未刷入真机。
- **存量升级（选项 B）**：`mihomoctl init` 在保留已有配置的前提下，仅补写旧 `config/rules.yaml` 中缺失的 Play 规则与 `config/dns.yaml` 中缺失的 Play DNS 例外；不覆盖已有字段，重复执行无变化。`customize.sh` 覆盖升级时会自动调用 init。
- **最终配置**：保留 `cgroup + hijack + bypass-rule-set: [cn_ip]`；加入 Play 的 8 条显式 PROXY 规则与 6 个 Play 域名 `nameserver-policy`（位于 `rule-set:cn_domain` 之前），`fake-ip-filter` 不加入 `cn_domain`。详见“排障：Google Play 下载与 bypass 规则集更新”和默认模板。
- **Play**：在节点 `🇺🇸美国•移联01` 下清 Play 缓存后，完整下载并安装 `com.facebook.katana`（约 112.9 MB；07:18:24 INSTALLED）；`services.googleapis.cn`、`play-fe.googleapis.com`、`*.xn--ngstr-lra8j.com` 命中 PROXY，未再走国内 GGC 死 IP。此前去掉 bypass 的试验配置曾以 `com.facebook.aura` 验证成功，最终采用保留 bypass 的基线。
- **IMS/SIM**：用户实测真实 VoLTE 通话可正常听到声音、短信可接收；测试期间 Phone1 `IN_SERVICE`、IMS network connected，最新 `mIsImsRegistered='true'`（按 Phone1 / `mMccmnc=46001` 核对）。
- **rules update**：`cn_ip` 被 `bypass-rule-set` 引用，更新时触发核心重启；`cn_domain` 等普通规则集热重载；更新前保存 `.mrs.bak`，重启失败自动还原并拉起旧核心。2026-12-18 Windows + 同提交 eBPF 主机核心下集成测试 75 PASS / 0 FAIL，Go 单测通过。
- **已知限制**：Play/IMS 验证基于 v1.0.3 运行配置；Play 完整下载测试使用固定 `🇺🇸美国•移联01`。设备当前 PROXY 已切换为 `🇯🇵日本•移联01`，尚未用日本节点重复完整 Play 下载验证。v1.0.4 包已构建但未刷入设备，`rules update` 触发重启/回滚与旧配置迁移仍需刷入后真机验收。

---

## 需在真机完成的最终验收（主机无法替代）

主机侧已完成所有可离线验证的逻辑与真实 `-t` 校验；以下 eBPF 内核/Android 行为仍需在目标 arm64 设备上确认：

- 刷入 v1.0.4 并重启不卡开机；从 v1.0.3 覆盖升级后 `/data/adb/mihomo-ebpf/` 配置与订阅保留，旧配置缺失的 Play 例外由 `init` 幂等补写且不改其他字段；
- `mihomoctl status` 显示 `reachable: true`，`GET /ebpf` 可见 active inbound，TCP/UDP 与 DNS 接管生效；
- `cn_ip` 旁路生效且 IPv4/IPv6 节点混用正常（IPv4-only 节点不断网，IPv6 入口保持可用）；
- 系统电话/IMS（`com.android.phone`）默认豁免，VoLTE/VoNR/SIM 注册与国内 IPv6 通话正常（2026-12-18 已通过真实 VoLTE 通话与短信验证）；
- 日本节点下清 Play 缓存后完成一次完整 APK 下载/安装（当前已通过 `/dns/query` 确认 Play 域名返回 `142.251.*` 海外地址）；
- 刷入 v1.0.4 后验证 `rules update cn_domain` 热重载不重启、`rules update cn_ip` 重启且 `status` 仍显示 cgroup active、失败时还原 `.mrs.bak`；
- 关闭私人 DNS 后无明显 DNS 泄露；`dns-mode: hijack` 下 `su -c curl` 无自我回环；
- `mihomoctl stop` / 卸载后网络立即恢复且无残留 TC qdisc/filter、cgroup attach、BPF pin（`bpftool prog/map/link show` 核对）；
- `core update` 在真机执行 arm64 新二进制的 `-t` 与重启健康检查，以及失败自动回滚到 `bin/mihomo.bak`；
- 开启 `shared`/`hybrid` 后热点/USB 共享与 `shared sync` 动态下联网卡识别、`pending` 状态与 detach 行为；
- 可选 `dns-guard.sh` 的 iptables/ip6tables 规则在目标 ROM 上的兼容性（默认关闭）。
