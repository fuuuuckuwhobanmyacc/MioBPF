# MioBPF

[English](README.en.md) | 中文

**Android Root 设备上的 mihomo eBPF 透明代理模块**，配套 NetProxy 风格控制器 App。

[![Release](https://img.shields.io/github/v/release/fuuuuckuwhobanmyacc/MioBPF)](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest)
[![License: GPL-3.0-only](https://img.shields.io/badge/License-GPL--3.0--only-blue)](LICENSE)

无需开启 VPN / TUN，基于 eBPF 在内核层接管本机（及热点）流量；国内直连、海外走代理，支持订阅、智能选路、分应用策略与状态栏快捷开关。

- 模块显示名：`MioBPF`　·　Magisk 模块 id：`mihomo-ebpf`（兼容既有安装）
- 当前版本：**模块 v3.0.0**（内置控制器 v3.0.0，versionCode 20261282，与模块同版本号；正式发布签名，证书与 v2.1.1 一致）
- 许可证：**GPL-3.0-only**（GNU General Public License v3.0，仅限第 3 版；见 [LICENSE](LICENSE)）
- 适用：**Android 11+ / API 30+** · arm64-v8a · 已 Root（Magisk / KernelSU / APatch）· 内核提供 eBPF/cgroup v2 能力
- 核心：`liuran001/mihomo` smart + eBPF 固定构建

## 功能对比：MioBPF vs VPN/TUN 类代理模块

| 能力 | MioBPF（eBPF） | 传统 VPN/TUN 类模块 |
|---|---|---|
| **无 VPN** | 不需系统 VPN、无 TUN 设备、无 VPN 图标 | 占用系统 VPN，易与其他 VPN/应用冲突 |
| **eBPF 接管** | 内核层 cgroup/BPF hook 接管 TCP/UDP/DNS，国内 IP 自动旁路 | TUN 虚拟网卡全量接管，分流依赖路由规则 |
| **热点共享** | 代理范围三档（仅本机 / 仅热点 / 两者），后出现的热点网卡自动挂载 | 多数 ROM 限制热点客户端流量走 VPN，支持不稳 |
| **分应用排除** | 三层 UID 策略 + 动态 DIALER/SMS/IMS 边界，fail-closed；Google Play 已修复 | 分应用路由名单，通话/短信边界依赖系统默认 |
| **熔断救援** | breaker 滑动窗口失败率自动 trip → 回退全排除 + 冷却锁；`rescue --ttl` 一键临时全排除窗口 | 无对应机制，异常靠手动排查 |

## v3.0.0 更新说明

> **升级前必读**：v3.0.0 与 v2.1.1 使用同一正式发布签名。从 v2.1.1 可直接刷入 v3.0.0 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 3.0.0（versionCode 20261282）。**本版含破坏性行为变更**（见下与 docs/upgrade-v3.md）：固定保护 overlay 拆分、critical AID 集替代 0:9999 全排除、uid 0 不再强制排除。刷入后建议用 `mihomoctl status` / `diagnose` 核对分应用策略与电话边界；首次 init/merge 自动迁移 app-policy（schema 2，丢弃旧冗余排除行并留记录）。

- **保护重构（破坏性）**：固定保护 overlay 拆分——控制器（com.miobpf.manager）保留强制排除；电话/短信包改由动态发现层（DIALER/SMS 角色 + ImsService/CarrierService 查询）+ 静态四包兜底（永不 fail-open）；root 工具（Magisk/KernelSU/APatch）不再强制排除，其流量按正常 UID 策略经代理（修复 KSU 管理器更新下载走直连超时）。
- **critical AID 集替代 0:9999 blanket 排除（破坏性）**：uid 0 不再强制排除（root 流量按策略走代理）；固定关键集 {1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051} + DRM/OTA 包名动态匹配（AID<10000，不钉死厂商 AID）；其余 1:9999 按正常 UID 策略。
- **cgroup / socket-cookie 自绕过**：核心自身连接经独占 cgroup + socket-cookie 自绕过保持不被拦截（取代旧「排除 uid 0」）；真机无回环，核心上游连接不入站计数。
- **app-policy schema 2 迁移**：init/merge（含 daemon 重建/rescue/breaker 全路径）自动迁移；丢弃被自动安全层取代的旧排除行，证据写 cache/app-policy-migration.json + service.log，永不静默；schema>N 明确拒绝；写入失败 txn 回滚。
- **fail-closed 更严**：包管理器不可用且设有包名边界列表时，核心启动中止（绝不 fail-open）。
- **保护熔断 + TTL 救援**：breaker 滑动窗口失败率自动 trip → 回退全排除 overlay + 冷却锁 + 状态持久化；rescue on [--ttl 1m..60m] 一键全排除临时窗口（TTL 到期自动撤销，守护 watch 主动重建）；熔断与救援互不解除；breaker inject 为 root-only 诊断 CLI（不在 daemon 白名单）。
- **low-AID 诊断快照**：diagnose 生成 data/logs/low_aid_snapshot.json（平台 AID 存在性报告，非策略排除集；仅平台包、脱敏、只落本地、无上传）。
- **订阅拉取自绕过（修复，行为保持）**：mihomoctl 直连 fetch socket（含无 resolver 直连）登记进核心 self-bypass map，核心运行时不再误拦订阅/规则/诊断直连；拉取行为与 direct 语义不变。
- **保持不变**：核心仍 liuran001/mihomo v1.19.35-baka.1（ELF SHA-256 `a05434f3…2882868`）；DNS hijack+redir-host+sniffer、规则引擎、订阅自动更新调度、Smart 选路、UI 与设置界面不变。

完整变更、验证与下载校验见 [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md)；破坏性变更与恢复路径见 [docs/upgrade-v3.md](docs/upgrade-v3.md)。

## v2.1.1 更新说明（历史）

> **升级前必读**：v2.1.1 与 v2.1.0、v2.0.0 及 v1.1.1+ 使用同一正式发布签名。从 v2.1.0 可直接刷入 v2.1.1 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 2.1.1（versionCode 20261281）。无破坏性改动，设置与数据面行为不变。

- **错误码边界修复**：`ErrorInfo` 改用 `errors.As` 解包——被 `FetchError` 或 `%w` 链包装的错误不再在 CLI 与 daemon RPC 边界降级为 `internal_error`；M3 白名单的本地订阅拒绝正确返回 `path_not_allowed`（消息含允许目录提示）。新增 CLI 边界单测。
- **安全加固（全项目审查修复）**：PID 复用误杀修复（发信号前核验核心进程身份，不符按已退出处理、绝不 TERM/KILL）；重定向上限 10 跳、https→http 降级拒绝、跨 host 剥除除 `User-Agent` 外全部头；本地订阅源与本地规则集源白名单限定用户存储目录（范围外拒绝 `path_not_allowed`）。
- **模块与守护进程可靠性**：daemon 监督器快速失败熔断（连续 5 次 <10s 退出停止重启，下次会话自动恢复）；模块安装移除 `pm install -g`、init 失败经 `initPending` 标记外显；控制器 `RootShell` 输出封顶 8MiB、su 路径仅 `uid=0` 核验后信任。
- **保持不变**：核心仍 `liuran001/mihomo v1.19.35-baka.1`（ELF SHA-256 `a05434f3…2882868`）；UI、设置界面、CLI 命令面、订阅自动更新与 eBPF 数据面无改动。

完整变更、验证与下载校验见 [docs/release-notes-v2.1.1.md](docs/release-notes-v2.1.1.md)。

## v2.1.0 更新说明（历史）

> **升级前必读**：v2.1.0 与 v1.1.1 及之后的版本使用同一正式发布签名。从 v2.0.0 或 v1.2.1 可直接刷入 v2.1.0 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 2.1.0。v1.0.x 的 debug 签名 App 仍需先卸载旧 App 再刷入。
>
> **破坏性与回滚**：v2.1.0 永久移除运行时核心更新与回滚（App 无入口，CLI/daemon 也拒绝 `core update` / `core rollback`）；核心固定随模块整包发版，换核请直接发布新模块 zip。若需退回旧版，刷回旧 zip 后需手动卸载当前 App 再重装对应旧版 APK（新版 versionCode 更高，旧模块会跳过安装已有 App）。

- **设置页收口**：删除独立「核心信息」二级页与 `Route.Core`；「核心」分组内联只读「核心版本」行，右侧显示 `v1.19.35-baka.1 · 运行中` / `· 已停止`（无箭头、不可点击）。异常时仅在副标题显示提示：运行中 API 不可达为黄色，`matches_pin=false` 为红色（`CoreRowWarningsTest` 覆盖）。运行环境移入「通用」并更名「运行环境」，代理分组只留 4 个高频项；副标题整体精简，关于页删除重复核心版本行，控制器/模块版本统一带 `v`，MioBPF 副标题改为「mihomo eBPF 透明代理管理器」。
- **只读数据保留**：`core status` 仍返回 `pinned_commit` 与 `matches_pin`，`diagnose` 仍保留 `core` 与 `GET /ebpf` 段。
- **写路径彻底收口**：删除 App「从 URL 更新核心」「回滚到备份核心」按钮与对话框、`updateCore` / `rollbackCore`；CLI 只保留 `core status`；daemon 白名单只允许精确的 `core status`，`core update` / `core rollback` 返回 usage / `not_allowed`。
- **清理死代码**：移除 `corex.Update/Rollback`、`PinnedSourceURL`、下载/解压/ELF 替换、`mihomo.bak` 备份切换、`txn.CaptureDisk/DiskSnapshot`、`VerifyELFArm64`、`ParseCoreMeta` 与 `diagnose` 的 `data/core-meta.json` 条目。
- **旧文件处理**：设备上已有的 `bin/mihomo.bak`、`data/core-meta.json` 在 v2.1.0 代码中不再读取或写入，也**不会由代码主动删除**。`data/core-meta.json` 位于持久数据目录，覆盖升级保留；`bin/mihomo.bak` 位于模块目录，模块安装器替换模块目录时可能移除（KernelSU 实测会移除），如需留存请升级前自行备份。核心、订阅自动更新、`cn_ip` 异步热重载、Smart 双栈联动与 eBPF 数据面均未改动。

完整变更、验证与下载校验见 [docs/release-notes-v2.1.0.md](docs/release-notes-v2.1.0.md)。

## v2.0.0 更新说明（历史）

> **升级前必读**：v2.0.0 与 v1.1.1 及之后的版本使用同一正式发布签名，从 v1.2.1 可直接刷入 v2.0.0 ZIP（配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 2.0.0）。v1.0.x（含 v1.0.27）的 debug 签名 App 仍不能直接覆盖：请先卸载旧版 MioBPF App，再刷入 v2.0.0 模块并重启。
>
> **破坏性与回滚**：v2.0.0 不再支持运行时回滚到 v1.2.1 旧核心（旧核心未随包提供，升级后 `backup_present=false`）。若需退回 v1.2.1，刷回 `MioBPF-v1.2.1.zip` 后**需手动卸载 v2 App 并重装 v1.2.1 APK**；v2 App 的 versionCode（20261270）高于 v1.2.1（20261251），旧模块会跳过安装已有 App。

- **核心升级**：固定核心升至 `liuran001/mihomo v1.19.35-baka.1`（commit `4174f463…`，ELF SHA-256 `a05434f3…2882868`）。
- **订阅自动更新调度**：由 `service.sh --rules-watch` 在核心运行时按订阅的 `auto_update` / `update_interval_hours` 驱动 `sub update --if-due`；失败按 1h→2h→4h→6h 退避，手动成功清零退避并重算下次到期点。
- **`cn_ip` 异步热重载**：内容变化改走 provider 热更新（`provider_updated:true`、`bpf_sync:"async"`，不再重启核心）；`cn_domain` 等规则集同样热更新，未变化不写盘不重载。
- **Smart 组**：生成时显式写 `sticky:false`；`prefer-ipv6` 联动全局双栈（海外 AAAA）开关——开启=`true`，关闭=`false`，开关热重载后自动重建。
- **诊断包**：`mihomoctl diagnose` 的 bundle 新增 `ebpf` 段（best-effort `GET /ebpf`，带 `resources`/programs/maps 详情与降级状态）；Dashboard 与 `status` 继续使用轻量 `GET /ebpf/summary`。
- **保持精简**：本版基于 v1.2.1，不含规则包 / 自定义策略组编辑器，不含 Tailscale / TUN；保留 `exclude-uid` 中的 UID `0` 与 `GET /dns/query` 真实 DNS 查询。

完整变更、验证与下载校验见 [docs/release-notes-v2.0.0.md](docs/release-notes-v2.0.0.md)。

## v1.2.1 更新说明（历史）

> **升级前必读**：v1.2.1 与 v1.1.1 及之后的版本使用同一正式发布签名，覆盖刷入即可，无需卸载 App；配置、订阅、规则与 App 本地数据保留。v1.0.x（含 v1.0.27）的 debug 签名 App 仍无法直接覆盖安装：请**先卸载旧版 MioBPF App**（卸载会清除 App 本地数据；`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 v1.2.1 模块并重启；内置安装器会自动装好正式签名的 v1.2.1 控制器。

- **路由规则界面打磨**（v1.2.0 新增功能的 UI/UX 修复，CLI 与配置逻辑零改动）：
  - **匹配方式不再截断**：添加/编辑弹窗的「匹配方式」改为自动换行（FlowRow），5 个选项分两排完整可见。
  - **删除确认更醒目**：标题改为「删除规则」，文案带类型与匹配值（`确定删除「代理 · 域名及子域名」example.com？`），确认按钮改为红色警示色。
  - **删除入口收进编辑弹窗**：列表卡片只保留启用开关，点击卡片进入编辑后按钮行显示 `删除 | 取消 | 保存`（删除为红色紧凑按钮），避免单手误触。
  - **多行输入框**：添加态输入框高度提升到 3 行（最多 6 行），一眼可知可批量粘贴；弹窗内容可滚动，键盘弹起不遮挡。
  - **选中态与语义色**：弹窗内选项选中态对比增强；列表卡片「代理 / 直连 / 拦截」徽章底色加深，扫一眼可辨。
  - **提示层次**：示例文案与 `cn_ip` 旁路提醒分层显示（4.dp 间距 + 琥珀色 `• ` 前缀）；保存按钮禁用态文字对比度提升。
- **其余不变**：沿用 v1.2.0 的全部功能、CLI 逻辑与正式签名（证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`）。`mihomoctl` 仅因构建时注入版本号变为 `1.2.1`（`cli.version`），代码未改。

## v1.2.0 更新说明（历史）

> **升级前必读**：v1.2.0 与 v1.1.1 / v1.1.2 / v1.1.3 使用同一正式发布签名，覆盖刷入即可，无需卸载 App；配置、订阅、规则保留。v1.0.x（含 v1.0.27）的 debug 签名 App 仍无法直接覆盖安装：请**先卸载旧版 MioBPF App**（卸载会清除 App 本地数据；`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 v1.2.0 模块并重启；内置安装器会自动装好正式签名的 v1.2.0 控制器。

- **自定义路由规则**：设置 → 代理 → **路由规则**，可添加代理 / 直连 / 拦截规则，匹配方式支持域名及子域名、完整域名、域名关键词、IP / 网段（自动识别 v4/v6 并补 `/32`、`/128`）、目标端口（支持 `8000-8080` 范围）；支持多行批量添加、粘贴 URL 自动归一化、启用开关、编辑与删除（二次确认）。
- **独立存储**：规则保存在 `config/custom-rules.json`（schema 1，原子写入），与手写 `config/custom.yaml` 彻底隔离；升级 / `init` 保留，缺失等同空列表。
- **注入顺序**：自定义规则（按列表顺序，先匹配先命中）→ Google Play 例外 → `cn_domain` → 私网 → `cn_ip` → `MATCH,PROXY`；IP 规则自动带 `no-resolve`。
- **DNS 自动联动**：`DOMAIN-SUFFIX` / `DOMAIN` 的代理与直连规则自动写入 `dns.nameserver-policy`（代理走海外 `#PROXY` DoH、直连走国内 DoH）；域名关键词 / IP / 端口 / 拦截不写 DNS。关闭「全局双栈（海外 AAAA）」时，自定义代理域名的海外 DoH 自动追加 `&disable-qtype-28=true`，重新开启后自动移除；`3gppnetwork.org` 由系统自动管理，不可覆盖。
- **校验与事务**：严格 JSON（schema=1、拒绝未知字段、≤500 条、字段长度上限）、`mihomo -t` 预检、失败整体回滚；核心运行中热重载（不重启、不断连），核心停止时只落盘不拉起核心。
- **免 Root**：daemon 白名单精确放行 `rules custom list` 与 `rules custom apply --stdin`（与 `apps apply` 同构），App 全程经 UDS daemon 操作，无需 su。
- **诊断包**：收录 `config/custom-rules.json`（JSON 校验，损坏标 `corrupt`）。
- **已知边界**：`bypass-rule-set: [cn_ip]` 开启时，解析到国内 IP 的目标会在入站层被直接旁路——自定义「代理」不生效、自定义「拦截」也拦不住（仅「直连」结果一致）；添加代理规则时弹窗已提示。
- **其余不变**：沿用 v1.1.3 的全部功能与正式签名（证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`）。

## v1.1.3 更新说明（历史）

> **升级前必读**：v1.1.3 与 v1.1.1 / v1.1.2 使用同一正式发布签名，覆盖刷入即可，无需卸载 App；配置、订阅、规则保留。v1.0.x（含 v1.0.27）的 debug 签名 App 仍无法直接覆盖安装：请**先卸载旧版 MioBPF App**（卸载会清除 App 本地数据；`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 v1.1.3 模块并重启；内置安装器会自动装好正式签名的 v1.1.3 控制器。

- **修复核心关闭时订阅导入失败**：核心停止状态下添加/更新域名订阅不再报 `direct dial: resolve`。静态 Go 二进制在 Android 上没有 `/etc/resolv.conf`，旧逻辑回退到无人监听的 `127.0.0.1:53` / `[::1]:53`（核心运行时被 eBPF 的 53 劫持掩盖）。本版让 `direct` 解析在核心停止时自给自足：**默认网络 DNS 优先**（避免先踩蜂窝/IMS 慢 DNS）、**公共 DNS 兜底**（`223.5.5.5`/`119.29.29.29`，不再落回坏的 `net.DefaultResolver`）、**超时分层**（单台 1.5s、命中即取消其余慢查询，不让首台慢 DNS 吃光 4s 父预算）。真机（OnePlus PKG110，核心全程关闭）实测三类请求均不再卡 resolve。
- **诊断包新增 CLI 身份**：`diagnose` 输出新增 `cli` 段（version / sha256 / size，哈希取自运行中的二进制），排查旧二进制不再靠猜；`mihomoctl version` 由构建脚本注入真实模块版本（本版 `1.1.3`）。
- **其余不变**：控制器功能、规则、eBPF 数据面、全局双栈、免 Root daemon 等均未改动，沿用正式签名（证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`）。

> v1.1.2（已发布）修复了无订阅误报 Toast、索引缺失提示与重复 Toast/请求；v1.1.1 是首个对外正式签名版本。历史说明见对应 Release Notes。

---

## v1.1.2 更新说明（历史）

> **升级前必读**：v1.1.2 与 v1.1.1 使用同一正式发布签名。v1.0.x（含 v1.0.27）的 debug 签名 App 无法直接覆盖，需先卸载旧版 App 再刷入。

- **无订阅不再误报**：全新安装/未添加订阅时，`mihomoctl nodes list` 对缺失的 `cache/nodes-index.json` 返回正常空结构（`groups: []`、`nodes: {}`、`empty_reason: no_subscriptions`）；进入仪表盘、节点、订阅页均为 0 条错误 Toast，空态引导正常。
- **真正索引缺失才提示，且说人话**：缺索引改用独立错误码 `nodes_index_missing`（`corrupt_data` 不变）；仅“已有订阅但索引缺失”时 App 提示「节点索引尚未生成，请更新一次订阅」，不再展示原始 CLI 英文，更新一次订阅即可重建索引。
- **去掉重复 Toast / 重复请求**：主 Pager 只在停稳的页签（`settledPage`）加载，移除节点/订阅子页的重复 `LaunchedEffect(Unit)`；`loadNodes` 只接受最新请求的结果/提示；`notify` 增加 1.5 秒同文案去重。冷启动恢复订阅页时，在根权限/模块就绪后重试加载。

---

## 使用要求（刷入前必读）

| 要求 | 说明 |
|---|---|
| **设备架构** | 仅支持 **arm64-v8a（AArch64）Android**；不支持 armeabi-v7a、x86 或纯 32 位系统 |
| **最低系统** | **Android 11 / API 30** 及以上；旧 Android 8/9 回退已移除 |
| **Root 权限** | 必须已安装并能正常使用 **Magisk / KernelSU / APatch**（模块与核心自身需要 Root）。控制器 App 的日常操作与仪表盘显示通过常驻 UDS daemon 完成，**无需给 App 授 Root**；仅当 daemon 不可达/协议不匹配回退 RootShell 时才需要允许 App 取得 Root |
| **内核 eBPF 能力** | 内核必须启用 cgroup v2、BPF 系统调用和 cgroup BPF hook（通常需要 `CONFIG_BPF`、`CONFIG_BPF_SYSCALL`、`CONFIG_CGROUP_BPF`），并能加载 mihomo eBPF 所需的 hooks、maps 与 helpers；Root 进程需能加载 BPF 并调整 cgroup/网络配置（涉及 `CAP_BPF` 或 `CAP_SYS_ADMIN`、`CAP_NET_ADMIN` 等内核能力）。**只有 Root 不等于支持**：厂商裁剪内核、未启用 cgroup v2 或缺少相应 hook/helper 的设备可能无法启动核心，本模块不修改内核 |
| **热点 / USB 共享** | 基础本机代理使用 `local.data-plane: cgroup`；共享模式还依赖可用的下游网卡及所选共享数据面所需的 netns / TC / `bpf_sk_assign` 等能力，缺失时只能使用仅本机模式 |
| **私人 DNS** | 必须设为 **关闭**（不要选“自动”）；否则 DNS 可能绕过 eBPF 劫持。修改后建议开关一次 Wi-Fi |
| **冲突软件** | 不可同时运行 NetProxy、FlClash 模块、其他 eBPF 接管或 TUN/VPN 代理；也不要占用 `127.0.0.1:9090` 等模块端口。请先停用或卸载对方 |
| **已验证范围** | vivo V2217A（ARM64，Android 16，内核 `5.10.246-gki-g02b2e21da816`，KernelSU）；OnePlus PKG110（ColorOS 17 / Android 17，内核 `6.1.157-android14-11`）。其他 ROM / 内核即使同架构也需自行确认 eBPF 能力，未验证设备不保证可用 |

> 本模块面向高级用户：需要自行刷入 ZIP、授予 Root、确认内核能力并排查代理规则。首次使用请完整阅读「快速开始」和「兼容性与限制」。

---

## 功能特性

| 能力 | 说明 |
|---|---|
| **eBPF 透明代理** | 内核层接管 TCP/UDP 与 DNS，不依赖 VPN 图标与 TUN 设备；国内 IP 自动旁路。DNS 为 `hijack` + `redir-host` + `sniffer`（HTTP/TLS/QUIC，还原 SNI/Host） |
| **智能分流** | 内置 `cn_ip` / `cn_domain` 离线规则集；可选 Smart 自动选路或手动指定节点 |
| **代理范围三档** | 仅本机网络 / 仅热点与共享网络 / 本机网络与共享网络（热点、USB 共享可代理；热点/USB 网卡在核心启动后才出现也会自动同步挂载，不依赖切模式） |
| **订阅管理** | 所有已导入订阅默认挂载；名称留空自动识别机场名；用量/到期/状态/更新模式；新增/编辑共用全屏页；更新方式 自动 / 直连 / 代理；顶栏刷新图标一键更新全部；不保留更新历史；无订阅时不误报，有订阅但节点索引缺失时提示更新一次订阅 |
| **节点切换** | 节点页顶部按订阅切换；每订阅专属 `Smart · <sub_name>` + 节点列表；运行时一次本机 `PUT /proxies/PROXY`（真机实测约 7–16ms，核心 PID 不变） |
| **Smart 过滤** | 每个 Smart 组使用原生 `exclude-filter` 过滤流量/到期/官网/TG群/占位分隔标题等假信息节点，订阅级补充过滤支持 |
| **统一延迟** | 默认 `unified-delay: true`：测速按 RTT 口径，消除 TCP/TLS/WS 握手差异；不影响正常转发。旧配置由 `mihomoctl init` 幂等补写 |
| **全局双栈（海外 AAAA）** | 默认开启：国内与海外代理均可解析 AAAA；可在 设置 → 核心 或 `mihomoctl dns ipv6 [on|off]` 关闭为「国内双栈、海外仅 IPv4」。切换经 UDS daemon 免 Root 完成，核心运行时热重载（PID 不变）；同时联动各 Smart 组的 `prefer-ipv6`（开启=true / 关闭=false） |
| **日志与体积** | 日志页最新在上：核心日志按行倒序、服务日志按块倒序（多行 JSON 整块保序）；「核心日志｜服务日志」等分 Tab 固定顶部，刷新或切 Tab 后自动回顶；日志页顶栏纯不透明；`mihomo.log` 4MiB 硬上限、最多 3 份，`service.log` 同样轮转；自动清理旧诊断包；Release 已启用 R8/资源收缩，APK 从 12.75MB 降至 1.50MB |
| **分应用代理** | 按应用（含多用户/分身）选择走代理或直连；NetProxy 风格草稿交互、离开时保存，两套名单与三态保留；三层 UID 通话安全边界 |
| **出站模式** | 规则 / 全局 / 直连，下拉切换并即时生效 |
| **控制器 App** | NetProxy 同款 Miuix 界面：仪表盘、节点、订阅、设置四页 |
| **免 Root 控制通道** | 常驻 root UDS daemon（`@miobpf_ctl` + `SO_PEERCRED` 鉴权 + 帧协议/白名单）；App 通过 `DaemonClient` 完成状态、启停、测速、订阅、规则、全局双栈开关（`dns ipv6`）、日志、核心 API 与 CPU/内存指标；`autostart=off` 时 daemon 仍常驻；daemon 不可达自动回退 RootShell |
| **状态栏磁贴** | 下拉一键启停代理；状态缓存防闪烁，长按打开 App |
| **通话 / 应用兼容** | 三层安全边界：低 AID 区间、动态 DIALER/SMS/IMS/CarrierService 查询、固定保护 overlay，全部强制排除且 fail-closed；Google Play 下载已修复可完整安装 APK |
| **ColorOS / Oplus 兼容** | 自动探测 Oplus netd 的 pinned UID 限制表；命中时清除 GMS / Play 商店 / GSF / ConfigUpdater 的限制 key，开机前 5 分钟 5 秒节奏自愈；其他机型零开销跳过（`config/oplus-gms.conf` 写 `off` 可关闭） |
| **规则集自动更新** | 离线 `cn_ip` / `cn_domain` 每 24 小时自动检查一次（仅核心运行时；两者内容变化均走 provider 热更新，不重启核心；`cn_ip` 的 eBPF bypass map 异步刷新，结果 `bpf_sync:"async"`；未变化零重载）；「设置 → 规则集」可开关并查看最近/下次时间 |
| **开机自启** | 默认关闭（全新刷入后重启不会自动拉起核心）；但免 Root UDS daemon 仍常驻，可在 App 随时手动启动核心；也可在设置页开启自启 |
| **安全与脱敏** | 订阅/诊断输出自动脱敏；配置校验失败自动回滚 |

---

## 界面速览

| 页面 | 你能做什么 |
|---|---|
| **仪表盘** | 启停核心、实时速率与流量、CPU/内存、内网 IP、出站模式、当前节点 |
| **节点** | 顶部订阅切换栏；浏览该订阅的 `Smart · <sub_name>` 与节点；点选切换、单节点/整组测速 |
| **订阅** | 卡片式管理：标题 + 异常徽章、细进度条、用量/到期两行摘要；右侧圆形 `↻` 更新（原地转圈）与 `⋯` 操作面板（编辑 / 复制订阅链接 / 删除）；点卡片进编辑；不再有启用/停用开关或“使用中”徽章 |
| **设置** | **代理**：代理范围、应用代理、规则集、路由规则；**核心**：只读核心版本状态行、开机自启、全局双栈；**通用**：主题、运行环境、日志、导出诊断包；**关于**：版本与项目信息 |

状态栏磁贴：点击启停代理，图标随状态变为开启/关闭；长按打开 App。

真机截图（OnePlus Ace 5 · 控制器 v3.0.0；节点名、订阅名与内网 IP 已脱敏）：

| ![仪表盘](docs/assets/dashboard.png) | ![节点](docs/assets/nodes.png) | ![订阅](docs/assets/subscriptions.png) |
|---|---|---|
| **仪表盘**：服务状态 / eBPF 徽标 / CPU 内存 / 出站模式 | **节点**：订阅切换、Smart 组与节点延迟 | **订阅**：卡片管理、更新与操作面板 |

更多截图与细节见 [docs/controller.md](docs/controller.md)。

---

## 快速开始

### 前置条件（三项，刷入前必读）

1. **Root 与内核**：arm64-v8a、Android 11+；Magisk / KernelSU / APatch 可用，且内核提供 eBPF / cgroup v2 能力（**只有 Root 不等于支持**，详见「使用要求」）。
2. **私人 DNS 关闭**：系统设置 → 网络 → 私人 DNS → **关闭**（不要选“自动”）；改完建议开关一次 Wi-Fi。
3. **无冲突模块**：NetProxy、FlClash 模块、其他 eBPF 接管或 TUN/VPN 代理不可同时运行（含占用 `127.0.0.1:9090` 等模块端口），请先停用或卸载对方。

### 三步开始使用

1. **下载刷入**：[Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) 下载 `MioBPF-v3.0.0.zip`，用 Magisk / KernelSU / APatch 刷入并重启；控制器 App 已内置在模块包中，刷入时自动安装/升级，无需单独下载 APK。
2. **添加订阅**：启动 **MioBPF** →「订阅」→ `+`，粘贴订阅链接（名称可留空，自动使用机场名）→「保存并更新」；所有已导入订阅默认挂载，无需启用。
3. **开始使用**：「节点」页顶部选择订阅或具体节点；仪表盘或状态栏磁贴启停代理。日常使用无需给 App 授 Root（控制操作由模块的常驻 UDS daemon 代理）；仅当 daemon 不可达回退 RootShell 时，才需要在 Root 管理器中允许 App 取得 Root。

### 覆盖升级与卸载

- **从 v2.0.0 升级到 v2.1.0**：同一正式签名，直接刷入 v2.1.0 ZIP 并重启；配置、订阅、规则与 App 本地数据保留，内置控制器自动升级。
- **从 v2.1.1 升级到 v3.0.0**：同一正式签名，直接刷入 v3.0.0 ZIP 并重启；配置、订阅、规则与 App 本地数据保留，内置控制器自动升级。**注意破坏性行为变更**（overlay 拆分 / critical 集 / uid 0 不再排除 / root 工具按策略经代理），app-policy 首次 init/merge 自动迁移并留记录；升级后用 `mihomoctl status` / `diagnose` 核对。详见 [docs/upgrade-v3.md](docs/upgrade-v3.md)。
- **从 v1.0.x 升级到 v2.1.0**：控制器 App 已改为正式签名，无法直接覆盖旧 debug 签名 App。请先卸载旧版 MioBPF App（只清 App 本地数据），再刷入 v2.1.0 模块；`/data/adb/mihomo-ebpf/` 的配置、订阅、规则继续保留。详见上方「升级前必读」。
- **回滚到旧版**：v2.1.0 不提供运行时核心更新/回滚。刷回旧 zip 后需手动卸载当前 App 并重装对应旧版 APK；旧模块会跳过安装已有更高 versionCode 的 App。
- **覆盖升级**：直接刷入新版 ZIP 不会清空 `/data/adb/mihomo-ebpf/`，已有配置、订阅、日志和自定义规则继续保留。
- **真正卸载**：会停止核心并清理 BPF / TC / 运行时状态，然后删除 `/data/adb/mihomo-ebpf/` 全部持久数据（含配置、订阅、规则和日志）。删除前请自行备份需要保留的内容；重装后是全新数据目录，不会带回旧订阅。
- 卸载模块不会自动卸载已安装的控制器 App；如需移除 App，请在系统应用管理中单独卸载。

---

## 功能说明

### 代理范围（本机 / 热点）

设置 → 代理 → 代理范围，三选一：

| 选项 | 效果 |
|---|---|
| 仅本机网络 | 只代理手机自身流量 |
| 仅热点与共享网络 | 只代理热点 / USB 共享的下游设备 |
| 本机网络与共享网络 | 手机与热点客户端都走代理 |

切换会重建 eBPF 接管，正在进行的连接可能短暂中断。热点/USB 客户端经代理访问已验证可用。

### 订阅与流量

- 名称留空时按 `Profile-Title` / 文件名 / 域名自动取名，支持中文。
- 卡片显示**已用 / 总量 / 到期**（需订阅源返回 `Subscription-Userinfo`）：标题下 3dp 进度条（≥90% 橙、满额红）；左侧两行摘要「已用 / 总量 · N 节点」「剩 X 天 · 更新于 MM-DD HH:mm」（≤7 天橙、「今天到期」、过期红；无到期/未更新自动省略）；正常状态不显示徽章，仅失败/未更新显示；右侧 36dp 圆按钮 `↻`（更新中原地转圈）与 `⋯`（编辑 / 复制订阅链接 / 删除，删除二次确认）；点卡片本体直接进编辑。
- 所有已导入订阅默认挂载，订阅页不再有启用/停用开关或 `sub use/enable/disable`。
- 每个订阅自动生成独立的 `Smart · <sub_name>`；节点页顶部 Tab 切订阅或点节点，运行时只发一次本机 `PUT /proxies/PROXY`，不经过 root 命令、不跑 `mihomo -t`、不重载核心或 eBPF。
- 切换后 UI 乐观更新；约 400ms 防抖后轻量回写 `default-selected`。停服点击节点只在 `start` 时统一做一次完整校验并生效。
- 更新方式三档：`auto`（先直连，仅网络/TLS/超时错误且核心运行时经本机 mixed-port 重试一次）、`direct`、`proxy`。`direct` 在核心运行时通过本机受鉴权的 `/dns/query` 取得真实 A/AAAA（支持 CNAME，不返回 FakeIP），再让 UID 0 的 `mihomoctl` 直接连接真实 IP，不再被当前 PROXY 节点接管；核心未运行时按「当前默认网络的系统 DNS → 公共 DNS（223.5.5.5 / 119.29.29.29）」并发解析（默认网络优先、单台超时受限，不依赖 Android 上不可用的 `[::1]:53` 系统解析器，也不再因首台慢而饿死回退）；非 Android 环境仍使用标准系统解析器。`proxy` 仍按当前 PROXY 节点联网，失败时明确提示切换节点/DIRECT 或改用自动/直连。`sub update --mode` 单次覆盖不改变持久设置。
- 新增/编辑共用全屏二级编辑页：顶栏仅返回 + 紧凑标题，底部唯一按钮「保存并更新」，保存中原地转圈；编辑保存后总是更新（新增由 `sub add` 直接完成首次下载校验）。停服保存只写配置，绝不启动核心。表单顺序：基本信息（名称、URL）→ 自动更新 / 更新间隔（关闭置灰）/ 更新方式 → 默认折叠的「高级选项」（只包含 / 排除 / 自定义请求头，多行框按内容自动增高，最多 6 行，提交仍走 stdin 与 0600 文件）。订阅页右上角刷新图标位于 `+` 左侧，一键更新全部。
- 更新失败会保留旧节点，不会弄丢配置。

### 节点与测速

- 点节点卡片切换；延迟区可**单独测速**，也可整组测速。
- 默认开启 `unified-delay: true`（统一延迟）：测速只统计 RTT，消除 TCP/TLS/WS 握手耗时带来的跨协议延迟差异；只影响测速，不影响正常上网流量。
- 每个订阅的 `Smart · <sub_name>` 由核心自动选路；失效节点自动回退。
- Smart 组原生 `exclude-filter` 默认过滤“剩余流量/到期/官网/公告/Telegram/TG群/占位分隔标题/expire”等假信息节点，订阅的 `exclude_filter` 可追加冷门提示词；节点页只展示有效节点。

### 出站模式

- **规则**（默认）：国内直连，其余走代理  
- **全局**：全部走代理  
- **直连**：全部直连（临时关代理分流）

### 自定义路由规则

设置 → 代理 → 路由规则：

- 规则类型：**代理 / 直连 / 拦截**；匹配方式：**域名及子域名**、**完整域名**、**域名关键词**、**IP / 网段**（自动识别 v4/v6，单地址补 `/32`、`/128`）、**目标端口**（单端口或 `8000-8080` 范围）。
- 多行输入每行一个匹配值；粘贴完整 URL、带端口、`+.` / `*.` 前缀或尾随点会自动归一化；重复项去重，同匹配值冲突会提示。
- 规则保存在 `config/custom-rules.json`，与手写 `config/custom.yaml` 隔离，升级保留；合并时按「自定义规则 → Play 例外 → `cn_domain` → 私网 → `cn_ip` → `MATCH,PROXY`」注入，IP 规则自动带 `no-resolve`。
- 域名规则自动联动 DNS：代理走海外 `#PROXY` DoH、直连走国内 DoH，并跟随「全局双栈（海外 AAAA）」开关自动增删 `disable-qtype-28=true`；域名关键词、IP、端口与拦截不写 DNS。`3gppnetwork.org` 由系统自动管理，不可自定义。
- 已知边界：`bypass-rule-set: [cn_ip]` 开启时，解析到国内 IP 的目标在入站层被直接旁路——自定义「代理」不生效，自定义「拦截」也拦不住（仅「直连」结果一致）；添加代理规则时弹窗会提示。
- 核心运行中修改会热重载（不重启、不断连）；核心停止时只落盘。App 经免 Root daemon 操作，无需 su。

### 分应用

设置 → 分应用代理：可对微信等 App 单独指定走代理或直连；电话 / IMS 默认豁免，保障 VoLTE 通话与短信。

### 状态栏磁贴

- 下拉面板添加 **MioBPF** 磁贴后，一键启停。
- 已做防闪烁：进程被杀后再次下拉会先显示上次状态，后台校验后再校正。

### ColorOS / Oplus（GMS 联网限制）

ColorOS / OxygenOS / realmeUI 的 netd 会在内核里用两张 pinned eBPF map 限制 Google 全家桶联网：
`map_oplus-netd_app_wlan_socket_uid_limit_map`、`map_oplus-netd_app_qcom_socket_uid_limit_map`（MTK 机型为 `..._mtk_...`）。

- 启动核心后自动检查一次；运行期间巡检循环发现限制表时，前 5 分钟每 5 秒、之后每 15 秒清理一次（其它机型只做几次 `stat`，不启动任何额外进程）。
- 清理范围：`com.google.android.gms`、`com.android.vending`、`com.google.android.gsf`、`com.google.android.configupdater` 的 UID。
- 关闭：`/data/adb/mihomo-ebpf/config/oplus-gms.conf` 写入 `off`（默认开启，文件不存在即开启）。
- 排查：`mihomoctl oplus-gms status`（查看是否存在限制表、当前 key、包 UID）；`mihomoctl oplus-gms clear` 手动执行一次。

---

## 命令行（可选）

控制器已覆盖日常操作。如需在 root shell 使用 CLI：

```sh
mihomoctl status
mihomoctl start | stop
mihomoctl mode [rule|global|direct]
mihomoctl dns ipv6 [on|off]                        # 全局双栈开关（默认开启；off=国内双栈、海外仅 IPv4）
mihomoctl shared mode [local|shared|both]
mihomoctl sub add --url "https://example.com/sub" --update-mode auto --update-interval-hours 24
mihomoctl sub edit "订阅名" --exclude-filter "广告|试用"
mihomoctl sub update "订阅名" --mode proxy    # 单次覆盖，不改 update_mode
mihomoctl nodes preselect PROXY "[订阅名] 节点名"
mihomoctl oplus-gms status | clear             # ColorOS/Oplus GMS 联网限制排查 / 立即清理
mihomoctl rules update --if-due                 # 离线规则自动更新入口（到期且核心运行时才执行）
```

完整命令见 [docs/development.md](docs/development.md)。

---

## 下载

| 产物 | 说明 |
|---|---|
| [MioBPF-v3.0.0.zip](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest) | 模块包（含核心、CLI、规则、内置控制器 APK），Release 唯一附件；29,917,886 B |

校验（当前版本）：

- `MioBPF-v3.0.0.zip`
  `7c483100ca12e3923c1a2517458d737b004cac98336dd88f9a83597c85e3bb61`
- 包内 `bin/mihomoctl`：`ebf72b247c575bc531fd46c74d77dcc43f3b621ec782a16af592e8d93a683586`（8,650,914 B，`cli.version=3.0.0`）
- 包内 `controller/MioBPF-Controller.apk`：`712121c9c5e06ab7116a5dd61a564c8f38b85e3c93e35277726914c5b1d7bd6a`（3,225,987 B，badging 3.0.0 / 20261282，正式签名证书 `dce609…26e9`）
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B，与 v2.1.1 一致）

控制器 App 已内置于模块包，不再单独发布 APK。

历史版本见 [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases)。

---

## 兼容性与限制

| 项目 | 说明 |
|---|---|
| Root 管理器 | **KernelSU / Magisk / APatch** 均支持（刷模块与核心需 Root）；控制器 App 日常无需授权，仅 daemon 回退 RootShell 时需要 |
| 架构 | 仅 **arm64-v8a** |
| 已验证机型 | vivo V2217A（Android 16，KernelSU，内核 `5.10.246-gki-g02b2e21da816`）；OnePlus Ace 5 PKG110（ColorOS 17 / Android 17，KernelSU，内核 `6.1.157-android14-11`） |
| 私人 DNS | 须设为「关闭」，否则 DNS 可能绕过接管 |
| 同类模块 | 不可与 NetProxy、FlClash 模块等 eBPF/TUN 方案同时开启 |
| 核心 | 固定 liuran001/mihomo eBPF 构建，请勿混用官方主线 |
| WebUI | 已移除（v1.0.8+），请用控制器 App |
| 磁贴 | 部分 ROM 的 `cmd statusbar click-tile` 不触发点击，需实体点按 |
| 自动更新 | v2.0.0 起订阅自动更新由 `service.sh --rules-watch` 仅在核心运行时、按 `auto_update` / `update_interval_hours` 调度；离线规则集仍按各自的 24 小时自动更新开关调度，核心停止时不触发 |

---

## 常见问题（FAQ）

**Q：核心日志出现 `connectivitycheck.gstatic.com` 等 DIRECT 超时警告？**
A：Android 系统连接性检查域名，直连 Google 被阻断必然超时；警告级、无功能影响，非模块回归（v3 规则与 v2.1.1 逐字节一致）。可忽略；介意时可为该域名添加直连规则。

**Q：订阅更新失败 / 节点不更新？**
A：更新方式三档 `auto` / `direct` / `proxy`：`auto` 先直连，仅网络/TLS/超时错误且核心运行时经本机 mixed-port 重试一次；失败保留旧节点、不丢配置。自动更新由 `service.sh --rules-watch` 仅在核心运行时按 `auto_update` / `update_interval_hours` 调度；手动更新用订阅页 `↻` 或顶栏刷新图标。

**Q：如何回滚到旧版本？**
A：v2.0.0+ 已移除运行时核心更新/回滚，模块级回滚 = 刷回旧版 zip 并重启。注意 App versionCode 单调递增：刷回旧 zip 后可能需手动卸载当前 App 再重装对应旧版 APK（旧模块会跳过安装已有更高 versionCode 的 App）；升级前请备份 `/data/adb/mihomo-ebpf/`。

**Q：如何排查问题？**
A：`mihomoctl status` 看状态与 eBPF 概要；`mihomoctl diagnose` 生成诊断包（含 core / ebpf / cli 与 low-AID 快照段，脱敏、仅落本地）；设置页可「导出诊断包」；ColorOS/Oplus GMS 限制用 `mihomoctl oplus-gms status | clear`。详见 [docs/development.md](docs/development.md)。

---

## 构建（开发者）

```bash
bash build-controller.sh            # 产出本地控制器 APK（作为模块内置输入，不随 Release 单独发布）
bash build.sh                       # 产出模块 zip（版本号取自 module/module.prop）
```

模块与控制器版本号统一由 `module/module.prop` 驱动（`version` / `versionCode` 同号）。依赖 Go 1.22+ 与 Android 构建环境。Release 构建需要正式签名配置（`MIOBPF_RELEASE_*` 环境变量或未跟踪的 `controller/keystore.properties`）；缺钥会 fail-fast，绝不回退 debug 签名，详见 **[docs/release-signing.md](docs/release-signing.md)**。架构、CLI、测试与安全说明见 **[docs/development.md](docs/development.md)**。

---

## 文档

| 文档 | 内容 |
|---|---|
| [docs/controller.md](docs/controller.md) | 控制器 App 使用说明 |
| [docs/development.md](docs/development.md) | 架构、CLI、构建与测试、工程细节 |
| [docs/release-signing.md](docs/release-signing.md) | 正式 Release 签名、keystore 备份/恢复与发布注意事项 |
| [docs/upgrade-v3.md](docs/upgrade-v3.md) | v3 升级说明（破坏性变更与恢复路径） |
| [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md) | v3.0.0 Release Notes |
| [docs/release-notes-v2.1.1.md](docs/release-notes-v2.1.1.md) | v2.1.1 Release Notes（错误码边界修复、安全加固与模块可靠性） |
| [docs/release-notes-v2.1.0.md](docs/release-notes-v2.1.0.md) | v2.1.0 Release Notes（设置页收口、核心只读状态行与写路径收口） |
| [docs/release-notes-v2.0.0.md](docs/release-notes-v2.0.0.md) | v2.0.0 Release Notes（核心升级、自动更新与精简边界） |
| [docs/release-notes-v1.2.1.md](docs/release-notes-v1.2.1.md) | v1.2.1 Release Notes（路由规则界面打磨与下载校验） |
| [docs/release-notes-v1.2.0.md](docs/release-notes-v1.2.0.md) | v1.2.0 Release Notes（自定义路由规则） |
| [docs/release-notes-v1.1.3.md](docs/release-notes-v1.1.3.md) | v1.1.3 Release Notes（改动、验证摘要与下载校验） |
| [docs/release-notes-v1.1.2.md](docs/release-notes-v1.1.2.md) | v1.1.2 Release Notes（改动、验证摘要与下载校验） |
| [docs/release-notes-v1.1.1.md](docs/release-notes-v1.1.1.md) | v1.1.1 Release Notes（升级提示、改动、验证摘要与下载校验） |
| [docs/handover.md](docs/handover.md) | 项目交接文档 |
| [docs/real-device-test-2026-12-18.md](docs/real-device-test-2026-12-18.md) | 真机测试覆盖矩阵 |

---

## 许可证

本项目以 **GNU General Public License v3.0 only**（SPDX：`GPL-3.0-only`）授权：仅适用 GPL 第 3 版，**不包含**“或任何更新版本（or later）”选项。完整条款见 [LICENSE](LICENSE)。

随项目分发或引用的第三方组件（包括 mihomo 核心、Go 依赖及 Android 组件）仍遵循各自上游许可证。

---

## 致谢

- 核心：[liuran001/mihomo](https://github.com/liuran001/mihomo)（smart + eBPF）
- 界面风格参考：NetProxy
- 组件库：Miuix

---

**MioBPF** — 让 Root 手机上的透明代理简单可控。
