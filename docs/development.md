# MioBPF 开发与工程说明

> **v2.1.1 更新（2026-12-25，模块/控制器 v2.1.1 / 20261281）**：修复与加固版本，无 UI/数据面行为改动。① 错误码边界修复：`cmd.ErrorInfo` 改 `errors.As` 解包，`FetchError`/`%w` 链中的 `*errs.Error` code/message/Exit 在 CLI 与 daemon RPC 边界不再降级为 `internal_error`（新增 2 个 CLI 边界单测）；② 安全：`proc` 发信号前核验 PID 身份（`procidentity`，M1）、`httpc` 重定向上限 10 跳/降级拒绝/跨 host 剥头（M4）、本地订阅与规则集源共享 `localpath` 白名单（M3/M3-rx）；③ 模块可靠性：daemon 监督器快速失败熔断、init 失败经 `initPending` 标记外显（移除 `pm install -g`）、`RootShell` 8MiB 上限与 su 路径 `uid=0` 信任；④ integration 断言更新（`recomp_mrs` 依赖 Python 3.14+ `compression.zstd`）。详见 [docs/release-notes-v2.1.1.md](release-notes-v2.1.1.md)。
>
> **v2.1.0 更新（2026-12-22，模块/控制器 v2.1.0 / 20261280）**：核心管理改为纯只读。`corex` 只保留固定版本常量与 `StatusOf`，`core status` 新增 `pinned_commit` 并移除备份/meta 字段；移除 `PinnedSourceURL`、`Update/Rollback`、下载解压/ELF 替换、`mihomo.bak` 备份切换及对应测试。CLI 只保留 `core status`，daemon 白名单只允许精确的 `core status`（`core update` / `core rollback` 拒绝）。App 删除独立 CoreScreen/Route.Core：设置页「核心」分组内联不可点击的只读「核心版本」行（`v1.19.35-baka.1 · 运行中/已停止`，运行中 API 不可达黄色提示、`matches_pin=false` 红色提示；规则由 `coreRowWarnings` 与 6 个 `CoreRowWarningsTest` 覆盖），停止/运行直接复用 `status` 轮询；运行环境移到「通用」并更名，代理分组只留 4 项，副标题精简，关于移除重复核心版本行并统一 `v` 前缀。同步删除 `txn.CaptureDisk/DiskSnapshot`、`VerifyELFArm64`、`ParseCoreMeta` 与 `diagnose` 的 `data/core-meta.json` 条目。旧设备遗留的 `bin/mihomo.bak`、`data/core-meta.json` 不再读写，也不由代码主动删除；data 目录文件覆盖升级保留，模块目录的 `bin/mihomo.bak` 可能随安装器替换模块目录被移除（KernelSU 实测），需留存请先备份。
>
> **v1.0.23 更新（2026-12-19，模块/控制器 v1.0.23）**：阶段 1A–2c + `metrics.proc` 收尾：免 Root UDS 常驻守护进程（`@miobpf_ctl` + `SO_PEERCRED` + 帧协议/命令白名单/`api.request`/`logs.tail`/`file.read`/`metrics.proc`）、`DaemonClient` 与 `ModuleRepository`/`MihomoApi`/`procMetrics` 迁移及 `RootShell` fallback、`service.sh` 常驻 daemon（`autostart=off` 仍常驻）与 `uninstall.sh` 清理、`delay` 白名单、`dns-guard.sh` IPv4/IPv6 独立 MARK 与规则校验；`core update/rollback` 等仍持 `LockFile`（未拆）。详见 [phase2-daemon-design.md](phase2-daemon-design.md)。
>
> **v1.0.22 更新（2026-12-19，模块/控制器 v1.0.22）**：修复全新安装默认关闭自启时，手动启动核心后热点/USB 下联网卡晚出现不自动挂载的问题。`module/service.sh` 的 `--rules-watch` 循环每 15 秒在规则检查后无条件执行 `"$CTL" shared sync >/dev/null 2>&1 || true`（不 grep YAML，不依赖开机主循环；是否共享模式由 `iface.ModeOf(cfg)` 判断 eBPF listener，local 为快速 no-op）；`mihomoctl shared sync` 新增 `sharedSyncDelta`：同时比对 detected、inbound fragment declared 与 runtime `shared.interface`，`added` 或 `missing_runtime` 非空即 `Build→Commit→ReloadConfig` 热重载（不重启核心），输出新增 `missing_runtime`；其余不变。详见 [handover.md](handover.md) 第 25 节。
>
> **v1.0.21 更新（2026-12-19，控制器 v1.0.21）**：离线规则集每 24 小时自动更新：`config/rules-auto-update.conf`（默认 on）+ `data/rules-auto-update.json` + `data/rules-auto-update.next`（epoch）；`mihomoctl start/restart` 成功后单实例拉起 `service.sh --rules-watch`（核心停止自动退出）；仅当核心运行且可达、到期才调 `rules update --if-due`；自动任务拆锁（独立 auto 锁无锁下载，直连 15s 失败转本机 mixed-port 45s，再拿全局锁复查 due/SHA/核心状态），SHA-256 相同 `unchanged` 不写盘/不重载/不重启，`cn_ip` 变化才经 `proc.RestartIfNotStopped` 单锁守卫重启（**历史行为；v2.0.0 已改为 provider 热更新 + `bpf_sync:async`，见 §4.7**）；核心被用户停止则回滚并跳过、不计失败；失败 1h→2h→4h→6h 退避。CLI 新增 `rules update --if-due`、`rules auto-update [on|off]`、`rules list` 附 `auto_update`；控制器规则集页新增开关与状态。同版本二级页/设置页 UI 重构：新增共享 `SecondaryTopBar`（单行 ←+标题+actions，`statusBarsPadding` 在 `height(64.dp)` 前保证 `innerPadding` 对齐）、`SelectionTabs`（节点订阅切换与日志等分 Tab 复用）、`CircleActionButton`（订阅与规则卡复用）；`BlurredBar` blend alpha 0.8→0.94、设置/二级页顶栏 `surface.copy(alpha=0.92f)`；`rules list` 对缺失源补 `missing:true`；控制器 `UiState.rulesUpdating/rulesUpdatingAll` 驱动顶栏与卡片转圈。详见第 4.7 节与 [handover.md](handover.md) 第 23 节；日志页定稿（最新在上、核心按行倒序、服务日志块级倒序且多行 JSON 整块保序、`formatLogsNewestFirst` / `formatServiceLogsNewestFirst`、`loadLogs` 成功回调回顶、Tab 固定在 `Column` 顶部、`DetailScaffold(barColor=…)` 日志页不透明顶栏）与最终产物/发布记录见 [handover.md](handover.md) 第 24 节。
>
> **v1.0.20 更新（2026-12-19，模块与控制器同号 v1.0.20）**：全新刷入默认关闭开机自启（`defaults/autostart.conf=off`，`mihomoctl init` 首次写入且不覆盖已有 on/off；`service.sh` / CLI / App 均按「缺失或非 on = 关闭」）；`module/module.prop` 成为模块与控制器唯一版本源（控制器 `build.gradle.kts` 动态读取 versionName/versionCode，`build.sh` 去掉按日期改写 versionCode，并用 `aapt2` 校验内置 APK 实际版本）；GitHub Release 不再单独发布控制器 APK，只上传模块 zip；控制器订阅页空态极简（居中淡灰「暂无订阅」+「点击右上角 + 添加」），编辑页去掉底部大按钮恢复右上角 `✓`（URL 空置灰、提交中转圈），编辑保存只 `sub edit` 不再自动更新；应用图标改为 Adaptive Icon（纯色背景 `#EFF6F6` + 居中透明前景 M 图形 54dp，各密度 `mipmap-*/ic_launcher_foreground.png`，`mipmap-anydpi-v26/ic_launcher(.xml|_round)`，旧 `drawable/ic_launcher.xml` 移除）。详见 [handover.md](handover.md) 第 22 节。
>
> **v1.0.16 更新（2026-12-18）**：修复 v1.0.15 在核心停止时的系统 DNS 回退——Android 无 `/etc/resolv.conf`，纯 Go `net.DefaultResolver` 会误连 `[::1]:53`；现读取 Android 当前网络的系统 DNS 服务器并直接解析。详见第 8.10 节与 [handover.md](handover.md) 第 18 节。

> **v1.0.15 更新（2026-12-18）**：修复核心运行时 direct 订阅命中 FakeIP 后仍被代理的问题，以及真正卸载后旧订阅残留的问题；README 补充 Root、内核 eBPF/cgroup v2、私人 DNS、冲突软件等使用要求。详见第 8.9 节与 [handover.md](handover.md) 第 17 节。

> **v1.0.12 历史更新（2026-12-18，控制器 v1.0.7）**：已实现订阅/节点解耦（schema 2 meta；`enabled` 与 `sub use/enable/disable` 移除；`configx/subgroups.go` 由 meta 动态生成带 prefix 的 file provider、每订阅 `Smart · <sub>` 与顶层 PROXY；`nodesx` 索引带 `display_name/excluded`）；三档更新方式 `auto/direct/proxy` 与 mixed-port 迁移；完整 `sub add/edit/update/remove/list/get`（headers 走 0600 文件或 stdin，无 history）；`nodes preselect` 轻量 Patch 且 `start` 时统一构建；`logx` 4MiB×3 与 `logpipe`、`service.sh` 轮转、诊断清理；R8/资源收缩/单 arm64 APK（12.75→1.50MB）。**下方旧的 CLI/订阅启用/切换/日志/构建说明属于历史，请以本节及 [handover.md](handover.md) 第 14 节为准（`tests/integration.sh` 已同步改写）。**

更新时间：2026-12-18（GMT+8）  
面向：需要改代码、理解内部结构、做二次开发或深度排障的人员。产品功能介绍见根目录 [README.md](../README.md)。

---

## 1. 交付物与关键哈希

| 路径 | 说明 |
|---|---|
| `dist/MioBPF-v1.0.23.zip` | 可刷入模块包（Magisk / KernelSU / APatch），含固定核心、CLI、默认配置、离线规则集与内置控制器 APK；GitHub Release 唯一附件 |
| `dist/MioBPF-Controller-v1.0.23.apk` | Android 控制器 App 本地构建中间产物（同时已内置于模块包，不随 Release 单独发布） |
| `controller/` | 控制器 App 源码（Kotlin + Jetpack Compose + Miuix 0.9.4） |
| `module/` | 模块源目录（`module.prop`、`defaults/`、`bin/mihomo`、脚本） |
| `mihomoctl/` | Go 控制 CLI 源码（`gopkg.in/yaml.v3` Node API、单元测试） |
| `tests/integration.sh` + `tests/http_server.py` | 主机侧端到端集成测试 |
| `build.sh` | 构建 `mihomoctl`（linux/arm64）、组装模块、内置控制器 APK、打包 zip |
| `build-controller.sh` | 构建控制器 APK |
| `docs/controller.md` | 控制器使用说明 |
| `docs/handover.md` | 项目交接文档 |
| `docs/real-device-test-2026-12-18.md` | 真机总覆盖矩阵 |
| `docs/v1010-shared/`、`docs/v1011-tile/` | 代理范围、磁贴防闪烁验收 |

当前构建哈希：

- `dist/MioBPF-v1.0.23.zip`：`72790e845d4d0b4725b8467b756065195ce1c55f0f8e2814ad4080a66bde7564`（29,901,859 字节）
- `dist/MioBPF-Controller-v1.0.23.apk`：`facf307cfe24e61c7a9ab10088828a9dac86afaaf7709ffb7e4467a34edcb894`（1,604,991 字节）
- `module/bin/mihomo`（固定核心 v1.19.35-baka.1）：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`
- `build/mihomoctl-arm64`：`4af3a5de9a752cd560b483e2264f61e3dd41ed9be10776e4ffbf7faa7873b684`
- 离线规则：`cn_ip.mrs` `aa4ca144d92cb78fe57d5dec51a18968e09513cbd56e525cb994808ab272eab7`；`cn_domain.mrs` `0b8c7c4d9773471991dd65737fdb16f3bf1baf2512c8b764d4c235318f01b7c6`

命名约定：模块显示名与仓库名为 **MioBPF**；Magisk 模块 id 与持久数据路径仍为 `mihomo-ebpf`（`/data/adb/modules/mihomo-ebpf/`、`/data/adb/mihomo-ebpf/`），以兼容既有安装与覆盖升级。

---

## 2. 阶段 0 核实结论（定版二进制与对应提交源码）

### 2.1 固定核心

| 项 | 值 |
|---|---|
| 仓库 / 分支 | `liuran001/mihomo` @ `v1.19.35-baka.1`（定版提交 `4174f46363aa5b91d3d2162d7ab935891f76ea90`） |
| 资产 | `mihomo-android-arm64-v8-v1.19.35-baka.1.gz`（23,759,240 字节，解压后 70,166,808 字节） |
| 校验 | gz SHA-256 `32ba6e82922c1a29451822fc01ec57747d3fbf765fbb63cee13d768be42122e8`；解压后 ELF SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`；ELF 头 `e_machine=0xB7 (AArch64)`，64-bit LE |
| 版本标识 | `v1.19.35-baka.1` |
| 备注 | 官方 MetaCubeX 主线及官方 Smart / sing-box 正式包不支持 `type: ebpf`，禁止混用 |

### 2.2 `type: ebpf` listener 精确 YAML 字段

（按定版源码 `listener/config/ebpf.go`、`docs/ebpf-inbound.md` 核实）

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
      ipv6: true
      bypass-private-address: true
      bypass-rule-set: []
      bypass-exclude: []
      include-uid: [10123]
      include-uid-range: ["10000:19999"]
      exclude-uid: [1001]
      exclude-uid-range: []
      include-android-user: [0]           # 仅 Android
      include-package: []                 # 仅 Android
      exclude-package: []                 # 仅 Android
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

**UID / package 过滤**：该版本原生支持 `local.include-package` / `exclude-package` / `include-android-user`，但仅 Android 且核心启动时解析一次。模块以 `config/app-policy.conf`（`<user-id>:<package> <mode>`）为唯一事实源，由 `mihomoctl merge` 按 `pm list packages -U --user <id>`（回退 `/data/system/packages.list` 与系统包内置映射）解析为 `local.include-uid` / `exclude-uid`；UID = `userId * 100000 + appId`。

**Smart 组字段**（`adapter/outboundgroup/parser.go` + `smart.go` + `selector.go`）：`type: smart` 支持 `url`、`interval`、`lazy`、`prefer-udp`、`prefer-ipv6`、`penalize-unstable`、`empty-fallback`、`uselightgbm`、`collectdata`、`prefer-asn`、`sample-rate`、`policy-priority`、`sticky` 等；`default-selected` 仅属于 `type: select` 组。`lgbm-url` / `lgbm-auto-update` / `lgbm-update-interval` 位于配置顶层，`smart-collector-size` 位于 `profile` 下。**v1.19.35-baka.1 的 `sticky` 缺省为 false**（旧核默认行为相当于现在的 `sticky: true`）。v2.0.0 起 `configx/subgroups.go` 的 `Smart · <sub_name>` 生成点显式写 **`sticky: false`**，并按全局双栈开关写 `prefer-ipv6`：开关开启（`#PROXY` DoH 无 AAAA 过滤）为 `true`，关闭（`#PROXY` DoH 带 `disable-qtype-28=true`，复用 `proxyAAAAOff`）为 `false`；`mihomoctl dns ipv6 on/off` 走 `Build→Commit→hot reload` 会重新生成 Smart 组。

**最小配置校验**：手写完整最小配置通过同提交二进制 `mihomo -t`。主机非 Android，无法执行 arm64 二进制与真实 eBPF attach；真机验收见 `docs/real-device-test-2026-12-18.md` 与 `docs/handover.md`。

### 2.3 代理范围映射（v1.0.10+）

| App 选项 | CLI 值 | 底层 listener mode | 本机数据面 | 共享数据面 |
|---|---|---|---|---|
| 仅本机网络 | `local` | `local` | `cgroup` | — |
| 仅热点与共享网络 | `shared` | `shared` | — | `packet_rewrite` |
| 本机网络与共享网络 | `both` | `hybrid` | `cgroup` | `packet_rewrite` |

---

## 3. 架构与目录

模块严格隔离三层目录：

1. **模块目录** `/data/adb/modules/mihomo-ebpf/`（刷入覆盖升级可整体替换）  
   `module.prop`、`customize.sh`、`service.sh`、`uninstall.sh`、`dns-guard.sh`、`bin/mihomo`、`bin/mihomoctl`、`defaults/`、`controller/MioBPF-Controller.apk`。
2. **持久数据目录** `/data/adb/mihomo-ebpf/`（覆盖升级不触碰；真正卸载时由 `uninstall.sh` 在停服和清理 BPF/TC 后默认整体删除，重新安装会得到全新的配置与订阅）
   - `config/*.yaml`：唯一事实源（base / inbound / dns / proxy-groups / rules / 可选 custom）  
   - `config/app-policy.conf`：分应用策略  
   - `config/autostart.conf`：开机自启开关（默认关闭：全新安装由 `init` 写入 `off`；缺失或非 `on` 一律按关闭处理，只有显式 `on` 才在开机拉起核心）  
   - `subscriptions/meta.json`（0600）与 `subscriptions/providers/<name>.yaml`  
   - `rules/*.mrs`、可选 `rules/sources.json`  
   - `cache/nodes-index.json`、`cache/revisions.json`（字段级 revision 乐观锁）  
   - `data/logs/`、`data/smart/`、`data/geo/`（v2.1.0 起代码不再生成/读写 `data/core-meta.json`、`bin/mihomo.bak`，也不主动删除；data 下旧文件升级保留，模块目录中的 `bin/mihomo.bak` 可能随安装器替换模块目录消失）
   - `runtime/config.yaml`（合并校验后生成，禁止手改）与 `runtime/config.yaml.bak`
3. **瞬态状态目录** `/dev/mihomo-ebpf/`（重启清空）：`mihomo.pid`、`service.lock`、`effective-state.json`、`tx.journal`、`stopped`、`circuit-open`、`dns-guard.applied`。

核心设计约束：

- 原生 YAML 为唯一事实源，不引入中间 JSON 配置模型；`mihomoctl` 用 `yaml.v3` Node API 做字段级 Patch，保留注释、键顺序与高级字段。
- 每次 Patch 前校验 `cache/revisions.json` 中的内容哈希；冲突时拒绝覆盖并提示先 `mihomoctl merge`。
- 所有外部调用显式传绝对路径：`mihomo -d /data/adb/mihomo-ebpf -f /data/adb/mihomo-ebpf/runtime/config.yaml`。
- 停服静默：`merge`、`nodes preselect`、`sub` 配置变更、`rules update` 在核心停止时绝不自动拉起。
- 升级迁移：覆盖升级保留已有 `config/*.yaml`；`mihomoctl init` 对旧配置缺失的 Play 规则/DNS 例外、`mixed-port`、`unified-delay` 做幂等补写（已有键不覆盖，显式 `false` 保留）。
- 空闲/离线启动：内置 `cn_ip.mrs` / `cn_domain.mrs`，默认关闭 `prefer-asn` 与 `uselightgbm`。
- 诚实状态：`probe` 探测不到的一律 `unknown`；`shared` 无下游网卡报 `pending`；`diagnose` 对损坏 JSON/YAML 省略原文并注明原因。`diagnose` 的 `ebpf` 段（v2.0.0）在核心运行时才 best-effort 调 `GET /ebpf`（2s 超时，成功 `status:"ok"`、`http_status:200`、`data` 经 `redact.Any`；未运行 `core_not_running`、429 `busy`、连接失败 `unreachable`、非 2xx `http_error`、非法响应 `invalid_response`，失败不影响诊断包）；`status`/Dashboard 继续只用 `GET /ebpf/summary`。

### 3.1 默认配置要点

- `base.yaml`：`ipv6: true`、`external-controller: 127.0.0.1:9090`、首次安装生成的 48 位十六进制随机持久 `secret`、`profile.store-selected: false`、`unified-delay: true`。
- `inbound.yaml`：单一 `type: ebpf`（`mode: local`、`bypass-rule-set: [cn_ip]`、`local.data-plane: cgroup`、`local.dns-mode: hijack`、`ipv6: true`、`bypass-private-address: true`）；不叠加 TUN。`apppolicy.Apply` 固定 `local.dns-mode: hijack`。
- `dns.yaml`：`enhanced-mode: redir-host`、`dns.ipv6: true`（v1.1.1 起全局双栈默认开启，`#PROXY` DoH 默认不带 AAAA 过滤；关闭开关时由 `dns ipv6 off` 追加 `disable-qtype-28=true`）；`default-nameserver` / `proxy-server-nameserver` 为国内 IP 直连 DNS；`nameserver` 为经 `#PROXY` 的海外 DoH；Google Play 域名 `nameserver-policy` 排在 `rule-set:cn_domain` 之前。不再使用 fake-ip（因为 fake-ip 目标会无视 UID 排除被强制接管）。`base.yaml` 的 `sniffer` 开启 TLS SNI / HTTP Host / QUIC，恢复 redir-host 下的域名匹配。
- `proxy-groups.yaml`：`PROXY`（`type: select`）+ `SMART`（`type: smart`）。首次无订阅时 `PROXY` 默认 `DIRECT` 且 `SMART` 带 `REJECT` 占位；首次 `sub add` 移除占位。
- `rules.yaml`：`cn_ip`/`cn_domain` 使用 `type: file` 与 `__DATA_DIR__/rules/*.mrs`；Play 8 条显式 PROXY 规则位于 `RULE-SET,cn_domain,DIRECT` 之前；`RULE-SET,cn_ip,DIRECT,no-resolve`；`MATCH,PROXY`。
- `app-policy.conf`：默认 `0:com.android.phone bypass`、`0:com.android.providers.telephony bypass`（保障 IMS/VoLTE）。

**`config/custom.yaml`：高阶定制入口（默认不存在）**

`mihomoctl merge` 按 `base.yaml → inbound.yaml → dns.yaml → proxy-groups.yaml → rules.yaml → custom.yaml` 顺序，用 `DeepMerge` 把 `config/*.yaml` 合并成 `runtime/config.yaml`：`config/custom.yaml`（首次安装不创建，用户自行新建）排在最后，可覆盖或补充原生 mihomo 字段，且**覆盖升级不触碰**（与其余 `config/*.yaml` 一致，真正卸载才删除）。

**关键语义：`DeepMerge` 对列表是「整体替换」，不是追加。** 合并规则是「map 递归、其余（含 list）直接替换」。因此：

- 在 `custom.yaml` 里写 `rules:` 会**整体替换** `rules.yaml` 的全部规则——一旦写了，默认的 Play 例外、`cn_domain` / 私网 / `cn_ip` 兜底、`MATCH,PROXY` 全部失效。**自定义规则必须把需要的默认规则一并抄全**，否则会造成分流异常或泄露。这是高阶入口，不建议普通用户使用。
- 对 map 型字段（如 `dns.nameserver-policy`、`proxy-groups`）则是递归合并，可只补自己的键，不会丢默认键（已有键以 custom 为准）。
- 注意 4.5 节的 `bypass-rule-set: [cn_ip]` 边界：解析到中国 IP 的连接在入站层旁路，**到不了规则引擎**，所以 `DOMAIN-SUFFIX,...,PROXY` 仅对解析到非中国 IP 的域名生效；需要域名规则绝对优先时见 4.5 节的临时清空方案。
- 电话/IMS 豁免在 `app-policy.conf`（UID 排除），不受规则引擎影响，但自定义规则仍需自行避免误伤其它系统服务。
- 修改后需 `mihomoctl merge` + 核心重载（或重启）生效；App 内无 custom 编辑入口，请用 root shell / 文件管理器编辑，权限 0600。

**`config/custom-rules.json`：控制器管理的自定义路由规则（v1.2.0+，默认不存在）**

设置 → 代理 → 路由规则 的唯一事实源，与 `custom.yaml` 完全隔离（App 只读写此文件，手写 YAML 不受影响）。文件不存在等同空规则列表，覆盖升级 / `init` 保留：

```json
{
  "schema": 1,
  "rules": [
    { "id": "r_alpha1", "enabled": true, "action": "PROXY", "type": "DOMAIN-SUFFIX", "value": "example.com", "note": "" }
  ]
}
```

- `action`：`PROXY` | `DIRECT` | `REJECT`；`type`：`DOMAIN-SUFFIX` | `DOMAIN` | `DOMAIN-KEYWORD` | `IP-CIDR` | `IP-CIDR6` | `DST-PORT`（单端口或 `8000-8080` 范围）。
- CLI：`mihomoctl rules custom list` / `mihomoctl rules custom apply --stdin`（整份替换，严格 JSON：`DisallowUnknownFields`、`schema=1`、≤500 条；`withLock` + `txn` 快照 + `mihomo -t` 预检 + 失败回滚；核心运行中热重载，停止时只落盘）。App 通过 daemon 白名单免 root 调用这两个命令。
- 注入顺序：自定义规则（按列表顺序，仅 `enabled: true`）→ Play 例外 → `cn_domain` → 私网 → `cn_ip` → `MATCH,PROXY`；IP 规则自动带 `no-resolve`。注入点位于 `configx.Build` 的 `injectCustomRules`（在 `injectSystemDNSPolicy` 之前，保证 `+.3gppnetwork.org` 永远覆盖用户规则）。
- DNS 联动：`DOMAIN-SUFFIX` → `+.value`、`DOMAIN` → `value`；`PROXY` 用海外 `#PROXY` DoH、`DIRECT` 用国内 DoH；同名 key 覆盖 `dns.yaml` 已有条目（含 Play 例外）；`DOMAIN-KEYWORD` / IP / 端口 / `REJECT` 不写 DNS。双栈关闭（`dns.yaml` 的 `#PROXY` 条目带 `disable-qtype-28=true`）时，merge 注入的自定义 `PROXY` 条目自动追加同样过滤（`configx.HasProxyAAAAFilter` 与 `cmd/dnscmd.go` 共用）。
- 与 `custom.yaml` 叠加时：`custom.yaml` 在 `FragmentOrder` 最后，若其中写了 `rules:` 会整体替换默认规则，但自定义规则的 `rules` 仍会 prepend 在最前；`nameserver-policy` 为 map 递归合并，`injectCustomRules` 在合并之后执行，因此自定义规则的 DNS 键会覆盖 `dns.yaml` / `custom.yaml` 的同名键（`+.3gppnetwork.org` 除外，由 `injectSystemDNSPolicy` 最后覆盖）。
- 校验：`3gppnetwork.org` 禁止自定义；非 ASCII 域名需改用 Punycode；同 `type+value` 不同 `action` 视为冲突；同 `action` 重复自动去重。文件损坏时 `configx.Build` 报错（fail closed，不静默丢规则）。
- 已知边界见 4.5 节：`bypass-rule-set: [cn_ip]` 下，解析到国内 IP 的目标对 `PROXY` 与 `REJECT` 均不生效。

---

## 4. 订阅 / 规则事务与安全

- 先下载/读取到临时文件并校验（YAML 可解析、`proxies` 非空、节点名唯一/有 type；`.mrs` 校验 zstd magic 与最小长度），失败保留旧文件、旧索引、旧 runtime。
- 失败时在 `subscriptions/meta.json` 记录 `last_status: error` 与脱敏后的 `last_error`。
- 变更订阅后重建 `nodes-index.json`；`select` 组 `default-selected` 失效时回退组内首项并告警。
- 运行中：`sub update` 调 `PUT /providers/proxies/<name>`；`rules update` 对所有规则集（包括被 `bypass-rule-set` 引用的 `cn_ip`）调 `PUT /providers/rules/<name>` 热更新 provider；`cn_ip` 的 eBPF bypass map 由新核的 rule-update 回调异步刷新（结果 `provider_updated:true` / `bpf_sync:"async"`，不再重启核心）；配置变更调 `PUT /configs`。
- 规则更新先备份 `rules/<name>.mrs.bak` 再原子替换；失败还原并（重启路径）拉起旧核心。不修改 `config/rules.yaml` / `dns.yaml` / `custom.yaml`。
- 自定义 Header 由 Go HTTP 客户端进程内发送，不出现在命令行参数或临时文件；`meta.json` 0600；`sub list` / 诊断输出 URL 为 `scheme://***`、Header 为 `***`。
- 核心只读（v2.1.0）：核心固定随模块整包发布，不提供运行时更新/回滚。`core status` 返回当前版本、SHA-256、内置 `pinned_version` / `pinned_commit` / `pinned_sha256`、`matches_pin` 与 `running`；PID 与 API 可达由 `status` 轮询提供。旧设备遗留的 `bin/mihomo.bak` / `data/core-meta.json` 不再读写，也不由代码主动删除（data 下文件升级保留；模块目录的 `bin/mihomo.bak` 可能随安装器替换消失，需留存请先备份）。

### 4.1 分应用策略语义（`config/app-policy.conf`）

每行 `<user-id>:<package> <proxy|bypass>`：

- 带 `# app-policy-mode:` 的新格式为显式 `off/blacklist/whitelist`：
  - `blacklist` 只用 `bypass` 名单（排除 UID）；
  - `whitelist` 只用 `proxy` 名单（包含 UID），空名单用 `exclude-uid-range: ["0:4294967294"]` 表示全直连；
  - `off` 两份名单都保留为休眠数据，不参与过滤；
  - `proxy` 与 `bypass` 是两套独立名单，同一 key 可以各出现一次，切换模式不清空另一套。
- 无显式 mode 头的旧文件保留旧推断（任意 proxy 行 → whitelist，非空 → blacklist，空 → off）和旧 whitelist bypass 例外语义。
- 强制安全边界（独立于模式、不可被条目覆盖）：每个已发现 Android 用户的 `appId < 10000`（`uid % 100000`）加入 `exclude-uid-range`；`cmd role get-role-holders --user N android.app.role.DIALER|SMS` 与 `cmd package query-services --user N -a android.telephony.ims.ImsService|android.service.carrier.CarrierService --brief` 解析出的 UID 强制排除。命令非零退出、超时、输出无法解析或包名解析不到 UID 时 `Resolve` 返回错误（fail-closed）。
- DNS 使用 `hijack` + `redir-host`：所有 App 的 DNS 先经 mihomo（含 `nameserver-policy`）返回真实 IP；随后 TCP/UDP 按 include/exclude UID 接管或直连。`apppolicy.Apply` 与 `migrateAppPolicyNetworking` 统一固定该组合并补齐 sniffer。动态 `+.3gppnetwork.org` 仅取 `3gnet` 等移动数据 PDN 的 DNS（由 `mihomoctl system-dns sync` 存入独立 state；非默认网络绑定接口）。本机实测 iQOO `extra: ims` 的 DNS 绑定/不绑定 `rmnet_data2` 都超时，因此没有移动数据 DNS 时清空 state 与注入，退回默认 nameserver；不把不可达的 IMS DNS 写入策略。
- UID = `user-id * 100000 + appId`；解析来源优先 `pm list packages -U --user <id>`。
- 变更通过 `apps apply` 的一次完整快照原子写入并 `merge` 校验；运行中 `PUT /configs` 热重载。

### 4.2 热点 / USB 共享

- App：「设置 → 代理 → 代理范围」；CLI：`mihomoctl shared mode [local|shared|both]`。
- `shared/both` 自动补齐 `shared.data-plane: packet_rewrite`、候选下联网卡；`service.sh` 开机主循环与常驻 `--rules-watch` 每 15 秒各调一次 `shared sync`（watcher 静默且不 grep YAML，由 mihomoctl 判断 eBPF listener 模式，local 为快速 no-op；v1.0.22 起）。
- `shared sync`（v1.0.22）：`sharedSyncDelta(declared, runtimeIfaces, detected)` 同时找出要写入 inbound 的 `added` 与 runtime `shared.interface` 缺失的 `missing_runtime`；任一非空 → 必要时重写 inbound（仅 added 时）→ `configx.Build` → `Commit` → 运行中 `ReloadConfig`（不重启核心）；都为空则无操作。输出含 `missing_runtime`，`changed=true` 表示触发过重建。
- 候选接口示例：`[swlan0, ap0, rndis0, ncm0, usb0]`，**不要写 wlan0**。
- 热点/USB 客户端经代理访问互联网已手动验证可用（2026-12-18）。

### 4.3 可选：物理出口 DNS 防漏守卫（默认关闭）

创建 `/data/adb/mihomo-ebpf/config/dns-guard.conf`：

```
enable=true
block_dot=true      # 阻断上游接口 TCP/UDP 853
block_dns53=false   # 可选：阻断上游接口 53（可能影响 bypass 应用/IMS，慎用）
```

`service.sh` 启动后调用 `dns-guard.sh enable`；`uninstall.sh` 调用 `disable`。未创建文件时为空操作。

### 4.4 可选：Smart 进阶参数

`base.yaml` 顶层：`lgbm-url`、`lgbm-auto-update`、`lgbm-update-interval`；`profile` 下 `smart-collector-size`；`SMART` 组 `uselightgbm` / `collectdata`；`prefer-asn` 需 ASN mmdb。默认全部关闭。

### 4.5 排障：Google Play 与 bypass 规则集

- 保留 `bypass-rule-set: [cn_ip]`；Play 域名由显式规则 + 海外 DNS 策略处理，否则可能解析到国内不可达 GGC IP。
- 关键域名：`*.xn--ngstr-lra8j.com`、`services.googleapis.cn`、`play-fe.googleapis.com` 等应命中 `PROXY`；`nameserver-policy` 必须在 `rule-set:cn_domain` 之前。
- 若 `CANNOT_CONNECT (8)`：确认 `PROXY` 为非送中海外节点，并核实上述域名的 DNS 与规则命中。
- `withFakeIP` 在启用 bypass 时会先解析真实 IP；必要时可临时清空 `bypass-rule-set` 对照，**不要留作默认**。
- 更新 `cn_ip.mrs` 走 provider 热更新（不再重启核心）；eBPF bypass 策略由新核的 rule-update 回调异步刷新（`bpf_sync:"async"`，PUT 204 只代表 provider 已更新，不代表内核 map 已同步）；`cn_domain.mrs` 同样热更新。

**`bypass-rule-set: [cn_ip]` 的边界（重要）**：入站 eBPF 层对「解析结果属于 `cn_ip`」的连接**直接旁路放行，根本不进入 `rules.yaml` 的规则引擎**。这是省电、高性能的默认设计，但意味着：任何域名只要解析到中国 IP，即使你在 `rules.yaml` 顶部写了 `DOMAIN-SUFFIX,xxx,PROXY`，也会被入站旁路盖过、不会走代理（Play 例外正是靠「海外 DoH 解析出非中国 IP」+「显式规则」双重配合才绕开该旁路）。高阶用户若需要「域名规则绝对优先」（例如某些有国内 CDN 但希望强制走代理的服务），可临时清空 `inbound.yaml` 的 `bypass-rule-set`（只保留 `rules.yaml` 里的 `RULE-SET,cn_ip,DIRECT,no-resolve` 兜底），代价是性能略降、所有连接都进规则引擎；**不建议作为默认**，改前请确认分应用策略与通话豁免不受影响。

### 4.6 ColorOS / Oplus GMS 联网限制自愈（`oplus-gms`）

Oplus netd 在 ColorOS / OxygenOS / realmeUI 内核里通过 pinned map 按 UID 限制 Google 应用联网：

- `map_oplus-netd_app_wlan_socket_uid_limit_map`、`map_oplus-netd_app_qcom_socket_uid_limit_map`、`map_oplus-netd_app_mtk_socket_uid_limit_map`（`/sys/fs/bpf/`，hash 4B key = UID 小端 / 4B value）。
- 门控只看表是否存在（`os.Stat`），不看品牌/机型；三张表都不存在时 `status` 返回 `applicable:false`、`clear` 零操作（不起协程、不解析包名、不写日志）。
- 清理：运行时按包名解析 UID（`/data/user_de/0/<pkg>` → `/data/data/<pkg>`），对存在的表逐个 `cilium/ebpf` `LoadPinnedMap` + `Delete(uint32(uid))`，`ErrKeyNotExist` 静默忽略；只有真实删除/失败才写 `mihomoctl.log`。四个包：`com.google.android.gms`、`com.android.vending`、`com.google.android.gsf`、`com.google.android.configupdater`。
- 触发：`mihomoctl start`/`restart` 成功后 best-effort 调一次；`service.sh` 巡检循环在命中限制表时调用 `oplus-gms clear`，首次检测到表后的 5 分钟内每 5 秒一次，之后恢复 15 秒。非 Oplus 机型仅 3 次 `[ -e ]` shell 判断，不 spawn CLI。
- 开关：`config/oplus-gms.conf`（`off` 关闭，缺失默认 on；仅该功能默认开启，与默认关闭的 `autostart.conf` 不同）；`status` 仍照常汇报检测结果，`clear` 在关闭时返回 `skipped`。
- 排查：`mihomoctl oplus-gms status`（`pins` / 各表 `count` 与 `keys` / 包 UID）；`probe` 输出含 `oplus_gms`；`status` 仅在存在限制表的设备上附带 `oplus_gms.pins_present`。
- 代码：`internal/oplusgms/{oplusgms.go,linux.go,stub.go,oplusgms_test.go}`（Linux 真实实现 + 其它平台 stub，Windows 主机可跑逻辑单测）、`internal/cmd/oplusc.go`；`go.mod` 依赖 `github.com/cilium/ebpf`（go 1.26+、`x/sys`、`x/sync`）。
- 一加 PKG110（ColorOS 17 / Android 17 / 内核 6.1.157）实测：两张表各 3 个 key（10094 vending / 10097 configupdater / 10113 gms）；`clear` 删除 6 个 key 后 `bpftool map dump` 为空；手动写回 key 后再次 `clear` 删除 1 个；`off` 时跳过；删除 12s 后系统未立即重写（空闲期）。

### 4.7 离线规则自动更新（v1.0.21）

- 文件：`config/rules-auto-update.conf`（`on/off`，缺失默认 on；`init` 首次复制模板且保留已有选择）、`data/rules-auto-update.json`（0600 原子写：`last_updated/last_attempt/next_attempt/fail_count/last_error` + 每规则状态）、`data/rules-auto-update.next`（epoch 文本，仅供 `service.sh` 低成本判断）。
- 基线：首次安装/升级无 state 时 `init` 写入 `next_attempt = now + 24h`；`--if-due` 发现无 state 亦补基线并返回 `skipped:"baseline"`。
- watch 生命周期：`mihomoctl start`/`restart` 成功后（释放锁后）以 `Setsid` 拉起 `service.sh --rules-watch`；watch 用 `mkdir $RT/rules-watch.lock` 单实例，循环检查 `$RT/mihomo.pid` 存活（核心停止即退出清理锁），读 `next` epoch 文件，到期才调 `rules update --if-due`。`stop` 后循环自然退出，下次 `start` 重新拉起；不改动现有“崩溃重启 vs 手动停止”的主循环判断。v1.0.22 起每个 tick 同时无条件静默执行 `"$CTL" shared sync >/dev/null 2>&1 || true`，使默认关闭自启（或主循环已退出）时热点/USB 网卡晚出现也能在 ≤15 秒内自动同步并热重载。
- `--if-due` 流程：enabled/due/core running+reachable 预检 → `TryAcquireLock` 自动锁（忙→`skipped:"busy"`）→ 无全局锁下载校验（直连 15s，传输失败转本机 mixed-port 代理 45s；HTTP 状态/校验错误不重试）→ 非阻塞拿全局锁（忙→`skipped:"busy"`）→ 锁内复查 enabled/due/核心运行+无 stopped 标记/reachable → 逐条比对 SHA-256 应用。
- 应用：相同 SHA → `unchanged:true`，不写文件/不建 `.bak`/不重载/不重启；不同则 `.bak` + 原子写并 `PUT /providers/rules/<name>` 热更新 provider（`cn_domain` 与 `cn_ip` 同路径，不再 stop+start 核心）。
- `cn_ip` 异步语义（v2.0.0，新核 v1.19.35-baka.1）：`PUT` 返回 204 时 `ruleSetProvider.Update()` 已更新内存 strategy 并 `RuleUpdateCallback().Emit(rp)`；`Emit` 对每个回调 `go element.Value(item)`，eBPF inbound 的 `updateBypassRuleSet → refreshBypassCIDRsLocked` 在 goroutine 中执行（失败由新核重试调度器负责）。因此成功结果记 `hot_reloaded:true, provider_updated:true`，被 `bypass-rule-set` 引用的 `cn_ip` 另记 `bpf_sync:"async"`，不写 `synced`；`restarted` 不再置真。`bypassRuleSets` 解析保留（runtime + inbound.yaml 并集），只用于标注 `bpf_sync`，不再触发重启。
- 竞态保护：下载/apply 期间用户点停止 → 预检或热重载失败时回滚旧文件并返回 `skipped:"core_stopped"`，不改 state、不计失败/退避；下次 `start` 后 watch 首轮立即重试。
- 退避：失败 `fail_count++`，`next_attempt = now + {1,2,4,6,6...}h`；成功/unchanged 重置 `fail_count=0`、`last_updated=now`、`next_attempt = now + 24h`；实际运行结果写 `mihomoctl.log`（`[rules-auto-update] ok=... updated=... unchanged=... failed=... next=...`）。CLI：`rules update --if-due`（仅允许 `all`/省略，不可与 `--url/--sha256`/具名规则同用）、`rules auto-update [on|off]`、`rules list` 返回 `auto_update`。
### 4.8 订阅自动更新（v2.0.0，只随核心运行的 watch 调度）

- 调度依据：`subscriptions/meta.json` 每个订阅的 `auto_update` + `update_interval_hours`（1..720，默认 24h）；没有全局 conf 开关，`auto_update=false` 的订阅不参与。到期 = `last_updated + interval`；`last_updated` 缺失/不可解析视为立即到期（内部值 1，0 专用于「没有 auto 订阅」）。
- 文件：`data/sub-auto-update.json`（0600 原子写；`schema:1`；每订阅 `fail_count / last_attempt / last_success / next_attempt / last_error_category / last_error`；`last_error` 经 `redact.String` 脱敏并截断）、`data/sub-auto-update.next`（epoch 文本，供 `service.sh` 低成本判断；取全部 auto 订阅中最早的到期/退避时刻）、`cache/sub-auto-update.lock`（自动路径单实例锁）。`next=0` 表示没有 auto 订阅；`next` 缺失时 watch 调一次 `sub update --if-due` 以自愈并写回。
- watch：`module/service.sh --rules-watch` 在规则集分支之后新增订阅分支（本分支没有 rule-packs 分支）：读 `data/sub-auto-update.next`，缺失或 `now >= next` 才静默执行 `"$CTL" sub update --if-due`；其余 tick 只 sleep 15。核心停止（`$RT/mihomo.pid` 不再存活）watch 即退出，因此用户停服期间不联网；下次 `start` 拉起 watch 后若 `now >= next` 会在一个周期内补更。
- `sub update --if-due`（`subx.UpdateDue`）：只处理到期订阅；先 `proc.IsRunning` + 无 `stopped` 标记，否则 `skipped:"core_stopped"`；拿 `cache/sub-auto-update.lock`（忙→`busy`），重新读 meta/state 复查 due；逐个走**与手动完全相同的 `UpdateOne`**：网络/解析阶段不持 CLI 全局锁，commit 阶段在 `withLock`（`cache/mihomoctl.lock`）内写 provider/meta；因此手动 `sub update` 与自动 `--if-due` 共用同一把写锁，不会同时写同一份 YAML/meta。任一订阅停止核心后跳过剩余项（`skipped:"core_stopped"`）。
- 成功/失败：任意成功（含手动）在 commit 成功、hot reload 成功后 `clearSubAutoBackoffLocked`：清 `fail_count/next_attempt/last_error`、写 `last_success` 并重算 `next`；手动修好了卡在退避里的订阅不会再等 6h。自动失败 `recordSubAutoFailureLocked`：`fail_count++`、`next_attempt = now + {1,2,4,6,6...}h`、写 `last_error_category`（timeout/dns/tls/connect/http_status/invalid_content/other）与 redacted `last_error` 并重算 `next`。`sub add/edit/remove` 成功及改名迁移/删除都会刷新 state/next；refresh 失败只写 best-effort 日志，下个 watch tick 以 missing next 自愈。
- 日志：自动路径新增 `[sub-auto-update] name="…" ok=true mode=direct duration_ms=…` 或 `ok=false mode=proxy duration_ms=… error_category=timeout`（只含订阅名、模式、耗时、错误类别）；既有 `[subscription]` 行保持 `redact.String` 脱敏，不带完整 URL/token。注意 `mode` 记 `usedMode`：`auto` 更新可先 direct 失败后走 proxy 兜底，此时 mode 记 `proxy`。
- 测试：`internal/subx/auto_test.go`（到期/UTC/无 last_updated、not_due 不联网写 next、成功更新 meta+清 state、失败 1h 退避→到期成功清零、手动成功清退避并重算 next、core stopped 不联网、错误类别）；`go vet ./...`、`go test -count=1 ./...` 均通过；真机隔离验证见 handover §35。

---

## 5. CLI 全量命令

```sh
CTL=/data/adb/modules/mihomo-ebpf/bin/mihomoctl

$CTL status
$CTL start|stop|restart [--timeout N]
$CTL mode [rule|global|direct]
$CTL autostart [on|off]
$CTL probe
$CTL diagnose
$CTL merge
$CTL reload
$CTL core status|update [url|path] [--sha256 HEX]|rollback

# 节点
$CTL nodes list [--group PROXY]
$CTL nodes preselect PROXY "节点名"|SMART

# 订阅（全局单选、无停用）
$CTL sub add [name] --url URL [--interval N] [--header "K: V"]
$CTL sub list
$CTL sub current [--node <节点>]
$CTL sub use|enable "订阅名"
$CTL sub update <name>|all
$CTL sub update --if-due              # auto_update 到期且核心运行时自动更新（watch 调用；不可与目标/--mode 同用）
$CTL sub remove "订阅名"

# 规则
$CTL rules list                        # files/sources + auto_update 状态
$CTL rules update cn_ip|cn_domain|all [--url URL] [--sha256 HEX]
$CTL rules update --if-due              # 到期且核心运行时自动更新（watch 调用）
$CTL rules auto-update [on|off]         # 每 24 小时自动更新开关/查询

# 测速 / Smart
$CTL delay proxy "节点名" [--url URL] [--timeout MS]
$CTL delay group SMART
$CTL smart weights SMART
$CTL smart flush

# 分应用
$CTL apps list
$CTL apps set <user>:<package> proxy|bypass
$CTL apps remove <user>:<package>
$CTL apps sync

# 代理范围 / 热点
$CTL shared mode [local|shared|both]
$CTL shared status
$CTL shared sync

# ColorOS / Oplus GMS 联网限制
$CTL oplus-gms status
$CTL oplus-gms clear
```

所有命令向 stdout 输出 JSON（`{"ok":true,...}` / `{"ok":false,"error":{...}}`），日志与诊断走 stderr。  
环境变量 `MIHOMO_DEV_ROOT` / `MIHOMO_MODULE_DIR` / `MIHOMO_DATA_DIR` / `MIHOMO_RUNTIME_DIR` / `MIHOMO_CORE_BIN` 可覆盖路径用于主机侧测试。

---

## 6. 安全红线落实对照

| 红线 | 实现 |
|---|---|
| 绝对路径 | `proc.go` 始终以 `-d <DataDir> -f <DataDir>/runtime/config.yaml` 启动 |
| 停服静默 | 停服时配置/订阅/规则/预选不拉起核心；v2.1.0 起已无运行时核心更新/回滚入口 |
| 脱敏 | `internal/redact` 处理 URL、Bearer、secret/password/token 等；诊断包省略损坏原文 |
| 分应用多用户 | `app-policy.conf` 按 `<user-id>:<package> <mode>`，支持 user 10 等 |
| 诚实状态 | `probe` 未探测到为 `unknown`；`shared` 无下游 `pending` |
| 离线启动 | 内置 `cn_ip.mrs` / `cn_domain.mrs`，默认关闭 `prefer-asn`/`uselightgbm`/`collectdata` |

---

## 7. 构建与测试

```bash
bash build-controller.sh   # 新 clone 必须先跑这一步：dist/ 已不入库，内置控制器 APK 需本地生成
bash build.sh
```

- `dist/` 不再纳入版本库（发布产物在 GitHub Releases，本地构建生成即可）；**新 clone 后必须先跑 `build-controller.sh`** 生成 `dist/MioBPF-Controller-v<version>.apk`，否则 `build.sh` 会因找不到待校验的内置 APK 而报错。历史 `.git` 体积不因 `.gitignore` 变化而缩小，但后续产物不再入库。
- 构建环境：Go 1.22+（纯 Go、`CGO_ENABLED=0`）。构建脚本不内置任何机器专属路径，按「显式环境变量 → PATH → 明确报错退出」解析工具；缺失时打印工具名与应设的环境变量并 `exit 1`。环境变量清单：
  - `GO_BIN`（go 二进制；否则 PATH 中的 `go`）、`GOROOT`（可选）、`GOMODCACHE` / `GOCACHE`（可选，设置后自动启用 `GOFLAGS=-mod=mod` / `GOPROXY=off`）
  - `JAVA_HOME`（否则 PATH 中的 `java` 推导）、`GRADLE_BIN`（否则 PATH 中的 `gradle`）、`GRADLE_USER_HOME`（可选）
  - `ANDROID_SDK_ROOT`（或 `ANDROID_HOME`；AAPT2 从其 `build-tools/*/` 查找，或直接设 `AAPT2`）
  - `GOPROXY` / `GOFLAGS` 由脚本内部固定，无需设置；`APP_VERSION` / `CONTROLLER_APK` 为可选覆盖
- 版本号：`module/module.prop` 是唯一版本源（`version=vX.Y.Z`、`versionCode` 为逐次递增整数，手工维护，每次升版改这两行；当前 v1.1.2 / `20261242`；v1.1.0 为内部基线，v1.1.1 是首个对外正式签名版本）；控制器 `build.gradle.kts` 动态读取同一文件，控制器 versionName = 去掉 `v` 的 version、versionCode = module versionCode；`build.sh` 不再按日期改写 versionCode，也不支持 `VERSION_CODE` 覆盖。
- 内置控制器：`build-controller.sh` 从 `module/module.prop` 取版本输出 `dist/MioBPF-Controller-v<versionName>.apk`（仅本地中间产物，不随 GitHub Release 单独发布）；`build.sh` 先运行 `aapt2 dump badging` 校验该 APK 实际 versionName/versionCode 与 `module/module.prop` 一致（不一致直接报错，需重跑 `build-controller.sh`），再打包到模块内 `controller/MioBPF-Controller.apk` 并写 `controller/version.txt`，由 `customize.sh` 安装。可用 `CONTROLLER_APK` 指定待校验的 APK 路径。
- **正式 Release 签名（v1.1.0 起）**：`controller/app/build.gradle.kts` 的 `release` buildType 使用独立 `release` signingConfig，按字段读取 `MIOBPF_RELEASE_STORE_FILE` / `MIOBPF_RELEASE_STORE_PASSWORD` / `MIOBPF_RELEASE_KEY_ALIAS` / `MIOBPF_RELEASE_KEY_PASSWORD` 环境变量，或未跟踪的 `controller/keystore.properties`（`storeFile` / `storePassword` / `keyAlias` / `keyPassword`，环境变量优先，`storeFile` 相对 `controller/`）。任一字段缺失时打包任务前 fail-fast，keystore 文件缺失时 `validateSigningRelease` 失败，**绝不回退 debug 签名**；`:app:testDebugUnitTest` 与 `:app:lintRelease` 不需要密钥。`.gitignore` 已忽略 `.release-signing/`、`keystore.properties`、`*.jks`、`*.keystore`、`*.p12`、`*.pfx`。证书指纹、备份/恢复方案与发布注意事项见 [release-signing.md](release-signing.md)；密钥/密码/备份包绝不能提交或贴进日志/Issue/聊天。
- **Release lint gate（v1.1.0 起）**：`lint { abortOnError = true; checkReleaseBuilds = true }`。`lintRelease` 的 v1.1.0 基线为 **0 errors / 52 warnings / 1 hint**（warnings 仍是存量问题，不阻塞也不代表已修；本次未加 baseline，未调低检查强度）。新出现 error 会挡住 `lintRelease` 与 Release 构建；`abortOnError=false` / `checkReleaseBuilds=false` 不得再恢复。
- **v1.1.1 双栈修复**：daemon `execAllowed` 精确放行 `dns ipv6`、`dns ipv6 on`、`dns ipv6 off`（大小写敏感），App 的 `setDnsIpv6` 继续经 `DaemonClient.exec` 免 Root；写路径沿用 `cmdDNS` 的 `withLock` 与热重载。默认 `module/defaults/dns.yaml` 不带 AAAA 过滤；`migrateAppPolicyDNS` 只把 legacy `ipv6: false` 规范为 `true`（不添加过滤），已有的 `ipv6: true + filter` OFF 配置保留。
- **v1.1.2 空态/重复提示修复**：新增错误码 `nodes_index_missing`（`nodesx.Load` 缺索引时使用）；`cmd/nodes.go` 的普通 `nodes list` 在无订阅时返回空成功结构（`empty_reason: no_subscriptions`），有订阅仍返回新错误码；`corrupt_data` 不变。App `loadNodes` 用递增 `nodesRequestSeq` 只让最新请求更新状态/提示，并把 `nodes_index_missing` 映射为中文；`notify` 增加 1.5 秒同文案去重。主 Pager 数据加载改为 `LaunchedEffect(pagerState.settledPage, ready)`，`onTabChanged(currentPage)` 独立保留；移除节点/订阅页的 `LaunchedEffect(Unit)` 重复加载。新增 3 个 Go 单测覆盖空态、有订阅缺索引、损坏索引。
- GitHub Release 附件约定：只上传 `dist/MioBPF-v<version>.zip`，不再单独上传控制器 APK。
- Go 单测：`cd mihomoctl && go vet ./... && go test -count=1 ./...`（Phase 3 起恢复标准流程，不再使用 `-vet=off`）
- 控制器单测：Gradle `:app:testDebugUnitTest`
- 集成测试：

```bash
MIHOMO_TEST_CORE=/path/to/mihomo-windows-amd64-ebpf.exe \
MIHOMOCTL=build/host/mihomoctl.exe \
PYTHONUTF8=1 bash tests/integration.sh
```

历史结果：2026-12-18 Play 修复后 **75 PASS / 0 FAIL**。  
v1.0.12 起 `tests/integration.sh` 已按订阅/节点解耦语义改写，v1.0.13 起 `sub get` 的私有编辑 headers 回填断言也已更新；本机没有 bash/WSL，仅完成 `sh -n` 静态检查，整脚本仍需在有 bash 的主机补跑。

---

## 8. 历史真机验收摘要

> 完整记录见 `docs/real-device-test-2026-12-18.md`、`docs/v104-acceptance/`～`docs/v108-latency/`、`docs/v1010-shared/`、`docs/v1011-tile/`。下列早期结论中的“未覆盖”项，多数已由后续版本补齐，以 handover 为准。

### 8.1 v1.0.1（2026-12-18）

- 安装/升级/启动、eBPF cgroup attach、fake-ip、TCP/UDP 代理、CN 旁路、订阅/规则/分应用、核心 update/rollback、诊断脱敏、卸载清理均通过。
- 修复 `dns-guard.sh` `read_conf()` 末行 false 导致误报无配置。
- 设备：vivo V2217A / Android 16 / KernelSU / arm64。

### 8.2 v1.0.2 + 控制器

- 订阅自动取名（`Profile-Title` / `Content-Disposition`）、`sub current` 用量/到期。
- 控制器四页 + 磁贴 + 出站模式下拉真机可用。

### 8.3 控制器修复（节点双选、测速、BuildFast）

- 单一选中 key；延迟区可点单测速；`BuildFast` 使 preselect `1252ms → 130–193ms`。

### 8.4 v1.0.4 Play 修复

- 保留 `cgroup + hijack + bypass-rule-set: [cn_ip]`；Play 显式规则 + 海外 DNS；`rules update` 走 provider 热更新（`cn_ip` 的 BPF 同步为异步）；`init` 幂等迁移。
- 真机：Play 完整下载安装、VoLTE 通话与短信通过。

### 8.5 v1.0.9–v1.0.11

- 模块内置控制器；代理范围三选项与 hybrid 共存；磁贴防闪烁；热点客户端手动验证可用。详见 `docs/handover.md` 第 12 节。

### 8.6 需真机确认的通用项（主机无法替代）

- 任意数据面改动后的 eBPF attach / 流量路径
- 不同版本 arm64 核心 update/rollback
- `bpftool` 级残留检查（设备可能无 bpftool）
- 可选 `dns-guard.sh` 在目标 ROM 的兼容性

### 8.7 v1.0.13（2026-12-18）

- **直连更新的真实绕过**：固定 eBPF 分叉只支持「self socket cookie / UID include-exclude / bypass port」，没有 SO_MARK。`mihomoctl` 是 UID 0，旧 runtime 的 `local_uid_exclude=[1001]` 会把 `tr.Proxy=nil` 的请求仍按 `Match → PROXY` 接管。修复为 `apppolicy.Apply` 始终把 UID 0 加入 `exclude-uid`（保留已有 UID），`cmd init` 对已有 runtime 无条件重建一次让升级即生效；移除无效的 `MIHOMO_DIRECT_SO_MARK`/`DirectMark`。真机日志确认启动为 `local_uid_exclude=[0,1001]`；PROXY 选中 Smart 组时 `--mode direct`/`auto` 成功，成功时段核心日志中无该订阅源的 `PROXY[...]` 记录。
- **proxy 语义不变**：`proxy` 仍只经本机 mixed-port 并跟随当前 PROXY 节点；节点访问订阅源失败时返回明确提示（切换节点/DIRECT 或改用 auto/direct），不静默回退直连。真机实测同一订阅通过某订阅 Smart 组失败（EOF/TLS 超时）、切另一个订阅 Smart 组成功；这是节点可达性而非 mixed-port 路径失效。
- **Smart 默认假信息规则**：原规则漏掉了 `tg群`、`-----VIP CN-国内免流区-----` / `-----VIP国外免流区-----` 等占位标题；`DefaultExcludeFilter` 追加 `群|tg群|t.me/|电报|国内免流区|国外免流区|VIP群|[-—━─═]{3,}`。真机重启后实际 Smart 成员：订阅 A raw 40→33（排除 7）、订阅 B 25→22（排除 3）、订阅 C 50→46（排除 4），全部无假信息/占位节点。
- **UI**：节点页 `displaySub` 不再由 `activeSub ?: first` 推导，新增 `rememberSaveable viewedSub` 独立保存浏览 Tab；选 DIRECT 不再跳回第一个订阅，activeSub 变 null 不清空 viewedSub。切换订阅 Tab 仍会 `selectProxy(Smart · sub)`。Tab 下 Smart 提示文字和 `nodes_smart_tip`/`nodes_preselect` 字符串已移除。
- **订阅编辑页**：旧的 `SubscriptionEditorDialog` 弹窗删除；`Route.SubscriptionEdit(name)` 推全屏 `SubscriptionEditorScreen`。顶栏左侧返回、右侧唯一 ✓（无底部按钮），分段「基本信息 / 筛选与连接 / 高级请求设置」、更新间隔/更新方式下拉，自定义 headers 多行。`AppViewModel.saveAndUpdateSubscription` 唯一流程：新增 `sub add`（首拉内建）+ 编辑 `sub edit` 成功后总是 `sub update`；保存成功更新失败时留在页面并同步改名后的名称。`sub get` 增私有 `headers`（编辑回填）而 `sub list`/add/edit 仍脱敏；`SubInfo.headers` 解析。

### 8.8 v1.0.14（2026-12-18）

- `SubscriptionEditorScreen.kt`：自定义请求头 `minLines` 3→1、`maxLines` 8→6，标签缩短为「自定义请求头（每行 Name: Value）」；`LazyColumn` 纵向 spacing 10→6dp、三个区块标题上边距 6/8→2dp、底部 contentPadding 24→8dp。真机 1080×2400 首屏能看到请求头框完整底边与底部留白，无需滚动；临时输入 4 行时框按内容增高，返回不保存，已存 headers 仍为空。
- `SubscriptionsScreen.kt`：删除单独的「更新全部」文字行，在顶栏 `+` 左侧加 `Icons.Rounded.Refresh` `IconButton`（contentDescription 更新全部，非空且 !busy 可点、空列表不显示）；逻辑仍 `viewModel.updateSubscription("all")`。真机点击后三条订阅更新成功（订阅 A 11:00:22Z、订阅 B 11:00:24Z、订阅 C 11:00:27Z，mode=direct）。
- 版本：模块 v1.0.14 / versionCode 20261226；控制器 v1.0.9 / versionCode 10。设备手工同步模块内 APK/version.txt/module.prop 并 `adb install -r`；未闪整包、未重启核心。
- **README 基线**：用户新版“产品功能介绍”对应本地 HEAD `fab4b43` 与远端 `main` 的 README（blob `90f94f0`，SHA-256 `da16c376...67828`）；版本号当时还写 v1.0.11，所以曾被误判为旧稿。v1.0.14 的 README 已在该结构上增量合并，并更新到 v1.0.14/v1.0.9 的说明与哈希；不再使用旧版本地草稿覆盖。

### 8.9 v1.0.15（2026-12-18）

- **direct 订阅真实 DNS**：v1.0.14 的 UID 0 `exclude-uid` 在目标已是真实地址时生效；但核心 DNS 劫持先返回 FakeIP，TCP 到 FakeIP 又被强制送进核心。新增 `apix.QueryDNS` 调用本机受鉴权 `GET /dns/query`，只走原始解析器、不经 FakeIP 中间件；核心运行时并发查 A/AAAA、跟随 CNAME（最多 8 跳、检测循环），用真实 IP 建 TCP，TLS SNI/Host 保持原域名。`httpc.Options.DirectResolver` + `httpc.newDirectDialer` 只接 direct/auto 的 direct 分支；多真实地址按顺序回退，IP 字面量不查 DNS，proxy 仍走本机 mixed-port 且不调用新解析器。
- **核心状态与失败语义**：`subx.coreDirectResolver` 核心未运行用系统 DNS；核心仍存活但 API 失败直接返回错误，不静默退回系统 DNS；若查询期间核心确实停止，重新确认后才允许系统 DNS。生产代码不新增第三方依赖。（该处直接调 `net.DefaultResolver`，v1.0.16 证实 Android 纯 Go 回退不可用并修正，见 8.10。）
- **卸载清理**：`module/uninstall.sh` 在 `dns-guard disable`、`mihomoctl stop`、`mihomoctl cleanup`、清理运行态之后，默认删除 `/data/adb/mihomo-ebpf/` 全部持久数据；覆盖升级不执行 uninstall，继续保留。增加路径安全校验、删除结果复查、`MIHOMO_UNINSTALL_KEEP_DATA=1` 仅调试用。`tests/uninstall_test.sh` 覆盖默认清理、显式保留、异常路径拒绝、目录已不存在四种场景。
- **README**：新增「使用要求（刷入前必读）」，写明 arm64-v8a、Root 管理器与授权、内核 cgroup v2/eBPF 及共享数据面能力、私人 DNS、冲突软件与已验证范围；补充覆盖升级保留/真正卸载清除的说明，更新 direct 更新机制和 v1.0.15 构建参数。
- **验证**：`go test -count=1 ./...`、`go vet ./...` 通过；真机新二进制 direct 更新两个域名订阅成功且核心日志无目标入站记录，proxy 仍走 mixed-port；IP 字面量订阅仍为上游 HTTP 530（与解析无关）。隔离卸载回归 4/4 通过。
- **产物**：`dist/MioBPF-v1.0.15.zip` 28,730,148 B / SHA-256 `3f904ba468abc3212074accd1cad64303e861e3b6357ec9ca4e127492c5bf3aa`；`build/mihomoctl-arm64` 7,471,264 B / SHA-256 `77c52f7f638fa76edb6a565fead8b88f920c6ca7edb12c63f73e2488f64c6ab1`；控制器 v1.0.9 / code 10 未变（APK SHA-256 `a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`）。

### 8.10 v1.0.16（2026-12-18）

- **现象**：v1.0.15 真正卸载并重装后，核心关闭时新增域名订阅报 `system DNS lookup ... on [::1]:53 ... connection refused`；IP 字面量订阅不受影响，另一条旧 IP 订阅源当时返回上游 HTTP 530 / `error code: 1033`。
- **根因**：mihomoctl 为 `CGO_ENABLED=0` 纯 Go 程序；Android 没有 `/etc/resolv.conf`，`net.DefaultResolver` 使用内置 `127.0.0.1:53`、`[::1]:53`。核心运行时 53 端口被 eBPF 劫持到核心，掩盖了该问题；核心停止后没有该监听，系统 DNS 回退必然失败。v1.0.15 的主机单测未覆盖真实 Android 回退。
- **修复**：新增 `subx/systemdns.go`。核心停止的系统解析先执行 `/system/bin/dumpsys connectivity`，仅提取并去重 `DnsAddresses` 中的合法 IPv4/IPv6；对每个实际下发的 DNS 服务器创建 `net.Resolver{PreferGo:true}`，用自定义 `Dial` 把 Go 内置的 loopback 目标替换为该服务器 `:53`，UDP/TCP 与重试由标准库处理；单服务器 5 秒上限、逐个回退，空结果也继续下一台，均失败才回到 `net.DefaultResolver` 并在错误中保留两路原因。非 Android 环境直接走原默认解析器；没有新增依赖。
- **测试**：`systemdns_test.go` 覆盖真实 `dumpsys` 文本格式（含空格、方括号、前导斜杠、IPv4/IPv6、重复、非法与通配地址）和服务器回退/去重/全失败报错。`go test -count=1 ./...`、`go vet ./...` 通过。真机核心关闭（`/dev/mihomo-ebpf/mihomo.pid` 不存在）用新 linux/arm64 二进制在隔离全新数据目录实际 `sub add --update-mode auto` 两条域名订阅均 `ok:true`、`last_update_mode=direct`、`last_status=ok`，分别 25 / 50 节点；未改生产订阅数据。核心开启时仍走 `/dns/query` 路径，proxy 仍走 mixed-port。
- **产物**：模块 v1.0.16 / versionCode `20261228`；`dist/MioBPF-v1.0.16.zip` 28,732,987 B / SHA-256 `78481ec3f4230f49ce073f56ce7e15e072b285ed29577f967604bcbde674c436`；`build/mihomoctl-arm64` 7,471,264 B / SHA-256 `dd6d7dc01e3e0c5b9c03b67b692d58a63893187451978096206b1298914f9d2e`；控制器 v1.0.9 / code 10 未变，核心及规则未变。

---

## 9. 相关文档

| 文档 | 内容 |
|---|---|
| [README.md](../README.md) | 产品功能介绍 |
| [controller.md](controller.md) | 控制器 App 使用说明 |
| [handover.md](handover.md) | 项目交接（状态、待办、速查） |
| [real-device-test-2026-12-18.md](real-device-test-2026-12-18.md) | 真机覆盖矩阵 |
| [v1010-shared/](v1010-shared/README.md) | 代理范围 / hybrid 共存 |
| [v1011-tile/](v1011-tile/README.md) | 磁贴防闪烁 |
