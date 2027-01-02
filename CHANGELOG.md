# 更新日志（Changelog）

[English](CHANGELOG.en.md) | 中文

> 版本历史全量自 README.md 移入（2026-12-27，任务包 #038 README 瘦身）。当前版本 **v3.2.0**；各版本完整变更、验证与下载校验见条目内链接的 docs/release-notes-*.md 或 GitHub Release，发布包见 [GitHub Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases)。

## v3.2.0 更新说明

> **升级前必读**：与 v3.1.1 同一正式发布签名，可直接刷入，配置、订阅、规则与 App 数据保留，控制器自动升级到 3.2.0（versionCode 20261285）。回滚旧版请完全卸载模块与控制器 App 后再安装旧版，不要覆盖刷入旧版模块（旧版不识别自定义策略组规则，会拒绝启动代理）。

- **业务策略组**：新增 AI / YouTube / GitHub / Google / Streaming / Telegram 六个业务组，各自可独立选节点（默认跟随 PROXY），内置 MetaCubeX 规则集，解决自动选路下特定服务出口漂移（如 Google AI 不可用）的问题。
- **自定义策略组**：可自建策略组、自由勾选成员（组或具体节点），全屏管理/编辑/成员选择界面；被规则引用的组不可删除。
- **一站式路由规则**：在策略组编辑页直接添加域名规则（自动生成 DOMAIN-SUFFIX），建组与规则一次保存；改名自动同步规则指向，保存不影响无关规则。

## v3.1.1 更新说明

> **升级前必读**：与 v3.1.0 同一正式发布签名，可直接刷入，配置、订阅、规则与 App 数据保留，控制器自动升级到 3.1.1（versionCode 20261284）。无破坏性改动。

- **冷启动异步测速预热**：核心全新启动/重启后，后台对当前选择的具体节点做 delay test 预热（Smart 跳过、不切节点），缓解长闲置后首次连接需手动测速的问题。
- **DNS 地区化**：非 cn 旁路区域的直连侧 DNS 不再写死国内解析（223.5.5.5/119.29.29.29、AliDNS/DNSPod DoH），改用 1.1.1.1/8.8.8.8 与 Cloudflare/Google 直连 DoH；用户自定义解析器保留，cn 行为不变。
- **修复**：日志轮转竞态（L5）、waitHealthy 身份误判回退（L7，保留 IsRunning PID 复用保护）、uninstall.sh RT 危险路径校验（L8）；CI 绿（Linux 测试与 txn ENOTDIR 回滚修复）。

## v3.1.0 更新说明

> **升级前必读**：v3.1.0 与 v3.0.0、v2.1.1 使用同一正式发布签名。从 v3.0.0 可直接刷入 v3.1.0 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 3.1.0（versionCode 20261283）。无破坏性改动；数据面与设置行为不变。

- **新增俄语 locale（values-ru）**：332 条全量俄语翻译；中/英/俄三语键集合与占位符一致性单测（LocaleStringsConsistencyTest）；应用跟随系统语言，无应用内语言切换器。
- **新增英语 locale（values-en）**：硬编码中文字符串外置并全量英译（任务 #045）。
- **多区域直连旁路规则集**：安装时按 volume-key 选区域；页面仅展示当前区域规则集；ru 规则集 3 小时循环自动更新、其余 24 小时（任务 #047）。
- **Root 权限文案**：对齐 daemon-first 设计（任务 #046）。
- **构建护栏**：build.sh 增加 arm64 ELF magic/e_machine 校验，防 GOOS/GOARCH 误构建进包。
- **保持不变**：核心仍 `liuran001/mihomo` v1.19.35-baka.1（ELF SHA-256 `a05434f3…2882868`）；DNS hijack+redir-host+sniffer、规则引擎、订阅自动更新调度、Smart 选路、保护与熔断机制不变。

完整变更、验证与下载校验见 [GitHub Release v3.1.0](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v3.1.0)（中/英/俄三语说明）；真机验收：vivo V2217A / Android 16 / KernelSU 刷入 + 重启，模块/App/守护/核心全链路通过，0 崩溃。

## v3.0.0 更新说明（历史）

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

