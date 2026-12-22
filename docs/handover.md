# MioBPF 项目交接文档

更新时间：2026-12-20 21:05（GMT+8）
适用对象：接手继续开发、真机验证或发布的人员。

---

## 1. 项目一句话现状

**v1.1.2 已发布状态（2026-12-20 21:05）：模块/控制器 v1.1.2（versionCode 20261242），基于 v1.1.1 的补丁版本，正式签名证书不变（`dce609…26e9`）。代码+首轮文档提交 `7c0ea25de0f41279844d4b547f2d568ba887d7eb`（`v1.1.2: fix empty nodes index handling and duplicate notifications`）已推送 `origin/main`；附注标签 `v1.1.2`（tag 对象 `e2ff09bac8a011beedf0cc8cf3b9720a390ae61c`）指向该提交；GitHub Release <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.2>（release id `490029522`，published 2026-12-20T13:03:30Z，API `releases/latest` 已指向 `v1.1.2`），唯一附件 `MioBPF-v1.1.2.zip`（asset id `910707449`，29,788,950 B，`uploaded`，digest `sha256:aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497`）。本版改动：① Go 新增 `errs.CodeNodesIndexMissing = "nodes_index_missing"`；`nodesx.Load` 缺索引改新码（`corrupt_data` 不变）；`cmd/nodes.go` 普通 `nodes list` 仅在无订阅+缺索引且未带 `--group` 时返回 `ok:true` 空结构（`groups:[]`、`nodes:{}`、`empty_reason:no_subscriptions`），有订阅仍报新码；新增 3 个单测。② App `loadNodes()` 新增 `nodesRequestSeq`，成功/失败路径都只在最新请求时更新状态/提示，`nodes_index_missing` 映射为「节点索引尚未生成，请更新一次订阅」；`notify()` 加 1.5 秒同文案去重。③ `MainPager` 数据加载改为 `LaunchedEffect(pagerState.settledPage, ready)`（`onTabChanged(pagerState.currentPage)` 保留），移除 `NodesScreen` / `SubscriptionsScreen` 的 `LaunchedEffect(Unit)` 重复加载。验证：`go vet ./...`、`go test -count=1 ./...` 全通过；Gradle `testDebugUnitTest` / `lintRelease` / `assembleRelease` 成功（lint 0 errors / 52 warnings / 1 hint）；vivo V2217A 真机从 v1.1.1 同签名覆盖到 v1.1.2 成功（`firstInstallTime` 20:45:33 保持）；空订阅冷启动 Dashboard、点击底栏进入订阅、横滑经节点进入订阅均为 0 条错误 Toast，`am kill` 恢复订阅页直启无提示；用负责人测试订阅经 CLI 添加 1 个订阅（25 节点）生成索引并显示订阅卡片/节点；移走 `cache/nodes-index.json` 后进入节点页仅 1 条中文 Toast「节点索引尚未生成，请更新一次订阅」，等待后无第二条；订阅页刷新后索引重建、节点恢复；有订阅时直接冷启动订阅页正常加载；编辑页期间外部更新后返回，卡片更新时间 20:59→21:00；证据在忽略目录 `build/v1.1.2-device-test/`，详见 §31。v1.1.0 与 v1.1.1 产物原样保留未覆盖。发布记录与细节见 §31。

**v1.1.1 已发布状态（2026-12-20 20:35，历史；已被 v1.1.2 取代）：模块/控制器 v1.1.1（versionCode 20261241），首个对外正式签名版本；v1.1.0 仅为内部基线（未打 tag / 未发 Release）。v1.1.1 已推送 `main` 并创建附注标签 `v1.1.1` 与 GitHub Release（<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.1>，唯一附件 `MioBPF-v1.1.1.zip`，29,787,912 B，SHA-256 `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c`；内置控制器/本地 APK `dist/MioBPF-Controller-v1.1.1.apk` 3,162,631 B，SHA-256 `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad`）。代码与文档主体提交 `a219308`（`v1.1.1: default dual-stack on, root-free dns switch`）。本版改动：① `mihomoctl/internal/daemon/server.go` 的 `execAllowed` 新增精确 `dns` 分支，只放行 `dns ipv6`、`dns ipv6 on`、`dns ipv6 off`（大小写敏感），拒绝其他 `dns` 形态；App 的 `ModuleRepository.setDnsIpv6` 原本就经 `cli()` daemon-first，补白名单后不再因 `not_allowed` 回退 `RootShell`/`su`；`dnscmd.go` 的写路径原有 `withLock` / 事务回滚 / 热重载逻辑未改；测试增加允许/拒绝表与走 `cmd.Dispatch` 的 handler 用例。② 全局双栈（海外 AAAA）默认开启：`module/defaults/dns.yaml` 所有 `#PROXY` DoH 移除 `disable-qtype-28=true`；`migrateAppPolicyDNS` 只把 legacy `ipv6: false` 规范为 `ipv6: true`（不添加过滤），已有 `ipv6: true + filter` 的 OFF 配置保留；控制器设置页文案改为「默认开启」。③ `module/module.prop` 升到 `v1.1.1 / 20261241`，同一把正式 keystore 重签控制器（证书仍 `dce609…26e9`）并重编 mihomoctl；v1.1.0 两件产物原样保留未覆盖（zip `553625…c19f`，控制器 `b9cf…e116`）。验证：`go vet ./...`、`go test -count=1 ./...` 全通过；Gradle `:app:testDebugUnitTest :app:lintRelease` 成功（lint 0 errors / 52 warnings / 1 hint）、`assembleRelease` 成功；`apksigner` 验证 v1.1.1 控制器为正式证书。真机 vivo V2217A（KernelSU）：从 v1.1.0 内部构建同签名覆盖 v1.1.1 成功（`firstInstallTime` 保持 20:04:55，`lastUpdateTime` 20:28:37，配置/订阅/规则哈希不变）；在 KernelSU 将 MioBPF「超级用户」开关保持关闭时，App 设置页点击「全局双栈（海外 AAAA）」完成 OFF→ON→OFF→ON，全部成功、无 `MioBpfRoot` / Permission denied 日志，核心 PID 15226 三次热重载均不变且 `running/reachable=true`，`dns_ipv6.enabled` 与 `runtime_sha256` 同步（ON `f060e2700a4d…`、OFF `3626e2d685c5…`），`runtime_modified_at` 依次 20:29:57 / 20:30:17 / 20:30:20；隔离的全新数据目录 `mihomoctl init` 后 `dns ipv6` 读回 `enabled:true, ipv6:true`。文档：README 当前版本/下载/哈希、新增 `docs/release-notes-v1.1.1.md`、`docs/release-signing.md`、`docs/development.md`、`docs/controller.md` 已同步；真机证据在忽略目录 `build/v1.1.1-device-test/`，详见 §30。负责人已完成离线备份校验：2026-12-20 20:41 将 `F:\B\offline-backup\MANIFEST.txt` 的 `offline_media_copy_status` 更新为 `VERIFIED_2026-12-20`（同目录保留 `MANIFEST.txt.bak`），工作区 `.release-signing/offline-backup/MANIFEST.txt` 已同步为同一内容；keystore ZIP SHA-256 `274107…f3a` 复核一致。仍未复测：IMS/VoLTE 通话短信、Google Play 下载、分应用策略改动、节点切换、订阅更新、热点/USB 共享、长期稳定性。**

**v1.1.0 真机实测完成状态（2026-12-20 20:10，历史；v1.1.0 仅内部基线，被 v1.1.1 取代）：提交 `98da83e` 已推送且 `origin/main` 与本地一致（工作区仅有本交接文档的未提交改动）；GitHub `releases/latest` 仍重定向到 `v1.0.27`，无 `v1.1.0` tag / GitHub Release，README 仍写 v1.0.27。负责人已手动把离线备份复制到 `F:\B\offline-backup`；本机复核其中 keystore 包 SHA-256 `274107b3…f3a` 与预期一致，凭据信封同目录单独存放；本机 `.release-signing/offline-backup/MANIFEST.txt` 仍为 `PENDING_USER_ACTION`（未代改）。按负责人要求，20:04–20:10 从干净状态完成第二轮真机实测（证据在被忽略的 `build/v1.1.0-clean-install/`，详见第 29 节）：20:03 完整卸载（`ksud module uninstall mihomo-ebpf` 写 remove 标记后重启）→ 确认模块目录、`/data/adb/mihomo-ebpf`、App、进程与 bpffs pin 全部消失 → 20:04 `ksud module install dist/MioBPF-v1.1.0.zip` → 内置安装器自动装入 v1.1.0 / 20261240 正式签名控制器（设备内拉回 APK 的 SHA-256 `b9cf…e116` = dist）→ 重启后模块/控制器均 v1.1.0，默认 `autostart=off`、核心未自启、daemon 常驻 → App 前台正常，force-stop 后冷启动 `COLD 283ms`、无 FATAL/ANR → 在 App 内添加 1 个订阅（25 节点，`last_status=ok`），核心运行后 `running:true`、`reachable:true`、`local/cgroup + shared_data_plane: packet_rewrite`、`shared.enabled:false`、`mode=local`、`dns_ipv6.enabled=false`。**代理链路已实测走通**：被排除的 shell UID（2000）直连 Cloudflare trace 为 `loc=CN`；未被排除的 `net.quetta.browser` UID 10386 访问同一地址为 `loc=SG / colo=SIN`（出口属新加坡），`gstatic generate_204` 返回 204 且 mihomo 日志显示 `using PROXY[[…] 🇸🇬新加坡•移联01]`。**App 界面开关实测**：点击停止 → `running:false`；再点启动 → `running:true`、pid 18929（20:09:44 起），再次 204；最终截图 `09-final-dashboard.png` 显示「运行中 / eBPF / 当前节点 新加坡·移联01」。另外，19:54–20:00 的临时回退补测覆盖了 `v1.0.27 → v1.1.0` 的签名冲突与仅卸载旧 App 两条路径（详见 29.4）；其中发现本地 `dist/MioBPF-v1.0.27.zip`（29,309,712 B，`d624a4…`）已被重建，与 GitHub 已发布 v1.0.27 附件（29,787,213 B，`6c242c…`）不同，升级测试使用从 GitHub 下载并校验的官方附件。仍待：tag/Release/README/Release Notes（本次未做对外发布动作）；未复测 IMS/VoLTE 通话短信、Google Play 下载、分应用策略改动、节点切换、热点/USB 共享、长期稳定性。**

**v1.1.0 真机全新安装验收完成状态（2026-12-20 19:50，历史；已被 20:04 起的重测与第 29 节取代）：在 19:20 准备状态的基础上，提交 `98da83e` 已于 19:24 推送到 `origin/main`（工作区 clean；GitHub 恢复后复核 `origin/main=98da83e`、`releases/latest` 仍重定向到 `v1.0.27`、无 `v1.1.0` tag）。vivo V2217A 于 19:28–19:32 完成 v1.1.0「全新安装」真机验收（证据在被忽略的 `build/v1.1.0-device-test/`，详见第 28 节）：安装前 `/data/adb/modules/mihomo-ebpf`、`/data/adb/modules_update/mihomo-ebpf`、`/data/adb/mihomo-ebpf` 均不存在（旧模块与持久数据已清除，本次不是覆盖升级）；`ksud module install` 刷入 `dist/MioBPF-v1.1.0.zip`（设备端 sha256 与本地 `553625…ec19f` 一致）成功，安装器自动装好的控制器为 v1.1.0 / 20261240、正式签名（设备内 APK 的 `apksigner` 复核：V2、证书 SHA-256 `dce609…26e9`、`firstInstallTime=19:28:37`）；重启后模块为 v1.1.0 / 20261240、默认 `autostart=off` 核心未自启（`service.log`: `autostart disabled ... leaving core stopped`），daemon 常驻；核心自 19:30:33 以 pid 15993 运行、`reachable:true`、eBPF `local/cgroup` + `shared_data_plane: packet_rewrite`；HTTP 冒烟 `gstatic generate_204 → 204`、`baidu → 200`；App 前台 `MainActivity`、force-stop 后冷启动 289ms、无 FATAL EXCEPTION/ANR，运行中仪表盘截图见 `build/v1.1.0-device-test/screenshot-dashboard-running.png`。19:50 只读复核：设备仍为 v1.1.0、核心 pid 15993 自 19:30:33 持续运行且 reachable，`autostart=off`、`dns_ipv6.enabled=false`、`shared.enabled=false`、`mode=local`；`subscriptions/meta.json` 已有 3 个订阅（40/25/50 节点，`last_status=ok`，`last_updated` 19:30:29 / 19:37:53 / 19:38:27），runtime 修改时间更新为 19:38:29 / 19:50:09（19:50:09 的 SHA-256 前缀 `45b70735`）——设备在验收后仍被继续使用，这些订阅导入没有对应的工作区证据，不能据此宣称订阅/节点验收通过。**发布前仍阻塞：① 真实离线介质 keystore 副本仍未完成（本机 `MANIFEST.txt` 仍 `offline_media_copy_status=PENDING_USER_ACTION`）；② 未创建 `v1.1.0` tag / GitHub Release，README 仍写 v1.0.27，Release Notes 未写。另外本轮只验证了「旧模块+旧 App 全部清除后全新安装」；「仅卸载旧 App、保留模块配置再装 v1.1.0」与「旧 debug App 存在时模块内置安装器遇签名冲突的提示/手动安装路径」仍未验证。**

**v1.1.0 准备状态（2026-12-20 19:20，历史；当时真机重装尚未验证，19:28–19:32 已补做全新安装验收，见上方与第 28 节）：模块/控制器源码版本 v1.1.0（versionCode 20261240，见 `module/module.prop`）。提交 3 已在 v1.1.0 启动并完成本地实现：Release 改正式签名（证书 `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`，SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`，详见 `docs/release-signing.md`），缺钥/缺字段时在打包前 fail-fast，绝不回退 debug；`lintRelease` gate 已开启（基线 0 errors / 52 warnings / 1 hint）。本地已构建并验证 `dist/MioBPF-Controller-v1.1.0.apk`（3,162,643 B，SHA-256 `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`）与 `dist/MioBPF-v1.1.0.zip`（29,789,502 B，SHA-256 `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`）；尚未创建 tag / GitHub Release，线上 latest 仍为 v1.0.27，README 仍记 v1.0.27。正式 keystore 已生成并完成本机备份包恢复演练，但**离线介质副本仍待负责人手动复制/抽检**（本机 `MANIFEST.txt` 状态 `PENDING_USER_ACTION`）。发布前必须在 Release Notes 置顶：v1.0.x（debug 签名）不能覆盖安装 v1.1.0，需先卸载旧控制器 App 再重装（清除 App 本地数据，模块配置不受影响）。详见第 27 节。**

**v1.0.27 已发布状态（2026-12-20 19:10，历史；当时提交 3 仍挂起，现已在 v1.1.0 启动）：模块 v1.0.27、控制器 v1.0.27（versionCode 20261239，统一由 `module/module.prop` 驱动）。当前发行版 `dist/MioBPF-v1.0.27.zip`（29,787,213 B，SHA-256 `6c242c5c2319bfe7739084769e01a555e22fdfe5d49b633d3e9115d3954d555a`），GitHub Release `v1.0.27` 已发布（`releases/latest` 指向它）；README 与 `docs/development.md` 的下载/哈希已同步到 v1.0.27。v1.0.23–27 的主要演进（以 git 提交为准；第 26 节已补写本轮工程卫生与回归测试）：免 Root UDS 守护进程与常驻 daemon（`b4f6068`）、分应用策略 v2 / 三态与 UI（`f6e29ca`/`6bc0491`/`174206b`）、`hijack+redir-host+sniffer` 与动态 3gpp DNS（`8de50c0`）、Android 11 / API 30+ 与三层通话安全边界（`a08b03a`）、DNS 管辖权边界回归（`f9921e8`）、显式 AAAA / 双栈开关（`15ffcf3`/`a974fd3`/`e808339`）。**Phase 3 工程卫生与回归测试已分 6 笔独立提交完成并推送 `origin/main`（代码基线 `0283100`；当前提交见 `git log -1`），详见第 26 节：① `eccf78f` 修 `go vet`（`subcmd.go:160/164`）恢复标准 `go vet ./... && go test -count=1 ./...`，新增 `cmd/dnscmd_test.go` 锁定双栈开关，`customize.sh` 把 init stderr 写入 `install.log` 并保留退出码；② `b9d9e1f` 3gpp DNS 表驱动 + dns-guard mksh 测试 + 三个 fuzz target；③ `e0255b8` `git rm --cached -r dist/`（本地保留、注释同步、新 clone 需先跑 `build-controller.sh`）；④ `0705639` dns-guard enable/disable 边界在 Android mksh 补测（4→6 例）；⑤ `57fefec` 构建脚本去个人路径（env → PATH → 报错）；⑥ `0283100` `core update` / 手动 `rules update` 拆锁（下载移出全局锁，锁内双 SHA 比对，冲突返回 `conflict`）。** 当时未决事项与触发条件：提交 3（正式 Release 签名 + `lintRelease`）当时挂起，计划在下次开始准备大版本（如 v1.1.0）时先定正式 keystore 的生成/备份方案并完成备份与恢复验证，再实施签名与 lint 摸底（现已于 v1.1.0 启动，结果见第 27 节）。Phase 3 期间还有一次未定位的全量测试偶发 FAIL（单次 FAIL、重跑全绿，但未留下包名与报错），已登记为未决风险；发版前任何未知 FAIL 都按未通过处理，重跑全绿不得销账，复现时必须保留失败包名、测试名、报错/堆栈与完整日志（见第 26.8.2 节）。**

**v1.0.22 状态（2026-12-19 14:57，历史）：模块 v1.0.22、控制器 v1.0.22（versionCode 20261234，统一由 `module/module.prop` 驱动）。第 25 节为当时成果：修复全新安装默认关闭自启时热点/USB 下联网卡晚出现无法自动代理的问题——常驻 `service.sh --rules-watch` 每 15 秒无条件静默调用 `mihomoctl shared sync`（不 grep YAML，由 `iface.ModeOf(cfg)` 判断 eBPF listener 模式，local 快速 no-op）；`shared sync` 新增 `missing_runtime` 检测（同时比对 detected、inbound declared、runtime `shared.interface`），`added` 或 `missing_runtime` 非空即 `Build→Commit→ReloadConfig` 热重载、不重启核心。vivo 真机复现故障态：热点打开后 wlan2 出现时 runtime/inbound 尚无它，约 13 秒内自动挂上 `sb_share_in/out`，无需切模式。Go 全量单测（含新增 `TestSharedSyncDelta`）通过；最终产物 `dist/MioBPF-v1.0.22.zip`（29,832,454 B，SHA-256 `45892b76a0bea3485290f7fc8f4ea28d4b46dff7bef5889583318ba041f9d5d2`）与 `dist/MioBPF-Controller-v1.0.22.apk`（1,604,991 B，SHA-256 `159513a51ae4ba1a676f6f67c4542b327e333a2fb42b02d972b8622754f66e5b`）；已提交 `3be3da4762e80c01592e5e0538d40b9182c750ef` 并推送 `origin/main`，附注标签 `v1.0.22`（tag 对象 `15b54f86b8590799871e2bba0ed0d7e004c7f709`）；GitHub Release `v1.0.22` 已发布（id `488857799`，<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.22>），唯一附件 `MioBPF-v1.0.22.zip`（asset id `904817527`，29,832,454 B，`state=uploaded`，digest `sha256:45892b76a0bea3485290f7fc8f4ea28d4b46dff7bef5889583318ba041f9d5d2` 与本地一致）；API `releases/latest` 已指向 `v1.0.22`。热点客户端实际代理访问需另一台手机重连后确认。**

**v1.0.21 状态（2026-12-19 14:05，历史）：模块 v1.0.21、控制器 v1.0.21（versionCode 20261233，统一由 `module/module.prop` 驱动）。第 24 节为当时最终成果：日志页最新在上（核心日志按行倒序；服务日志块级倒序，多行 JSON 整块保序）；核心/服务 Tab 固定在顶栏下方不再随日志滚动；日志页顶栏纯不透明；刷新 ↻ 成功与切 Tab 均自动回顶（仅 App 展示层，日志文件/CLI/diagnose 不变）。最终产物已重建：`dist/MioBPF-v1.0.21.zip`（29,831,827 B，SHA-256 `0f71337f6723d7912b4611c9f6d26aa4782167505cdbf7cc78363e4433a95c7e`）与 `dist/MioBPF-Controller-v1.0.21.apk`（1,604,991 B，SHA-256 `0ab3dec101394fd551b1449cbd6700397fd044126cd985258e339b651b6866df`）；控制器 11 项单测与 Release 构建通过，vivo 真机验证 UI。已提交 `be0e6fb310471a99ba89b9abecddc269f5fb7b1a` 并推送 `origin/main`，附注标签 `v1.0.21`（tag 对象 `4f669603f6eb0a1aa9a233edb05d251ddbda3fd6`）；GitHub Release `v1.0.21` 已发布（id `488828515`，<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.21>），唯一附件 `MioBPF-v1.0.21.zip`（asset id `904668693`，`state=uploaded`，digest `sha256:0f71337f6723d7912b4611c9f6d26aa4782167505cdbf7cc78363e4433a95c7e` 与本地一致）；API `releases/latest` 已指向 `v1.0.21`。**

**v1.0.21 中期状态（2026-12-19 13:30，历史）：模块 v1.0.21、控制器 v1.0.21（versionCode 20261233，统一由 `module/module.prop` 驱动）。第 23 节为当时成果：离线规则集每 24 小时自动更新——仅核心运行时检查；`rules update --if-due` 拆锁（auto 锁无锁下载，直连 15s 失败转本机 mixed-port 45s；全局锁内复查 due/SHA/核心与 stopped 标记）；SHA 相同 `unchanged` 不写盘/不重载/不重启，`cn_domain` 热重载、`cn_ip` 变化才经 `proc.RestartIfNotStopped` 单 `ServiceLock` 守卫重启；核心停止/未就绪/锁忙跳过且不进退避；失败 1h→2h→4h→6h 退避；`start/restart` 拉起单实例 `service.sh --rules-watch`，核心停止自动退出；控制器规则集页新增开关与状态；二级页（规则集/运行环境/核心管理/日志）与设置页 UI 统一重构（单行顶栏+更高不透明度、规则卡新样式与 36dp 圆形刷新、运行环境 2 张分组卡、核心固定版本 ✓ 同行与版本去前缀、日志等分 Tab、主题 Miuix 下拉）。当时构建 `dist/MioBPF-v1.0.21.zip`（29,197,806 B，SHA-256 `3b953aa524c854d2ae7edf113aba06541c21ad2662a1533805c89672da23468c`）与 `dist/MioBPF-Controller-v1.0.21.apk`（1,604,991 B，SHA-256 `49b44f71293706f4a34e4c3bfd115e8a9af10765b43d5b6592a0611300beeb5a`）；Go 全量单测、Gradle 单测/Release、host CLI init/`--if-due`/auto-update、watch 门控脚本均验证通过；新控制器 APK 已 sideload 到一加 PKG110 并完成 UI 真机截图验收（规则集/运行环境/核心管理/日志/主题下拉均符合预期，见 23.5）。这些哈希已被第 24 节最终构建取代。**

**v1.0.20 状态（2026-12-19 12:20）：模块 v1.0.20、控制器 v1.0.20（版本号同步，统一由 `module/module.prop` 驱动）。第 22 节为本轮成果：全新刷入默认关闭开机自启（`defaults/autostart.conf=off`，init 写入且不覆盖已有选择，`service.sh`/CLI/App 缺失即关闭）；控制器订阅页空态极简（居中淡灰「暂无订阅」+「点击右上角 + 添加」），添加/编辑页去掉底部大按钮恢复右上角 `✓`（URL 空置灰、提交中转圈；新建保存并更新、编辑只保存不自动更新；自动更新关闭时收起更新间隔）；GitHub Release 不再单独发布控制器 APK，只上传模块 zip。已本地构建 `dist/MioBPF-v1.0.20.zip` 与 `dist/MioBPF-Controller-v1.0.20.apk`（后者仅本地中间产物）并通过单测/解包/init 行为验证；**已在一加 PKG110 刷入验证**：模块/控制器自动升级到 v1.0.20（code 20261232）、重启后自启关闭生效（核心未自启，`service.log` 记录 `autostart disabled`）、手动 `mihomoctl start` 成功（`reachable:true`、baidu 200）、App 正常打开；代码与文档已提交 `201df85` 并推送 `origin/main`；GitHub Release `v1.0.20`（id `488774352`）已发布，仅含 `MioBPF-v1.0.20.zip`（`uploaded`，digest 与本地一致）。**

**v1.0.19 状态（2026-12-19 11:58）：模块 v1.0.19、控制器 v1.0.11。第 21 节为本轮成果：控制器新增 Root 权限引导（分层探测、OverlayDialog 引导、请求/重新检测、暂不、ON_RESUME 自动恢复、未授权不轮询 su、操作快速返回）；模块新增 ColorOS/Oplus GMS 联网限制自愈（`mihomoctl oplus-gms status|clear`，`os.Stat` 探三张 pinned map 门控，`cilium/ebpf` 删除 Google 包 UID key，`start`/`restart` 后执行一次 + `service.sh` 命中表前 5 分钟 5 秒/之后 15 秒巡检，`config/oplus-gms.conf` 默认 on）。已重建 `dist/MioBPF-v1.0.19.zip` 与 `dist/MioBPF-Controller-v1.0.11.apk`，提交 `44922cf` 已推送 `origin/main`（未创建 GitHub Release）；**已在一加 PKG110（ColorOS 17 / Android 17 / 内核 6.1.157）刷入验证**：模块/控制器自动升级成功、核心启动 `reachable:true`、baidu 200，开机后 service 循环自动清除系统重写的 6 个 GMS/Play key（`deleted=6`），手动写回 key 9 秒内被巡检自动清掉（`deleted=1`）。**

**v1.0.18 状态（2026-12-19）：模块 v1.0.18、控制器 v1.0.10。统一延迟 `unified-delay: true` 默认开启（新装默认 + `mihomoctl init` 幂等补写）；控制器四主 Tab 单行顶层大标题（`SingleRowTopAppBar`）、节点页测速图标/自定义订阅切换栏/Smart 活跃节点副文案/延迟阈值、设置页去磁贴入口并重做关于页、订阅卡片图标操作方案 A（`↻` + `⋯` 面板/复制链接/整卡进编辑）、订阅编辑页改版。提交 `c0ae642` 推送 `origin/main`，GitHub Release `v1.0.18`（id `488731230`）已发布；vivo 真机刷入并启动核心 `ebpf hybrid`、`g204=204`。**

**v1.0.15 发布时状态（2026-12-18 20:30）：模块 v1.0.15、控制器 v1.0.9。第 17 节修复 direct 订阅的 FakeIP 劫持并让真正卸载默认清理持久数据，README 增加使用要求，ZIP 已重构建并通过 Go 单测、隔离卸载回归和真机验证。提交 `31cd10f` 已推送到 `origin/main`，GitHub Release `v1.0.15` 已发布（id `487862002`），ZIP 与 APK 附件均为 `uploaded`，`releases/latest` 当时指向 v1.0.15，详见 17.4。**

**v1.0.14 发布时状态（2026-12-18 19:08）：模块 v1.0.14、控制器 v1.0.9；第 16 节的编辑页/顶栏 UI 优化已完成本地实现、构建及真机验证（核心 PID 14453）。代码、文档、README 与 v1.0.12–v1.0.14 产物已提交 `84351e9` 并推送到 GitHub `origin/main`；GitHub Release `v1.0.14` 已发布（`https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.14`），ZIP 与 APK 两个附件已上传，`releases/latest` 当时指向 v1.0.14。用户的新版产品介绍 README 已作为基线合入 v1.0.13/v1.0.14 更新，详见 16.4。**

**v1.0.16 修复详见第 18 节；v1.0.15 修复详见第 17 节；v1.0.14 变更与验证详见第 16 节，v1.0.13 详见第 15 节，v1.0.12 详见第 14 节。第 3、5、6、7、9、10–12 节中 v1.0.11 及更早的订阅单选/启用、节点页双 Tab、切订阅重启核心、日志不轮转、APK 未压缩等描述属于历史状态，不再代表当前行为。第 13 节保留原始需求文本。**

- **v1.0.11**：修复状态栏磁贴闪烁（缓存上次状态、`onStartListening()` 不重置默认态、仅状态/文案/图标变化时 `updateTile()`、取消旧刷新任务防竞态）；代理范围三选项从仪表盘移到「设置 → 代理」。
- **v1.0.10**：代理范围三档（仅本机 / 仅热点与共享 / 本机与共享），CLI `shared mode [local|shared|both]`；hybrid 热重载与 `cgroup + shared packet_rewrite` 共存已真机验证；**热点/USB 客户端经代理访问互联网已由用户手动验证可用**。
- **v1.0.9**：模块包内置控制器 APK，安装/升级模块时按 versionCode 自动安装或升级 App。
- **稳定基线（2026-12-18 最终决策）**：保留 `cgroup + hijack + bypass-rule-set: [cn_ip]`；Google Play 用显式规则 + Play 域名海外 DNS 例外修复（`fake-ip-filter` 不加入 `cn_domain`）；`rules update` 对 bypass 引用的规则集重启核心同步 BPF map；`init` 幂等补写旧配置缺失的 Play 例外。真机已验证 Play 下载、真实 VoLTE 通话与短信。TC 数据面实验已结束，未作为默认。

MioBPF 是面向已 Root Android（arm64-v8a，Magisk / KernelSU / APatch）的 mihomo eBPF 透明代理模块，配套 NetProxy 风格 Kotlin Compose 控制器 App，模块与控制器已完成多轮真机验证。

---

## 2. 代码仓库与产物

### 2.1 本地工作区

- 工作区：`D:/workspace/2026-12-18-03-10-36`
- Git 分支：`main`（与 `origin/main` 同步；tag `v1.1.2` 指向本发布提交；2026-12-20 21:05 发布后工作区 clean）
- 远端：https://github.com/fuuuuckuwhobanmyacc/MioBPF（**公开仓库**，2026-12-18 16:55 由私有改为公开）
- 最新提交：`git log -1`（v1.1.2 发布后的 docs 提交）；发布提交/标签：tag `v1.1.2` 指向 `7c0ea25de0f41279844d4b547f2d568ba887d7eb`（`v1.1.2: fix empty nodes index handling and duplicate notifications`）；上一条正式发布 `v1.1.1` 指向 `f8f43b1bc1d9c3c454ab1ae6c3a8f943f1d90982`
- 近期关键提交（新→旧）：
  | 提交 | 说明 |
  |---|---|
  | `7c0ea25` | v1.1.2：空订阅/缺索引语义、中文错误映射、`nodesRequestSeq` / notify 去重、`settledPage` 加载；版本 1.1.2 / 20261242 |
  | `a219308` | v1.1.1：daemon 精确放行 `dns ipv6 [on|off]`（免 root 双栈开关）、全局双栈默认开启、版本号 1.1.1 / 20261241、产物与文档 |
  | `98da83e` | v1.1.0（内部基线，未对外发布）：正式 Release 签名、`lintRelease` gate、发布签名文档 |
  | `4380158` | 交接文档补写第 26 节 Phase 3 |
  | `0283100` | core/rules update：网络下载移出 CLI 全局锁 |
  | `57fefec` | 构建脚本去个人路径（env → PATH → 报错） |
  | `0705639` | dns-guard enable/disable 边界 Android mksh 补测 |
  | `e0255b8` | `dist/` 停止跟踪（本地保留；新 clone 需重建） |
  | `b9d9e1f` | 3gpp DNS 表驱动 + dns-guard mksh 测试 + 3 个 fuzz target |
  | `eccf78f` | 恢复 `go vet`、双栈开关测试、init stderr 写入 install.log |
  | `e808339` | v1.0.27：全局双栈开关与按线路过滤 AAAA（tag `v1.0.27`） |
- 发布渠道：GitHub Releases；**线上最新为 `v1.1.2`**（[Release](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.2)，唯一附件 `MioBPF-v1.1.2.zip`）。`v1.1.1` 为上一个正式版本；`v1.1.0` 仅内部基线，无 tag/Release。
- 工作区状态：v1.1.2 源码、测试、文档已提交并推送 `origin/main`；`dist/` 为本地忽略产物，v1.1.0 与 v1.1.1 的产物原样保留未覆盖。v1.1.2 的 zip 已发布为 Release 附件；文件哈希见 §2.3 与 §31。负责人已完成离线备份校验（2026-12-20 20:41）：`F:\B\offline-backup\MANIFEST.txt` 与本地 `.release-signing/offline-backup/MANIFEST.txt` 的 `offline_media_copy_status` 均为 `VERIFIED_2026-12-20`，keystore 包 SHA-256 复核一致。

### 2.2 关键目录

| 路径 | 说明 |
|---|---|
| `module/` | Magisk/KernelSU/APatch 模块源：`module.prop`、`customize.sh`、`service.sh`、`uninstall.sh`、`dns-guard.sh`、`defaults/`、`bin/mihomo` |
| `mihomoctl/` | Go 控制 CLI 源码（YAML v3 Node API、事务快照、节点索引、订阅/规则/核心/分应用等） |
| `controller/` | 控制器 App 源码（Kotlin + Jetpack Compose + Miuix 0.9.4） |
| `tests/integration.sh` | 主机侧端到端集成测试 |
| `docs/` | 真机报告、控制器说明、截图、开发说明、本文档 |
| `README.md` | 产品功能介绍（面向用户） |
| `docs/development.md` | 架构、CLI、构建测试与工程细节（面向开发者） |
| `build.sh` | 构建模块 zip 并将控制器 APK 内置为 `controller/MioBPF-Controller.apk`：`bash build.sh` |
| `build-controller.sh` | 构建控制器 APK：`bash build-controller.sh` |

### 2.3 当前产物（v1.1.2 已发布；v1.1.1 / v1.1.0 保留不动）

| 产物 | 版本 | SHA-256 | 大小 |
|---|---|---|---|
| `dist/MioBPF-v1.1.2.zip`（**已发布**，tag `v1.1.2`，latest） | 模块 v1.1.2 / versionCode 20261242，内置控制器 v1.1.2 / 20261242（正式签名 `dce609…26e9`） | `aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497` | 29,788,950 B |
| `dist/MioBPF-Controller-v1.1.2.apk`（本地构建、内嵌于 zip，不单独发布） | 控制器 v1.1.2 / versionCode 20261242，正式签名 | `f1d62891f58bc68cec46140b3b6f05a4791d6d5e53c2973c176427382efc406b` | 3,162,635 B |
| `dist/MioBPF-v1.1.1.zip`（上一个正式版本，保留不动，tag `v1.1.1`） | 模块 v1.1.1 / versionCode 20261241，内置控制器 v1.1.1 / 20261241（正式签名 `dce609…26e9`） | `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c` | 29,787,912 B |
| `dist/MioBPF-Controller-v1.1.1.apk`（上一个正式版本，保留不动） | 控制器 v1.1.1 / versionCode 20261241，正式签名 | `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad` | 3,162,631 B |
| `dist/MioBPF-v1.1.0.zip`（内部基线，未发布，保留不动） | 模块 v1.1.0 / 20261240，内置控制器 v1.1.0 / 20261240 | `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f` | 29,789,502 B |
| `dist/MioBPF-Controller-v1.1.0.apk`（内部基线，未发布，保留不动） | 控制器 v1.1.0 / 20261240 | `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116` | 3,162,643 B |

- v1.1.2 产物：`build/mihomoctl-arm64` 8,388,770 B，SHA-256 `d8b5a2af9b73267dea5ed7ac70518c365547ef487fced05c58d5f3f81c9bb461`；zip 19 个条目，`module.prop` / `controller/version.txt` 为 v1.1.2 / 20261242，zip 内 `controller/MioBPF-Controller.apk` 与 dist 控制器哈希一致（`f1d628…406b`），zip 内 `bin/mihomoctl` 与 `build/mihomoctl-arm64` 一致（`d8b5a2…bb461`）。构建/验签日志见被忽略的 `build/go-vet-v1.1.2.log`、`build/go-test-v1.1.2.log`、`build/gradle-v1.1.2-build.log`、`build/build-module-v1.1.2.log`、`build/controller-v1.1.2-signature-verify.txt`。已上传为 GitHub Release `v1.1.2` 唯一附件（回读见 §31.4）。
- v1.1.1 产物为 2026-12-20 晚本地构建的最终版：`build/mihomoctl-arm64` SHA-256 `1be3baff25f918b3ffa1b023be84c1256c69fc4bf082f6657dd221f004adcc0b`；zip 19 个条目，`module.prop` / `controller/version.txt` 为 v1.1.1 / 20261241，zip 内 `controller/MioBPF-Controller.apk` 与 dist 控制器哈希一致（`bb4f…`）。构建/验签日志见被忽略的 `build/build-module-v1.1.1.log`、`build/build-controller-v1.1.1.log`、`build/controller-v1.1.1-signature-verify.txt`、`build/gradle-v1.1.1-tests-lint.log`。已上传为 GitHub Release `v1.1.1` 唯一附件（回读见 §30）。
- `dist/` 自 `e0255b8` 起被 `.gitignore` 忽略、未入库；新 clone 需先 `bash build-controller.sh` 再 `bash build.sh`。
- 固定核心：`liuran001/mihomo` 提交 `319c9cd033d54082e13a4e715ba4448e9f336470`，ELF SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`（v1.1.1 zip 内 `bin/mihomo` 与真机安装后回读均为该哈希）。
- 更早的已发布版本：v1.0.27（`MioBPF-v1.0.27.zip`，29,787,213 B，SHA-256 `6c242c5c2319bfe7739084769e01a555e22fdfe5d49b633d3e9115d3954d555a`，GitHub Release `v1.0.27`，控制器为 debug 签名）。v1.1.0 从未对外发布，无 tag/Release；v1.1.1 为上一个正式版本（见上表）。
- ⚠️ 本地 `dist/MioBPF-v1.0.27.zip` 实际为 29,309,712 B、SHA-256 `d624a4e481bc01943269f530fb05665f9b5795ce5dc90317fb235faf896e9d1e`，**不是** GitHub 已发布的 v1.0.27 附件；它被 2026-12-20 18:54 的本地构建覆盖，不要当作已发布 v1.0.27 包使用（升级测试用的是从 GitHub 下载并校验的官方附件 `build/v1.1.0-upgrade-test/MioBPF-v1.0.27-github.zip`，被忽略目录）。


---

## 3. 真机当前状态（2026-12-20 20:34 只读快照）

设备：vivo V2217A（PD2217A，adb serial `10AC7C1BAW000NP`），Android 16 / SDK 36，内核 `5.10.246-gki-g02b2e21da816`，KernelSU，arm64-v8a。数据来自 `build/v1.1.1-device-test/`（20:23–20:34）；`build/v1.1.0-clean-install/` 是 v1.1.0 的上一轮实测（§29）。pid 等运行时会变化。

| 项目 | 当前值 |
|---|---|
| 模块 | **v1.1.1 / versionCode 20261241**，`/data/adb/modules/mihomo-ebpf`；`bin/mihomoctl` SHA-256 `1be3baff…cc0b`，`bin/mihomo` `d4057220…acc19`，内嵌控制器 APK `bb4f0037…82aad` |
| 控制器 App | **v1.1.1 / versionCode 20261241**，`com.miobpf.manager`；`firstInstallTime=2026-12-20 20:04:55`、`lastUpdateTime=2026-12-20 20:28:37`；签名集合 `[7b89917a]`（V2 正式签名），设备内拉回 APK SHA-256 `bb4f0037…82aad` = dist |
| 安装/升级 | 20:23 在 v1.1.0 内部构建上同签名覆盖 v1.1.1（日志：`安装内置控制器 App v1.1.1（code 20261241）` / `控制器 App 安装完成`）；最终同一 v1.1.1 版本 `ksud` 刷新模块内 APK 后经 `adb install -r -g` 安装最终控制器（版本号相同、签名同）；配置/订阅/规则哈希未变 |
| 开机自启动 | **关闭**（`config/autostart.conf=off`）；20:24:34 重启 `service.log`: `autostart disabled ... leaving core stopped`；daemon 常驻 |
| 核心进程 | **运行中**：pid 15226、`started_at=2026-12-20T12:27:30Z`、`reachable:true`；`controller_version=alpha-smart-319c9cd-ebpf`；双栈开关三次热重载（20:29:57 / 20:30:17 / 20:30:20）PID 保持 15226 |
| 出站模式 | `mode=rule`（`mihomoctl mode`）；`configured.ebpf_mode` 在 20:30–20:34 间由 `local` 变为 `hybrid` |
| 代理范围（20:34 只读） | 20:30 实测时 `shared.enabled=false`、`mode=local`。20:34 复核：`shared.enabled=true`、`mode=both`、`raw_mode=hybrid`、`data_paths=both`、`state=active`、`declared=[swlan0,ap0,rndis0,ncm0,usb0,wlan1]`、`detected=[wlan1]`、`upstream=wlan0`，`runtime_modified_at=2026-12-20T12:32:06Z`（`runtime_sha256=495f49d1…`）；这是双栈测试之后设备上发生的后续改动，热点客户端经代理本轮未实测 |
| 数据面 | eBPF inbound id=2 `mode=hybrid`、`local_data_plane=cgroup`、`shared_data_plane=packet_rewrite`、`self_bypass=userspace_socket_cookie`；双栈测试期间（20:30）为 id=1 `mode=local`、`shared.enabled=false` |
| DNS | **`dns_ipv6.enabled=true` / `ipv6=true`（20:34）**；运行时 `#PROXY` DoH 无 `disable-qtype-28=true`（`config/dns.yaml` 与 `runtime/config.yaml` 的生效 URL 过滤数为 0；仅注释中有该字样）。`probe` → `private_dns_mode: off`。切换过程见 §30 |
| 订阅 | **1 个订阅**（25 节点，`last_status=ok`，`last_updated=2026-12-20T12:06:14Z`）；名称/URL 未写入本文档；升级与双栈切换后保留 |
| 历史代理链路实测 | `build/v1.1.0-clean-install/09-proxy-path-evidence.txt`（v1.1.0）：shell UID（2000，被排除）直连 `loc=CN`；`net.quetta.browser` UID 10386 出口 `loc=SG / colo=SIN`，gstatic 204 且日志 PROXY。v1.1.1 本轮未重复做外网出口测试 |
| 根权限状态 | KernelSU App Profile 的 MioBPF「超级用户」开关为关闭（截图 `ksu-root-revoked.png`）；在此状态下 App 的双栈切换成功（§30） |
| 未复测 | IMS/VoLTE 通话与短信、Google Play 下载、分应用策略改动、节点切换、订阅更新、热点/USB 客户端实际转发、长期稳定性本轮未复测 |
### 3.1 历史快照（2026-12-18，已过时，仅供追溯）

> 以下为 2026-12-18 的旧快照（v1.0.11 时期），不再代表当前设备。旧快照列出的 `/data/local/tmp/...` 备份本轮未核对是否存在，其中可能含订阅/节点敏感信息，不得提交进公开仓库。

设备：vivo V2217A（PD2217A），Android 16 / SDK 36，内核 `5.10.246-gki-g02b2e21da816`，KernelSU，SELinux Enforcing，arm64-v8a，Wi-Fi `wlan1` 双栈。

| 项目 | 当前值 |
|---|---|
| 模块 | 设备当前运行 **v1.0.11**（versionCode 20261223），`/data/adb/modules/mihomo-ebpf`；无 `webroot`（WebUI 已移除） |
| 控制器 | v1.0.6（versionCode 7），包名 `com.miobpf.manager` |
| 核心进程 | 正在运行（09:28 快照 pid `19991`，`reachable:true`；pid 会随重启变化） |
| 开机自启动 | 关闭（`autostart.enabled=false`；重启后不会自动拉起核心，当前核心是手动 `start` 启动的） |
| 出站模式 | `rule` |
| 代理范围 | `local`（仅本机网络；验证后已恢复） |
| PROXY 当前选择 | `🇯🇵日本•移联01`（与 `proxy-groups.yaml` 的 `default-selected` 一致，属于当前启用的订阅 B）；订阅状态及选择可被 App 随时更改 |
| 私人 DNS | 此前验证为 `off`（本轮未重新核对） |
| 数据面 | `cgroup`（TC 实验已结束，未作为默认） |
| DNS 模式 / 入站旁路 | `hijack`；`bypass-rule-set: [cn_ip]` |
| Google Play 例外 | 8 条显式 PROXY 规则；6 个 Play 域名的代理 DoH `nameserver-policy`（在 `rule-set:cn_domain` 之前）；`fake-ip-filter` 不含 `cn_domain` |
| NetProxy | 此前确认已停用/模块 `disable`（本轮未复核） |
| 当前订阅 | 3 个：订阅 B（25 节点，启用）、订阅 A（40，未启用）、订阅 C（51，未启用）；`sub list` 中只有一个 enabled=true |
| WebUI | 已移除：`/data/adb/modules/mihomo-ebpf/webroot` 不存在；模块包内也无 `webroot`/`webui` 条目 |
| IMS/SIM | 此前真机验证通过（真实 VoLTE 通话、短信接收；Phone1 `IN_SERVICE`，`mIsImsRegistered='true'`，IMS network connected）；本轮未重测 |
| Google Play | 此前验证通过（Play 显式规则与海外 DNS 策略；`com.facebook.katana` 完整下载安装）；本轮未重测 |

设备上的主要备份（均可能包含配置、订阅 URL/节点信息，注意权限）：
- `/data/local/tmp/tcbackup/`（历史 TC 实验备份）
- `/data/local/tmp/playfix-backup/`（方案 A 前）
- `/data/local/tmp/playfix2-backup/`（方案 A 后、Play 规则前）
- `/data/local/tmp/playfix3-backup/`（最终 Play 验证前）
- `/data/local/tmp/v104-backup`、`v104-multi`、`v104-multi-rt`（v1.0.4 验证阶段）
- `/data/local/tmp/v106-backup`、`v106-pretest`（v1.0.6）
- `/data/local/tmp/v107-pretest`（v1.0.7）
- `/data/local/tmp/v108-pretest`（v1.0.8；目录 700 / 文件 600）

---

## 4. 历史实验（已结束，不代表当前配置）：local eBPF 数据面 `cgroup` → `tc`

> 本节保存 05:15–05:40 的 TC 实验过程，不是当前状态。用户最终选择保留 `cgroup`；后续 Google Play 修复采用 `cgroup + hijack + bypass-rule-set: [cn_ip]`，详见第 3 节与第 10 节。

### 4.1 目的

NetProxy 上游没有针对 IMS/SIM 的专门代码，主要靠：

1. 本机数据面默认 `socket_assign`（只挂默认出口接口，IMS 独立 PDN 天然不被接管）；
2. `dns_mode: respect_policy`（先应用 UID/包名策略再劫持 DNS）；
3. 通用 UID/包名排除能力（不内置电话/IMS 名单）。

MioBPF 默认是 `local.data-plane: cgroup` + `dns-mode: hijack` + `exclude-uid: [1001]`。用户要求“试试 3”，即先验证最接近上游思路的第 3 项：**把本机数据面由 `cgroup` 改为 mihomo 分叉的 `tc`（等价于 socket_assign 思路）**，看是否能在不破坏代理的前提下降低 IMS/电话流量被接管的风险。

### 4.2 设备端操作

1. 备份原配置到 `/data/local/tmp/tcbackup/`。
2. 编辑 `/data/adb/mihomo-ebpf/config/inbound.yaml`：
   ```yaml
   local:
     data-plane: tc   # 原为 cgroup
   ```
3. 执行 `mihomoctl merge`：
   - `ok: true`
   - `validated: true`
   - `warnings: []`
   - `runtime/config.yaml` 中 `data-plane: tc`
4. 执行 `mihomoctl restart --timeout 20`：
   - `ok: true`
   - `pid: 18880`
   - `rolled_back: false`

### 4.3 验证证据

- 启动日志有一条告警：
  ```text
  [EBPF] default interface unavailable; local TC eBPF interception is paused
  ```
  这是 Android 策略路由环境下，sing-tun 默认接口监视器在启动瞬间尚未拿到默认接口导致的；**后续接口监控已恢复并挂载**。
- 同一时刻的 TC 状态日志：
  ```text
  [EBPF] TC active: mode=local, network=tcp,udp, local_data_plane=tc,
  shared_data_plane=off, default_interface=, local_interface=,
  tc_listeners=[tcp4=0.0.0.0:42719, tcp6=[::]:42719,
                udp4=127.0.0.1:42719, udp6=[::1]:42719],
  tc_priority=1, local_uid_include=[], local_uid_exclude=[1001]
  ```
- `tc filter show dev wlan1 egress` 实际挂载成功：
  ```text
  filter protocol all pref 1 bpf chain 0
  filter protocol all pref 1 bpf chain 0 handle 0x5344 sb_tc_local \
    direct-action not_in_hw id 187 tag d075e75570ec0a81 jited
  ```
- mihomo API `/ebpf`：`local_data_plane: tc`、`mode: local`、`self_bypass: userspace_socket_cookie`。
- 透明代理流量：`curl https://www.google.com/generate_204` 返回 `204`，耗时约 `0.5–0.8s`。
- 启动后日志显示 `TC active`，没有再次出现 `cgroup active`，说明 cgroup 钩子已不再作为本机数据面使用（未用 bpftool 直接列举，属间接确认）。
- 内核能力已检查：`CONFIG_NET_NS`、`CONFIG_VETH`、`CONFIG_NET_CLS_BPF`、`CONFIG_BPF_SYSCALL/JIT/CGROUP_BPF` 均为 `y`，`bpf_sk_assign`、`bpf_sk_lookup_tcp` 在 kallsyms 中存在，具备 TC 数据面条件。

### 4.4 尚未完成（重要）

以下项目还没验证，不能直接把 TC 设为正式默认值：

1. **IMS/SIM 注册对比**：切换前基线为 `mVoiceRegState=0(IN_SERVICE)`、`mDataRegState=0(IN_SERVICE)`、LTE、`VOICE,SMS,VIDEO`、双卡中一张 `OUT_OF_SERVICE` 占位；切换后尚未重新抓取 `dumpsys telephony.registry` 和 radio logcat 对比。
2. **DNS 行为**：`dns-mode: hijack` 未改，fake-ip 是否仍按预期、DNS 是否泄露、被排除 UID 的 DNS 行为，尚未在 TC 下验证。
3. **IPv6 / UDP**：TC 下 IPv6 与 UDP 透明代理尚未系统验证。
4. **默认接口切换**：Wi-Fi 断开、切到蜂窝 `rmnet_data*` 时，TC 是否能自动改挂到新默认接口，尚未验证。
5. **稳定性与 SELinux**：长时间运行、netd 刷新 TC filter 后的自动恢复、SELinux denials，尚未验证。
6. **失败回滚**：TC attach 失败时是否能自动回退到可用状态，尚未验证。

### 4.5 回滚方法

如需回到已发布默认状态：

```sh
CTL=/data/adb/modules/mihomo-ebpf/bin/mihomoctl
DATA=/data/adb/mihomo-ebpf
cp /data/local/tmp/tcbackup/inbound.yaml "$DATA/config/inbound.yaml"
$CTL merge
$CTL restart --timeout 20
```

或直接把 `config/inbound.yaml` 中 `data-plane: tc` 改回 `cgroup` 后执行 `merge` + `restart`。

### 4.6 若当时验证通过的落地步骤（历史记录，未执行）

1. 修改 `module/defaults/inbound.yaml`：把 `local.data-plane` 默认值与注释从 `cgroup` 改为 `tc`。
2. 结合 NetProxy 上游结论，评估是否同步把 `dns-mode` 改为 `respect_policy` 并内置 IMS/SIM 包名排除清单。
3. 模块版本升至当时的下一版本并重跑 `bash build.sh`（实际 `v1.0.4` 用于 Google Play 修复，未切换 TC）。
4. 重跑 Go 单测与 `tests/integration.sh`。
5. 真机覆盖升级、完整验证第 4.4 节清单。
6. 更新 `README.md`、`docs/real-device-test-2026-12-18.md`，提交并推送 GitHub。

---

## 5. 已完成功能摘要

### 5.1 模块 / mihomoctl

- 固定核心与离线规则集（`cn_ip.mrs`、`cn_domain.mrs`）。
- `config/*.yaml` 作为唯一事实源，yaml.v3 Node 字段级 Patch + revisions 乐观锁。
- `app-policy.conf` 解析为多用户 UID `include-uid` / `exclude-uid`。
- 订阅：本地 file provider、`Profile-Title` 自动取名、`Subscription-Userinfo`、`sub current`、失败保留旧文件；失效节点回退 SMART。
- 订阅启用（v1.0.7 起）：全局单选、无停用；`sub use` / `sub enable` 等价，`sub disable` 已移除；首个订阅导入自动启用，已有订阅时新增默认不启用；删除后只剩 1 个且未启用时自动启用；源 `proxy-providers` 保留所有订阅定义，runtime 按 `enabled` 过滤；节点索引保留全部订阅节点并标注 `provider` / `enabled`。
- 订阅切换运行态：切换前执行一次完整 `mihomo -t` 校验；核心运行中执行 stop+start 并在失败时回滚，停止状态不启动核心。
- 开机自启动（v1.0.5）：`config/autostart.conf` 控制（文件缺失=开启）；`mihomoctl autostart [on|off]`；关闭时 `service.sh` 不拉起核心。
- `mode [rule|global|direct]`：持久化到 `base.yaml`，校验并热重载。
- `nodes preselect`：使用 `BuildFast` 跳过 `mihomo -t`，真机 `1252ms → 130–193ms`；v1.0.8 起 `proc.Start` 的 shared_state 读取和订阅回退重建也改用 `BuildFast`，带节点回退的订阅切换实测 `3948ms → 2131ms`。
- HTTPS/CA：`mihomoctl` 通过 `internal/httpc` 加载 Android 系统 CA 目录（`/apex/com.android.conscrypt/cacerts`、`/system/etc/security/cacerts`），修复规则/订阅 HTTPS 校验失败。
- YAML：`yamlutil.Marshal` 使用 yaml.v3 Node API，统一 2 空格缩进并保留注释/字段。
- 模块 WebUI 已移除（v1.0.8）：删除 `module/webroot`，安装包与安装目录均无 `webroot`；`customize.sh` 覆盖安装时清理旧残留。
- 代理范围三选项（v1.0.10）：`mihomoctl shared mode [local|shared|both]`；`local/shared/both` 映射到底层 `local/shared/hybrid`。`shared/both` 自动补齐 `shared.data-plane: packet_rewrite`、`dns-mode: hijack` 与候选下联网卡；运行中切换会热重载并重建 eBPF listener，失败回滚。详见 `docs/v1010-shared/README.md`。
- 核心 `update` / `rollback`、`diagnose` 脱敏、`probe`、`shared`、DNS 守卫等。
- Google Play 修复：默认保留 `bypass-rule-set: [cn_ip]`；新增 8 条 Play 显式 PROXY 规则和 6 个 Play 域名 `nameserver-policy`；详见 README 排障与第 10 节。
- `rules update`（v1.0.4）：校验后写 `<name>.mrs.bak` 并原子替换；被 `bypass-rule-set` 引用的规则集（当前 `cn_ip`）更新后重启核心，其他规则集热重载；失败还原 `.bak` 并拉起旧核心。停服时只替换本地文件，结果新增 `restarted` 字段。
- 选项 B 迁移（v1.0.4）：覆盖升级执行 `mihomoctl init` 时保留已有配置，仅幂等补写缺失的 Play 规则与 DNS 例外，不改已有字段；重复执行无变化。

### 5.2 控制器 App

- 当前版本：v1.0.6（versionCode 7），包名 `com.miobpf.manager`。
- NetProxy 同款四页布局：仪表盘 / 节点 / 订阅 / 设置，Miuix 0.9.4 风格。
- 仪表盘：服务开关、速率折线、CPU/内存、内网 IP/累计流量、出站模式原版下拉、当前节点；**已按用户要求删除订阅卡与顶栏刷新**。
- 设置：**代理范围三选项**（仅本机网络 / 仅热点与共享网络 / 本机网络与共享网络，Miuix `OverlayDropdownPreference`，与出站模式同款交互，对应 CLI `shared mode local/shared/both`）；分应用代理、规则集、运行环境探测、核心管理、日志、主题、诊断、关于、**开机自启动开关**。
- 节点：双列卡片、单节点延迟区点击测速、整组“测速”、单一选中框；只显示当前启用订阅的节点。
- 订阅：名称留空自动取名、用量/到期、更新/删除；**只保留“启用”，无“停用”**；已启用显示“使用中”，点其他订阅的“启用”即单选切换；切换后刷新节点列表；添加新订阅后若未启用，提示点击启用。
- 状态栏磁贴（v1.0.11 防闪烁）：SharedPreferences 缓存 `tile_running`；`onStartListening()` / `onTileAdded()` 先恢复缓存、不重置默认态；仅 state/label/图标变化时 `updateTile()`；查询失败/过渡态保留缓存；`refreshJob` 取消旧任务、`toggleJob` 防重入；App 轮询同步缓存并在启停后 `requestListeningState()`。点击启停核心，长按打开 App。证据见 `docs/v1011-tile/README.md`。
- Root 通过 `su -c mihomoctl`；实时状态与节点切换通过 mihomo 本地 API。

### 5.3 验证

- Go 单测：v1.0.11 前最后一次完整跑通过（含代理范围映射/`shared mode`、Play 规则/DNS 策略、`rules update` 重启/热重载/回滚、订阅单选、BuildFast 回退等）；`gofmt -l` 无输出。
- 控制器 JVM 单测：通过（磁贴防闪烁改动后已重跑）。
- 主机侧集成测试：2026-12-18 早前版本 75 PASS / 0 FAIL；v1.0.5 之后尚未重跑。`tests/integration.sh` 仍含 `sub disable` 步骤，需按“无停用、单选启用”更新后再运行。
- 真机报告/验收记录：
  - `docs/v104-acceptance/`、`docs/v105-autostart/`、`docs/v106-subs/`、`docs/v107-single-sub/`、`docs/v108-latency/`
  - `docs/v1010-shared/README.md`（代理范围 / hybrid 共存 / TC filter）
  - `docs/v1011-tile/README.md`（磁贴防闪烁 + 设置页入口）
  - `docs/real-device-test-2026-12-18.md`（总覆盖矩阵；热点 shared/hybrid 已记为通过）

---

## 6. 待办与未覆盖

| 优先级 | 事项 | 说明 |
|---|---|---|
| 已完成 | v1.0.4–v1.0.11 提交/推送 | 均在 `origin/main`；最新 `83ab9ae` |
| 已完成 | v1.0.9 内置控制器真机安装验证 | v1.0.10 起真机确认 `pm install` 自动安装/升级控制器 |
| 已完成 | 代理范围三选项 + hybrid 共存 | v1.0.10 真机验证；`docs/v1010-shared/README.md` |
| 已完成 | 热点/USB 客户端经代理访问 | 用户手动验证可用（2026-12-18）；内核层证据见 `docs/v1010-shared/README.md` |
| 已完成 | 磁贴防闪烁 + 代理范围移设置页 | v1.0.11 真机验证；`docs/v1011-tile/README.md` |
| 已完成 | GitHub 仓库转公开 | 2026-12-18 16:55，API 回读 `visibility=public`，无登录可访问 |
| 高 | 更新并重跑 `tests/integration.sh` | 脚本仍含 `sub disable`/多订阅步骤，v1.0.7 起已改为单选、无停用 |
| 中 | App 新增/自愈流程 UI 回归 | 新增订阅默认规则与“唯一未启用订阅自愈”在后端验证过，未单独点 App 新增对话框回归 |
| 中 | 历史多启用订阅状态 | 新版本不再产生多启用；升级前若已有多个启用，可用 `sub use <name>` 收敛 |
| 低 | 旧 `dist` 包仍含旧 WebUI | v1.0.8 已无 WebUI；旧压缩包未清理 |
| 低 | 不同版本核心更新 | 仅用同版 arm64 副本验证 update/rollback |
| 低 | bpftool 级残留检查 | 设备无 bpftool，依赖进程/端口/直连恢复间接确认 |
| 低 | TC 数据面完整清单 | 历史实验（第 4 节）未做完 IMS/DNS/IPv6/接口切换对比；当前默认仍为 cgroup，不影响发布 |

---

## 7. 常用操作速查

```sh
# 模块 CLI 路径（设备上，root shell）
CTL=/data/adb/modules/mihomo-ebpf/bin/mihomoctl

$CTL status
$CTL start --timeout 20
$CTL stop
$CTL restart --timeout 20
$CTL mode                 # 查看/切换 rule|global|direct
$CTL autostart            # 查看/切换开机自启动：on|off
$CTL shared mode          # 查看代理范围
$CTL shared mode local|shared|both   # 仅本机 / 仅热点与共享 / 两者（底层 hybrid）
$CTL shared status
$CTL shared sync          # 探测并追加下联网卡
$CTL probe
$CTL diagnose

# 节点
$CTL nodes list
$CTL nodes preselect PROXY "节点名"

# 订阅（全局单选、无停用；首个订阅导入自动启用，后续新增默认不启用）
$CTL sub add --url "https://example.com/sub" --interval 12   # 名称留空自动取名
$CTL sub list
$CTL sub current
$CTL sub use "订阅名"        # 切换为唯一启用
$CTL sub enable "订阅名"     # 与 sub use 等价
$CTL sub remove "订阅名"
$CTL sub update "订阅名"
$CTL sub update all          # 只更新已启用订阅

# 规则（cn_ip 被 bypass-rule-set 引用，更新会重启核心；cn_domain 热重载）
$CTL rules list
$CTL rules update cn_ip|cn_domain|all [--url URL] [--sha256 HEX]

# 构建
bash build-controller.sh   # 控制器 APK
VERSION_CODE=20261223 bash build.sh   # 模块 zip（内置当前版本控制器 APK）
```

切换使用 MioBPF（设备当前 NetProxy 已停用）：

```sh
netproxyctl service stop
touch /data/adb/modules/netproxy/disable
rm -f /data/adb/modules/mihomo-ebpf/disable
mihomoctl start
```

---

## 8. 安全与注意事项

- **GitHub 仓库已公开**（2026-12-18）：任何人可读代码、文档与 Release。此前仓库为私有；对话历史中曾出现过 GitHub Token，**不要写入仓库文件**，建议在 GitHub 设置中轮换该 Token。
- 公开后请避免提交：订阅 URL、节点/账号信息、设备备份、`/data/local/tmp` 导出内容。当前仓库提交前已做过 Token/私钥扫描。
- 不要修改 `.gitattributes` 中的换行规则：脚本必须保持 LF，否则 Android `/system/bin/sh` 可能执行失败。
- 模块 id 与数据路径仍为 `mihomo-ebpf`（`/data/adb/modules/mihomo-ebpf/`、`/data/adb/mihomo-ebpf/`），显示名与仓库名为 MioBPF；这是为了兼容既有安装和升级。
- 主机侧不是 Android，无法替代真机验证 eBPF attach；任何数据面改动都必须真机验证后再发布。
- `dns-mode: hijack` 在私人 DNS 为“自动”时可能出现 DoT 绕过；从“自动”改为“关闭”后需要开关一次 Wi-Fi 才立即生效。
- 模块 v1.0.8 起不再包含 WebUI；历史 `dist` 压缩包仍含旧 WebUI，不要误把旧包当作无 WebUI 版本分发。
- 设备当前开机自启动关闭；重启后核心不会自动启动，需要 App 开启或在 root shell 执行 `mihomoctl start`。
- 备份目录/压缩包包含订阅 URL、节点信息等敏感数据；保持目录 700、文件 600，**不要提交进公开仓库**。

---

## 9. 交接确认清单

接手人应先确认：

- [ ] 能访问**公开仓库** https://github.com/fuuuuckuwhobanmyacc/MioBPF；知道 v1.0.4–v1.0.11 均已推送 `origin/main`，Release 当前为 `v1.0.11`；产物为模块 v1.0.11、控制器 v1.0.6。
- [ ] 能构建模块 zip 与控制器 APK（`bash build-controller.sh` 后 `VERSION_CODE=YYYYMMDD bash build.sh`）。
- [ ] 理解稳定配置是 `cgroup + hijack + bypass-rule-set: [cn_ip]` + Play 规则/DNS 例外；TC 实验（第 4 节）已结束，不是当前状态。
- [ ] 知道模块自 v1.0.8 起无 WebUI；v1.0.9 起模块包内置控制器 APK（`controller/MioBPF-Controller.apk`），安装时按 versionCode 自动升级 App。
- [ ] 知道订阅是全局单选、无停用：`sub use`/`sub enable` 切换，`sub disable` 已移除；App 只有“启用/使用中”；节点页只显示当前启用订阅。
- [ ] 知道代理范围三选项在 **App 设置页**（不在仪表盘）：仅本机 / 仅热点与共享 / 本机与共享；CLI `shared mode [local|shared|both]`；热点客户端代理已手动验证可用。
- [ ] 知道状态栏磁贴已做防闪烁：缓存 `tile_running`、首帧不重置、无变化不 `updateTile()`。
- [ ] 知道设备当前开机自启动关闭；重启后核心不会自动启动。
- [ ] 知道订阅切换仍会做一次完整 `mihomo -t` 校验；BuildFast 优化后带节点回退切换约 2.1s。
- [ ] 知道 `/data/local/tmp/tcbackup/`、`playfix*`、`v104-*`、`v106-*`、`v107-pretest`、`v108-pretest` 等备份含敏感订阅/节点信息，**不得进入公开仓库**。
- [ ] 知道 `tests/integration.sh` 尚未按单选/无停用语义更新并重跑；Go/控制器单测已通过。

---

## 10. 历史：2026-12-18 早间 Google Play 修复与 rules update（v1.0.4 阶段）

> 本节记录 v1.0.4 定稿时的状态与验证；其中“v1.0.4 尚未刷入/提交”等描述已过时。当前状态见第 1–3 节与第 11 节。

### 10.1 最终决策与依据

- **保留稳定基线**：`data-plane: cgroup`、`dns-mode: hijack`、`bypass-rule-set: [cn_ip]`。此前 IMS/SIM 在 cgroup + bypass 下通过真实 VoLTE 通话；本轮在该基线上再次实测通话可听到声音、短信可接收。
- **Play 修复只用例外**：在 `rules.yaml` 增加 8 条 Play 调度/CDN 显式 PROXY 规则；在 `dns.yaml` 的 `nameserver-policy` 中，按顺序先为 Play 域名指定代理 DoH，再保留 `rule-set:cn_domain` 的国内 DoH。`fake-ip-filter` 不加入 `cn_domain`。
- **依据证据**：恢复 bypass 后，在固定 `🇺🇸美国•移联01` 节点下，`services.googleapis.cn` 经代理 DoH 解析为 `142.251.23.110` 等海外 IP，Play CDN 使用 `rr*---sn-vgqs*.xn--ngstr-lra8j.com` 海外节点；核心日志均命中显式规则并走 PROXY，`com.facebook.katana`（约 112.9 MB）完整下载并安装成功。
- **根因**：`liuran001/mihomo` 的 `withFakeIP` 在启用 `bypass-rule-set` 时会先解析真实 IP 并按 bypass 集合判断；若 Google 下发国内 GGC IP（例如 `58.63.233.67`、`113.108.239.131`），连接会绕过规则直连且这些节点不可达。让 Play 域名走代理 DoH、配合非送中海外节点后即可避开；若未来再次出现，README“排障”给出节点检查及临时清空 bypass 的对照方法。
- **规则更新防同步漂移**：`rules update` 对被 `bypass-rule-set` 引用的 `cn_ip` 更新后重启核心，刷新内核 BPF map；`cn_domain` 等普通规则集仍走 API 热重载。更新前写 `<name>.mrs.bak`，重启/热重载失败还原并（重启路径）再次拉起核心；停服只替换本地文件。实现见 `mihomoctl/internal/rulesx/rules.go`、`bypass.go`。
- **仓库同步范围**：`module/defaults/rules.yaml`、`module/defaults/dns.yaml`、`mihomoctl/internal/rulesx/*`、`mihomoctl/internal/configx/*`、`mihomoctl/internal/cmd/*`、`module/module.prop`、`dist/MioBPF-v1.0.4.zip`、`tests/integration.sh`、本文件、README 和真机报告；`module/defaults/inbound.yaml` 功能不变（已是 cgroup/hijack/bypass [cn_ip]）。
- **选项 B**：`mihomoctl init` 在保留旧配置的同时，仅补写缺失的 Play 规则/DNS 例外；不覆盖其他字段、重复执行无变化。模块版本已从 v1.0.3 升到 v1.0.4 并构建 ZIP。
- **验证**：Go 单测通过（含 Play 迁移幂等测试）；主机集成测试（同提交 Windows eBPF 核心、`PYTHONUTF8=1`）75 PASS / 0 FAIL；真机 Play 下载、VoLTE 通话与短信通过；日本节点下 `/dns/query` 查询 Play 域名返回 `142.251.*` 海外地址。

### 10.2 尚未完成的事项

- v1.0.4 已构建但未提交/推送、未刷入；设备上仍是 v1.0.3 的 `mihomoctl` 二进制，新的 `rules update` 重启/回滚与选项 B 迁移尚未真机执行。
- 当前 PROXY 与 `default-selected` 均为 `🇯🇵日本•移联01`；`store-selected:false` 下重启会保持日本默认节点。日本节点下 `/dns/query` 已返回 Play 域名的 142.251.* 海外地址，但尚未用日本节点重复完整 Play 下载。
- 真机 Play 完整下载验证使用 `com.facebook.katana`（当时为美国节点）；此前方案 A 曾用 `com.facebook.aura` 对照，原 `com.phoenix.read.oversea.gp` 尚未在最终配置下重新完整下载验证。

---

## 11. 2026-12-18 后续开发与验收（v1.0.5–v1.0.8）

### 11.1 版本进展

- **v1.0.5（控制器 v1.0.3）**：开机自启动开关；`config/autostart.conf`、`mihomoctl autostart [on|off]`、`service.sh` 开机检查、App 设置页开关。记录见 `docs/v105-autostart/README.md`。
- **v1.0.6**：订阅启用/单选管线；runtime 按 `enabled` 过滤 provider；节点索引包含全部订阅节点并带 `provider`/`enabled`；`sub use`；运行中切换重启核心、停止时不启动；失败回滚。记录见 `docs/v106-subs/README.md`。
- **v1.0.7（控制器 v1.0.4）**：订阅改为全局单选、无停用；移除 `sub disable`；首个订阅自动启用、后续新增默认不启用；App 订阅页只有“启用/使用中”。记录见 `docs/v107-single-sub/README.md`。
- **v1.0.8**：切换延迟优化（`BuildFast` 用于 Start 的 shared_state 与回退重建）；移除模块 WebUI。记录见 `docs/v108-latency/README.md`。
- **v1.0.4 验收补充**：HTTPS CA 加载修复（规则/订阅 HTTPS 校验）和 YAML 2 空格缩进修复；记录见 `docs/v104-acceptance/README.md`。

### 11.2 订阅当前规则（v1.0.7 起）

- 源 `proxy-providers` 保留所有订阅定义；runtime 按 `subscriptions/meta.json` 的 `enabled` 过滤；PROXY/SMART 的 `use` 只写当前启用订阅。
- App 只保留“启用”：未启用卡片显示“启用”，当前订阅显示“使用中”，没有“停用”；点其他订阅的“启用”即切换为唯一启用；节点页只显示当前启用订阅。
- 首个订阅导入自动启用；已有订阅时新增默认不启用；删除后只剩 1 个且未启用时自动启用；删除当前启用且剩余多个时不自动替用户选择。
- `sub use` 与 `sub enable` 等价；`sub disable` 已移除。App 加载到唯一未启用订阅时会自动启用一次。

### 11.3 切换延迟优化

- 之前每次切换会执行多次完整 `mihomo -t` 配置校验（切换前、节点回退后、核心启动后）；核心重启本身约 0.2 秒，命令和列表读取约几十毫秒。
- v1.0.8 将 `proc.Start` 后的 shared_state 读取和 `applySelectFallbacks` 后的重建改用 `configx.BuildFast`；仍保留切换前一次完整校验和运行中 stop+start。
- 同场景（订阅 C预选 `[Hy2]美国-11|IPV6`，切换订阅 A并回退 SMART）实测 `3948ms → 2131ms`（主机侧统计 root CLI 端到端耗时，含 adb/su 开销）。

### 11.4 模块 WebUI 移除

- 删除 `module/webroot/index.html`；`module/customize.sh` 覆盖安装时清理旧 `webroot`。
- v1.0.8 模块包和安装目录均无 `webroot`；历史 `dist` 旧包仍保留旧 WebUI。
- 根 README、`docs/handover.md`、旧 v1.0.6 报告中的 WebUI 引用已清理。

### 11.5 当前测试状态

- Go 单测（含新增订阅单选、Nodes 索引、BuildFast 回退等）通过，`gofmt -l` 无输出。
- 控制器 JVM 单测 8 项通过。
- `tests/integration.sh` 尚未按“无 `sub disable`、单选启用”更新并重跑。

---

## 12. 2026-12-18 后续开发与验收（v1.0.9–v1.0.11）

### 12.1 版本进展

- **v1.0.9（内置控制器）**：`build.sh` 读取控制器 `versionName/versionCode`，把 APK 打进 `controller/MioBPF-Controller.apk` 并写 `controller/version.txt`；`customize.sh` 安装/升级模块时按 versionCode 自动 `pm install -r -g`，同版本或更高跳过，失败不阻断模块安装。提交 `70821c1`，Release `v1.0.9`。
- **v1.0.10（代理范围三选项，控制器 v1.0.5）**：
  - CLI：`mihomoctl shared mode [local|shared|both]`；`both` → 底层 `hybrid`；`status.shared` 增加 `data_paths` / `raw_mode`。
  - `shared/both` 自动补齐 `shared.data-plane: packet_rewrite`、`dns-mode: hijack` 与候选下联网卡。
  - App 增加与出站模式同款 `OverlayDropdownPreference`（后在 v1.0.11 移到设置页）。
  - 真机：三模式切换、运行中 hybrid 热重载、`cgroup active` + `TC active: local_data_plane=cgroup, shared_data_plane=packet_rewrite` 共存、`wlan1` 上 `sb_share_in/out` TC filter。证据 `docs/v1010-shared/README.md`。提交 `0c561c1`，Release `v1.0.10`。
- **v1.0.11（磁贴防闪烁，控制器 v1.0.6）**：
  - `MioBpfTileService`：缓存 `tile_running`；`onStartListening/onTileAdded` 不重置默认态；仅 state/label/图标变化时 `updateTile()`；取消旧刷新任务、防重入；App 轮询同步缓存 + `requestListeningState()`。
  - 代理范围入口移到「设置 → 代理」，仪表盘只保留出站模式与当前节点。
  - 真机：停止/启动核心后缓存正确更新；force-stop 后打开 QS 保留缓存；设置页下拉三选项正常。证据 `docs/v1011-tile/README.md`。提交 `9abdb7b`，Release `v1.0.11`。

### 12.2 热点结论（用户确认）

- 自动化验证覆盖到内核层（hybrid 共存、TC filter、热重载）。
- **热点/USB 客户端经代理访问互联网由用户手动验证可用**（2026-12-18）。
- 文档与 v1.0.10 / v1.0.11 Release 说明已同步为“验证通过”，不再标注为未覆盖。

### 12.3 仓库可见性

- 2026-12-18 16:55：`PATCH /repos/fuuuuckuwhobanmyacc/MioBPF`，`private: false`。
- API 回读 `visibility=public`；无登录可打开仓库页（私有仓未登录会 404）。
- 公开后注意：不得再提交订阅 URL、节点信息、设备备份等敏感数据；历史 Token 建议轮换。

### 12.4 版本速查表

| 模块 | 控制器 | 要点 | Release |
|---|---|---|---|
| v1.0.8 | v1.0.4 | BuildFast 延迟优化、移除 WebUI、订阅单选 | — |
| v1.0.9 | v1.0.4 | 模块内置控制器 APK | `v1.0.9` |
| v1.0.10 | v1.0.5 | 代理范围三选项、hybrid 共存验证 | `v1.0.10` |
| **v1.0.11** | **v1.0.6** | **磁贴防闪烁、代理范围移设置页、热点验证通过、仓库公开** | **`v1.0.11`（当前）** |

当前正式产物 SHA-256：

- `dist/MioBPF-v1.0.11.zip` = `b1261b4a3b461c381e31c7f68614e39f93903e75aec107ba9551b372a4bf1b08`（39,719,223 B）
- `dist/MioBPF-Controller-v1.0.6.apk` = `1b3d5f8ea49f4ceed72eee38c24ed34b347912bec2ed53db36ba700b6cf334c2`（12,749,969 B）

---

## 13. v1.0.12 改动需求清单（6 项，已落地）

> 记录时间：2026-12-18 17:04（GMT+8）。来源：用户本轮提出的新增改动。**状态：已按确认的 v2 方案实施，结果见第 14 节；以下保留原始需求文本（含截断注记）。**
>
> 历史对照：第 5、6、7、9、11 节记录的 v1.0.11 及更早行为（订阅全局单选、启用/使用中、`sub use`/`sub enable`、切订阅会校验并重启核心）已被第 14 节实现取代。

### 13.1 重构：订阅与节点解耦（对标 NetProxy 8.6.2，毫秒级切换）

- **订阅管理页（只管源）**：移除“启用/停用”开关、“使用中”徽章及 `sub use` / `enable` / `disable` 命令；所有已导入订阅默认挂载。
- **节点页（管切换）**：顶部提供订阅切换栏（Tab/下拉），展示对应订阅专属的 `Smart · <sub_name>` 和该订阅下的节点列表（按 `cache/nodes-index.json` 的 `provider` 字段过滤）。
- **底层原生 YAML 合并规则**：
  - 每个订阅注册为 `proxy-providers.<sub_name>`（`type: file`），加 `override.additional-prefix: "[<sub_name>] "` 防重名冲突（UI 展示可隐藏前缀）。
  - 自动为每个订阅生成专属 `Smart · <sub_name>` 子组（`type: smart`、`use: [<sub_name>]`、`lazy: true` 避免未选中订阅后台测速、默认带 `exclude-filter` 与 `empty-fallback: REJECT`）。
  - 顶层 `PROXY`（`type: select`）包含 `DIRECT` + 全部 `Smart · <sub_name>` + 全部订阅的 `use` 列表。
- **切换策略**：日常切订阅/切节点统一只需一次 `PUT http://127.0.0.1:9090/proxies/PROXY`（~10–20ms，零重载、不碰 eBPF）；仅在新增/删除/重命名订阅时更新 `runtime/config.yaml`（优先 `PUT /configs?force=true`，失败回退 restart）。删除/重命名当前选中订阅时，`default-selected` 自动更新或回退至首个可用 `Smart · <sub_name>` / `DIRECT`。

### 13.2 新增：订阅更新方式 3 档开关（自动 | 直连 | 代理）

- `subscriptions/meta.json` 新增 `update_mode`（`auto | direct | proxy`，默认 `auto`）与 `last_update_mode`。
- `auto`：先直连，仅遇网络/TLS/超时错误且核心运行时改走本机 `127.0.0.1:<mixed-port>` 重试一次（401/403/404、空节点、YAML 错误不重试）。
- `direct`：强制 `tr.Proxy = nil`（若 eBPF 劫持 UID 0 再补 `SO_MARK` 绕过）。
- `proxy`：强制走本机 mixed-port；核心未运行时直接报错，不自动拉起也不静默退回直连。
- UI 加 3 选 1 分段开关；CLI 支持 `sub add/edit --update-mode` 与 `sub update --mode` 单次覆盖。

### 13.3 新增：完整订阅管理（对齐最新 NetProxy，移除更新历史）

- `meta.json` 补齐 `source_type`、`url`、`auto_update`、`update_interval_hours`（1–720h）、`filter`、`exclude_filter`、`headers_file`（0600 权限不进命令行）、`userinfo`、`last_updated`、`last_status`、`last_update_mode`、`last_error`。
- 不保留订阅更新历史：不建 `history` 数组或历史文件；更新成功时置 `last_status: "ok"` 并清空 `last_error: ""`，排障过程统一写入受轮转控制的运行日志。
- `mihomoctl sub` 补齐 `add / edit / update / remove / list / get`（改 url 不删现有节点缓存；重命名原子同步 `providers/`、`meta.json`、组引用和 `nodes-index.json`）。
- UI 列表卡片展示流量/到期/更新模式/状态；新增与编辑复用表单，底部提供「保存」与「保存并更新」（停服点保存绝不启动核心）。

### 13.4 优化：节点切换与停服预切换延迟

- **运行时切换**：直走本机 `PUT /proxies/PROXY`（不绕 su、不跑 merge / `mihomo -t`），UI 乐观更新，后台异步防抖回写 `default-selected`，不触发全量刷新。
- **停服预切换**：`mihomoctl nodes preselect` 仅查 `cache/nodes-index.json` + yaml.v3（2 空格缩进）轻量 Patch `default-selected`，移除热路径里的 merge 与 `mihomo -t`，统一延迟到点击「启动服务（start）」时执行一次；UI 加防抖只落最后一次点击。

### 13.5 优化：过滤 Smart 组中的假信息节点

- 每个 `Smart · <sub_name>` 组默认配置原生 `exclude-filter`（节点页 UI 可按需同步过滤）：

  ```regex
  (?i)(剩余|流量|到期|过期|套餐|官网|网址|公告|通知|客服|重置|订阅|失联|防走丢|频道|群组|Telegram|expire|traffic|reset|website|official)
  ```

- 特定机场的冷门提示词通过订阅编辑表单的 `exclude_filter` 按需补充。

### 13.6 治理：控制 App 体积（144MB）与日志轮转

- 用 `du -sh` 确认占用来源是 App 本体（APK/oat/lib）还是用户数据（files/logs/cache）。
- 日志轮转：单日志文件硬上限（如 2–5 MB）、最多保留 3 份，清理临时诊断包；日常 mihomo 日志级别默认设为 `warning` 或 `info`（非排障不开 `debug`）。
- APK 瘦身（如占用在本体）：切 Release + R8（`isMinifyEnabled` / `isShrinkResources`），仅保留 arm64-v8a，检查 assets 未误塞大文件（如二进制/规则库），做

> 注：第 13.6 节最后一条在需求原文中截断于“做”字，其余内容待用户补充。

---

## 14. v1.0.12 实现与真机验证（2026-12-18）

### 14.1 版本、产物与发布状态

- 模块 **v1.0.12**（versionCode `20261224`），控制器 **v1.0.7**（versionCode `8`，R8 Release）。
- 本地产物（尚未提交/推送/发 Release；当前远端仍为 v1.0.11 / 控制器 v1.0.6）：
  - `dist/MioBPF-v1.0.12.zip`：29,336,462 B，SHA-256 `292ca4a138638fbe62b5a0537506487615d896c6af73a4a4745082dc6f302345`
  - `dist/MioBPF-Controller-v1.0.7.apk`：1,503,435 B，SHA-256 `cbbc4eb38a8105844c7696cdefe37bccacceace507f52f5baa23a9a08e98f8ff`
- `build-controller.sh` 默认版本名改为从 `controller/app/build.gradle.kts` 读取；`build.sh` 仍按现有流程读取模块/控制器版本。

### 14.2 实现摘要

1. **订阅/节点解耦**：`subscriptions/meta.json` 升到 schema 2，移除 `enabled`、`sub use/enable/disable`；`configx/subgroups.go` 在合并时按 meta 动态生成全部 `proxy-providers.<sub>`（file + `override.additional-prefix: "[<sub>] "`）、每订阅 `Smart · <sub>`（smart、use、lazy、empty-fallback REJECT、原生 filter/exclude-filter）和顶层 PROXY（DIRECT + 全部 Smart + 全部订阅的 use）。运行时切订阅/节点由 App 直接 `PUT /proxies/PROXY`，乐观更新 + 400ms 防抖轻量 `nodes preselect` 回写 `default-selected`；不再调用 root CLI、merge、`mihomo -t`。
2. **更新方式三档**：meta 增 `update_mode`（默认 auto）与 `last_update_mode`（实际 direct/proxy）；`httpc.New` 支持 direct 的 `tr.Proxy = nil` 与显式本机 mixed-port proxy；auto 仅对网络/TLS/超时错误且核心运行时重试一次，HTTP 状态错误、空节点、YAML 错误不重试；proxy 在核心未运行时报 `core_not_running`，不自动启动、不退回直连；`sub update --mode` 单次覆盖。base 默认并迁移 `mixed-port: 7890`。直接模式已验证在当前真机无需 SO_MARK；Linux dialer 保留 `MIHOMO_DIRECT_SO_MARK` opt-in hook，未猜写 mark 值。
3. **完整订阅管理**：新字段 `source_type`、`url`、`auto_update`、`update_interval_hours`（1–720）、`filter`、`exclude_filter`、`headers_file`、`last_updated`、`last_status`、`last_update_mode`、`last_error`、`userinfo`；无 history 数组/文件。旧内联 headers 迁移到 `subscriptions/headers/<name>.json`（0600），新 headers 经 `--headers-file`/`--headers-stdin` 提交，值不进入命令行。`sub add/edit/update/remove/list/get/current`；`edit` 改 url 不删缓存，rename 按事务同步 provider/headers/meta/组引用/index 并在失败时回滚；删除/重命名当前选中订阅按约定回退或映射到 Smart 组。更新成功 `last_status=ok`、`last_error=""`；排障写 `data/logs/mihomoctl.log`。
4. **切换延迟**：`nodes preselect` 只读 index + `config/proxy-groups.yaml` yaml.v3 Node Patch，并轻量同步 index 的 `default_selected` 与 revisions，不改 runtime、不启动/重载核心。停服点击只在 `start` 前经防抖落最后一次；`proc.Start` 每次停服启动执行一次完整 `Build + Commit`（`mihomo -t` 一次）。结构变更（add/remove/rename/filter）仍走完整 Build/Commit，运行中优先 `PUT /configs?force=true`，失败回退 restart，再失败回滚快照并恢复旧核心。
5. **Smart 过滤**：默认 `exclude-filter` 为第 13.5 节正则；用户 `exclude_filter` 以非捕获分组追加，`filter` 正向过滤也传给 Smart 组；add/edit 校验正则。`nodesx` 用带前缀 effective name 为 key、`display_name` 去前缀、`provider` 订阅名、`excluded` 标记；节点页按 provider 过滤并隐藏 excluded，标题隐藏 `[<sub>] ` 前缀。
6. **体积与日志**：
   - `controller/app/build.gradle.kts` 打开 R8 `isMinifyEnabled/isShrinkResources`，新增 `proguard-rules.pro`，abiFilters 仅 `arm64-v8a`（4 ABI 的 37KB 小库降为单 ABI；主因不是 native）。
   - 新增 `internal/logx`：4MiB 单文件硬上限、active+.1+.2 共 3 份；`mihomoctl __logpipe` 由 `proc.startOnce` 通过管道连接 mihomo stdout/stderr，长期运行也会在写入时轮转；`service.sh` 的 `log/run_logged` 轮转 `service.log`；`diagnose` 写新包后清旧 `diagnose-*.json`，init 升级清残留；App 复用并清理诊断缓存文件。默认 `log-level: info` 未改成 debug。
   - **真机 A/B（`du -sh` + `cmd package get-package-storage-stats`）**：
     - 升级前（控制器 v1.0.6）：系统设置显示总 143.95MB / 应用 143.51MB；StorageStats `code=143,513,088 B`、`apk=12,749,969`、`dexopt artifacts=66,137,396`、data=438,272、cache=417,792。`du` 实际 `/data/app/...` 75.3MiB（78.96MB）；系统 `code` 与 apk+dexopt 相差 64,625,723 B，实际磁盘并无对应第二份文件（按 OAT 精确大小全盘仅一份）。APK 解压 47.65MB，其中 3 个 DEX 47.36MB；`isMinifyEnabled=false/isShrinkResources=false`。ART bg-dexopt(speed-profile) 生成 vdex 47.87MB、odex 16.20MB、art 2.07MB，共 66.14MB。
     - 升级后（控制器 v1.0.7 R8）：APK **1,503,435 B（1.50MB**，-88.2%），DEX 解压 **2.92MB**（单个 classes.dex）；设备 StorageStats `code=10,589,696 B`、`apk=1,503,435`、`dexopt artifacts=9,043,064`、data/cache 未变；`du -sh` App 安装目录约 **10MB**（升级后安装目录下 base.apk + oat/arm64 文件已重算；此时 `code` 与 apk+artifacts 基本相符，先前多出的 64.6MB 统计虚增消失，进一步说明那不是实体占用）。`assets` 仅 baseline.prof/profm（约 7KB），无大文件；native 仅 `arm64-v8a/libandroidx.graphics.path.so` 10KB。

### 14.3 本地与真机验证记录

- Go：`go test ./...` 通过；新增单测覆盖迁移/headers、overlay/fallback、带前缀节点过滤索引、direct/proxy/auto 错误分类（含 401/403/404、空节点、YAML 不重试、核心停不重试）、preselect 轻量语义、logx 硬上限/3 份/超大单次写入、默认选择迁移等；`gofmt -l` 无输出。
- Gradle：`:app:testDebugUnitTest :app:assembleRelease` 通过；R8 产物真机启动与页面回归通过。
- 主机冒烟（真实 `mihomo-windows-amd64-compatible.exe`，alpha-smart-319c9cd-ebpf）：init/add 的生成配置通过 `mihomo -t`；节点页组 PROXY + Smart · demo；preselect 后 runtime 文件哈希不变；start 只构建一次并健康；API 切 `Smart · demo`/带前缀节点/PROXY 返回 204 且不重启；edit filter/rename/remove 后组/默认选择正确回退；temporary subscription 的 `sub update --mode proxy` 成功且 `hot_reloaded=true`、meta.update_mode 不变。
- 真机（vivo V2217A，Android 16，KernelSU，arm64）：
  - 先备份：设备 `/data/local/tmp/miobpf-pre-v1012-data.tar` + `miobpf-pre-v1012-mihomoctl`；本地 `build/device-backup-v1011/`（含 `status-before.json`，敏感文件，仅构建缓存，不进仓库）。
  - `ksud module install /data/local/tmp/MioBPF-v1.0.12.zip` → customize 自动安装控制器 v1.0.7 / code 8 → 重启后活动模块二进制 SHA-256 与本地一致，`modules_update` 清空。
  - 迁移：meta schema 2、3 个旧订阅全部 mounted（`update_mode:auto`、interval 24、status ok，无 enabled）；runtime：`mixed-port: 7890`、3 个 Smart 组、3 个 `lazy: true`、3 个 `empty-fallback:REJECT`、3 个 prefix、3 个 exclude-filter，无旧全局 SMART。旧默认选中节点成功映射为 `[订阅 B] 🇯🇵日本•移联01`（迁移后首启仍为该选择）。
  - 运行态（adb forward + 本机 HTTP 调 device 127.0.0.1:9090）：切 `Smart · <sub>`、带前缀节点、DIRECT 的 PUT 返回 204，时长 **6.7–16.1ms**（3 次样本）；核心 PID 8325 前后不变，`runtime/config.yaml` SHA-256 前后不变，最后恢复原选择。
  - 节点页实际 UI：三个订阅 Tab、对应 Smart 组与节点列表、节点标题无 `[sub] `；点另一订阅 Tab → PROXY.now=该 Smart 组且后台回写 `default-selected: Smart · <sub>`；点具体节点 → PROXY.now=带前缀节点、PID 8325 不变、runtime 文件哈希不变、约 1 秒后源 proxy-groups 的 default-selected 已回写该节点。停服保存表单（更新方式切回自动）后核心仍 stopped，随后恢复原默认节点并 `start` 成功，最终 PID 19619、运行中可达、PROXY.now 恢复原节点，三个订阅 `update_mode=auto`。
  - 临时本地订阅（adb reverse + tests/http_server.py）：运行中 add → hot_reloaded=true；`sub update __devtest__ --mode proxy` → ok/hot_reloaded=true/last_update_mode=proxy/update_mode=direct 不变；`--mode auto` → direct 成功；remove → hot_reloaded=true、restarted=false；全过程 PID 8325 不变，随后临时订阅/临时 headers 文件清理，真实订阅未被改写。
  - `sh -n` 检查新 `service.sh`、`dns-guard.sh`、`uninstall.sh` 通过；重启后日志目录仅 mihomo.log / mihomoctl.log / service.log，旧诊断包已清理；logpipe 进程存在，mihomo.log 持续增长但在 4MiB 阈值内（18:19 快照 3,518,914 B）；轮转边界由单测验证。`mihomoctl.log` 仅含脱敏后的临时测试更新事件。
  - 实际 UI 截图与过程材料保存在本地 `build/device-test/`（app-dashboard-final.png、app-nodes-switched.png、app-subscriptions.png、app-sub-edit-bottom.png 等；均为构建缓存，不进入仓库）。

### 14.4 已知边界/后续

- **发布状态（后续更新）**：v1.0.12 当时尚未 commit/push/Release；这些改动已随 v1.0.14 一并推送并发布，见第 16 节。公开仓库不得提交备份、订阅 URL、节点或 headers。
- **auto_update 未做后台定时调度器**：按确认 v2 方案，本轮只落 `auto_update/update_interval_hours` 字段、表单、CLI 校验与展示；没有到点自动拉取任务。
- **`tests/integration.sh` 已按新语义改写但本次主机环境没有 bash/WSL，未实际执行整脚本**；等价的主机冒烟（真实核心）与真机验证已如上完成。CI/有 bash 的开发机需补跑并确认。
- 直接模式 SO_MARK 仅保留 opt-in `MIHOMO_DIRECT_SO_MARK`；当前真机 temp sub direct 拉取成功，未观察到 UID 0 被劫持，故未启用/硬编码任何 mark 值。
- 正常新增/删除/重命名结构变更若 `PUT /configs?force=true` 失败会回退 stop/start；若回退也失败，事务快照恢复并尝试拉起旧核心（`Start(SkipMerge=true)`）。旧自定义组若引用已移除的全局 `SMART` 将无法通过 `mihomo -t`，需要手工改指向 `Smart · <sub>`（默认配置已无该引用）。
- 升级时 `init` 迁移会补 `mixed-port: 7890`（已有值不覆盖）并重建一次 runtime；之后日常切换不再写 runtime。

---

## 15. v1.0.13 修复与订阅编辑页重做（2026-12-18）

### 15.1 版本、产物与状态

- 模块 **v1.0.13**（versionCode `20261225`），控制器 **v1.0.8**（versionCode `9`，R8 Release）。
- 本地产物（尚未提交/推送/Release；远端仍为 v1.0.11）：
  - `dist/MioBPF-v1.0.13.zip`：29,343,239 B，SHA-256 `0312bed0c24264b1295af504a6cb1e4135ce5f9be8cede6b74406cb9e47b32d9`
  - `dist/MioBPF-Controller-v1.0.8.apk`：1,519,119 B，SHA-256 `131e0874a27bee92de8c3c2038bf3322ddddf092b3d2efb3b6eb8e6893e0cb43`
  - `build/mihomoctl-arm64`：7,471,264 B，SHA-256 `d720804d9fcfc2cc45bb1f2ad2af4ce9d0e05f539593465a88c9a0d8ff2c57d4`
- 当前真机（vivo V2217A）：控制器 1.0.8 / code 9、模块 v1.0.13 / code 20261225，设备上的 CLI/APK 哈希与上一行一致；核心运行中 PID 14453、可达；当前 PROXY/default-selected = `Smart · 订阅 B`；三条真实订阅 `update_mode=auto`、`auto_update=true`、间隔 6/12/24h、last_status=ok。临时 UI 订阅、临时 headers 文件、adb reverse/本地 HTTP 服务器均已清理。
- 本轮因为 `mihomoctl __logpipe` 运行时占用旧二进制，采用 `mihomoctl stop` → 拷贝新二进制/APK/版本信息 → `adb install -r` → 新 CLI `init`（重建 runtime）→ `start` 的真机覆盖流程，未整包刷入 v1.0.13 ZIP、未重启手机。

### 15.2 根因与实现

1. **直连更新被 eBPF 再次接管**：`tr.Proxy=nil` 只去掉了 HTTP 代理。固定 mihomo 分叉的 eBPF `base_bypass` 只支持 socket cookie、UID 策略、端口，不实现 SO_MARK；旧 `local_uid_exclude=[1001]` 未排除 `mihomoctl` 的 UID 0，故所谓 direct 读取仍按 Match→PROXY 走当前节点，只有 PROXY 本身选 DIRECT 才“看起来正常”。修复：`apppolicy.Apply`（`internal/apppolicy/apppolicy.go`）无论策略为空或黑白名单，都向 `local.exclude-uid` 注入 UID 0（排序去重，保留 1001 等原有 UID），`Resolution.ExcludeUID` 同步报告；`cmd init` 只要已有 runtime 就无条件完整 Build/Commit，升级无需等 meta schema/端口变化；删除了无效的 `httpc.Options.DirectMark`、`dial_linux.go`、`dial_other.go`、`MIHOMO_DIRECT_SO_MARK`。eBPF 仍是 `local_uid_exclude=[0,1001]`，这会让 **所有 UID 0 的流量**绕过本地接管（主要是 root CLI/daemon；普通 App 与 DNS 劫持逻辑不受影响），这是该分叉下无 SO_MARK 时的取舍。`go test` 新增 `TestApplyAlwaysExcludesRootUIDForDirectCLI`。
2. **proxy 失败是当前节点可达性，不是 mixed-port 失效**：`subx.fetch` 的 `proxy` 仍严格走本机 mixed-port → 规则 → 当前 PROXY，不静默直连；`UpdateModeProxy` 和 `auto` 二次失败文案现在明确提示当前 PROXY 节点可能不可达，建议切节点/DIRECT 或改用 auto/direct。真机同一命令在某一订阅 Smart 组下 EOF、另一订阅 Smart 组成功；`--mode` 单次覆盖不改 `update_mode`（已查测试）。
3. **Smart 假节点漏网**：原 `DefaultExcludeFilter` 未覆盖 `tg群` 及 `-----VIP CN-国内免流区-----` / `-----VIP国外免流区-----` 占位分组；`configx/subgroups.go` 追加 `群|tg群|t\.me/|电报|国内免流区|国外免流区|VIP群|[-—━─═]{3,}`。`subgroups_test.go` 回归测试列出真实残留名和合法真实节点，避免误杀。重建 runtime 后真机 API 核验：订阅 A 40→33（排除 7：剩余流量/套餐到期/无网更新订阅/官网/tg群/2 个 VIP 占位标题）、订阅 B 25→22（排除 3：剩余/重置/到期）、订阅 C 50→46（排除 4：剩余/到期/连不上时更新订阅/官网）；三组 `all` 内假信息、占位分隔标题匹配数 0，且重启核心后仍为 0。
4. **节点页 DIRECT 重置 Tab**：旧 `displaySub = activeSub ?: subNames.firstOrNull()` 在 `proxyNow=DIRECT` 时 `activeSubscriptionFor` 返回 null 即跳第一。`NodesScreen.kt` 新增 `rememberSaveable viewedSub` 独立保存当前浏览订阅；`LaunchedEffect(subNames, activeSub)` 仅在 viewedSub 无效/需要跟随非空 activeSub 时同步，activeSub 变 null（DIRECT）不清空；Tab 点击先设 viewedSub 再按需 `selectProxy(Smart · sub)`。同时删除 Tab 下两行 Smart 提示（测速状态行一并移除，只保留右上角测速按钮文字）和 `nodes_smart_tip`/`nodes_preselect` 字符串。
5. **订阅编辑改为 NetProxy 风格全屏二级页**：删除 `SubscriptionsScreen` 的 `SubscriptionEditorDialog` 与弹窗状态；`MainActivity.Route` 增 `data class SubscriptionEdit(name)`，订阅页 `+` 传空名、卡片“编辑”传名称，`push` 全屏 `SubscriptionEditorScreen`（返回/系统 Back 丢弃未保存）。新文件 `feature/subscriptions/SubscriptionEditorScreen.kt`：`BlurredBar + AdaptiveTopAppBar` 左返回、右唯一 ✓（contentDescription 保存并更新；保存中换加载圈并禁用），无底部保存/取消按钮；`LazyColumn` 按「基本信息（名称/URL/更新间隔下拉/自动更新开关/更新方式下拉）→ 筛选与连接（只包含/排除）→ 高级请求设置（headers 多行）」分组。没有新增 UA/HWID/超时/TLS 忽略等后端未支持字段。
6. **唯一“保存并更新”流程与 headers 回填**：`AppViewModel.saveAndUpdateSubscription` 取代 `saveSubscription(alsoUpdate)`；新增 `sub add` 本身已下载/校验，直接算保存并更新；编辑 `sub edit` 成功后总是 `sub update`。保存成功但更新失败时保留在编辑页并显示失败信息，`onResult(savedName,false)` 让页面同步改名后的 name；成功则回退列表并提示“已保存并更新：<name>”。`subx.HeadersForEdit` + `sub get` 的私有 `subEditorView.headers` 为编辑页回填 map（`sub list`/add/edit 响应仍脱敏）；`SubInfo.headers` 解析并在 UI 按 `Name: Value` 多行输出/提交，空内容走 `--clear-headers`。集成脚本 `tests/integration.sh` 中旧“get 永不输出 headers”断言已改为 get 私有 headers/list 仍脱敏，并做 `sh -n` 静态检查（整脚本未跑）。

### 15.3 验证记录

- Go：`gofmt -l .` 无输出，`go test -count=1 ./...` 全通过（含新增 apppolicy/UID0、subgroups 假节点正则回归；原 14 节测试通过）。
- Gradle：`:app:testDebugUnitTest :app:assembleRelease` BUILD SUCCESSFUL；R8 APK 1,519,119 B，较 v1.0.7 1,503,435 B 略增（新编辑页）。
- 真机直连/代理：
  - 新核心启动日志 `local_uid_exclude=[0,1001]`（旧为 [1001]）。
  - PROXY=Smart·订阅 B（非 DIRECT）时 `sub update 订阅 A --mode direct` 和 `--mode auto` 均 ok，操作日志记 `mode=direct`；10:43:52–10:44:16 测试段核心日志中没有该源 `129.151.144.69:35119` 的新 `PROXY[...]` 接管记录（旧 18:34 失败时段有）。最新复测同源 direct 也通过。
  - 同源 `--mode proxy` 在订阅 B Smart 下失败：`proxy update through local mixed-port failed (the current PROXY node may be unable to reach the subscription source; switch node/DIRECT or use auto/direct): ... EOF`；切订阅 C Smart 后同命令 ok；再 API 恢复 DIRECT 后 ok。说明 proxy 只是默认跟随当前节点，不是死代码。
- 真机 Smart 实际成员（重启后 + 临时订阅清理后两次）：上述 33/22/46，`dummy_left=[]`；`/providers/proxies` 查询 raw provider 仍含 7/3/4 条假节点，说明是真被 Smart 排除而非源已消失；节点页当前订阅只显示有效节点（订阅 C第三 Tab 截图无假信息行）。节点页已无 Tab 下说明文字。
- 真机 UI（截图在 `build/device-test/v1013-*.png`，含真实订阅 URL 的截图仅本地构建缓存，不提交）：
  - 第三订阅订阅 C页点 DIRECT：Tab 仍高亮订阅 C，DIRECT 卡高亮、Smart 卡取消；回节点页无 Smart 说明。
  - 订阅列表点订阅 A“编辑”进入全屏“编辑订阅”二级页，右上 ✓ 可用、无底部按钮、无弹窗；下拉“更新方式”可选自动/代理/直连并回显；将更新方式改直连保存 → 列表提示“已保存并更新：订阅 A”，操作日志 10:48:43Z `mode=direct ok`，`updated` 变为 18:48；随后 CLI 把更新方式恢复为测试前界面值 auto。
  - `+` 打开同页“添加订阅”：空名称/URL、默认 24h/自动更新关闭/更新方式自动；填 `__ui_add__` + 本地 adb reverse 测试 URL 后 ✓ 直接添加成功（2 节点、last_update_mode=direct、列表回显），说明新增路径复用同页且 `sub add` 内建首拉。
  - headers：通过 CLI add 临时订阅 `__ui_headers__`（`X-Ui-Check: header-value-713`，0600 输入文件）→ `sub get` 返回私有 headers、`sub list` 不含值；打开其编辑页，多行 headers 区回显 `X-Ui-Check: header-value-713`（截图 `v1013-editor-headers.png`）。两条 `__ui_*` 临时订阅随后已删除，真实订阅不受影响。
  - 旧按钮/弹窗确认：`SubscriptionsScreen.kt` 不再引用 `saveSubscription` 或 `SubscriptionEditorDialog`；主源码搜索 `nodes_smart_tip|nodes_preselect` 无引用；编辑页截图为单一顶栏勾选。

### 15.4 已知边界 / 后续

- **发布状态（后续更新）**：v1.0.13 当时尚未 commit/push/Release；这些改动已随 v1.0.14 一并推送并发布，见第 16 节。公开提交仍不得带入 `build/` 的订阅 URL、headers 和截图。
- 未整包刷入 ZIP 或重启手机；已真机手工替换活动模块文件 + 新 CLI init/start 验证。需要发布前，按既有 `ksud module install` + 重启流程再跑一次即可。
- `auto_update` 仍只保存/展示/校验，没有后台定时调度器。
- `proxy` 模式无法绕过出口节点自身不可达；本机混合端口路径已验证。若以后要从代码上自动换节点/回退直连，需要另行确认新语义（本轮明确不做）。
- 加入 UID 0 到 eBPF `exclude-uid` 使所有 UID0 流量绕过本地接管，这是固定分叉不支持 SO_MARK 的已知取舍；如要最小权限替代，需要引入专用 helper UID 或扩展核心，非本轮范围。
- `tests/integration.sh` 仅 `sh -n` 静态检查，缺失 bash 主机未整跑；新 UID0 bypass 的主机/设备验证已做。

---

## 16. v1.0.14 编辑页与订阅页顶栏 UI 优化（2026-12-18）

### 16.1 版本、产物与设备状态

- 模块 **v1.0.14**（versionCode `20261226`），控制器 **v1.0.9**（versionCode `10`，R8 Release）。
- `dist/MioBPF-v1.0.14.zip`：29,343,132 B，SHA-256 `e3a1a742871cdd8a19f1aab52b7f10a8439a612507a676ffd5483c489287948a`
- `dist/MioBPF-Controller-v1.0.9.apk`：1,519,111 B，SHA-256 `a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`
- `build/mihomoctl-arm64` 未变：7,471,264 B，SHA-256 `d720804d9fcfc2cc45bb1f2ad2af4ce9d0e05f539593465a88c9a0d8ff2c57d4`；ZIP 内 CLI/控制器 APK 已核对与上述独立产物一致，module.prop/controller version.txt 为 v1.0.14/1.0.9。
- 真机手工同步活动模块 `controller/MioBPF-Controller.apk`、`controller/version.txt`、`module.prop`（`mihomoctl` 未变，故核心 PID 14453 保持，未重启）；`adb install -r` 成功。当前三条真实订阅：`订阅 A auto/6h`、`订阅 B auto/12h`、`订阅 C auto/24h`，`auto_update=true`、last_status=ok；PROXY 仍为 `Smart · 订阅 B`。

### 16.2 实现

1. `SubscriptionEditorScreen.kt`：
   - 请求头框 `minLines 3→1`、`maxLines 8→6`；空/单行只占一行，内容多条时随行数增高，最多 6 行内部滚动。
   - `strings.xml` `subs_form_headers` 缩短为「自定义请求头（每行 Name: Value）」，避免标签折两行。
   - `LazyColumn` bottom padding `24→8dp`、verticalArrangement `10→6dp`、基本信息标题 top `6→2dp`、筛选/高级标题 top `8→2dp`；URL 框仍 `minLines=2,maxLines=4`。其他字段和保存/更新逻辑未改。
2. `SubscriptionsScreen.kt`：
   - 顶栏 `AdaptiveTopAppBar.actions` 在 `+` 左侧增加 `Icons.Rounded.Refresh` `IconButton`，`contentDescription=更新全部`；`state.subs.isNotEmpty()` 时显示，`enabled=!state.busy`，busy 时用 muted tint；空列表只剩 `+`。
   - 删除原列表里单独占一行的「更新全部」`TextButton` 行；onClick 仍调用 `viewModel.updateSubscription("all")`。
3. 版本：`module/module.prop` 与 `controller/app/build.gradle.kts` 递增；本轮无 mihomoctl/Go 行为改动，未重编 Go 二进制。

### 16.3 验证

- Gradle：`:app:testDebugUnitTest :app:assembleRelease` BUILD SUCCESSFUL（R8 产物大小 1,519,111 B）。Go 代码未改，沿用 15 节全通过结果；本轮无 Go 改动。
- 真机（vivo V2217A 1080×2400）：
  - 冷启动后订阅页顶栏：右起 `+`，其左为圆形刷新箭头图标；原「更新全部」文字行消失，首张订阅卡上移。
  - 点订阅 A「编辑」→ 全屏编辑页首屏：从「编辑订阅」标题到自定义请求头单行框底边、底部留白全部可见（截图 `build/device-test/v1014-editor-empty.png`）；无需滚动，无底部按钮。
  - 在编辑页临时键入 4 行 `X-One:one` / `X-Two:two` / `X-Three:three` / `X-Four:four`（不保存）：输入框按 4 行增高（截图 `v1014-editor-multiline.png`），再按系统 Back 返回丢弃；`sub get 订阅 A` 的 headers 仍为空，name/mode 未变。
  - 返回订阅页点顶栏刷新图标：截图 `v1014-after-refresh.png` 显示按钮/卡片进入 busy（刷新图标 disabled、卡片按钮变灰）；随后 mihomoctl.log 新增 11:00:22Z 订阅 A、11:00:24Z 订阅 B、11:00:27Z 订阅 C三条 `mode=direct result=ok`，`sub list` 三条 last_updated 同步、last_update_mode=direct、last_status=ok。说明图标就是原 update all 功能。
- 源码查漏：`SubscriptionsScreen.kt` 不再含 `subs_update_all` 的 TextButton 调用（仅剩新 Icon 的 contentDescription 与字符串资源）；`SubscriptionEditorScreen.kt` 头字段为 `minLines=1,maxLines=6`。

### 16.4 README 与发布提醒（重要）

- 复盘：用户所说“已修改的 README”就是本地 `main` HEAD `fab4b431ac093a5036a435fe054f7ed2d6735a66`（提交说明 `docs: rewrite README as product feature intro, add development guide`，README blob `90f94f060f65194124035f37d31bb18a946ccd01`），字节内容与 `raw.githubusercontent.com/.../main/README.md` 的 7515-byte/4448-char 文本一致（SHA-256 `da16c3766738908b2e8aa51ee6fb49679b7920d4860538fab45e92c567de7828`）。之前看到版本号仍写 v1.0.11 就误判为旧稿，实际这就是用户的“产品功能介绍”新版；抓取副本 `build/remote-README.md` 与 HEAD 一致。
- 已在用户新版 README（HEAD）上**增量合并**，不采用此前基于旧结构的本地草稿：保留“功能特性 / 界面速览 / 快速开始 / 功能说明 / 命令行 / 下载 / 兼容性 / 构建 / 文档 / 致谢”原结构，更新 v1.0.12–v1.0.14 的订阅/节点解耦、三档更新模式、UID0 直连修复、Smart 假信息规则、全屏编辑页、顶栏刷新图标与 v1.0.14/v1.0.9 产物哈希；并修复几个 Markdown 列表缩进与 `VERSION_CODE=20261226` 构建示例。`git diff HEAD -- README.md` 应只显示上述增量改动。
- **已提交、推送并发布**：`84351e9ca7c4ca5f9c9a4a23c9aa54fe0b8af0b8`（`MioBPF v1.0.14: sync latest module, controller and docs`）和 `bb880a4fccbbe60e32cd50f7c7c64185855c8ad2` 已推送到 `origin/main`；GitHub `ls-remote` 与 raw README 复读确认远端为 v1.0.14/1.0.9、哈希一致。GitHub Release `v1.0.14` 已发布（release id `487770439`，tag target `bb880a4`，创建时间 `2026-12-18T11:07:03Z`），附件 `MioBPF-v1.0.14.zip`（29,343,132 B / digest `sha256:e3a1a742871cdd8a19f1aab52b7f10a8439a612507a676ffd5483c489287948a`）与 `MioBPF-Controller-v1.0.9.apk`（1,519,111 B / digest `sha256:a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`）均 `uploaded`，`releases/latest` = v1.0.14。README 增量基于用户 HEAD `fab4b43`；后续提交不要把 `build/` 缓存、截图或真实订阅 URL/headers 加入。
- 其余边界同 15.4：未整包闪 ZIP/未重启手机、无自动更新调度器、proxy 出口节点不可达无法消除、UID0 exclude 取舍；临时设备截图 `v1014-*.png` 与 `v1013-*.png` 含真实订阅 URL，只留本地 build 缓存、不提交。

### 16.5 发布后脱敏修订（2026-12-18）

- 用户指出公开 Release/文档不应写具体机场名（等同给机场打广告）。已通过 GitHub API PATCH v1.0.14 Release 正文：所有具体机场名改为“订阅 A/B/C”“三个真实订阅”或“按订阅列表顺序 33 / 22 / 46 个有效节点”；正文复查无三个具体名称、无供应商推广链接。
- 当前 main 文本中的具体机场名和供应商推广链接一并清理：`docs/**`（含历史验收 JSON/TXT/MD）55 个文件与 `mihomoctl/internal/configx/subgroups_test.go`、`subx/sub_test.go` 测试 fixture 改用“订阅 A/B/C / 供应商 A/B/C”和 `example.invalid`；Go 受影响测试重跑通过；41 个原有合法 JSON 快照仍可解析（4 个历史 JSON 本来即非法，与本次无关）。
- 代码逻辑、模块/APK 附件、发布附件 SHA-256 均未变化；脱敏只影响文档、测试 fixture 和 Release 文字。提交后应把 `v1.0.14` tag 指向包含该脱敏修订的提交，让 GitHub Release 的源码归档也使用脱敏文档。
- 说明：不重写既有 Git 提交历史（旧提交/旧 tag 的历史对象中仍可能留有旧文本）；当前 main 与发布 tag 的树已脱敏。GitHub Release 附件 ZIP/APK 内不含这些文档。

---

## 17. v1.0.15：direct 订阅真实 DNS 与真正卸载清理（2026-12-18）

### 17.1 版本与产物

- 模块 **v1.0.15**（versionCode `20261227`），控制器仍为 **v1.0.9**（versionCode `10`，APK 未改）。
- `dist/MioBPF-v1.0.15.zip`：28,730,148 B，SHA-256 `3f904ba468abc3212074accd1cad64303e861e3b6357ec9ca4e127492c5bf3aa`。
- `build/mihomoctl-arm64`：7,471,264 B，SHA-256 `77c52f7f638fa76edb6a565fead8b88f920c6ca7edb12c63f73e2488f64c6ab1`。
- `dist/MioBPF-Controller-v1.0.9.apk`：1,519,111 B，SHA-256 `a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`（未改）。
- ZIP 与 v1.0.14 同为 17 个条目，仅 `module.prop`、`uninstall.sh`、`bin/mihomoctl` 内容变化；ZIP 自检通过，`bin/mihomoctl` 0755，内容哈希与本地构建一致。

### 17.2 实现

- **direct 订阅真实解析**：eBPF 的 FakeIP 强制拦截优先于 UID 0 排除，所以仅 `tr.Proxy=nil + UID0 exclude` 不够。新增 `apix.QueryDNS` 调核心本机受鉴权的 `GET /dns/query`；该接口走原始 `DefaultResolver.ExchangeContext`，不经过 FakeIP 中间件。
- `subx.coreDirectResolver`：核心运行时并发查 A/AAAA、跟随 CNAME（最多 8 跳、检测循环）；核心未运行或查询期间确认停止才回退系统 DNS；核心仍存活但 API/DNS 出错则直接报错，不静默退回系统 DNS。`httpc.DirectResolver` 只在 direct 且无显式代理时安装 DialContext：IP 字面量不查 DNS，真实 IP 多地址逐个回退，TLS SNI/证书与 Host 由标准 Transport 继续使用原域名；proxy/auto 的 proxy 重试路径保持原样。
- **卸载清理**：`module/uninstall.sh` 在 `dns-guard disable` → `mihomoctl stop` → `mihomoctl cleanup` → 清理运行态后，默认 `rm -rf /data/adb/mihomo-ebpf`；覆盖升级不跑 uninstall，数据继续保留。增加危险/非规范路径拒绝、删除结果验证、`MIHOMO_UNINSTALL_KEEP_DATA=1` 调试开关；新增 `tests/uninstall_test.sh` 四场景回归。
- **README**：新增「使用要求（刷入前必读）」——arm64-v8a、Root 管理器/授权、内核 cgroup v2 与 eBPF hooks/maps/helpers、共享数据面附加能力、私人 DNS 必须关、冲突软件/端口、已验证设备范围；补充真正卸载清除数据说明；更新 direct 机制、版本号、ZIP/哈希与构建 versionCode。

### 17.3 验证

- Go：`go test -count=1 ./...`、`go vet ./...` 全通过；新增 httpc/apix/subx 单测覆盖多地址回退、原 Host/SNI、TLS 校验、proxy 隔离、CNAME 循环、核心停止/失败分支。
- 真机：新二进制实测第 2 条（25 节点）与第 3 条（50 节点，含 CNAME）订阅 `--mode direct` 均成功、热重载；核心日志没有目标主机入站记录；默认 `auto` 也走 direct 成功；`--mode proxy` 成功且核心日志出现经 mixed-port 的 `match Match using PROXY[...]`。第 1 条为 IP 字面量，确实不进 DNS API/核心日志，仍收到上游 `HTTP 530`（不是解析问题）。
- 卸载：`tests/uninstall_test.sh` 在真机 `/data/local/tmp` 隔离数据目录运行 4/4 通过（默认停服后清数据；显式保留；异常路径不删；数据本不存在）；未对生产数据执行真实卸载，原三条订阅数据保持完好。
- 设备活动模块的 `bin/mihomoctl`、`uninstall.sh` 已同步为新版并核对哈希、权限、SELinux 标签；旧二进制/旧卸载脚本备份在本机 `build/device-backup-v1014-directdns/`。

### 17.4 发布

- 提交 `31cd10f17a8b51113c6dc72e7896a2b5da32edc4`（`MioBPF v1.0.15: fix direct subscription DNS and uninstall cleanup`）已推送到 `origin/main`；附注标签 `v1.0.15` 的 tag 对象为 `38583bd9323c97ae4412c92e1c17d43d8e94697d`，peel 到同一提交。`git ls-remote` 已核对。
- GitHub Release `v1.0.15` 已发布：<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.15>，release id `487862002`，创建时间 `2026-12-18T12:28:22Z`，发布时间 `2026-12-18T12:28:43Z`，`draft=false`、`prerelease=false`，`releases/latest` 已指向它。
- 附件 `MioBPF-v1.0.15.zip`（28,730,148 B，`uploaded`，digest `sha256:3f904ba468abc3212074accd1cad64303e861e3b6357ec9ca4e127492c5bf3aa`）与 `MioBPF-Controller-v1.0.9.apk`（1,519,111 B，`uploaded`，digest `sha256:a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`）均与本地文件一致。

---

## 18. v1.0.16：修复核心停止时的 Android 系统 DNS 回退（2026-12-18）

### 18.1 问题与根因

- 用户卸载并全新安装 v1.0.15 后，核心关闭状态下无法导入域名订阅；`/data/adb/mihomo-ebpf/subscriptions/` 为空，`mihomoctl.log` 不存在（`sub add` 失败仅返回 CLI/App 提示，不落操作日志）。核心 `.pid` 文件不存在，确认核心确已停服。
- 隔离复现第 2、3 条域名订阅均报：`system DNS lookup ... on [::1]:53: read udp ...:53: connection refused`。第 1 条为 IP 字面量，不走 DNS；隔离复现返回上游 `HTTP 530`，响应 `nginx/1.18.0 (Ubuntu)`、`text/plain`、17 字节正文 `error code: 1033`，与本机解析无关。
- 根因：`mihomoctl` 用 `CGO_ENABLED=0` 静态构建；Android 没有 `/etc/resolv.conf`，Go `net.DefaultResolver` 回退内置 `defaultNS` 的 `127.0.0.1:53`、`[::1]:53`。核心运行时 eBPF 劫持 53 端口到核心，掩盖了该缺陷；核心停止后这些地址没有监听，v1.0.15 的“系统 DNS”分支不可用。该分支的主机测试仅在本机 Windows 用 `localhost`，没有覆盖 Android 纯 Go 环境。

### 18.2 实现

- 新增 `mihomoctl/internal/subx/systemdns.go`。`lookupSystemAddrs` 先尝试 Android 当前网络由 `dumpsys connectivity` 报告的 `DnsAddresses`；只解析地址，不记录原始网络信息。
- 解析器处理 `[ /IP,/IP ]` 的空白/括号/前导斜杠、IPv4/IPv6、去重，丢弃非法、未指定和组播地址；原顺序保留（当前默认网络在前）。
- 每台系统 DNS 服务器创建独立 `net.Resolver{PreferGo:true}`，`Dial` 忽略 Go 默认传入的 loopback 地址，直接向该服务器 UDP/TCP 53 查询；单次解析 5 秒、连接 3 秒，空结果/错误继续下一服务器；全部失败才调用 `net.DefaultResolver`，并在最终错误里同时保留 Android 与默认解析错误。非 Android 环境没有 `/system/bin/dumpsys`，行为仍是原默认解析器。无新依赖。
- 保留 v1.0.15 的核心运行路径（本机 `/dns/query`）不变；只有在核心未运行/确认停止时才进入系统 DNS 分支。

### 18.3 验证

- 新增 `systemdns_test.go`：解析真实形态的 IPv4/IPv6/重复/异常 `DnsAddresses`；服务器按序回退、空结果继续、去重、全部失败保留每台错误。`go test -count=1 ./...` 与 `go vet ./...` 全通过。
- 真机（模块已升到 v1.0.15、核心已关闭、手机 Wi-Fi 已连接）：先用临时探针验证 Android 下发的 DNS 服务器可返回真实 A/AAAA（example.com 及两条域名订阅，约 40–50 ms，无 FakeIP）；再用新构建的 `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` 二进制，在 `/data/local/tmp` 全新隔离数据目录执行 `mihomoctl init` 后真实 `sub add --update-mode auto`。两条域名订阅均 `ok:true`、`last_update_mode=direct`、`last_status=ok`，节点数 25 / 50；全程核心未启动、生产 `/data/adb/mihomo-ebpf` 订阅数据未被修改。IP 型第 1 条仍是上游 HTTP 530。
- 真机活动模块的 `bin/mihomoctl`（SHA-256 `dd6d7dc0…f9d2e`）与 `module.prop` 已同步为 v1.0.16，权限与 SELinux 标签保持；核心仍为停止状态，`subscriptions/meta.json` 仍不存在。旧 v1.0.15 二进制/属性备份在本机 `build/device-backup-v1015/`；临时探针与隔离数据已从 `/data/local/tmp` 清理。
- 发布前再次跑全量 Go 测试/vet；ZIP 为 17 个条目、相对 v1.0.15 仅 `module.prop` / `bin/mihomoctl` 变化（docs 不入包），自检通过。

### 18.4 版本产物与发布

- 模块 **v1.0.16**（versionCode `20261228`），控制器 **v1.0.9**（code 10）未变。`dist/MioBPF-v1.0.16.zip` 28,732,987 B / SHA-256 `78481ec3f4230f49ce073f56ce7e15e072b285ed29577f967604bcbde674c436`；`build/mihomoctl-arm64` 7,471,264 B / SHA-256 `dd6d7dc01e3e0c5b9c03b67b692d58a63893187451978096206b1298914f9d2e`；控制器 APK SHA-256 仍为 `a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`。
- 提交 `b0e50b00c118b86a93e08ba8a5c9e978c09482f5`（`MioBPF v1.0.16: fix Android system DNS fallback when core is stopped`）已推送到 `origin/main`；附注标签 `v1.0.16` 的 tag 对象为 `1eef11cb356d2896ad184b99769bcd3a0352fe33`，peel 到同一提交。
- GitHub Release `v1.0.16` 已发布：<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.16>，release id `487885638`，创建时间 `2026-12-18T12:48:13Z`，发布时间 `2026-12-18T12:48:29Z`，`draft=false`、`prerelease=false`，`releases/latest` 已指向它。附件 `MioBPF-v1.0.16.zip`（28,732,987 B，`uploaded`，digest `sha256:78481ec3f4230f49ce073f56ce7e15e072b285ed29577f967604bcbde674c436`）与 `MioBPF-Controller-v1.0.9.apk`（1,519,111 B，`uploaded`，digest `sha256:a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`）均与本地文件一致。

---

## 19. v1.0.17：订阅更新提速（2026-12-19）

### 19.1 背景与根因

用户反馈订阅更新慢。真机（vivo V2217A / Android 16 / KernelSU）实测单次 `sub update` 端到端 2697ms，分段：

| 环节 | 实测 | 结论 |
|---|---|---|
| `mihomo -t`（`configx.Build`） | 1057ms | 最大头，更新已有订阅节点文件完全不需要 |
| `mihomoctl merge` | 1448ms | 含 `-t` |
| `/dns/query` A / AAAA | 各 ~4ms | 已并发，非瓶颈 |
| provider 热重载 PUT | 43ms | 非瓶颈 |
| CA 文件 | 149×2=298 | 每次 `httpc.New()` 全扫 |

3 个订阅均 `update_mode=auto` 且 `last_update_mode=direct`（直连可用），故“被墙订阅白等 direct 超时”当前未触发，但 45s 超时设计存在风险。

### 19.2 改动（纯 Go CLI，未动 App/模块配置）

1. **`internal/subx/update.go`**：`configx.Build`→`BuildFast`（跳过 `mihomo -t`）；PUT 失败 `snap.Restore()` 回滚；`prepareUpdate`（无锁 fetch+validate）与 `commitUpdate`（持 CLI 锁 snapshot+写+BuildFast+commit+SaveMeta+PUT）两段拆分；`UpdateAll` 用 3 worker 并发拉取、串行提交；提交前复查订阅仍在 meta.json，避免并发删除后复活。
2. **`internal/subx/fetch.go`**：`fetchAuto` 永远先 direct、失败（仅网络/DNS/TLS/超时）才 proxy；`last_update_mode` 仅记录诊断、不参与选路；4s 分阶段超时（连接/TLS/响应头）；每请求 `context.WithTimeout(45s)` 兜底 Body 卡死；HTTP 状态/空节点/坏 YAML 不重试。
3. **`internal/httpc/httpc.go`、`direct.go`**：`Options.ProbeTimeout` + `newDirectDialerWithTimeout`（DNS+连接一起压到 4s）；`loadCertPool` 加 `sync.Once` 缓存。

设计取舍：最初实现过 auto 优先 `last_update_mode=proxy`，后按用户判断回退——更新订阅常因节点挂了，不能依赖可能坏掉的代理链路；且 4s 探测已解决直连被墙痛点。回退见 19.4 测试。

### 19.3 验证

- 新增 5 个单测：PUT 失败回滚恢复 provider + runtime backup、auto 直连优先（`last=proxy` 仍先 direct）、auto 网络失败才 fallback、prepare 不落盘、并发删除不复活、慢 Body 不被 4s 截断。全量 `go test ./...` 通过，`gofmt -l` 空。
- 真机：单次 `sub update` 2697ms→1284–1538ms；`sub update all`（3 家）约 3408ms（旧串行约 8s）；auto 强制 proxy 后改回直连优先，更新报 `last_update_mode=direct`；核心全程 `reachable:true`。
- 新 CLI SHA-256 `36795f7cab507685f5d52f8812650862b8e8d86aefa9d2f79731f5ee304175c5`，已 mv 替换到模块路径（直接 cp 报 `Text file busy`，须 mv）。

### 19.4 版本产物与发布

- 模块 **v1.0.17**（versionCode `20261229`），控制器 **v1.0.9**（code 10）未变。`dist/MioBPF-v1.0.17.zip` 28,736,955 B / SHA-256 `b15580c06967d3d89d3fa76dbad865e545bd7159b9bff2794da8c4beb2ea1963`；内置 `build/mihomoctl-arm64` SHA-256 `36795f7cab507685f5d52f8812650862b8e8d86aefa9d2f79731f5ee304175c5`；控制器 APK SHA-256 `a07cc549b7361e8b086505542d0b5ec38b0c74c7b5241d9f63203e8d21790db2`。
- 提交与 Release 状态：见本文件开头“最新状态”及本轮同步记录。

---

## 20. v1.0.18 + 控制器 v1.0.10：统一延迟 + 控制器 UI 全面改版（2026-12-19）

### 20.1 统一延迟（默认开启，App 不加开关）

- `module/defaults/base.yaml` 新增 `unified-delay: true`（测速按 RTT 口径，不影响转发）。
- `mihomoctl/internal/configx/unifieddelay.go`：`EnsureUnifiedDelayFragment(p)` 仅当 `unified-delay` 键缺失时写入 `true`，显式 `false` 不覆盖，保留注释/键序；`cmdInit` 调用并输出 `unified_delay_added`；旧安装升级时走既有 `Build → Commit → ReloadConfig` 自动热重载。新增 `unifieddelay_test.go`。
- 真机：`init` 返回 `unified_delay_added:true`，`config/base.yaml:22` 与 `runtime/config.yaml:214` 均生效；二次 `init` 返回 `false`；热重载后核心 `reachable:true`。

### 20.2 控制器 v1.0.10 UI 改版

- 新增 `ui/component/SingleRowTopAppBar`：单行顶层大标题 + 同行 actions（`statusBarsPadding()` 在 `height(64.dp)` 之前；标题 `weight(1f)` + 单行省略）；四主 Tab 页替换 `AdaptiveTopAppBar` 并清掉 `scrollBehavior`/`nestedScroll`；二级页保持 `AdaptiveTopAppBar`。
- 仪表盘：CPU/内存卡去 pid/MB，仅标题 + 30sp 加粗百分比；服务副标题去掉「运行中 ·」。
- 设置页：移除「状态栏磁贴」入口并清理 `onRequestAddTile` 参数链；关于页改为 `MioBPF` 标题 + `InfoRow` 三行版本 + `ArrowPreference("GitHub 仓库")`。
- 节点页：顶栏测速改 `IconButton` + `ic_speed.xml` 闪电图标（测速中原地 20dp 主题色转圈）；订阅切换栏改自定义 `Row+horizontalScroll`；`MihomoApi.Traffic` 解析 `/connections[].chains`，`activeSmartNodes()` 仅统计含 `Smart · <subName>` 的连接，取 `chains[0]` -> `节点名` / `节点名 (+N)` / 空闲 `自动`；延迟阈值 `<300 绿 / 300–600 橙 / >600 红`。
- 订阅卡片（方案 A）：标题（正常无徽章，仅失败/未更新显示）+ 3dp 进度条（≥90% 橙 / 满额红）+ 左侧两行摘要（`used / total · N 节点`、`剩 X 天 / 今天到期 / 已过期 · 更新于 MM-DD HH:mm`，≤7 天橙、过期红，单行省略） + 右侧 36dp 圆形 `↻`（更新中原地转圈禁用）与 `⋯`（`OverlayDialog`：编辑 / 复制订阅链接 / 红色删除 -> 二次确认）；整卡点击进编辑（更新中禁用）。`copySubscriptionUrl` 用 `sub get` 取完整 URL + `ClipData` 的 `IS_SENSITIVE` 扩展位，不占 busy。`UsageBar` 新增 `height` 参数（默认 6dp，卡片传 3dp）。
- 订阅编辑页：顶栏改 `SmallTopAppBar`（仅返回 + 紧凑标题）；去掉右上 ✓，底部 `bottomBar` 唯一整宽「保存并更新」（保存中原地转圈）；`saveSubscription(originalName, draft, onResult)` 去掉 `andUpdate`（编辑后总是更新）；输入框统一 `surfaceContainer` 背景 + 淡占位符；顺序改 自动更新 → 更新间隔（关闭置灰）→ 更新方式；「节点筛选 + 高级请求设置」合并为默认折叠的「高级选项」卡片（只包含 / 排除 / 自定义请求头 minLines=2）；名称提示精简为「留空则自动获取订阅名称」。

### 20.3 验证与产物

- `gofmt` 干净、`go test ./...` 全过；Gradle `testDebugUnitTest` + `assembleRelease` 通过；真机验证四页布局、节点测速/副文案、订阅卡片/菜单/复制/更新转圈、编辑页折叠展开与编辑态；证据在 `docs/v1019-ui/README.md` 与 `docs/v1018-ui/`。
- 模块 **v1.0.18**（versionCode `20261230`），控制器 **v1.0.10**（versionCode 11）。
  - `dist/MioBPF-v1.0.18.zip`：28,736,667 B，SHA-256 `219adc2bd9e96226ecc16699152a190462394810b99926bfcea8b353ebf2c79a`（内含 controller v1.0.10，无 webroot，`defaults/base.yaml` 含 `unified-delay: true`）
  - `dist/MioBPF-Controller-v1.0.10.apk`：1,521,035 B，SHA-256 `80162735823cc37a32b916033873a6ddda71f6733a93a57a70297c5c810f8e15`
  - 内置 `build/mihomoctl-arm64`：SHA-256 `6377ed2b692f19f6a848a01f66088da732ebff82ba63d8ec6f9b8c72618296ef`（与真机验证二进制一致）
- 发布：已提交 `c0ae642` 推送 `origin/main`，并创建 GitHub Release `v1.0.18`（id `488731230`，https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.18），上传 `MioBPF-v1.0.18.zip` 与 `MioBPF-Controller-v1.0.10.apk`，GitHub digest 与本地 SHA-256 一致。真机模块仍运行旧安装目录（模块 zip 未刷入），CLI 已为 v1.0.18 对应二进制并已启用 `unified-delay`，App 已是 v1.0.10。

### 20.4 真机刷入 v1.0.18 验证（2026-12-19 11:15）

- `ksud module install /sdcard/Download/MioBPF-v1.0.18.zip` 成功；安装日志：内置控制器 v1.0.10（code 11）自动安装完成；重启后模块 `v1.0.18` / `20261230`，App `1.0.10` / `11`，CLI SHA `6377ed2b…96ef`，`unified-delay: true` 在 config 与 runtime 中保留，模块目录无 `webroot`。
- 设备自启动仍按既有配置关闭；手动 `mihomoctl start` 后 `pid 8927`、`ebpf hybrid`（cgroup + packet_rewrite），核心 API 正常，`http://www.google.com/generate_204` → 204、`https://www.baidu.com` → 200；关于页截图见 `docs/v1019-ui/flash-about.png`。真机已升级到 v1.0.18 / 控制器 v1.0.10。

---

## 21. v1.0.19 + 控制器 v1.0.11：Root 权限引导 + ColorOS/Oplus GMS 联网限制自愈（2026-12-19）

### 21.1 控制器 Root 权限引导（v1.0.11）

- `RootShell`：新增分层 `RootProbe(root, module, suAvailable)` 与 `probe(timeoutSec)`；`RawResult.noSu` 区分「su 启动被拒（`error=13 Permission denied`，KernelSU 撤销授权）」与「找不到 su 文件」，前者判 `suAvailable=true` 走 KernelSU/APatch/Magisk 引导文案，后者提示设备无 Root 环境。
- `AppViewModel`：`UiState` 新增 `rootChecked / rootChecking / suAvailable / rootPromptDismissed`；未授权或模块未就绪时轮询循环不调用 `su`；`requestRoot()` 手动重测（60s 超时，兼容 Magisk 授权弹窗等待），成功拉状态 + 订阅 + 节点，失败保留弹窗；`dismissRootPrompt()` 仅本次会话有效；ON_RESUME 的 `doRefresh` 检测「已探测过未授权 → 授权成功」时补 `loadSubscriptions(true) + loadNodes()`；写操作统一 `readyOrHint()` 快速返回，读取类未就绪静默返回。
- `RootPermissionDialog`（`OverlayDialog`，必须放在 `MainActivity` Scaffold 内容 `Box` 内——`OverlayDialog` 基于 Popup，放根级不显示）；`rootChecking` 期间忽略外点并禁用按钮；仪表盘未授权 HintCard 可点击重测；文案补 APatch。
- 真机（vivo V2217A / KernelSU）：撤销 MioBPF 授权后冷启动弹出引导 → 点「暂不」关闭且提示条保留 → KernelSU 重新授权后切回 App（不杀进程）弹窗自动消失、仪表盘恢复、订阅页数据自动加载。证据 `docs/v1020-root/`。

### 21.2 ColorOS / Oplus GMS 联网限制自愈（模块/CLI）

- 新增 `internal/oplusgms`：`os.Stat` 探测 `/sys/fs/bpf/map_oplus-netd_app_{wlan,qcom,mtk}_socket_uid_limit_map`（hash 4B key=UID 小端 / 4B value）；解析 `com.google.android.gms` / `com.android.vending` / `com.google.android.gsf` / `com.google.android.configupdater` 的 UID（`/data/user_de/0` → `/data/data`）；`cilium/ebpf` `LoadPinnedMap` + `Delete(uint32(uid))`，`ErrKeyNotExist` 忽略；Linux 实现 + 非 Linux stub（Windows 主机可跑单测）。
- CLI：`mihomoctl oplus-gms status | clear`；`cmdStart` / `cmdRestart` 成功后 best-effort 执行一次 `clear`（非 Oplus 不附加字段）；`probe` 含 `oplus_gms`；`status` 仅在存在限制表时附带 `oplus_gms.pins_present`。
- 开关：`config/oplus-gms.conf`（`off` 关闭，缺失默认 on）；`clear` 关闭时返回 `skipped`。仅真实删除/失败写 `mihomoctl.log`（`[oplus-gms] clear deleted=N failed=M`）。
- `service.sh`：命中限制表时 `oplus-gms clear`；首次检测到表后 300 秒内巡检间隔 5s，之后恢复 15s；非 Oplus 仅 3 次 `[ -e ]` 判断、不 spawn CLI。
- `go.mod` 升至 `go 1.26`，新增 `github.com/cilium/ebpf`（v0.22.1-0.20261119135504）、`golang.org/x/sys v0.49.0`、`golang.org/x/sync v0.25.0`（离线缓存可构建）。
- 一加 PKG110（ColorOS 17 / Android 17 / 内核 6.1.157）`: /sys/fs/bpf` 实测：`wlan`/`qcom` 两表各 3 个 key（10094 vending / 10097 configupdater / 10113 gms），`mtk` 表空；未授权/无表设备 `applicable:false` 零操作（主机 stub + 单测覆盖）。

### 21.3 一加刷入 v1.0.19 验证（2026-12-19 11:54）

- `ksud module install /sdcard/Download/MioBPF-v1.0.19.zip` 成功；安装日志：内置控制器 v1.0.11（code 12）自动安装完成。重启后：模块 `v1.0.19` / `20261231`，App `1.0.11` / `12`，CLI SHA-256 `e12e428678c19dd8d432611ffbd395a7cd62467ecb8c2688750344d7a13e1598`，`service.sh` 含 oplus 逻辑，默认配置 + `unified-delay: true`。
- 核心在 ColorOS 17 自动启动：`pid 8275`、`ebpf local / cgroup`、`reachable:true`；`https://www.baidu.com` 200（eBPF 旁路正常）；无订阅时 google 走默认 `PROXY -> DIRECT` 超时属预期（新装无节点）。
- 自愈闭环：开机后系统重新写入 6 个 key，service 巡检自动清除（oplog `03:55:13Z clear deleted=6`）；手动 `bpftool map update` 写回 GMS key 后，9 秒内被巡检清除（oplog `03:55:28Z clear deleted=1`），两张表 `Found 0 elements`。

### 21.4 产物

- 模块 **v1.0.19**（versionCode `20261231`）：`dist/MioBPF-v1.0.19.zip`，29,109,136 B，SHA-256 `f3f16f8ba3f41d9a9ed84890d3783700e4cd8f39b627c9a344305ca4109daaaa`；内置 `build/mihomoctl-arm64` SHA-256 `e12e428678c19dd8d432611ffbd395a7cd62467ecb8c2688750344d7a13e1598`；控制器 `v1.0.11`（code 12）。
- 控制器：`dist/MioBPF-Controller-v1.0.11.apk`，1,523,843 B，SHA-256 `a7c8becf8fbd5b07f407c12ab5a8c122c6c2d2e3241d54dfdeb7a2b91763af14`。
- 校验：`go test -vet=off ./...` 全过、`gofmt` 干净、arm64 交叉编译通过；模块 zip 完整性通过（内含 controller v1.0.11、`service.sh` 含 oplus、`defaults/base.yaml` 含 `unified-delay`、无 `webroot`）。
- 发布：提交 `44922cf665b617481d00eaf3520a0b7f51f53d1c` 已推送 `origin/main`；GitHub Release 尚未创建（按本轮要求仅提交/打包/刷机验证）。一加模块已刷入 v1.0.19，核心运行中（`pid 8275`、`reachable:true`），GMS 限制表保持清空。

---

## 22. v1.0.20：默认关闭自启、版本号统一、Release 仅发模块 zip、订阅页空态与编辑页 ✓（2026-12-19）

### 22.1 模块 / CLI / 控制器行为

- **默认关闭开机自启**：
  - 新增 `module/defaults/autostart.conf`（内容 `off`）；`customize.sh` 调用的 `mihomoctl init` 首次初始化时写入 `config/autostart.conf`（0600；模板缺失回退 `off`），已有 on/off 值记入 `preserved` 不覆盖。
  - `service.sh`：`AUTOSTART` 默认 `off`，仅当文件内容（忽略大小写与空白）为 `on` 才继续拉起核心，否则写日志并退出；`mihomoctl autostart`（`readAutostart`）缺失或非 `on` 返回 `enabled=false, persisted=false`。
  - 控制器 `ServiceStatus.autostart` 与 `ModuleRepository` 兜底默认值改为 `false`；设置页文案改为「默认关闭；开启后重启设备会自动启动服务」。
  - 兼容说明：已有 `autostart.conf=on` 的覆盖升级保留开启；从未写过该文件的老设备升级后也变为关闭（未显式开启即关闭）。
- **版本号同步（单一来源 `module/module.prop`）**：
  - `module.prop` 升至 `v1.0.20` / `versionCode=20261232`；`controller/app/build.gradle.kts` 动态解析 `../module/module.prop`（`version` 去 `v` 作 versionName、`versionCode` 直接取 versionCode，读不到抛 `GradleException`）。
  - `build-controller.sh` 从 `module.prop` 取版本，输出 `dist/MioBPF-Controller-v1.0.20.apk`。
  - `build.sh` 从 `module.prop` 读 version/versionCode，删除按 `date +%Y%m%d` 改写 versionCode 的 python 步骤与 `VERSION_CODE` 覆盖；打包前用 `aapt2 dump badging` 校验 APK 实际 versionName/versionCode 与 `module.prop` 一致（找不到 aapt2 时 WARN 跳过）。
- **控制器订阅 UI**：
  - 订阅页空态：去掉 `AppCard` 与主色按钮；`state.subs.isEmpty()` 时整页 `Box` 居中略偏上（底部留 72dp 偏移）仅显示淡灰「暂无订阅」+ 更小更淡的「点击右上角 + 添加」；顶栏 `+` 常驻，`↻` 仅在有订阅时显示。
  - 编辑页：删除底部 `bottomBar` 全宽「保存并更新」按钮；`SmallTopAppBar` 右上角 `✓`（`Icons.Rounded.Check`）为唯一确认入口；`canSubmit = !loading && !loadFailed && !saving && form.url.isNotBlank()`（URL 为空/载入中/载入失败/提交中置灰禁用），`saving` 时同位置显示 20dp 主题色 `InfiniteProgressIndicator`；列表加 `navigationBarsPadding + imePadding`。
  - `AppViewModel.saveSubscription`：新建走 `subAdd`（下载校验并保存，提示「已添加并更新：name」）；编辑只走 `subEdit`（移除后续 `subUpdate`，提示「已保存：name」后返回列表，更新由卡片 `↻` 触发）。
  - 自动更新关闭时「更新间隔」行不渲染（值保留，重新开启恢复原值）；间隔范围校验仅在自动更新开启时执行。
- **应用图标（Adaptive Icon）**：以 `#EFF6F6` 为纯色背景（`values/colors.xml` 的 `ic_launcher_background`），从提供图片抠出透明底 M 图形并居中置于 108dp 画布（图形宽 54dp、最大半径 32.78dp，位于 66dp 安全区内），输出 `mipmap-{mdpi,hdpi,xhdpi,xxhdpi,xxxhdpi}/ic_launcher_foreground.png`（108/162/216/324/432px）；`mipmap-anydpi-v26/ic_launcher.xml` 与 `ic_launcher_round.xml` 引用背景色 + 前景；`AndroidManifest.xml` 改用 `@mipmap/ic_launcher` / `@mipmap/ic_launcher_round`；删除旧 `drawable/ic_launcher.xml`。
- **GitHub Release**：只上传 `MioBPF-v1.0.20.zip`，不再单独上传控制器 APK（README 与 docs 同步；历史 Release 不追溯修改）。

### 22.2 产物与验证

- 模块 **v1.0.20**（versionCode 20261232）：`dist/MioBPF-v1.0.20.zip`，SHA-256 `887a88995bf5f791381074e517e6248f894a7aa9e6831861549960df6faf0458`（29,182,134 B，含新自适应图标控制器）；内置 `build/mihomoctl-arm64` SHA-256 `38b5a3a27964033a123610cf0fa33710bad79478357395dc1d7825525c079cac`；`controller/version.txt` versionName=1.0.20 / versionCode=20261232。
- 控制器：`dist/MioBPF-Controller-v1.0.20.apk`，1,600,487 B，SHA-256 `1b1c741153b118a929cb29a1f53bf384f62a4dd8d072199bc496d5e27a300390`（`aapt2 dump badging`：`versionCode='20261232' versionName='1.0.20'`；仅本地中间产物，不随 Release 发布）。
- 验证：
  - `go test -vet=off ./...` 全过（`autostart_test.go` 覆盖默认 off、on/off 切换、status 反映、init 首次写 off 且二次 init 保留 on；`go test ./...` 的 vet 会因 `subcmd.go:154/158` 既有 non-constant format string 报错，与本次无关）。
  - 控制器 `:app:testDebugUnitTest` 通过、`assembleRelease` 成功、`aapt2 dump badging` 版本为 1.0.20 / 20261232。
  - `build.sh` 成功（aapt2 版本校验通过）；解包核对 `module.prop`、`controller/version.txt`、`defaults/autostart.conf=off`、`service.sh` 自启判断均正确。
  - 临时 data 目录执行 host `mihomoctl init`：生成 `config/autostart.conf=off`；写为 `on` 后再 init 保持 `on`；全新 data 下 `mihomoctl autostart` 返回 `enabled:false`。
- 状态：本地改动、构建与验证完成，已刷入一加真机（见 22.3），已提交推送并发布 GitHub Release `v1.0.20`（见 22.4）。设备上已有 `autostart.conf` 的值（若有）不受影响。

### 22.3 一加刷入 v1.0.20 验证（2026-12-19 12:20）

- `adb push dist/MioBPF-v1.0.20.zip /sdcard/Download/` + `su -c /data/adb/ksu/bin/ksud module install /sdcard/Download/MioBPF-v1.0.20.zip` 成功；安装日志显示内置控制器 v1.0.20（code 20261232）自动安装完成。
- 重启后（`sys.boot_completed=1`）：模块 `version=v1.0.20` / `versionCode=20261232`；App `versionName=1.0.20` / `versionCode=20261232`；`config/autostart.conf=off` 保留未被覆盖。
- 默认关闭自启生效：重启后 `status` 为 `running:false / pid:0`，`service.log` 记录 `12:20:55 autostart disabled (config/autostart.conf=off); leaving core stopped`，核心未被 `service.sh` 自动拉起。
- 手动 `mihomoctl start --timeout 30` 成功：`started:true`、`pid 9154`、`running:true`；随后 `status` 为 `running:true / reachable:true`、`ebpf_mode hybrid`、`shared mode both`；`curl https://www.baidu.com` 返回 `200`。
- 控制器 App `am start` 正常打开（`topResumedActivity=com.miobpf.manager/.MainActivity`，进程存活）。
- 新图标 APK 更新：重建控制器 `dist/MioBPF-Controller-v1.0.20.apk`（1,600,487 B，versionName 1.0.20 / versionCode 20261232，`aapt2 dump resources` 含 `mipmap/ic_launcher`、`mipmap/ic_launcher_foreground`、`mipmap/ic_launcher_round`）；`adb push` 后在设备 `su -c pm install -r` 成功（`lastUpdateTime=2026-12-19 12:25:34`），并同步覆盖模块目录内 `controller/MioBPF-Controller.apk`；同步重建了 `dist/MioBPF-v1.0.20.zip`（29,182,134 B）。

### 22.4 提交与发布（2026-12-19 12:28）

- 提交 `201df85847472c675cbe8a9cb8b4b143711425eb`（`MioBPF v1.0.20 + controller v1.0.20: default-off autostart, unified version, new adaptive icon, release simplification`）：包含代码、Adaptive Icon 资源（移除旧 `drawable/ic_launcher.xml`）、`module/defaults/autostart.conf`、文档与 `dist/MioBPF-v1.0.20.zip`、`dist/MioBPF-Controller-v1.0.20.apk`；已推送 `origin/main`。
- GitHub Release `v1.0.20` 已发布：<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.20>，release id `488774352`，tag/commit `201df85`，`draft=false`、`prerelease=false`，`published_at=2026-12-19T04:28:14Z`；`releases/latest` 已指向 `v1.0.20`。
- 唯一附件 `MioBPF-v1.0.20.zip`（asset id `904394916`，29,182,134 B，`state=uploaded`，GitHub digest `sha256:887a88995bf5f791381074e517e6248f894a7aa9e6831861549960df6faf0458`，与本地 SHA-256 一致）；按新约定不再上传控制器 APK。

---

## 23. v1.0.21：离线规则集每 24 小时自动更新 + 二级页/设置页 UI 重构（2026-12-19）

### 23.1 规则自动更新设计与实现

- **配置/状态**：新增 `module/defaults/rules-auto-update.conf`（`on`，缺失默认 on；`init` 首次复制且保留已有选择）与 `config/rules-auto-update.conf`；状态 `data/rules-auto-update.json`（0600 原子写：`last_updated/last_attempt/next_attempt/fail_count/last_error` + 每规则 `sha256/mode/unchanged/changed/last_error`）；`data/rules-auto-update.next`（epoch 文本供 shell 直读）。`EnsureAutoBaseline` 在无 state 时写 `now+24h`（`init` 调用；`--if-due` 无 state 也会补基线）并返回 `skipped:"baseline"`。
- **生命周期（方案 A）**：`cmdStart`/`cmdRestart` 成功后（释放锁后）在 Linux 通过 `spawnRulesWatch` 以 `Setsid` 脱离会话拉起 `service.sh --rules-watch`（`ruleswatch_linux.go`；非 Linux stub 供单测）。watch 用 `mkdir $RT/rules-watch.lock` 原子单实例；`watch_cleanup` trap 清理锁（TERM/HUP/INT 调用 cleanup 后 exit）；循环检查 `$RT/mihomo.pid` 存活（核心停止 → 记日志退出），配置非 off 时读 `next` epoch 文件（缺失则调一次 `--if-due` 建基线），到期才调用 `"$CTL" rules update --if-due`；watch 自身不启动/重启核心。autostart=off 或用户停止后不保留任何常驻进程；下次 `start` 重新拉起。
- **CLI**：
  - `rules update --if-due`（仅允许 `all`/省略；不可与 `--url`/`--sha256`/具名规则同用），返回 `skipped`（`disabled/baseline/not_due/core_stopped/core_unreachable/busy`）或结果+`next_attempt/fail_count/last_error`；结果 JSON 顶层 `ok` 表示本次实际尝试是否全部成功。
  - `rules auto-update [on|off]`：查询/切换开关；开启时若无 state 建基线；返回 `AutoUpdateStatus`（`enabled/persisted/last_updated/last_attempt/next_attempt/fail_count/last_error/rules/backoff_hours`）。
  - `rules list` 附带 `auto_update` 状态；`rules update <name|all>` 返回结果含 `unchanged`（手动更新内容未变也跳过写盘/重载/重启）。
- **拆锁与下载**：新增 `internal/fetchx`：`MixedPort`（从 runtime/config.yaml 解析 mixed-port，`subx` 复用）、`GetAuto`（直连 15s → 传输失败经本机 mixed-port 代理 45s；HTTP 状态/超限不重试；`DisableProxy` 用于核心停止时的手动更新 60s 直连）。`fsx.TryAcquireLock(path, stale)` 非阻塞锁（过期回收）。`UpdateDue` 流程：enabled→state/due→core running+reachable→auto 锁（忙 skip）→ 无全局锁下载校验（全部在内存/本地文件）→ 非阻塞拿全局锁（忙 skip）→ 锁内复查 enabled/due/核心运行+无 stopped 标记/reachable/bypass 元数据 → 逐条 `applyDownloaded`。
- **SHA 短路与重载**：`applyDownloaded` 先比对目标文件 SHA-256，相同 `OK=true, unchanged=true`（无写、无 `.bak`、无重载/重启）；不同才 `.bak` + 原子写；非 bypass `PUT /providers/rules/<name>` 热重载；bypass（`cn_ip`）经 `proc.RestartIfNotStopped`。手动 `updateOne` 与自动路径共用 `applyDownloaded`。
- **停止竞态守卫**：`proc.Start/Stop` 拆出 `startLocked/stopLocked`；新增 `RestartIfNotStopped` 单次持有 `ServiceLock` 复查「无 stopped 标记且 pid 存活」后才 stop+start，否则返回 `ErrStoppedByUser`（不会清标记/拉起已停止核心）。`applyDownloaded` 重启/热重载失败时若 `ErrStoppedByUser` 或 stopped 标记存在 → 回滚 `.bak` 并返回包裹的错误；`UpdateDue` 归类为 `skipped:"core_stopped"`，不写 state、不计失败/退避；下载期间停止在获取全局锁后复查即跳过；热重载失败且停止标记存在同样回滚+skip。
- **退避/日志**：失败 `fail_count++`，`next_attempt = now + {1,2,4,6}h 封顶`；成功/unchanged 重置 24h；实际尝试写 `mihomoctl.log`：`[rules-auto-update] ok=... updated=... unchanged=... failed=... next=... fail_count=...`；watch 仅记录 start/exit 两行，正常轮询不写日志。
- **控制器**：`RulesAutoStatus`（Models/UiState）；`rulesList` 解析 `auto_update` 返回 Triple；`rulesUpdate` 解析 `unchanged` 返回 `updated/unchanged`；新增 `rulesSetAutoUpdate`；`RulesScreen` 顶部卡片加 `Switch` 与上次更新/下次检查/最近错误；`updateRule` 按结果提示「已更新 / 已是最新」。字符串同步。

### 23.2 二级页与设置页 UI 重构（v1.0.21 同版本）

- 共享组件：新增 `ui/component/SecondaryTopBar.kt`（单行 ← + title1 + RowScope.actions；`fillMaxWidth().background().statusBarsPadding().height(64.dp)` 顺序与 `SingleRowTopAppBar` 一致，Scaffold `innerPadding` 严格对齐）、`SelectionTabs.kt`（圆角 Tab；`equalWidth` 支持日志两等分；节点页原私有 `SubscriptionTabs` 删除并复用）、`CommonComponents.kt` 新增共享 `CircleActionButton`（订阅页原私有实现删除）；`BlurredBar` blend alpha `0.8→0.94`。
- `SettingsDetails.kt` `DetailScaffold` 改用 `SecondaryTopBar`（`barColor = surface.copy(alpha=0.92f)`，去掉 AdaptiveTopAppBar/BlurredBar）；Apps 页自动继承。**规则集页**：顶栏右侧 ↻ 更新全部（`rulesUpdatingAll` 时 20dp 主题色转圈）、删除列表上方大号更新按钮；规则卡改 `Card` + 14/12 padding：左列 `title4` Bold 名称 + 单行 `size · shortSha`，右 36dp `CircleActionButton`（更新中 18dp 转圈）；正常不显示绿徽章，`invalid` 红 `StatusTag`（`missing`→「缺失」+ 描述，否则「失败」）；顶部保留自动更新开关卡。**运行环境页**：顶栏 ↻ 重新探测、删底部按钮；9 项按 `KernelProbeKeys` 分为「内核与 eBPF」「系统与网络」2 张 `AppCard` + 0.5dp 分割线，行 = 名称 + 小号副文本（value · detail 单行）+ 右侧紧凑 OK/WARN/FAIL（unknown→N/A 灰）徽章。**核心管理**：顶栏无右按钮；「固定版本」自定义行 `Row` 右 `Row(weight(1.5f), CenterVertically)` 包 `Text(weight(1f), maxLines=1, ellipsis, End)` + 16dp 绿色 `Icons.Rounded.Check`（不再掉行）；「核心版本」正则剥离 `^Mihomo\s+(?:Meta\s+)?` 前缀完整显示 `alpha-smart-319c9cd-ebpf`；底部 URL 更新/回滚不变。**日志页**：顶栏 ↻ 刷新、删除 Tab 旁刷新按钮；`SelectionTabs(equalWidth=true)` 两项等分「核心日志｜服务日志」；日志保持 Monospace 11sp/15sp。
- `SettingsScreen.kt` 主题改 `OverlayDropdownPreference`（`THEME_VALUES = [system, light, dark]`，`selectedIndex = indexOf(themeMode).coerceAtLeast(0)`，选中即写 `Graph.prefs("theme_mode")` 并回调），删除 `showTheme`/`OverlayDialog` 弹窗、`themeLabel` 与未用 import；顶栏 `barColor` 0.92。新增字符串 `rules_missing/rules_failed/rules_missing_desc/probe_group_kernel/probe_group_system/core_pinned`。
- 后端：`mihomoctl rules list` 对 `sources` 中有配置但文件不存在的规则补 `{name, path, size:0, valid:false, missing:true}`（`rulescmd_test.go` 新增 `TestRulesListMarksMissingSources`）；`RuleFileInfo.missing` 解析；`UiState.rulesUpdating/rulesUpdatingAll`，`updateRule` 不再用全局 `busy`，单卡/全部互斥并在 finally 复位后 reload。
- **文档**：README 功能行/下载/哈希、`docs/controller.md`、`docs/development.md`（新增 4.7 与 CLI）、本节。

### 23.3 产物

- 模块 **v1.0.21**（versionCode `20261233`）：`dist/MioBPF-v1.0.21.zip`，29,197,806 B，SHA-256 `3b953aa524c854d2ae7edf113aba06541c21ad2662a1533805c89672da23468c`；内置 `build/mihomoctl-arm64`，8,519,840 B，SHA-256 `e04fd802b4183c610a8de240bf202be8d835ba643457353e0d30a5e16cf9d649`；`controller/version.txt` versionName=1.0.21 / versionCode=20261233；`defaults/rules-auto-update.conf=on`；`service.sh` 含 `--rules-watch`。
- 控制器：`dist/MioBPF-Controller-v1.0.21.apk`，1,604,991 B，SHA-256 `49b44f71293706f4a34e4c3bfd115e8a9af10765b43d5b6592a0611300beeb5a`（仅本地中间产物，不随 Release 单独发布）。
- 注（后续定稿）：以上为 23.1/23.2 完成时的中间构建哈希；加入第 24 节日志页改动后已重建最终产物，最终大小/哈希见 24.3。

### 23.4 测试与验证

- Go：`go test -vet=off ./...` 全过。新增测试：`rulesx/auto_test.go`（unchanged 短路、基线/not_due/成功、退避阶梯 1/2/4/6h 封顶、核心未运行/stopped 标记/reachable/auto 锁/全局锁忙 skipped 且不改 state、下载中停止跳过、restart 被拒绝回滚、hot reload 期间停止回滚、开关与基线保持）；`fetchx_test.go`（直连成功、直连失败转本机 mixed-port、HTTP 状态不重试、DisableProxy 不兜底）；`fsx/lock_test.go`（非阻塞锁与过期回收）；`proc/restart_test.go`（stopped 标记与未运行返回 ErrStoppedByUser、不覆盖标记）；`cmd/rulescmd_test.go`（--if-due 组合校验、auto-update 开关持久化、list 含 auto_update 与 missing 条目、init 写默认 conf/基线且二次 init 保留）。
- 控制器：Gradle `:app:testDebugUnitTest` 通过；`assembleRelease` 成功；`build.sh` 的 aapt2 版本校验通过。
- 产物核对：zip 解包确认 `module.prop`、`controller/version.txt`、`defaults/rules-auto-update.conf=on`、`service.sh` 含 `--rules-watch`；host 执行 `mihomoctl init` 生成 conf=on、state 与 next，`rules update --if-due` 返回 `skipped:"not_due"`，`rules auto-update` 返回完整状态；host 模拟 `service.sh --rules-watch`：到期且 pid 存活时调用一次 stub `mihomoctl rules update --if-due`，核心 pid 不存在时立即退出并记 `core stopped; exiting`（宿主沙箱会拦截对临时目录的 rm，锁清理在真实 Android 由 trap 执行 + 下次启动检测 dead pid 回收）。

### 23.5 一加真机 UI 验收（2026-12-19 13:30）

- 安装：`adb install -r dist/MioBPF-Controller-v1.0.21.apk` 成功（versionName 1.0.21 / versionCode 20261233），`am start` 正常进入仪表盘。
- 截图验收（`build/ui-check/`，通过 uiautomator 导航逐页截图）：
  - **规则集页**（`rules.png`）：单行顶栏「← 规则集 + ↻」；顶部「每 24 小时自动更新」开关卡（on，副文案含 cn_ip 未变化不重启）；cn_domain（`520.39 KB · 0b8c7c4d9773`）/ cn_ip（`24.13 KB · aa4ca144d92c`）两张卡为「左名称+摘要 / 右 36dp 圆形 ↻」样式，无「有效」绿徽章。
  - **运行环境页**（`probe.png`）：顶栏「← 运行环境 + ↻」；两张分组卡「内核与 eBPF」「系统与网络」+ 细分割线，9 项一屏可见（内核 OK、cgroup2 WARN、BPF/TC/SELinux OK，Root/私人 DNS/默认路由/架构 OK），右侧紧凑 OK/WARN 徽章，无底部按钮。
  - **核心管理页**（`core.png`）：顶栏「← 核心管理」无右按钮；核心版本完整显示 `alpha-smart-319c9cd-ebpf android arm64 with go1.2…`（`Mihomo Meta ` 前缀已去除）；「固定版本」行 ✓ 与文本同行未掉行；底部「从 URL 更新核心」「回滚到备份核心」保持。
  - **日志页**（`logs.png`）：顶栏「← 日志 + ↻」；两等分 Tab「核心日志｜服务日志」与节点页选中样式一致；日志等宽小字号正常滚动。
  - **设置/主题**（`settings.png`、`theme-dropdown.png`）：主题行改为 Miuix 下拉（「跟随系统 ⇅」），点开锚点菜单三选一（跟随系统/浅色/深色）选中带 ✓；顶栏 0.92 不透明背景，滚动文字不再透到标题/状态栏。
- 观察：真机上核心版本因屏宽限制在副文本末尾显示省略号（`…go1.2…`），但关键版本段 `alpha-smart-319c9cd-ebpf` 完整可见，符合「不截断核心版本」的目标。
- 备注：设备当前仍运行 v1.0.20 模块（规则自动更新的 watch/CLI 逻辑未刷入）；待整体验证完成后可用 `dist/MioBPF-v1.0.21.zip` 刷入。
- 状态：未提交、未推送、未创建 GitHub Release；新 APK 已 sideload 到一加 PKG110 做 UI 验收，模块 zip 未刷入设备（v1.0.20 模块仍在设备运行）。

---

## 24. v1.0.21 定稿：日志页最新在上、Tab 固定、刷新/切 Tab 回顶（2026-12-19）

> 在 v1.0.21 同版本内完成，沿用版本 v1.0.21 / versionCode 20261233；不改模块/CLI 行为，纯 App 展示层 + 布局修复。

### 24.1 展示顺序（纯 App UI 层）

- `controller/app/src/main/java/com/miobpf/manager/ui/Format.kt` 新增 `formatLogsNewestFirst(raw)`（核心日志）：过滤空白行后按行 `asReversed()` 再 `joinToString("\n")`；新增 `formatServiceLogsNewestFirst(raw)`（服务日志）：从顶格 `{` 到顶格 `}` 的多行 JSON（如 `service.sh` 的 `run_logged "$CTL" start`、dns-guard 输出）作为一个整块保持内部顺序，嵌套缩进 `}` 不会提前闭合；其它非空行各自成块，块与块之间倒序；未闭合的截断块原样保留、不补 `}`。
- `feature/settings/SettingsDetails.kt` 的 `LogsScreen` 用 `remember(state.logs, selectedTarget)` 按当前 Tab 选格式化函数（服务日志走块级，核心日志走行级）；核心日志均为单行 `time="..." level=... msg="..."`。
- 原始 `state.logs`、`ModuleRepository.logs()` 的 `tail -n 400`、`.log` 文件、mihomoctl CLI、diagnose 导出均不变，仍为时间正序；`AppViewModel.loadLogs(target, onLoaded: (Boolean) -> Unit = {})` 读取成功 `onLoaded(true)`、异常 `onLoaded(false)`。

### 24.2 回顶、固定 Tab 与顶栏

- `LogsScreen` 的 `reload(target)` 在 `onLoaded(true)` 时 `scope.launch { listState.scrollToItem(0) }`，失败不滚动；右上角 ↻、切 Tab、首次进入统一走 `reload()`。
- 修复「Tab 随日志滚出屏幕」：`LogsScreen` 改为 `Column(Modifier.fillMaxSize().padding(top = innerPadding.calculateTopPadding()))` → 固定 `SelectionTabs`（`fillMaxWidth().background(colorScheme.surface).padding(start=12dp,end=12dp,top=8dp)`）→ `LazyColumn(state=listState, Modifier.weight(1f).fillMaxWidth().scrollEndHaptic().overScrollVertical().padding(horizontal=12dp))`；`contentPadding = PaddingValues(top=8dp, bottom=innerPadding.calculateBottomPadding()+16dp)`；日志 Card 为 LazyColumn 唯一 item（index 0，`scrollToItem(0)` 语义不变）。初始间距与改前一致（日志文本顶 y=487）。
- `DetailScaffold` 新增 `barColor: Color = colorScheme.surface.copy(alpha = 0.92f)` 并传给 `SecondaryTopBar(color = barColor)`；仅 `LogsScreen` 传 `colorScheme.surface`（1.0f），Apps/Rules/Core/Probe 四个二级页保持 0.92f。Tab 栏与 Column 顶部 padding 配合后，深滚时日志在 Tab 栏下方裁切，不再画到顶栏/状态栏下。
- 踩坑记录：`SelectionTabs` 曾在 LazyColumn 内作为 item 0，深滚后被滚出屏幕；当时只做了「Tab 可见时」的小幅滚动验证，漏测深滚。修复后实测 Tab 深滚全程固定且可点。

### 24.3 验证与最终产物

- 控制器单测 11 项通过（`FormatTest` 7 项，含 `logDisplayNewestFirst`、`serviceLogDisplayKeepsJsonBlocksIntact`；`ModelsTest` 4 项）；`:app:testDebugUnitTest :app:assembleRelease` 成功。曾经的 aapt2/Gradle 守护进程失败经 `gradle --stop` 后恢复，与代码无关。
- 真机 vivo V2217A（adb `10AC7C1BAW000NP`）安装最终 Release APK：核心日志首行最新（如 `2026-12-19T13:57:38…`）、末行最旧；服务日志顶部为最新 3 条单行日志（12:31:25 / 11:13:38 / 20:39:20），随后多行 JSON 块 `{`…`}` 内部顺序完整（块间倒序，原始 `run_logged` JSON 与后续时间戳行的相对位置随块倒序对调）；深滚 3 次后 Tab 仍为 `[36,307][528,427]` 且可点；深滚时切「服务日志」成功并回顶（服务日志首行最新），切回「核心日志」同样回顶；深滚后点 ↻ 回到顶部最新；滚到底最旧一行完整可见（文本节点底 2316 < 2400，底部留白正常）；顶栏无透出灰字；规则集页渲染正常。截图：`build/ui-check/logs-fixed-top.png`、`logs-fixed-scrolled.png`、`logs-fixed-bottom.png`、`logs-service-block.png`（本地 `build/`，不入库）。
- 最终产物：`dist/MioBPF-Controller-v1.0.21.apk` 1,604,991 B，SHA-256 `0ab3dec101394fd551b1449cbd6700397fd044126cd985258e339b651b6866df`；`dist/MioBPF-v1.0.21.zip` 29,831,827 B，SHA-256 `0f71337f6723d7912b4611c9f6d26aa4782167505cdbf7cc78363e4433a95c7e`。zip 共 19 个条目，`controller/version.txt` versionName=1.0.21 / versionCode=20261233，zip 内 `controller/MioBPF-Controller.apk` 哈希与本地 APK 一致；`build/mihomoctl-arm64` 8,519,840 B / SHA-256 `e04fd802b4183c610a8de240bf202be8d835ba643457353e0d30a5e16cf9d649` 与 23.3 一致；`module/bin/mihomo` 固定核心哈希 `d4057220…19` 不变；`module.prop` version=v1.0.21 / versionCode=20261233。zip 比中期构建大约 634KB（同为 Python zipfile compresslevel=6，条目/哈希均正常，无夹带；推测为构建环境 zlib 压缩率差异）。
- 构建环境备注：本机 MinGit 无 `cygpath`/`chmod`/`sha256sum`；`build-controller.sh` 以 `GRADLE_BIN=D:/AgentTools/_toolchain/gradle-9.9.1/bin/gradle.bat` 跑通（`dist/` APK 哈希与 Gradle 直接产物一致），`build.sh` 用 `build/shims/{chmod,sha256sum}` 临时 shim 跑通（`build/` 不入库，zip 权限由 build.sh 内 Python 按路径设置）。
- 未动 `tests/integration.sh`、Go 源码与日志文件；Go 全量单测沿用第 23 节 v1.0.21 已通过结果（本轮无 Go 改动）。

### 24.4 提交与发布

- 提交 `be0e6fb310471a99ba89b9abecddc269f5fb7b1a`（`MioBPF v1.0.21 + controller v1.0.21: rules auto-update, unified secondary UI, newest-first logs with pinned tabs`）：包含最终代码、文档与 `dist/MioBPF-v1.0.21.zip`、`dist/MioBPF-Controller-v1.0.21.apk`；已推送 `origin/main`（`git ls-remote` 回读 `refs/heads/main` = `be0e6fb…`）。附注标签 `v1.0.21` 的 tag 对象为 `4f669603f6eb0a1aa9a233edb05d251ddbda3fd6`，peel 到同一提交 `be0e6fb…`，已推送。
- GitHub Release `v1.0.21` 已发布：<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.21>，release id `488828515`，tag/commit `be0e6fb`，`draft=false`、`prerelease=false`，`published_at=2026-12-19T06:06:55Z`（GMT+8 14:06:55）；API `releases/latest` 回读指向 `v1.0.21`。
- 唯一附件 `MioBPF-v1.0.21.zip`（asset id `904668693`，29,831,827 B，`state=uploaded`，GitHub digest `sha256:0f71337f6723d7912b4611c9f6d26aa4782167505cdbf7cc78363e4433a95c7e`，与本地 SHA-256 一致，`content_type=application/zip`）；按约定不再单独上传控制器 APK。Release 正文为中文 UTF-8（回读含「日志页最新在上」与最终 zip 哈希）。
- 信息回填后另作一次 docs 提交并推送 `origin/main`，tag 仍指向 release 提交 `be0e6fb`。
- 推送备注：首次 `git push` 在 14:02 挂起于到 github.com 的旧 TCP 连接；终止后网络恢复，带 `GIT_HTTP_LOW_SPEED_TIME=20` 重试推送成功。
- 设备状态：一加 PKG110 模块仍为 v1.0.20（最终 zip 未刷入）；vivo V2217A 仅安装最终 APK 做 UI 验证；两机模块行为未在本轮重新刷机验证。

---

## 25. v1.0.22：修复热点/USB 下联网卡晚出现不自动挂载（全新安装默认自启 off）

### 25.1 根因（源码 + 真机日志）

- v1.0.20 起全新安装默认 `config/autostart.conf=off`。手动启动核心（App / `mihomoctl start`）只经 `cmdStart` 的 `spawnRulesWatch(p)` 拉起 `service.sh --rules-watch`；该循环原先只做规则自动更新，**没有 `shared sync`**。
- `shared sync` 原先只在 `service.sh` 开机主巡检循环里（[module/service.sh](../module/service.sh) 的 while 循环；自启 on 且开机后未被用户停止才运行）。全新安装默认自启 off 时主循环在 [service.sh](../module/service.sh) 开头 `autostart disabled` 处直接退出；用户停过核心再手动启动后主循环也已退出，同样缺失。
- vivo V2217A v1.0.21 真机证据：`autostart=off`，进程只有 `service.sh --rules-watch`、没有主 `service.sh`；`inbound.yaml` 的 `shared.interface` 只有默认 `[swlan0, ap0, rndis0, ncm0, usb0]`；`mihomo.log` 时间线：14:09:35 全新安装启动 `shared_interfaces=[swlan0, ap0, rndis0, ncm0, usb0]`（无 wlan1/2）→ 14:11:40 / 14:18:08 启动时检测到 wlan1，runtime 只有 `[..., wlan1]` → 热点继续启动后 `wlan2` 出现但无任何巡检把它写入 runtime，无新 `TC active` → 14:34 用户切「仅共享」再切「本机与共享」后，`ApplyMerge` 检测到 wlan1、wlan2 并热重载，两个 TC hook 都出现，热点客户端恢复。
- 不是 shared/hybrid 分支配置差异，也不涉及 `ip_forward`/nftables。`ensureSharedDefaults` 对两模式一致；`wlan1`、`wlan2` 是设备实际下游名，不能硬编码进默认候选（不同机型可能是上游 Wi‑Fi）；`iface.Detect()` 用正则动态探测。
- 次生问题：`shared sync` 原先只在检测到的网卡不在 inbound declared 列表时才重建/重载；若网卡名已在 declared（默认候选）但 runtime `shared.interface` 缺失，也会漏同步。v1.0.22 一并修复。

### 25.2 改动

- `module/service.sh`：`--rules-watch` 的 `while true` 循环每轮（15 秒）在规则检查后无条件执行 `"$CTL" shared sync >/dev/null 2>&1 || true`；**不 grep 任何 YAML**，是否处于 shared/hybrid 由 mihomoctl 内部 `iface.ModeOf(cfg)` 判断（local 时快速 no-op）；失败不退出 watcher。主循环原有 `run_logged "$CTL" shared sync` 保留作兜底（幂等）。watcher 头部注释同步更新。
- `mihomoctl/internal/cmd/sharedcmd.go`：新增纯函数 `sharedSyncDelta(declared, runtimeIfaces, detected) (added, missingRuntime)`；`shared sync` 同时比对 inbound fragment declared 与 runtime `shared.interface`。仅当 `len(added) > 0 || len(missingRuntime) > 0` 才进入 `Build → Commit → ReloadConfig`；只有 `added` 才重写 inbound 并做 revisions 校验；输出新增 `missing_runtime`，`changed=true` 表示触发过重建（即使只缺 runtime）。
- `mihomoctl/internal/cmd/sharedcmd_test.go`：新增 `TestSharedSyncDelta` 5 个 case（新网卡；已 declared 但 runtime 缺失；已同步；无下游；重复检测只记一次）。
- `module/module.prop`：`version=v1.0.22`、`versionCode=20261234`（控制器版本自动跟随）。
- 不改控制器 UI、不改 `iface.Detect()` / `ensureSharedDefaults` / `cmdSharedMode`；共享同步只热重载、不重启核心。
- 关于 grep 守卫：曾拟在 watcher 里用 `grep -Eq '^[[:space:]]+mode:[[:space:]]*(hybrid|shared)[[:space:]]*$'` 只对共享模式调用；经真机 runtime 实测该正则当时只命中 ebpf listener 的 `mode: hybrid` 第 85 行（另一处 `mode: rule` 是顶格出站模式），但为避免日后 YAML 缩进/引号变化漏触发，最终按用户确认去掉 grep，统一无条件静默调用，由 `iface.ModeOf(cfg)` 做单一事实源判断。

### 25.3 验证与产物

- Go：`go test -vet=off ./...` 全过（含新增测试），`gofmt -l` 无输出；`:app:testDebugUnitTest :app:assembleRelease` 经 `build-controller.sh` / `build.sh` 成功（版本 1.0.22 / 20261234）。
- vivo V2217A（adb `10AC7C1BAW000NP`，KernelSU）：`ksud module install` v1.0.22 zip 后 App 自动升级到 1.0.22 / 20261234；`modules_update` 暂存新文件，测试时手动把新 `service.sh` / `mihomoctl` 同步到活动模块目录以便立即验证，随后重启完成正式应用（重启后模块/App 均 v1.0.22；`ip -br link` 只剩 wlan0 UP、wlan1 DOWN，**wlan2 不存在**；`service.log` 显示 `autostart disabled`、核心未启动）。
- 故障态复现与自动恢复：
  1. 手动 `start`（inbound mode 仍为 hybrid）：核心 pid 10340、`mihomoctl __logpipe` pid 10335、只有 `service.sh --rules-watch` pid 10516，无主循环；启动时 runtime `shared_interfaces=[swlan0, ap0, rndis0, ncm0, usb0, wlan1]`（无 wlan2）。启动后 20 秒内 watcher 已自动把 `wlan1` 追加进 `inbound.yaml` 的 declared（旧版不会）。
  2. 打开系统热点开关（无任何模式切换）：约 0.9 秒后 `wlan2` 出现（`DOWN→UP`），立即检查 `shared status`：`detected=[wlan1,wlan2]`，inbound/runtime 仍无 wlan2（故障态）；约 13 秒后 `tc filter show dev wlan2 ingress/egress` 出现 `sb_share_in` / `sb_share_out`；随后 inbound declared、runtime `shared.interface` 均自动包含 `wlan2`；mihomo 日志 `14:54:53.904642575 [EBPF] TC active: mode=hybrid, … shared_interfaces=[swlan0, ap0, rndis0, ncm0, usb0, wlan1, wlan2]`。
  3. 热重载期间核心 pid 10340、watcher pid 10516 不变（未重启核心）；随后多轮 watcher 无新 `TC active`，手动 `shared sync` 返回 `missing_runtime: []`（幂等 no-op）。
  4. 本机联网正常：`cp.cloudflare.com/generate_204`=204、`www.gstatic.com/generate_204`=204、`https://www.cloudflare.com/`=200、`https://www.baidu.com`=200（`http://www.google.com/generate_204` 返回 000/无响应，与本次无关）。
  5. 热点客户端在这一轮重启后未自动重连（`ip neigh show dev wlan2` 为空），**连接热点手机的实际代理访问待用户重连后确认**；内核侧自动挂 hook 证据已具备。
  6. 测试中热点曾短暂关闭，结束后已恢复：热点 ON、mode both、核心运行中、watcher 运行中。
- 最终产物：`dist/MioBPF-v1.0.22.zip` 29,832,454 B，SHA-256 `45892b76a0bea3485290f7fc8f4ea28d4b46dff7bef5889583318ba041f9d5d2`；`dist/MioBPF-Controller-v1.0.22.apk` 1,604,991 B，SHA-256 `159513a51ae4ba1a676f6f67c4542b327e333a2fb42b02d972b8622754f66e5b`；`build/mihomoctl-arm64` 8,519,840 B，SHA-256 `f45b323c367b23f8b7c210e4c35a7df7ff30a5fda64a213fe24f32030e267eb5`；zip 19 条目，`controller/version.txt` 1.0.22 / 20261234，内置 APK/CLI 哈希与本地一致，`service.sh` 含无条件 `shared sync` 行；`module/bin/mihomo` 哈希 `d4057220…19` 不变。
- 构建备注：MinGit 缺 `chmod`/`sha256sum`，`build-controller.sh` 用 `GRADLE_BIN=…gradle.bat`（尾部 sha256sum 报 127 不影响产物），`build.sh` 用 `build/shims` 临时 shim 跑通（`build/` 不入库）。

### 25.4 提交与发布

- 提交 `3be3da4762e80c01592e5e0538d40b9182c750ef`（`MioBPF v1.0.22: auto-sync hotspot/USB interfaces from the always-on watcher`）：包含 Go/模块改动、文档与 `dist/MioBPF-v1.0.22.zip`、`dist/MioBPF-Controller-v1.0.22.apk`；已推送 `origin/main`（`git ls-remote` 回读 `refs/heads/main` = `3be3da4…`）。附注标签 `v1.0.22` 的 tag 对象为 `15b54f86b8590799871e2bba0ed0d7e004c7f709`，peel 到同一提交 `3be3da4…`，已推送。
- GitHub Release `v1.0.22` 已发布：<https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.22>，release id `488857799`，tag/commit `3be3da4`，`draft=false`、`prerelease=false`，`published_at=2026-12-19T06:58:11Z`（GMT+8 14:58:11）；API `releases/latest` 回读指向 `v1.0.22`。
- 唯一附件 `MioBPF-v1.0.22.zip`（asset id `904817527`，29,832,454 B，`state=uploaded`，GitHub digest `sha256:45892b76a0bea3485290f7fc8f4ea28d4b46dff7bef5889583318ba041f9d5d2`，与本地 SHA-256 一致，`content_type=application/zip`）；按约定不再单独上传控制器 APK。Release 正文为中文 UTF-8（回读含「热点/USB」与最终 zip 哈希）。
- 信息回填后另作一次 docs 提交并推送 `origin/main`，tag 仍指向 release 提交 `3be3da4`。
- 设备状态：vivo V2217A 已是 v1.0.22 模块 + App（热点 ON、mode both、核心运行中 pid 10340、watcher 10516；客户端实际代理待重连确认）；一加 PKG110 仍为旧版（未刷入）。

---

## 26. Phase 3：工程卫生与核心回归测试（2026-12-20）

> 目标：把真机踩过的坑固化成不依赖真机的自动化断言，并把发版风险收敛到可评审、可回滚的独立提交。共 6 笔独立提交，已全部推送 `origin/main`（代码基线 `0283100`；当前提交见 `git log -1`）。

### 26.1 提交边界一览

| 提交 | 主题 | 范围 |
|---|---|---|
| `eccf78f` | 修 `go vet` + 双栈开关测试 + init 错误可见 | 第 26.2 节 |
| `b9d9e1f` | 3gpp DNS 表驱动 + dns-guard mksh 测试 + fuzz | 第 26.3 节 |
| `e0255b8` | `dist/` 止血（`git rm --cached`） | 第 26.4 节 |
| `0705639` | dns-guard enable/disable 边界真机补测 | 第 26.5 节 |
| `57fefec` | 构建脚本去个人路径 | 第 26.6 节 |
| `0283100` | `core update` / 手动 `rules update` 拆锁 | 第 26.7 节 |

### 26.2 `eccf78f`：vet 修复、双栈开关锁定、init 错误可见

- **vet 修复**：`mihomoctl/internal/cmd/subcmd.go:160/164` 的 `errs.New(errs.CodeUsage, usage)` 改为 `errs.New(errs.CodeUsage, "%s", usage)`（非常量格式串）。这是全仓仅剩的两处 vet 报错，修完后测试流程恢复标准 `go vet ./... && go test -count=1 ./...`，不再需要 `-vet=off`。
- **双栈开关测试**：新建 `mihomoctl/internal/cmd/dnscmd_test.go`，覆盖 `setDualStack` 的默认态（仅 `#PROXY` 抑制 AAAA，国内/direct 不抑制）、开启态（移除 filter）、重复切换幂等、**关→开→关完整往返**、URL 已带其他 `#` 参数时参数不丢不拼错、用户注释保留（对完整 doc marshal 校验）、`disable-ipv6` token 清理。已知边界：`hasProxyAAAAFilter` 只识别 `=true`，显式 `disable-qtype-28=false` 不在本轮处理，只在测试里写注释说明，未改生产逻辑。
- **init 错误可见**：`module/customize.sh` 把 `mihomoctl init` 的 stderr 追加到 `$DATA/data/logs/install.log`，写入前打一行时间戳+版本标记（`=== install <ver> @ <time> ===`）；**先存 `RC=$?` 再 `ui_print`**（`ui_print` 是 `echo`，会重置 `$?`）；**绝不使用 `| tee`**（mksh 无 `pipefail`，管道会吞掉 init 的退出码）；标记行自身用 `|| true` 兜底，不影响 init。
- **文档**：交接文档顶部状态同步到 v1.0.27。
- **验收**：`go vet ./... && go test -count=1 ./...` 双绿。

### 26.3 `b9d9e1f`：3gpp DNS 表驱动、dns-guard mksh 测试、fuzz

- **androidnet 表驱动**（新建 `mihomoctl/internal/androidnet/policy_table_test.go`）：用真实形状的 `dumpsys connectivity` 样本覆盖 iQOO/OnePlus 的 Wi-Fi+蜂窝共存（绝不混入 Wi-Fi DNS）、Wi-Fi 默认时移动数据带 `#iface`、蜂窝默认时不绑接口、仅 `extra: ims` 时清空 `+.3gppnetwork.org` 注入、移动 PDN 无 DNS / 只有死 IP（0.0.0.0、127.0.0.1、fe80::）时不回退到必超时 IP、移动数据 IPv6 地址加方括号。
- **dns-guard 假工具测试**（新建 `tests/dns_guard_test.sh`）：用假 `ip`/`iptables`/`ip6tables` 隔离真实防火墙，锁定 mksh 的 `${mk_raw%%\|*}` 转义（legacy 单网卡、`v4|v6` 双族、`v4|` 部分、双族齐全四例）。
- **fuzz**：新增 `FuzzParseConnectivity`（androidnet）、`FuzzReadFrame`（daemon IPC：超长帧、半包、非法 JSON、长度头与 body 长度一致性）、`FuzzParseServicePackages`（ImsService strict 解析）三个 target，均带种子语料。
- **验收**：常规测试双绿；三个 fuzz 各 `-fuzztime=5s` 限时跑 PASS。

### 26.4 `e0255b8`：`dist/` 止血

- `git rm --cached -r dist/`：35 个已跟踪产物移出索引（**本地文件全部保留**，构建/发布不受影响）；`.gitignore` 增加 `dist/` 并把首行注释从「tracked intentionally」改为「本地生成、发布到 GitHub Releases，不再入库」；`docs/development.md` 注明**新 clone 必须先跑 `build-controller.sh`** 生成内置控制器 APK，否则 `build.sh` 会因找不到待校验 APK 报错。
- **不重写历史**：`.git` 现有约 636 MB 不因 `.gitignore` 变化缩小；不做 `filter-repo` + force push，只阻止继续膨胀。
- **对其他机器的影响**：`git pull` 后那 35 个文件会从工作区删除（未跟踪的新产物不受影响）；若那台机器上有本地未提交修改，Git 会以「本地改动会被覆盖」拒绝删除，属正常保护。

### 26.5 `0705639`：dns-guard enable/disable 边界真机补测

- 在 vivo V2217A（Android mksh，`/system/bin/sh`）把 `tests/dns_guard_test.sh` 从 4 例扩到 6 例，补回第二档当时略过的两类边界：
  - **部分失败只记成功协议族**：强制 `ip6tables` 不可用 → `enable` 返回非零且标记只写 `wlan0|`（v4 成功、v6 空）。
  - **disable 清理校验失败保留标记**：规则残留（`-C` 恒报存在）→ `disable` 返回非零且标记文件保留。
- **脚手架踩坑与修复**（这是宿主 sh 通过、真机 mksh 失败的典型差异，值得记住）：
  1. toybox `grep` 不支持 `-qxF` 组合（宿主 GNU grep 支持）→ 改为 shell 逐行精确比较；
  2. 测试 knobs 不能靠跨进程 env 传递 → 改为烘焙进生成的 shim；
  3. v4/v6 必须用**独立 state 文件**——`add_rule_set` 的规则 key 不含工具名，共用 state 会让 v6 的 `-C` 误命中 v4 写入的规则、误判「规则已存在」；
  4. shim shebang 用 `$SHELL_BIN` 动态生成（宿主 `sh` / 真机 `/system/bin/sh`）。
- **验收**：宿主 sh 与真机 mksh **均 6/6 通过**；设备临时目录已清理。生产代码未改动。

### 26.6 `57fefec`：构建脚本去个人路径

- `build.sh`：Go 查找改为 `GO_BIN` → PATH → 明确报错；aapt2 改为 `AAPT2` → PATH → `ANDROID_SDK_ROOT`/`ANDROID_HOME` 的 `build-tools/*/` → 明确报错；**缺 aapt2 从原先 WARN 跳过版本校验改为 fail-fast**（否则可能把错版本 APK 打进包）。
- `build-controller.sh`：`JAVA_HOME`（env → 从 PATH 的 `java` 推导 → 报错）、`GRADLE_BIN`（env → PATH → 报错）、SDK 必须显式提供；`GRADLE_USER_HOME` 仅在显式设置时导出。
- **Windows 兼容坑**：Git Bash 的 `-x` 对 `.bat` 判断不可靠（gradle.bat 被误判为不可执行），改为 `-f` 判存在、`-x` 判可执行并存。
- **文档**：`docs/development.md` 补完整环境变量清单——`GO_BIN`/`GOROOT`/`GOMODCACHE`/`GOCACHE`/`JAVA_HOME`/`GRADLE_BIN`/`GRADLE_USER_HOME`/`ANDROID_SDK_ROOT`（或 `ANDROID_HOME`）/`AAPT2`；`GOPROXY`/`GOFLAGS` 由脚本内部固定，无需设置。
- **验收**：显式传 env 跑通两个构建脚本（控制器 APK 哈希 `17b6bca876da5ed96677e75275f62746c72171d819f3405767d93f126647bfd3` 不变）；置空工具路径立即报错退出并给出应设的环境变量名。

### 26.7 `0283100`：`core update` / 手动 `rules update` 拆锁

- **问题**：两处更新命令在**跨网络下载期间一直持有全局 `LockFile`**，期间 App 的其它 CLI 命令会被阻塞（`AcquireLock` 最多等 5s 后报错）。
- **改法（三段式）**：
  1. **锁外**：下载到同文件系统临时文件（`os.CreateTemp`，避免跨挂载点 `EXDEV`）→ 校验（core 走 ELF 64 字节头 + SHA256 + `mihomo -t` 预检；rules 走 `fetchRule`）→ 记录快照 SHA；
  2. **加锁临界区**：重新读取快照比对——core 比对 **core 二进制 SHA + runtime config SHA**，rules 比对**目标文件 SHA**；任一不一致返回 `conflict` 短路（不替换、不重启、不改 state）；然后才备份 / 原子替换 / 重启 / 回滚 / 写元数据；
  3. **重启保留在 `LockFile` 临界区内**（`proc.Start` 另持 `ServiceLock`，两把锁交替会出现半新半旧状态）。
- **并发防覆盖**：锁内重算 SHA 与锁外快照比对，旧下载不会覆盖更新版本；rules 侧下载期间目标被改 → `conflict`。
- **测试**：
  - `corex/update_lock_test.go`（新建）：`httptest.Server` 慢 handler 证明**下载期间锁空闲**（`TryAcquireLock` 立即成功）；坏 ELF 下载 → 当前 core 与备份不变、无残留临时文件。
  - `rulesx/lock_test.go`（新建）：handler 内改写目标文件模拟并发更新 → 返回 `conflict` 且并发写入内容未被覆盖。
  - `core update` 的 conflict 路径在宿主无法端到端测（`ValidateConfig` 需真实 `mihomo -t`），靠代码审查 + rules 侧 conflict 单测覆盖，真机侧仅验证新 CLI 可运行。
- **验收**：`go vet ./... && go test -count=1 ./...` 双绿；`corex`/`rulesx` `-count=5` 压测稳定；真机 arm64 新 CLI 在隔离目录可运行、`rules list`/`rules auto-update` 正常。

### 26.8 挂起项、注意事项与未决风险

- **未做 rewrite**：`.git` 约 636 MB 保留现状，不做历史重写。

#### 26.8.1 提交 3（正式 Release 签名 + `lintRelease`）：已在 v1.1.0 启动

- **状态**：原挂起条件已触发——v1.1.0（2026-12-20）开始实施，实际改动、备份状态与验收见第 27 节。
- 实施要求：Release 只使用正式签名配置（环境变量或未跟踪的 `controller/keystore.properties`；缺钥/缺字段 fail-fast，绝不回退 debug）；先定 keystore 生成/备份方案并完成恢复演练，再做 `lintRelease` 摸底并启用阻断；一次性破坏性变更（旧 debug 安装不能覆盖升级）必须在大版本 Release Notes 置顶。
- 正式签名方案、证书指纹与离线备份/恢复流程已单独记录在 `docs/release-signing.md`；离线介质副本仍须负责人在对外发布前手动完成。

#### 26.8.2 未定位的偶发测试失败（未决风险）

- **已观察**：2026-12-20 一次全量 `go test -count=1 ./...` 出现过单次 FAIL，随后立即重跑与 `-count=5` 压测均全绿；**未保留失败包名、测试名与报错/堆栈，目前未定位根因**。`-count=5` 的稳定记录仅覆盖 `corex`/`rulesx`（见第 26.7 节），不代表全仓压测。该现象只能记为“未定位的偶发失败”，不能据此认定已经稳定。
- **发版闸门**：发版前任何未知 FAIL（或非零退出）都按未通过处理，**重跑全绿不能销账**。只有定位根因并修复复测通过（或给出可靠证据证明无害），才可解除；查不清就保留为未决风险，不能让偶发 flaky 混进发布。
- **复现时先保现场**：保留完整 stdout/stderr 与退出码、执行时间、命令（建议 `go test -count=1 -json ./...` 整份日志落盘到工作区，不入库）、`git rev-parse HEAD`、`go version`、`GOOS/GOARCH`，以及失败包名、测试名、报错与堆栈。再针对失败包/测试用 `-run` 单独重复跑并放大 `-count`（必要时加 `-shuffle=on`、`-race`），记录失败率后再判因。
- **登记表**（后续复现追加；定位修复后补提交与验证结论）：

| 日期 | 提交 / 环境 | 命令 | 失败包 / 测试 | 报错摘要 | 复现情况 | 状态 |
|---|---|---|---|---|---|---|
| 2026-12-20 | 未记录（Phase 3 期间） | `go test -count=1 ./...` | 未记录 | 未记录 | 单次 FAIL；重跑与 `-count=5`（仅 `corex`/`rulesx`）全绿 | 未定位 · 未决 |

---

## 27. v1.1.0：正式 Release 签名与 lintRelease gate（2026-12-20）

> 原“提交 3”挂起项随 v1.1.0 启动。本节记录**源码、本地构建与发布准备**（19:20 的主体记录）：`98da83e` 已于 19:24 推送 `origin/main`；尚未创建 `v1.1.0` tag / GitHub Release，线上 latest 仍为 `v1.0.27`；离线介质副本仍待负责人完成/确认。真机重装验收已在 19:28–19:32 以「全新安装」方式完成，见第 28 节（27.3 末尾的覆盖尝试与 27.4 已据此更新）。

### 27.1 版本、签名与 lint 改动

- `module/module.prop`：`version=v1.1.0`、`versionCode=20261240`（沿用逐次递增规则）；控制器由同一文件驱动，`aapt2 dump badging` 实测 `versionName='1.1.0'`、`versionCode='20261240'`。
- `controller/app/build.gradle.kts`：
  - 新增独立 `release` signingConfig，按字段读取 `MIOBPF_RELEASE_STORE_FILE` / `MIOBPF_RELEASE_STORE_PASSWORD` / `MIOBPF_RELEASE_KEY_ALIAS` / `MIOBPF_RELEASE_KEY_PASSWORD` 环境变量，或未跟踪的 `controller/keystore.properties`（`storeFile` / `storePassword` / `keyAlias` / `keyPassword`；环境变量逐项优先；`storeFile` 相对 `controller/` 解析）。
  - 缺失任一字段时不创建 release signingConfig，`gradle.taskGraph.whenReady` 在 `packageRelease` / `bundleRelease` / `signRelease*` 等打包任务出现时抛 `GradleException` 并列出缺失字段；keystore 路径不存在时 `validateSigningRelease` 失败。**不再使用 `signingConfigs.getByName("debug")`，不存在缺钥回退 debug 签名的路径。** `:app:testDebugUnitTest`、`:app:lintRelease` 和 debug 构建不需要 release 密钥。
  - `lint { abortOnError = true; checkReleaseBuilds = true }`。仅开启阻断，未加 baseline、未关检查、未修改任何生产代码。
- `.gitignore`：新增 `.release-signing/`、`keystore.properties`、`*.jks`、`*.keystore`、`*.p12`、`*.pfx`；`git check-ignore` 与 `git status` 复核未跟踪任何密钥材料。
- 文档：新增 `docs/release-signing.md`（证书指纹、签名字段、备份/恢复方案、v1.1.0 破坏性变更与发版清单）；`docs/development.md` §7 同步签名环境变量与 lint 基线。

### 27.2 Keystore、备份方案与当前状态

- 2026-12-20 生成正式 Release keystore：PKCS12、别名 `miobpf-release`、RSA 4096、`SHA256withRSA`、自签名；主题/签发者 `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`；有效期 UTC 2026-12-20 11:13:21 至 2056-12-12 11:13:21（30 年）。
- 正式证书 SHA-256：`DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`。旧 v1.0.27 APK 的签名者是 `C=US, O=Android, CN=Android Debug`（SHA-256 `ba4b51e502f9767cce0ed3579da1300fd0fde72abb7f0176c20781a212235198`），两者不同。
- 密钥本机位置：被忽略的 `.release-signing/vault/miobpf-release.p12`（同目录有公开证书 `miobpf-release-cert.pem`、公开元数据、`RECOVERY.txt`）；本机构建凭据为被忽略的 `controller/keystore.properties`。两者已用 `icacls` 限制为仅当前 Windows 用户可访问，**均不得提交**。
- 本地离线打包件在 `.release-signing/offline-backup/`：keystore ZIP 只含 keystore 与公开材料、不含密码（SHA-256 `274107b37de2c6d629d0c2780774a98c587a7ee81193ecd71dca8a88af974f3a`，本机 `MANIFEST.txt` 记录校验值）；凭据信封单独在 `credentials-media/`，需与 keystore 分开保管。
- **本地恢复演练 PASS**：在受 ACL 限制的临时目录展开备份 ZIP，用单独凭据信封里的口令执行 `keytool -list -v`，成功读取 `miobpf-release` 且 SHA-256 指纹与正式证书一致；演练副本已删除。**真正的离线介质副本尚未完成**：需负责人把 keystore ZIP 复制到两块独立离线介质/位置、把凭据另行存入密码管理器或上锁地点、在离线介质上抽检恢复并私下登记；本机 `MANIFEST.txt` 当时仍为 `offline_media_copy_status=PENDING_USER_ACTION`。完成这些之前不得对外发布 v1.1.0。详细步骤见 `docs/release-signing.md`。**后续：负责人已于 2026-12-20 20:41 确认校验并更新为 `VERIFIED_2026-12-20`，见 §30.4。**

### 27.3 本地验收（2026-12-20）

- **Go**：`go vet ./...` 通过；`go test -count=1 ./...` 首次执行全包通过（`build/go-vet-v1.1.0.log`、`build/go-test-v1.1.0.log`，均被忽略）。本次未复现历史偶发 FAIL；历史未定位记录仍保留在 §26.8.2，发版闸门不放宽。
- **Gradle**：带本机凭据执行 `:app:testDebugUnitTest :app:lintRelease :app:assembleRelease`，BUILD SUCCESSFUL；JVM 单测 18 个（`AppsPolicyDraftTest` 5、`FormatTest` 7、`ModelsTest` 4、`RootShellAndApiTest` 2）全通过。`lintRelease` 改前摸底和启用阻断后均为 **0 errors / 52 warnings / 1 hint**（warning 未修，未加 baseline；无 lint error 可触发阻断，但配置与任务实际执行已确认）。
- **缺钥 fail-fast 实测**：临时隐藏 `controller/keystore.properties` 且不设 `MIOBPF_RELEASE_*` → `:app:assembleRelease` 退出码 1，日志含 `Official Release signing is not configured` 并列出缺失字段，已有 APK 的修改时间未变（未产出新包、未回退 debug）；同一缺钥状态 `:app:testDebugUnitTest :app:lintRelease` 仍 BUILD SUCCESSFUL，证明无密钥不会阻止测试/lint；`:app:assembleDebug` 也成功，签名者仍是 `CN=Android Debug`（只影响 debug，不进入 Release）。仅用 4 个环境变量（仍隐藏 properties）执行 `:app:assembleRelease --rerun-tasks` 成功。测试后已恢复凭据文件并清除临时环境变量。
- **正式签名 APK**：`apksigner verify --verbose --print-certs` → `Verifies`，APK Signature Scheme v2 true，1 个 signer，证书 DN `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`，证书 SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`（不是 debug 证书）。
- **本地构建产物**（`dist/` 已忽略、未入库）：
  - `dist/MioBPF-Controller-v1.1.0.apk`：3,162,643 B，SHA-256 `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`。
  - `dist/MioBPF-v1.1.0.zip`：29,789,502 B，SHA-256 `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`。共 19 个条目，无 keystore/凭据/备份文件；ZIP 内 `controller/MioBPF-Controller.apk` 与 `dist/MioBPF-Controller-v1.1.0.apk` 哈希一致，`module.prop` 为 `v1.1.0` / `20261240`，`controller/version.txt` 为 `1.1.0` / `20261240`。
  - 两个正式构建脚本 `build-controller.sh`、`build.sh` 均实际运行成功（为在 MinGit 缺 `sha256sum`/`chmod` 的本机跑通，测试时仅在忽略的 `build/toolshims/` 提供临时 shim，不改仓库脚本）。
- **真机覆盖路径只做了非破坏性验证（19:20 当时记录；19:28–19:32 已补做全新安装验收，见第 28 节）**：连接的 vivo V2217A（Android 16）当时仍装 v1.0.27 / 20261239（debug 签名）。`adb install -r` 新正式签名 APK 被系统拒绝：`INSTALL_FAILED_UPDATE_INCOMPATIBLE: Existing package com.miobpf.manager signatures do not match newer version; ignoring!`；之后回读设备仍为 v1.0.27 / 20261239。**当时没有卸载旧 App，也未验证卸载重装后的完整流程**；覆盖安装必然失败（签名不同）的结论仍成立，Release Notes 必须先写清该破坏性变更。19:28 起改为全新安装路径并已验收（安装前旧模块、旧持久数据均不存在），但未验证「仅卸载旧 App、保留模块配置」的升级路径，见 28.5。

### 27.4 截至 2026-12-20 20:10 的发布前待办

- [已由负责人处理并确认] 负责人已手动将离线备份复制到 `F:\B\offline-backup`（`keystore-media/MioBPF-release-keystore-v1.1.0-20261220.zip` 7,321 B，SHA-256 `274107b37de2c6d629d0c2780774a98c587a7ee81193ecd71dca8a88af974f3a` 与预期一致；`credentials-media/…txt` 同目录另存）。2026-12-20 20:41 负责人完成校验并把 `MANIFEST.txt` 的 `offline_media_copy_status` 改为 `VERIFIED_2026-12-20`（保留 `MANIFEST.txt.bak`），本机 MANIFEST 已同步为同一内容（见 27.2 / §30.4）。
- [已完成 20:04–20:10] 第二轮从完全干净状态的真机实测：全新安装、重启默认、App/冷启动、订阅导入、核心启停、代理出口链路均通过，见第 29 节；19:54–20:00 另外补测了两条 `v1.0.27 → v1.1.0` 升级路径（旧 debug App 存在时的签名冲突提示与手动卸载/安装；仅卸载旧 App 后重新刷入时自动安装正式签名 App），见 29.4。
- [已完成 19:24] 提交已推送 `origin/main`（`98da83e`；20:10 本地/远端一致，工作区仅有交接文档未提交改动）。
- [仍待] 创建 tag `v1.1.0` 与 GitHub Release，并更新 README 的“当前版本/下载/哈希”和 v1.1.0 Release Notes（置顶签名变更提示）。目前 `releases/latest` 仍为 `v1.0.27`，README 仍写 v1.0.27。**本次文档更新未做任何对外发布动作。**
- [仍待/本轮未复测] IMS/VoLTE 通话短信、Google Play 下载、分应用策略改动、节点切换、订阅更新、热点/USB 共享、长期稳定性。

---

## 28. v1.1.0 真机全新安装验收（2026-12-20 19:28–19:32；19:47–19:50 只读复核）

> 本节补记 `98da83e` 推送后的真机进度，证据保存在被 `.gitignore` 忽略的 `build/v1.1.0-device-test/`（未入库；下文文件名均相对该目录）。结论只覆盖「安装前设备上已无旧模块目录与持久数据」的全新安装路径，不等同于从 v1.0.27 覆盖升级。`_live-*` 文件是本次更新文档时的只读补证。

### 28.1 前置状态与安装

- 设备 vivo V2217A（`00-device-model.txt`），Android 16 / SDK 36，内核 `5.10.246-gki-g02b2e21da816`（`15-mihomoctl-probe.txt`）；模块通过 `/data/adb/ksu/bin/ksud module install` 安装。
- 安装前 `00-preinstall-module-state.txt`：`/data/adb/modules/mihomo-ebpf`、`/data/adb/modules_update/mihomo-ebpf`、`/data/adb/mihomo-ebpf` 均 `No such file or directory` → 旧模块与持久数据已被清除，本次不是覆盖升级。
- `01-*`：`adb push dist/MioBPF-v1.1.0.zip`（29,789,502 B）到 `/data/local/tmp/`；设备端 `sha256sum` = `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`，与本地一致。
- `02-ksud-module-install.txt`：`ksud module install` 解包并安装到 `/data/adb/modules_update/mihomo-ebpf`；安装日志：「安装内置控制器 App v1.1.0（code 20261240）」「控制器 App 安装完成」「Done」「Module installed successfully!」。
- `03-pm-path.txt` + `04-installed-apk-apksigner.txt` + `installed-controller-v1.1.0.apk`：从设备拉回的已安装 APK 与 `dist/MioBPF-Controller-v1.1.0.apk` SHA-256 完全相同（`b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`，3,162,643 B）；dumpsys 显示 `versionName=1.1.0`、`versionCode=20261240`、`firstInstallTime=2026-12-20 19:28:37`、`lastUpdateTime=2026-12-20 19:28:37`、`apkSigningVersion=2`。`apksigner verify` → `Verifies`，V2 signer `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`，证书 SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`。即内置安装器在无旧 App 的干净环境下可直接装好正式签名控制器。
- `06-postreboot-module.txt` / `06-postreboot-app.txt`：重启后模块 `version=v1.1.0 / versionCode=20261240`，`/data/adb/modules_update/mihomo-ebpf` 已不存在；`bin/mihomoctl` SHA-256 `b4e21bdb696e1f0c4e74d4872a77829f179bd3c9d1be089861e0eb9c45596f03`，`bin/mihomo` SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`（与固定核心一致）；App 仍为 v1.1.0 / 20261240，签名集合 `[7b89917a]` 保持。

### 28.2 首次启动与默认值

- `08-install-log.txt`：`mihomoctl init` 返回 `ok:true`，`initialized` 列出 10 个默认配置/规则文件，`preserved: []`，`app_network_migration.sniffer_changed=true`，`secret_generated=true`，`rules_auto_update_baseline=true` → 全新默认配置。
- `07c-service-log-tail.txt`：重启后 `2026-12-20 19:29:18 autostart disabled (config/autostart.conf=off); leaving core stopped` → 新装默认关闭自启，核心未自动启动。
- `07b-processes.txt`（19:29:54）：只有 `mihomoctl` 进程，没有 `mihomo` 核心 → 与上一条一致。
- `09-mihomoctl-status.txt`（19:29）：`runtime_present:false`（尚未 merge）、`effective.running:false`、`autostart.enabled:false`。这是首次打开 App 前的状态。
- App：`10-am-start.txt`（intent 已投递到已有前台实例）、`11-foreground.txt`（`topResumedActivity=.../.MainActivity`）→ 首次启动后主界面在前台；`13-clean-relaunch.txt` force-stop 后冷启动 `Status: ok / LaunchState: COLD / TotalTime: 289ms`；`19-ui-and-crash-summary.txt`：冷启动后 logcat 对 `com.miobpf.manager` 无 `FATAL EXCEPTION` / ANR，App PID 16214 存活。

### 28.3 启动核心后的状态与验证

- `14-mihomoctl-status-running.txt`（核心 19:30:33 启动，文件反映该时刻）：`running:true`、`reachable:true`、`pid:15993`、`controller_version: alpha-smart-319c9cd-ebpf`；eBPF inbound `mode: local`、`local_data_plane: cgroup`、`shared_data_plane: packet_rewrite`、`self_bypass: userspace_socket_cookie`；`shared.enabled:false`、`mode:local`、`raw_mode:local`、`data_paths:local`；`dns_ipv6.enabled:false`、`ipv6:true`；`runtime_modified_at: 2026-12-20T11:30:33Z`；`fragments_changed_since_merge:false`、`unmerged_fragments: []`。启动动作本身未单独存证，但状态文件、进程表与截图互相印证。
- `15-mihomoctl-probe.txt`：`ok:true`；`oplus_gms.applicable:false`、`pins:[]`、`maps:[]`（`no Oplus netd UID limit maps pinned on this device`，该机不适用）；`result.supported:true`、`platform:linux`、`arch:arm64`、`kernel.status:ok`（`5.10.246-gki-g02b2e21da816`）、`root.status:ok`（`0`）、`cgroup2.status:warn`（`value:/sys/fs/cgroup`、`detail:"controllers: "`）、`bpffs.status:ok`。文件在 `bpffs` 字段处截断（未保存完整 JSON），以上为文件中可见内容。
- `16-core-processes.txt`：记录脚本自身 Android shell 引号错误（`syntax error: unexpected 'done'`），**不是产品失败**；`18-processes-after-test.txt` 的进程表可补证：`service.sh`（3049）、`mihomoctl daemon run`（3054）、`mihomoctl __logpipe`（15992）、`mihomo`（15993）、`service.sh --rules-watch`（16009）、`com.miobpf.manager`（16214）。该文件为 UTF-16LE 编码。
- `17-proxy-http-tests.txt`：`https://www.gstatic.com/generate_204 => HTTP 204 (curl_exit=0)`；`https://www.baidu.com/ => HTTP 200 (curl_exit=0)`。仅为 HTTP 连通性冒烟，不是分应用/热点/长期稳定性验证。
- `screenshot-dashboard-running.png`（19:31，1080×2400 真机截图）：仪表盘显示「运行中 / 已运行 57s」、eBPF 徽标、CPU 0.1% / 内存 0.7%、内网 IP 192.168.1.5、累计流量 ↑180.55 KB ↓393.99 KB、出站模式「规则」、当前节点「JP-日本 01」；四主 Tab 在底部。截图已人工目检（`19-ui-and-crash-summary.txt`）；截图时已有一个已导入订阅的节点。

### 28.4 验收后的设备演变（19:30–19:50 只读复核）

- 19:50:17 的 `_live-check-1948.txt` / `_live-status-1948.json`（本次更新文档时只读采样）：模块仍 v1.1.0 / 20261240，App 仍 v1.1.0 / 20261240（`firstInstallTime=lastUpdateTime=19:28:37`，签名集合 `[7b89917a]`）；进程 `mihomoctl`(3054)、`mihomoctl`(15992)、`mihomo`(15993)、`com.miobpf.manager`(16214) 均在；`running:true`、`reachable:true`、`pid:15993`、`started_at=2026-12-20T11:30:33Z`（= 19:30:33 +08）；`autostart=off`、`dns_ipv6.enabled=false`、`shared.enabled=false`、`mode=local`；eBPF 仍 `local/cgroup` + `shared_data_plane:packet_rewrite`；`configured.runtime_modified_at=2026-12-20T11:50:09Z`、`runtime_sha256=45b707359818a215384ff54de76703751648c976afd8c25e76cd335b1de3a320`、`fragments_changed_since_merge:false`、`unmerged_fragments:[]`；维护统计 `sb_cg_rec_value entries=64/removed=144`（运行时字段，会变化）。
- 同次只读查看 `/data/adb/mihomo-ebpf/subscriptions/meta.json`（未把订阅名/URL/节点写进文档）：`schema=2`，3 个订阅，节点数 40 / 25 / 50，均 `last_status=ok`、`update_mode=auto`，`last_updated` 分别为 `2026-12-20T11:30:29Z` / `11:37:53Z` / `11:38:27Z`。`runtime_modified_at` 在 19:38、19:50 均变化过，说明验收后设备仍被继续使用（导入/切换/更新）。**这些导入没有保存到 `build/v1.1.0-device-test/` 的命令或截图证据**，本文只作设备只读快照记录，不据此宣称订阅/节点/代理链路验收通过。

### 28.5 结论与仍未验证

- **通过（全新安装路径）**：`ksud` 刷入 v1.1.0 zip → 内置安装器在干净设备上自动安装正式签名控制器 v1.1.0（设备内 APK 哈希与 dist 一致、证书匹配） → 重启后模块生效且默认 `autostart=off`、核心未自启、daemon 常驻 → 打开 App 前台显示、冷启动无崩溃 → 核心运行 `local/cgroup` + `packet_rewrite`、reachable → HTTP 204/200 冒烟通过。签名阻塞在干净设备上不再出现。
- **未验证（不得写成已通过）**：从 v1.0.27（debug 签名 App、已有模块数据）仅卸载旧 App、保留模块配置再刷 v1.1.0 的升级路径；旧 App 存在时模块安装器遇签名冲突的提示与手动安装路径（本次安装前旧 App 已不在，`firstInstallTime` 为本次安装时间）；订阅/节点切换、分应用策略、DNS/Play/IMS/热点/USB、长期稳定性等本轮未复测（19:50 的订阅只是设备快照）。
- **发布状态**：见 §1 顶部与 §27.4——仍待真实离线 keystore 副本、tag `v1.1.0` / GitHub Release、README 版本与哈希、Release Notes；本次只更新交接文档并补充了被忽略的 `_live-*` 只读证据，没有做任何 git 提交/推送或对外发布动作。

> **后续进展（20:04–20:10）**：上述“未验证”的升级路径、订阅/代理链路已在第 29 节补测；§3 已更新为 20:10 的当前状态。

---

## 29. v1.1.0 第二轮真机实测（2026-12-20 20:04–20:10）与升级路径补测（19:54–20:00）

> 负责人说明已手动完成离线备份（`F:\B\offline-backup`）并要求从干净状态进行真机实测。以下证据位于被忽略的 `build/v1.1.0-clean-install/`（第二轮全新安装 + 功能实测）、`build/v1.1.0-upgrade-test/`（19:54–20:00 的升级路径补测，随后被 20:03 的完整卸载清空，再按第 29.1 节重装）。文中的文件名均相对对应目录。**⚠️ 本节及证据中的订阅名、URL、token、节点名、公网 IP 仅用于本次测试，不要提交到公开仓库。**

### 29.1 从完全干净状态安装与首次重启

- 20:03：`adb uninstall com.miobpf.manager` → `Success`；`ksud module uninstall mihomo-ebpf` 写入 `remove` 标记 → `adb reboot`。`01-after-clean-uninstall-reboot.txt`：`/data/adb/modules/mihomo-ebpf`、`/data/adb/modules_update/mihomo-ebpf`、`/data/adb/mihomo-ebpf`、`/dev/mihomo-ebpf`、`/sys/fs/bpf/sb_cg_rec_value` 全部 `No such file or directory`；`pm list packages com.miobpf.manager` 无输出；`ps` 无 mihomo/miobpf 进程。
- 20:04：`adb push dist/MioBPF-v1.1.0.zip` → 设备端 `sha256sum` `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`（与本地一致）→ `ksud module install /data/local/tmp/MioBPF-v1.1.0.zip`。`02-ksud-install-v110-clean.log`：`- 安装内置控制器 App v1.1.0（code 20261240）`、`- 控制器 App 安装完成`、`- Done`、`- Module installed successfully!`。
- 装后 `dumpsys package`：`versionName=1.1.0`、`versionCode=20261240`、`firstInstallTime=lastUpdateTime=2026-12-20 20:04:55`、签名集合 `[7b89917a]`、`apkSigningVersion=2`。`pm path` → `/data/app/~~jkiiu1AwJ188SKEkk0JPiw==/com.miobpf.manager-YM26WiMaT4oP4DcmvJsIfw==/base.apk`；root 拷贝到 `/data/local/tmp/installed-controller-v1.1.0.apk` 后拉回为 `installed-controller-v1.1.0.apk`，SHA-256 `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`（3,162,643 B）= `dist/MioBPF-Controller-v1.1.0.apk`；即模块内置安装器在全新设备上自动装好了正式签名控制器。
- 重启后 `03-post-reboot-check.txt` / `03-status-after-first-reboot.json`：模块 `v1.1.0 / 20261240`，`modules_update/mihomo-ebpf` 已不存在；模块内 `bin/mihomoctl` `b4e21bdb…96f03`、`bin/mihomo` `d4057220…acc19`、`controller/MioBPF-Controller.apk` `b9cf07b9…e116`；App 仍 1.1.0/20261240、签名 `[7b89917a]`。
- `03-install-log-after-reboot.txt`：首次安装 `mihomoctl init` → `ok:true`、`preserved: []`、`initialized` 10 个默认 config/rules、`secret_generated:true`、`app_network_migration.sniffer_changed:true`（全新默认配置）。
- `service.log`：`2026-12-20 20:05:31 autostart disabled (config/autostart.conf=off); leaving core stopped` → 新装默认关闭自启、核心未自启。进程只有 `mihomoctl`（daemon）与 App 进程（`com.miobpf.manager`），**没有 `mihomo` 核心**；`status`：`running:false`、`reachable:false`、`runtime_present:false`、`autostart.enabled:false`、`dns_ipv6.enabled:false`、`shared.enabled:false`（首次打开 App 前状态）。

### 29.2 订阅、核心启动、界面

- 负责人在 App 内添加 1 个订阅（名称/URL 未写入本文档）。`09-final-sub-summary.txt`：`count=1`、`node_count=25`、`last_status=ok`、`last_updated=2026-12-20T12:06:14Z`、`auto_update=false`、`update_interval_hours=24`、`update_mode=auto`；`mihomoctl sub current` 返回 `ok:true, count:1`。
- 20:06 核心已运行（`running:true reachable:true pid=13901`；20:06:24 前后，负责人在 App 内添加订阅期间，启动点击未单独留证）；`05-running-status.json`：eBPF inbound `mode:local`、`local_data_plane:cgroup`、`shared_data_plane:packet_rewrite`、`self_bypass:userspace_socket_cookie`；`shared.enabled:false`、`mode:local`、`dns_ipv6.enabled:false`。`05-probe.json`：`kernel 5.10.246-gki-g02b2e21da816`、`root ok`、`selinux enforcing`、`private_dns_mode off`、`default_route wlan0`、`bpffs ok`、`cgroup2 warn (controllers: )`；`oplus_gms.applicable:false`（本机无 Oplus netd 限制 map）。
- `07-cold-launch.txt`：force-stop 后 `am start -W` → `Status ok / LaunchState: COLD / TotalTime: 283ms / WaitTime: 291ms`；前台 `MainActivity`、App PID 18697；logcat 扫描无 `FATAL EXCEPTION` / ANR（`com.miobpf.manager`）。`07-app-running-with-subscription.png`：仪表盘「运行中 / 已运行 3m / eBPF / 当前节点 新加坡·移联01」。
- **App 界面开关实测**（`08-app-toggle-stop-start.txt`）：点仪表盘开关 → CLI 查询 `running:false reachable:false pid:0`；再点 → `running:true reachable:true pid=18929`、`started_at=2026-12-20T12:09:44Z`；随后 App UID 再测 `gstatic` 仍 204。最终截图 `09-final-dashboard.png`：`运行中 / 已运行 13s / eBPF / CPU 0.4% / 内存 0.6% / 内网 IP 192.168.1.5 / 出站模式「规则」/ 当前节点「新加坡·移联01」`。
- `09-final-status.json`：`running:true`、`reachable:true`、`pid:18929`、`fragments_changed_since_merge:false`、`autostart.enabled:false`。

### 29.3 代理链路实测与“shell UID 被排除”的注意点

- **注意**：`adb shell curl` 的 UID 2000 在 `app-policy` 的排除范围内（`exclude_uid_range: 0:9999`，`com.android.shell` 属 safety package）。shell 直连 `baidu` 200 / `gstatic` 超时只说明系统直连网络，**不能当作经过代理的证据**；§28.3 的 `17-proxy-http-tests.txt` 中 204/200 也只是 shell 直连的 HTTP 连通性冒烟，已在本轮更正表述。
- 用未被排除的 App UID 实测（`net.quetta.browser`，appId 10386，`su 10386 -c '/system/bin/curl …'`）——`09-proxy-path-evidence.txt`：
  - shell UID 2000：`https://www.cloudflare.com/cdn-cgi/trace` → `loc=CN`、`colo=SJC`（直连；精确 IP 不写入本文档）。
  - App UID 10386：同一 URL → `loc=SG`、`colo=SIN`（经代理，出口为新加坡；精确 IP 不写入本文档）。
  - App UID 10386：`https://www.gstatic.com/generate_204` → **HTTP 204**；`09-mihomo-proxy-log-lines.txt` 同期日志：`[TCP] 127.0.0.1:44728 --> www.gstatic.com:443 match Match using PROXY[[…] 🇸🇬新加坡•移联01]`（20:09:49、20:09:57）。
- 已知限制：`su 10386` 只有 `uid/gid=10386`、没有正常 App 的 `inet` 等附加组；用它访问走 `cn_ip` bypass 的国内直连目标（baidu/qq）超时且无日志，不能据此判定直连分流故障。真实 App 进程的国内直连未在本轮单独测量；代理判定以 Cloudflare trace 与 mihomo 日志为准。
- `mihomoctl delay group PROXY --timeout 5000` 返回 `ok:true`，列出 25 个节点的延迟（如默认 🇸🇬新加坡•移联01 76ms、🇯🇵日本•移联01 96ms、🇭🇰香港•移联01 132ms 等；订阅名前缀略），说明节点可达。

### 29.4 升级路径补测：`v1.0.27 (debug App) → v1.1.0`（19:54–20:00，`build/v1.1.0-upgrade-test/`）

> 这是负责人在 20:00 前后指出“已卸载模块和 App”之前，按 §27.4/§28.5 的“未验证”清单临时做的补测；完成后被 20:03 的完整卸载清空，再按 29.1 重测。**测试用的是从 GitHub 下载并校验的正式 v1.0.27 附件**（`MioBPF-v1.0.27-github.zip`，29,787,213 B，SHA-256 `6c242c…555a`），不是被重建的本地 `dist/MioBPF-v1.0.27.zip`（见 §2.3）。

- 19:54 备份：`backup-preupgrade-data.tgz`（613,464 B，SHA-256 `ac226fa1…a8bc8`）、`backup-preupgrade-appdata.tgz`（526 B，SHA-256 `5f91a142…8d1b`，仅 `mio_controller.xml` 的 `tile_running` 缓存）。
- 19:54 装回 v1.0.27：卸载 v1.1.0 App → 安装 `dist/MioBPF-Controller-v1.0.27.apk`（`versionCode=20261239`、`versionName=1.0.27`、签名集合 `[ba9e2015]`）→ 推送并 `ksud module install` **官方 v1.0.27 zip** → 重启。重启后模块 v1.0.27/20261239、App 1.0.27/20261239（debug 签名），`autostart=off` 核心未起；12 个跟踪文件的 SHA-256 中仅 `cache/nodes-index.json` 变化（重新生成），其余 11 个（`config/*`、`subscriptions/meta.json`、`rules/*`）全部一致，3 个订阅（40/25/50 节点）都在。
- **路径 A：旧 debug App 还在时直接刷 v1.1.0**（`04-ksud-install-v110-over-v1027-with-old-app.log`）→ 安装器打印：
  `- 安装内置控制器 App v1.1.0（code 20261240）`
  `! 控制器 App 安装失败：请检查签名冲突，或手动安装 /data/adb/modules_update/mihomo-ebpf/controller/MioBPF-Controller.apk`
  随后仍 `Module installed successfully!`。重启后模块是 v1.1.0，App 仍是 v1.0.27/20261239（签名 `[ba9e2015]`）；`data/logs/install.log` 显示 `initialized:[]`、`preserved` 含 10 个 config/rules 文件；`sub list` 仍 3 个订阅（40/25/50）；跟踪哈希同样仅 `cache/nodes-index.json` 变化。**提示里的 `modules_update` 路径在重启后已不存在**；重启后实际可用的内置 APK 在 `/data/adb/modules/mihomo-ebpf/controller/MioBPF-Controller.apk`（本轮用 root 拷贝到 `/data/local/tmp` 后拉回，`pulled-controller-from-module.apk` SHA-256 `b9cf…e116` 与 dist 一致）。
- 手动补救（`06-manual-uninstall-old-app.log`、`07-manual-reinstall-start.json`、`07-manual-reinstall-status.json`、`post-manual-reinstall-dashboard.png`）：只 `adb uninstall com.miobpf.manager`（旧 App），模块 v1.1.0 与 `/data/adb/mihomo-ebpf` 配置/订阅/规则哈希全部保持；再把内置 APK 拖回并 `adb install -r -g` → 20:04 前 App 变回 v1.1.0/20261240、签名 `[7b89917a]`、`firstInstallTime=19:57:45`；`am start -W` 冷启动 670ms，前台 `MainActivity`，截图显示「运行中 / 新加坡·移联01」且 3 个订阅仍在；CLI `start` → pid 14246 running/reachable。
- **路径 B：先只卸载旧 App、保留 v1.0.27 模块与配置，再刷 v1.1.0**（`08-prepare-second-cycle.log`、`08b-after-second-downgrade-check.txt`、`09-second-cycle-uninstall-app-flash-v110.log`、`10-after-second-cycle-upgrade-check.txt`、`11-final-*.json/txt`）：再次（卸载 App → `ksud` 装官方 v1.0.27 → 重启）得到 v1.0.27 模块 + 自动装上的 debug App；`adb uninstall com.miobpf.manager` 只卸 App；`ksud module install` v1.1.0 zip → 日志 `- 安装内置控制器 App v1.1.0（code 20261240）`、`- 控制器 App 安装完成`、`- Module installed successfully!`；重启后模块 v1.1.0、App v1.1.0/20261240（签名 `[7b89917a]`、`firstInstallTime=19:59:24`）；哈希仍仅 `cache/nodes-index.json` 变化；`sub list` 仍 3 个订阅（40/25/50）；`service.log` `20:00:01 autostart disabled ... leaving core stopped`；CLI `start` → pid 8741 reachable；随后按负责人要求 20:03 完整卸载清空、进入第 29.1 节重测。

### 29.5 结论与剩余事项

- **通过（20:04–20:10 干净状态真机实测）**：完全卸载 → ksud 刷 v1.1.0 → 内置安装器自动安装正式签名控制器（设备内 APK 哈希 = dist）→ 重启模块/控制器 v1.1.0 → 默认关闭自启、核心未自启、daemon 常驻 → App 界面显示/冷启动无崩溃 → 订阅导入 25 节点 → App 开关启停核心 → eBPF `local/cgroup + packet_rewrite` → **非排除 App UID 经 PROXY 出口 SG（trace `loc=SG/colo=SIN`），gstatic 204 且日志命中 PROXY** → App 开关停止/再启动（pid 18929）再测仍 204。负责人已在 App 中导入 1 个 25 节点订阅，最终设备保持**运行中**（pid 18929）。
- **通过（19:54–20:00 升级路径补测）**：旧 debug App 存在时刷 v1.1.0 → 明确打印签名冲突失败提示但不阻断模块安装；仅卸载旧 App 后模块/配置/订阅/规则保留（仅缓存索引重建），手动装内置 APK 或先卸 App 再刷模块自动装 v1.1.0 正式签名 App 均可完成；两条路径数据保持，3 个订阅仍可用。
- **仍未复测/待办**：IMS/VoLTE 通话与短信、Google Play 实际下载安装、分应用策略改动、节点切换与订阅更新、热点/USB 共享、长期稳定性。发布前仍需：创建 tag `v1.1.0` / GitHub Release、更新 README 的当前版本/下载/哈希与 v1.1.0 Release Notes（置顶签名迁移提示）。离线备份：负责人已手动复制到 `F:\B\offline-backup`（keystore 包 SHA-256 `274107b3…f3a` 与预期一致），但本机 `.release-signing/offline-backup/MANIFEST.txt` 仍为 `PENDING_USER_ACTION`、F 盘副本的 MANIFEST 也原样为 PENDING（未代改）。**本次仅更新交接文档与忽略目录证据，没有做 git 提交、tag/Release 或任何对外发布动作。**

---

## 30. v1.1.1：双栈开关免 Root + 全局双栈默认开启（2026-12-20，首个对外正式签名版本）

> v1.1.0 是内部基线、不发布；以 v1.1.1 作为首个对外正式签名版本。代码/文档主体提交 `a219308`，发布记录提交 `f8f43b1`（附注标签 `v1.1.1` 指向它，tag 对象 `c88d381871c44c0daa28c6ace609f29158e2ff99`）。证据在忽略目录 `build/v1.1.1-device-test/` 及 `build/*v1.1.1*` 日志。

### 30.1 改动

- `mihomoctl/internal/daemon/server.go` 的 `execAllowed` 增加 `case "dns"`：只允许 `{"dns","ipv6"}`、`{"dns","ipv6","on"}`、`{"dns","ipv6","off"}`，大小写敏感、拒绝其他参数/多余参数。原因：App `ModuleRepository.setDnsIpv6` 已走 `cli()` daemon-first，但 `dns` 不在白名单 → `DaemonClient.exec` 对 `not_allowed` 返回 null → 回退 `RootShell` → 触发 `su`。补齐后不再回退；`ModuleRepository` / `RootShell` / `dnscmd.go` 的 `withLock` 与热重载均未改。读状态仍走 `status` 的 `configured.dns_ipv6`（原本就已免 root）。
- `mihomoctl/internal/daemon/server_test.go`：`TestExecAllowlistTable` 新增允许 3 个与拒绝用例（未知子命令、非法 on/off 大小写、额外参数、flag 等）；新增 `TestHandleExecDNSIPv6ReadThroughDispatch`，用 `MIHOMO_DEV_ROOT` 临时配置走 `handleRequest("exec") → cmd.Dispatch → cmdDNS` 读回 `enabled:false/ipv6:true`（临时 config 带 `#PROXY&disable-qtype-28=true`）。
- 默认双栈开启：`module/defaults/dns.yaml` 所有 `#PROXY` DoH 去掉 `disable-qtype-28=true`（全局 nameserver 2 条 + Play 域名 nameserver-policy 12 条 = 14 条）；注释更新为「默认开启」。`migrateAppPolicyDNS` 改为仅在 `ipv6 != true` 时设 `ipv6: true`（不再添加过滤）；`ipv6: true + filter` 的 OFF 配置保持不变。`mihomoctl/internal/cmd/dnscmd.go` / `root.go` 帮助文案与相关注释同步；`dnscmd_test.go` 仅改测试名/注释（OFF 行为语义不变）。
- `mihomoctl/internal/rulesx/defaults_test.go`：默认 DNS 断言从“必须带 AAAA filter”改为“不得带”；`configx/app_policy_network_migration_test.go` 改为验证 legacy ipv6:false → 默认 ON 且无过滤，并验证显式 OFF（ipv6:true + filter）迁移后保持、`DNSChanged=false`。
- `controller/app/src/main/java/...` 未改业务逻辑；`controller/app/src/main/res/values/strings.xml` 设置页「全局双栈（海外 AAAA）」说明改为「默认开启：国内与海外代理均可解析 AAAA；关闭：国内双栈、海外仅 IPv4，IPv4-only 节点安全」。
- `module/module.prop`：`version=v1.1.1`、`versionCode=20261241`。控制器和模块同版本重建：`bash build-controller.sh` / `bash build.sh` 流程（本机用 MinGit sh + 临时 shim 与显式 `GO_BIN/GOCACHE/GOMODCACHE/GOFLAGS/GOPROXY/AAPT2` 跑通；临时 wrapper 位于忽略的 `build/run-build-v1.1.1.sh`，未改仓库脚本）；未改 keystore。`build/build-controller-v1.1.1.log` 中最终 BUILD SUCCESSFUL。

### 30.2 构建产物与保留

- `dist/MioBPF-v1.1.1.zip`：29,787,912 B，SHA-256 `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c`；19 entries；`module.prop` v1.1.1/20261241；`controller/version.txt` 1.1.1/20261241；zip 内 mihomoctl SHA-256 `1be3baff25f918b3ffa1b023be84c1256c69fc4bf082f6657dd221f004adcc0b`、mihomo `d4057220…acc19`、controller `bb4f0037…82aad`。
- `dist/MioBPF-Controller-v1.1.1.apk`：3,162,631 B，SHA-256 `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad`；`aapt2 badging` versionName 1.1.1 / versionCode 20261241；`apksigner`：Verifies、v2 true、1 signer、DN `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`、证书 SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`（与 v1.1.0 相同证书）。最终控制器改动仅版本号与 UI 文案（因设置页出现「关闭（默认）」旧文案，重编了一次；同一 v1.1.1 构建覆盖本地 v1.1.1 产物，未发布前允许；v1.1.0 未动）。
- `dist/MioBPF-v1.1.0.zip` 与 `dist/MioBPF-Controller-v1.1.0.apk` 原样保留（哈希 `553625…c19f` / `b9cf…e116`，大小 29,789,502 B / 3,162,643 B）；不打 v1.1.0 tag/Release。`dist/` 所有文件仍被忽略不入库。

### 30.3 验证

- Go：`go vet ./...` exit 0、`go test -count=1 ./...` 全通过（`build/go-vet-v1.1.1.log`、`build/go-test-v1.1.1.log`）；daemon 定向 `go test ./internal/daemon -run 'TestExecAllowlistTable|TestHandleExecDNSIPv6ReadThroughDispatch'` PASS。
- Gradle：`assembleRelease` BUILD SUCCESSFUL（`build/build-controller-v1.1.1.log`）；`testDebugUnitTest` + `lintRelease` BUILD SUCCESSFUL，lint **0 errors / 52 warnings / 1 hint**（`build/gradle-v1.1.1-tests-lint.log`）。凭据仍来自本机未跟踪配置/正式 keystore，未打印。
- 真机 `build/v1.1.1-device-test/`（vivo V2217A / Android 16 / KernelSU）：
  - 升级前备份 `backup-v110-pre111-data.tgz`（575,494 B，SHA-256 `a9866c711a25881589e51da23053dc08ee1eaccdde3787cceefb7fc928ed14c1`）。20:23 `ksud module install /data/local/tmp/MioBPF-v1.1.1.zip` 覆盖 v1.1.0：安装日志「安装内置控制器 App v1.1.1（code 20261241）」「控制器 App 安装完成」；重启后 module v1.1.1/20261241、`bin/mihomoctl` `1be3baff…cc0b`、`controller` `bb4f0037…82aad`、App 1.1.1/20261241（`firstInstallTime` 仍 20:04:55，`lastUpdateTime` 20:23:55，随后最终重装为 20:28:37）；升级后 11 个配置/订阅/规则哈希与升级前完全一致（`02-after-upgrade-config-sha256.txt` 对 `00-pre-config-sha256.txt` 比较无差异）；`install.log` preserved 10 个 config/rules、`initialized: []`；重启 `autostart=off` 核心未自启。升级前 `dns_ipv6=False/True`（旧 v1.1.0 默认 OFF 配置），符合「已有配置保留」。
  - 同一 v1.1.1 的最终 controller 重新出包后（仅 UI 文案+版本不变）：`ksud` 刷新模块内 APK，`adb install -r -g dist/MioBPF-Controller-v1.1.1.apk` 成功（`lastUpdateTime=20:28:37`）；设备内拉取 APK hash `bb4f0037…82aad`、签名 `[7b89917a]`。随后 `am start -W` 冷启动 `COLD / TotalTime 248ms`。
  - **免 Root 双栈切换**：在 KernelSU App Profile 将 MioBPF「超级用户」开关关闭（`ksu-root-revoked.png` 为关闭态）后，在 App 设置页点击「全局双栈（海外 AAAA）」：20:29:57 OFF→ON 成功，`dns_ipv6.enabled=True / ipv6=True`，`runtime_sha=f060e2700a4d…`；20:30:17 ON→OFF 成功，`enabled=False / ipv6=True`，`runtime_sha=3626e2d685c5…`，生效 `#PROXY` DoH 行带 `disable-qtype-28=true` 共 14 条；20:30:20 OFF→ON 成功，`enabled=True`，`runtime_sha=f060e2700a4d…` 回到第一次 ON 的值、生效过滤 0 条。三次切换核心 PID 均 15226、`started_at=2026-12-20T12:27:30Z`、`running/reachable=true`，`runtime_modified_at` 分别为 20:29:57 / 20:30:17 / 20:30:20；mihomo 日志对应三次 `Start initial configuration ... complete`（热重载），无核心重启。切换后 logcat 无 `MioBpfRoot` / `Permission denied` 错误。截图 `07-after-dns-on.png`（开关 teal + toast「已开启全局双栈：国内与海外均可解析 AAAA」）、`08-ui-after-off.png`、`08-ui-final-on.png`；状态文件 `07-after-dns-on-status.json`、`08-dns-after-off-status.json`、`08-dns-after-on-again-status.json`；DNS 文本 `07-dns-yaml-after-on.txt`、`08-dns-yaml-after-off.txt`、`08-dns-yaml-final-on.txt`。
  - 新装默认 ON（隔离验证）：`MIHOMO_DATA_DIR=/data/local/tmp/v111-fresh-data ... mihomoctl init`（临时目录，不动设备真实数据）后 `dns ipv6` 读回 `{"enabled":true,"ipv6":true,"ok":true,...}`（`06-fresh-dns-default-read.json`、`06-fresh-init-isolated.json`）；临时目录随后删除。
  - 20:34 只读状态：核心仍 pid 15226 / running / reachable，`dns_ipv6.enabled=true`；此后设备 `configured.ebpf_mode=hybrid`、`shared.enabled=true / mode=both / raw_mode=hybrid / state=active / detected=[wlan1]`（runtime 20:32:06），是双栈测试之后的后续改动，未做热点客户端实测（见 §3）。
  - 现有 1 个订阅（25 节点）在升级与双栈切换后保留（订阅/规则哈希未变）；v1.1.1 本轮未重复做外网出口实测（v1.1.0 的 App UID SG 出口/204 证据见 §29.3），未复测 IMS/VoLTE、Play 下载、分应用策略改动、节点切换、订阅更新、热点/USB、长期稳定性。

### 30.4 文档与发布

- README：`当前版本 v1.1.1`、v1.1.1 更新说明（置顶签名/卸载提示）、功能列表/CLI/设置入口、下载与 SHA-256 更新为 v1.1.1；新增 `docs/release-notes-v1.1.1.md`；`docs/release-signing.md` 更新为 v1.1.1 首个对外版本 & 检查清单 & 离线备份现状；`docs/development.md`、`docs/controller.md` 的版本/默认值/构建说明同步。
- 发布：附注标签 `v1.1.1`（tag 对象 `c88d381871c44c0daa28c6ace609f29158e2ff99`，指向 `f8f43b1bc1d9c3c454ab1ae6c3a8f943f1d90982`）+ GitHub Release <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.1>（release id `490007915`，`published_at=2026-12-20T12:35:14Z`，draft=false、prerelease=false），唯一附件 `MioBPF-v1.1.1.zip`（asset id `910601376`，`state=uploaded`，29,787,912 B，`digest=sha256:317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c` 与本地一致）。发布后 API 回读 `releases/latest` 指向 `v1.1.1`；`main` 随后仅再追加记录 release/asset id 的 docs 提交（不改代码与附件，tag `v1.1.1` 保持指向 `f8f43b1`）。v1.1.0 不发布、无 tag/Release。
- 离线备份：负责人已于 2026-12-20 20:41 确认完成校验：`F:\B\offline-backup\MANIFEST.txt` 与本机 `.release-signing/offline-backup/MANIFEST.txt` 的 `offline_media_copy_status` 均为 `VERIFIED_2026-12-20`（F: 端保留 `MANIFEST.txt.bak`；keystore ZIP SHA-256 `274107…f3a` 复核一致，两份 MANIFEST 文件 SHA-256 同为 `158709c8…573c`）。

## 31. v1.1.2：空订阅误报、重复 Toast 与索引缺失文案（2026-12-20）

### 31.1 改动

- `mihomoctl/internal/errs/errs.go`：新增 `CodeNodesIndexMissing = "nodes_index_missing"`。
- `mihomoctl/internal/nodesx/index.go`：`Load` 的 `os.IsNotExist` 分支由 `not_found` 改为 `nodes_index_missing`；`corrupt_data` 不变。改前全仓扫过 5 个调用方：`cmd/nodes.go` 的 `list`/`preselect` 直接返回错误，`subx/current.go` 只判断 `ierr == nil` 并在失败时降级，`cmd/misc.go`、`cmd/root.go` 只在 `ierr == nil` 时使用索引；没有一处对 `CodeNotFound` 做精确匹配，不会破坏已有分支。
- `mihomoctl/internal/cmd/nodes.go`：普通 `nodes list` 在无订阅、无索引且未带 `--group` 时返回 `ok:true` 空结构（`groups:[]`、`nodes:{}`、`index:{...}`、`empty_reason:"no_subscriptions"`）；有订阅仍返回 `nodes_index_missing`；`--group` 查询与损坏索引仍报错。订阅判断调用 `subx.List(p)`（`subx` 已 import `nodesx`，不能在 `nodesx.Load` 内反向 import 以免循环依赖）。
- `mihomoctl/internal/cmd/nodescmd_test.go`：新增 3 个单测：无订阅 + 缺索引返回空成功（并确认过滤查询仍为新码）、有订阅 + 缺索引返回 `nodes_index_missing`、损坏索引仍 `corrupt_data`。
- `controller/app/src/main/java/com/miobpf/manager/AppViewModel.kt`：`loadNodes()` 新增 `nodesRequestSeq`，成功与失败路径都只在 `seq == nodesRequestSeq` 时更新状态/提示；`CancellationException` 原样抛出；`ModuleCommandException.code == nodes_index_missing` 映射为中文「节点索引尚未生成，请更新一次订阅」；`notify()` 用 `lastNotice` / `lastNoticeAt` 做 1.5 秒同文案去重。
- `controller/app/src/main/java/com/miobpf/manager/MainActivity.kt`：数据加载改为 `LaunchedEffect(pagerState.settledPage, ready)`（`ready = rootGranted && moduleReady`）；`onTabChanged(pagerState.currentPage)` 独立保留；Proxies/Subscriptions 分支在 `ready` 后才加载，冷启动恢复订阅页会在探测完成后重试。`NodesScreen.kt`、`SubscriptionsScreen.kt` 移除重复的 `LaunchedEffect(Unit)` 加载（`NodesScreen` 其余两个 `LaunchedEffect` 保留）。
- `module/module.prop`：升到 `v1.1.2 / 20261242`；控制器同号重签，证书不变（`dce609…26e9`）。

### 31.2 构建产物与保留

- `dist/MioBPF-v1.1.2.zip`：29,788,950 B，SHA-256 `aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497`；19 个条目；`module.prop` / `controller/version.txt` 为 v1.1.2 / 20261242；zip 内 `controller/MioBPF-Controller.apk` 与 dist 控制器哈希一致，zip 内 `bin/mihomoctl` 与 `build/mihomoctl-arm64` 一致。
- `dist/MioBPF-Controller-v1.1.2.apk`：3,162,635 B，SHA-256 `f1d62891f58bc68cec46140b3b6f05a4791d6d5e53c2973c176427382efc406b`；`aapt2 badging` versionName 1.1.2 / versionCode 20261242；`apksigner` Verifies、v2 true、1 signer、证书 SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`。
- `build/mihomoctl-arm64`：8,388,770 B，SHA-256 `d8b5a2af9b73267dea5ed7ac70518c365547ef487fced05c58d5f3f81c9bb461`。日志：`build/go-vet-v1.1.2.log`、`build/go-test-v1.1.2.log`、`build/gradle-v1.1.2-build.log`、`build/build-module-v1.1.2.log`、`build/controller-v1.1.2-signature-verify.txt`。
- 保留：`dist/MioBPF-v1.1.1.zip` 29,787,912 B / `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c`，`dist/MioBPF-Controller-v1.1.1.apk` 3,162,631 B / `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad`；v1.1.0 两件产物也未改动。

### 31.3 验证

- Go：`go vet ./...` exit 0，`go test -count=1 ./...` 全通过；新增的 3 个 `TestNodesList*` 用例全通过。
- Gradle：`:app:testDebugUnitTest :app:lintRelease :app:assembleRelease` BUILD SUCCESSFUL；lint **0 errors / 52 warnings / 1 hint**；`apksigner` 验证新控制器为正式证书。
- 设备：vivo V2217A / Android 16 / KernelSU；证据目录 `build/v1.1.2-device-test/`（被 `.gitignore` 忽略）。
  - 升级前：App 为已重装的 v1.1.1（`firstInstallTime=20:45:33`），无订阅、无 `cache/nodes-index.json`、`runtime/config.yaml` 缺失、核心 stopped、autostart off、`dns_ipv6.enabled=true`；先做设备数据备份 `backup-v111-pre112-data.tgz`（560,632 B，SHA-256 `3641876578bf7da29e156effe59d4c150451b9a880c11fac3a7ef2511ef39cf6`）。
  - 20:57 `ksud module install /data/local/tmp/MioBPF-v1.1.2.zip` 覆盖 v1.1.1 并重启（约 49 秒到 `sys.boot_completed=1`）；模块 `v1.1.2 / 20261242`，控制器 `1.1.2 / 20261242`，`lastUpdateTime=20:57:00`、`firstInstallTime=20:45:33` 保持；设备内 `bin/mihomoctl` / `controller/MioBPF-Controller.apk` 哈希分别为 `d8b5…bb461` / `f1d6…406b`，与 dist 一致。
  - 空订阅（无索引、runtime 缺失）三条路径：冷启动后 Dashboard → 点击底栏「订阅」：订阅页显示「暂无订阅 / 点击右上角 + 添加」，无 Toast（`03-click-subscriptions-empty.png`，1s 与 3s 截图一致）；Dashboard 横滑经节点页到订阅（`04-swipe-mid-nodes-empty.png` 为节点页空态、`04-swipe-subscriptions-empty.png` 为订阅页空态）无 Toast；在订阅页 `HOME` → `am kill com.miobpf.manager` → `am start`（任务恢复，COLD，pid 14701）直接落回订阅页（`05-direct-start-subscriptions.png`）无 Toast。`logcat` 无 `MioBpfRoot` / `nodes-index` / `FATAL EXCEPTION`。
  - 添加负责人提供的测试订阅（经 CLI `sub add --url`，URL/token 未写入文档）：`sub list` count=1、node_count=25、last_status=ok；`cache/nodes-index.json` 8,355 B；`nodes list` groups=2 / nodes=25。App 从 Dashboard 点击订阅后显示卡片（`07-sub-loaded-after-cli-add.png`），点击节点底栏显示 25 个节点（`07-nodes-loaded-after-cli-add.png`）。
  - 手动把 `cache/nodes-index.json` 移到 `/data/local/tmp/v112-nodes-index-bak.json`，从订阅页点节点底栏后，截图仅 1 条中文 Toast「节点索引尚未生成，请更新一次订阅」（`08-missing-index-friendly-toast.png`，0.9s / 1.7s 相同；等待后 `08-after-toast-gone.png` 已无 Toast）；`logcat` 无 `MioBpfRoot` / `Permission denied` / `nodes-index` 错误。
  - 订阅页顶栏刷新（App UI）后显示「已更新 1/1 个订阅」（`09-after-ui-update-subscriptions.png`），2 秒后索引以 8,355 B 重建，`nodes list` 为 groups=2 / nodes=25；节点页重新显示节点（`11-nodes-after-ui-refresh.png`）。CLI 复核 `sub update all`：`ok=true total=1 updated=1 failed=0`。
  - 有订阅时再 `HOME` → `am kill` → 恢复任务（COLD，pid 15886），直接落在订阅页且卡片正常加载（`10-direct-start-subscriptions-with-sub.png`）；证明 `ready` 作为 effect key 的首次探测后重试生效。
  - 打开订阅编辑页（截图含 URL/token，验收后已从工作区与设备临时目录删除）；期间用 CLI `sub update all` 更新订阅（`last_updated=2026-12-20T13:00:44Z`），按返回键回到订阅页后卡片「更新于」从 20:59 变为 21:00（`13-after-editor-back-reloaded.png`），证明编辑页返回会重新加载。编辑页刚打开时返回亦有卡片（`12-after-editor-back.png`）。
  - 有订阅时 Dashboard 横滑两页到订阅页，卡片正常显示（`14-swipe-subscriptions-loaded.png`）。
  - 结束设备状态：`running=false / pid=0`（升级前即为 stopped；本轮未启动核心），`autostart=off`，`dns_ipv6.enabled=true`，1 个测试订阅保留（25 节点），索引存在，`runtime/config.yaml` 已由订阅更新重建；最终状态 `15-final-status.json` / `16-test-summary.txt`。
  - 未复测：核心启动/外网出口、IMS/VoLTE、Play 下载、分应用策略、热点/USB、长期稳定性。v1.1.1 的 §30.3 记录仍为历史基线。

### 31.4 文档与发布

- README：当前版本 v1.1.2、v1.1.2 更新说明、下载文件名/大小/SHA-256 更新为 `MioBPF-v1.1.2.zip`（29,788,950 B，`aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497`）；保留 v1.0.x 升级签名提示并补充 v1.1.1→v1.1.2 可直接覆盖。新增 `docs/release-notes-v1.1.2.md`；`docs/development.md`、`docs/controller.md`、`docs/release-signing.md` 已同步版本/清单。
- 发布提交 `7c0ea25de0f41279844d4b547f2d568ba887d7eb`（`v1.1.2: fix empty nodes index handling and duplicate notifications`）已推送 `origin/main`；附注标签 `v1.1.2`（tag 对象 `e2ff09bac8a011beedf0cc8cf3b9720a390ae61c`）指向该提交。
- GitHub Release <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.2>：release id `490029522`，draft=false，prerelease=false，published_at `2026-12-20T13:03:30Z`，`releases/latest` 已回读为 `v1.1.2`；唯一附件 `MioBPF-v1.1.2.zip`，asset id `910707449`，size `29788950`，state `uploaded`，digest `sha256:aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497`，body 长度 2556（与 `docs/release-notes-v1.1.2.md` 一致）；回读存档 `build/v1.1.2-release-api.json`。tag/release 后只追加 docs 提交（含 handover 与 README 的补充），未移动 tag、未重传附件；当前 main 最新提交见 `git log -1`。
- v1.1.1 的 tag `v1.1.1`、GitHub Release 与附件保持不变；v1.1.1 文档保留为历史记录。
- 离线备份状态未变：F 盘与工作区 MANIFEST 均 `VERIFIED_2026-12-20`，keystore 包未被本次发布触碰。

---

## 32. v1.1.3：核心停止时 direct 订阅 DNS 修复（2026-12-21）

### 32.1 问题与根因

- 用户真机反馈：核心运行时添加域名订阅成功（`last_update_mode: direct`），核心关闭后添加同一订阅失败，Toast 为 `download subscription failed: Get "https://***": direct dial: resolve "wap.nnpy.o…"`。诊断包 `MioBPF-diagnose.json`（2026-12-21 19:07）确认两次失败时核心 `running=false`、`.pid` 不存在、用户手动停止。
- 根因是 v1.0.16 修复链的残留结构缺陷（交接 §18 记录过同类问题）：静态 Go 二进制在 Android 无 `/etc/resolv.conf`，核心关闭时 `net.DefaultResolver` 回退 `127.0.0.1:53` / `[::1]:53`（无人监听）。本轮抓出三处仍存在的缺陷：
  1. 父 probe 预算 4s < 子 DNS/dumpsys 超时 5s，首台慢 DNS 会饿死整个回退链；
  2. `AllDNSServers()` 未按 `DefaultNetworkID` 优先——真机现场 network 102（IMS 蜂窝 IPv6 `2408:8663::1`）排在 network 103（wlan0 `192.168.1.1`/`114.114.114.114`）前；
  3. Android 上所有解析失败后仍落回坏的 `net.DefaultResolver`。
- 设备侧另确认 `settings get global private_dns_mode = null`（ROM 从未手动切换时的常见返回，等同自动），不能依赖用户先关私人 DNS。

### 32.2 实现（纯 Go CLI，未动 App 功能）

- `internal/androidnet/connectivity.go`：`AllDNSServers()` 把默认网络 DNS 排最前，`DefaultNetworkID=0` 时退化原顺序；新增单测。
- `internal/subx/systemdns.go`：dumpsys 5s→1s、单台 DNS 5s→1.5s、dial 3s→1s；候选 DNS 并发查询、按优先级取首个成功，命中即 `cancel` 其余；单台超时上移到 `lookupWithSystemDNSServers`（连 caller 传入的 lookup 也受控）；新增公共 DNS 兜底 `223.5.5.5`/`119.29.29.29`、`isAndroidHost()` 环境隔离。
- `internal/subx/directdns.go`：`lookupSystemAddrs` 抽出 `lookupAndroidSystemAddrs`（可注入 lookup 便于测试）；Android 上不再回退 `net.DefaultResolver`，非 Android 保留标准解析器。
- `internal/buildinfo/buildinfo.go`（新）：CLI 版本叶子包，避免 cmd↔diagnosex 循环依赖；`Version` 为 var，由 build.sh 的 `-ldflags -X` 注入真实模块版本。
- `internal/cmd/root.go`：`cmd.Version` / `usageText` 改 var 别名 buildinfo.Version。
- `internal/diagnosex/diagnose.go`：Bundle 新增 `cli{version,sha256,size}`，哈希由 `os.Executable()` 自哈希；新增 `diagnose_test.go`。
- `build.sh`：CLI 构建加 `-ldflags "-s -w -X mihomoctl/internal/buildinfo.Version=$MODULE_VERSION_NAME"`。
- `module/module.prop`：v1.1.3 / 20261243。控制器 App 代码未改，仅随版本号重编（正式签名不变）。
- README：新增 v1.1.3 更新说明，v1.1.2 降为历史；下载文件名/大小/SHA-256 更新；新增 `docs/release-notes-v1.1.3.md`。

### 32.2b 合并的第二批改动（同并入 v1.1.3，Release 未发）

用户审查分流配置后确认的 4 项取舍，并入本版一起收口（不另开 v1.1.4）：

- **补齐 Play DNS 例外**（真实缺陷）：`module/defaults/dns.yaml` 的 `nameserver-policy` 与 `configx/play_migration.go` 的 `playDNSExceptions` 原本只有 6 条，`rules.yaml` 有 8 条——漏 `+.gvt0.com`、`+.googleusercontent.com`。两处补齐；新增 `playRuleToDNSPolicyKey()` 与 `TestPlayRuleAndDNSExceptionsMatch` / `TestDefaultDNSHasAllPlayExceptions`（断言规则与 DNS 例外一一对应、defaults 含全部例外），并更新 `cmd/init_migration_test.go` 的迁移计数 6→8。老用户升级 `init` 也能补上。
- **PROXY=DIRECT 提示条**（不做自动切换）：`AppViewModel.directProxyHintTarget()`（纯函数：核心运行 + `proxyNow=="DIRECT"` + 首个有节点的订阅 → `Smart · <name>`），`DashboardScreen.kt` / `NodesScreen.kt` 用现有 `HintCard`（error=false）显示，点击调 `selectProxy()`；新增 `R.string.hint_proxy_direct`。用户手动切走后自然消失，不抢用户意图。
- **文档**：`docs/development.md` §4.5 补 `bypass-rule-set: [cn_ip]` 边界（入站层放行解析到中国 IP 的连接、到不了规则引擎，置顶 DOMAIN 规则对其无效）；§3.1 新增 `config/custom.yaml` 小节，核实 `DeepMerge` 语义为「map 递归、list 整体替换」——custom 的 `rules` 会覆盖默认全部规则，必须抄全（纠正了「置顶追加」的错误认知）。
- **暂缓**：`default-nameserver` / `proxy-server-nameserver` 补 IPv6（`2400:3200::1` 等）留作后续兼容性项。

### 32.3 验证

- Go：`go test -count=1 ./...` 全通过、`go vet ./...` exit 0；新增单测覆盖「首台超时不饿死回退」「默认网络优先」「全失败走公共 DNS」「命中即取消慢查询」「去重」「优先级」「诊断包 CLI 哈希」。`-race` 本机无 gcc 未跑（目标平台 `CGO_ENABLED=0` 静态，无影响）。期间 `daemon/TestServerCapsInFlightConnections` 偶发失败一次，单独连跑 3 次与随后全量均通过（时序测试，与本轮无关）。
- 真机（OnePlus PKG110 / Android 17 / KernelSU，设备 adb 547745ec）：交叉编译 `GOOS=linux GOARCH=arm64 CGO_ENABLED=0` 新 CLI（SHA-256 `1961e12b…`），推 `/data/local/tmp` + `MIHOMO_DEV_ROOT` 隔离目录测试，核心全程关闭、生产数据零改动。三类 URL 均不再报 `direct dial: resolve`：`www.baidu.com` → `HTML not YAML`（HTTP 全通）、`www.google.com` → `connect 69.171.235.22:443 i/o timeout`（已出真实 IP）、真实订阅 → `HTTP 403`（解析+连接+TLS 全通，token 被服务器拒）。诊断包 `cli` 段核对一致。测试临时文件已从设备清理，生产 CLI 未替换、核心未启动。
- 控制器 APK v1.1.3 用 Gradle 9.8.0（`D:/AgentTools/_toolchain/gradle-dist/gradle-9.8.0`，AGP 9.4.1 要求 ≥9.6）离线构建成功；`aapt2 badging` versionName 1.1.3 / versionCode 20261243。注意 `D:/AgentTools/gradle-8.13` 版本不足会 fail。
- 未复测：控制器 UI、核心启停、eBPF 转发、热点、分应用、长期稳定性——本版仅改 CLI 解析路径。

### 32.4 产物与发布状态

- `dist/MioBPF-v1.1.3.zip`：29,122,626 B，SHA-256 `6e64ff43e8d4f9ac5cabe5fe21cd1180a6ce8b562bad4642d7af2545c9e80c2b`，19 条目（与 v1.1.2 一致）；zip 内 `bin/mihomoctl` SHA-256 `047f8452733f3e66fc8428263c58d58a99b61f1d19b7608046584f7e36bb6a09`（`cli.version=1.1.3` 注入已真机核对）、`controller/MioBPF-Controller.apk` SHA-256 `0da49e0bcb5cbe1085355db3da3a2f19ded2f3c392d8f3e61e984706ce33decf`、`bin/mihomo` SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`（未变）。
- 构建环境：Go `D:/AgentTools/_toolchain/go/bin/go.exe`；Gradle 9.8.0；aapt2 `D:/AgentTools/_toolchain/android-sdk/build-tools/36.0.0/aapt2.exe`；SDK `D:/AgentTools/_toolchain/android-sdk`（`controller/local.properties` 已配置）；正式签名 `controller/keystore.properties`。
- 上述产物哈希为**第二批改动并入后重新构建**的最终值（Play 例外 + DIRECT 提示条 + 文档；CLI 因 play_migration 改动从 `73279c5f…` 变为 `047f8452…`，控制器 APK 因提示条改动从 `24500f31…` 变为 `0da49e0b…`，ZIP 从 `49e0e233…` 变为 `6e64ff43…`）。zip 内 `defaults/dns.yaml` 已核对含 8 条 Play 例外；19 条目。
- **发布状态**：代码已推送 `origin/main`（当前 HEAD `a64f9d1`），附注标签 `v1.1.3` 指向 tag 对象 `9f75936bb23e7367ae61af701743896d3cd85eb9`（peel 到 `a64f9d1a68adebb7036bf85f8d20f95d44fdd73e`），`git ls-remote` 已核对。
- GitHub Release <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.1.3>：release id `491166493`，draft=false，prerelease=false，published `2026-12-21T12:20:26Z`，`releases/latest` 回读为 `v1.1.3`；唯一附件 `MioBPF-v1.1.3.zip`，asset id `915728142`，size `29122626`，state `uploaded`，digest `sha256:6e64ff43e8d4f9ac5cabe5fe21cd1180a6ce8b562bad4642d7af2545c9e80c2b`，body 长度 3087（与 `docs/release-notes-v1.1.3.md` 一致）。回读存档 `build/v1.1.3-release-api.json`。
- v1.1.2 的 tag / Release / 附件保持不变；v1.1.1 及更早历史保留。

---

## 33. v1.2.0：自定义路由规则（2026-12-21）

### 33.1 需求与范围

- 新增「设置 → 代理 → 路由规则」：代理 / 直连 / 拦截；匹配方式 `DOMAIN-SUFFIX` / `DOMAIN` / `DOMAIN-KEYWORD` / `IP-CIDR` / `IP-CIDR6` / `DST-PORT`（支持 `8000-8080` 范围，已用 `mihomo -t` 实测确认）；多行批量添加、URL 自动归一化、启用开关、编辑、删除（二次确认）、中文错误映射与 Toast 去重。
- 唯一事实源 `config/custom-rules.json`（schema 1，原子写入 0600），与 `custom.yaml` 隔离；缺失=空列表，升级/`init` 保留。
- 注入顺序：自定义规则（按列表顺序）→ Play 例外 → `cn_domain` → 私网 → `cn_ip` → `MATCH,PROXY`；IP 规则带 `no-resolve`。
- DNS 自动联动：`DOMAIN-SUFFIX`/`DOMAIN` 的 PROXY/DIRECT 写 `nameserver-policy`（PROXY 海外 `#PROXY` DoH、DIRECT 国内 DoH）；同名 key 覆盖 dns.yaml；双栈关闭时自定义 PROXY 条目追加 `&disable-qtype-28=true`；`3gppnetwork.org` 禁止自定义并由 `injectSystemDNSPolicy` 最后覆盖。
- 评审修正（相对初始规格书）：① `REJECT` 同样受 `cn_ip` 入站旁路影响（不只是 PROXY）；② `nameserver-policy` 按域名特异性匹配、不依赖 YAML 顺序，真正要处理的是同名 key 覆盖与 3gpp 保护；③ 注入点必须在 `configx.Build` 新增 overlay（`DeepMerge` 对 list 是整体替换，不能靠 `custom.yaml`）；④ 双栈联动由 merge 读取 dns.yaml 状态动态加 filter，`HasProxyAAAAFilter` 抽到 `configx` 共享；⑤ CLI 收敛为 `rules custom list` + `rules custom apply --stdin`（与 `apps apply` 同构）；⑥ daemon `handleExec` 增加 `--stdin` 必须带 `params.stdin` 校验。

### 33.2 实现（3 个提交：CLI 后端 → daemon/诊断 → 控制器 App）

- **CLI 后端**：
  - `internal/paths/paths.go`：`CustomRulesFile()`。
  - `internal/customrules/customrules.go`（新）：模型、`Load`（缺失=空，损坏/未知字段/不支持 schema 报错 fail closed）、`Save`（`fsx.AtomicWriteFile`）、`Normalize`（域名 URL/端口/`+.`/`*.`/尾点归一化、非 ASCII 拒绝、3gpp 拒绝、IP 单地址补 `/32` `/128` 并按族归类、端口范围、ID/note 校验、≤500 条、同值同 action 去重、同值不同 action 冲突）、`RenderRules`（`TYPE,VALUE,ACTION[,no-resolve]`）、`DNSPolicy`（联动矩阵、首条优先、3gpp 跳过、双栈 filter）。
  - `internal/configx/custom_rules.go`（新）：`HasProxyAAAAFilter`（从 `cmd/dnscmd.go` 上移共享）、`proxyAAAAOff`、`injectCustomRules`（prepend rules + 注入 DNS，在 `injectSystemDNSPolicy` 之前调用）；`configx/build.go` 接入并在 `Commit` 记录 `custom-rules.json` revision。
  - `internal/cmd/rulescmd.go`：`cmdRulesWithStdin` + `custom` 分支；`internal/cmd/rulescustomcmd.go`（新）：`list` 与 `apply --stdin`（严格 JSON、schema、`withLock`、`txn.Capture(custom-rules.json, runtime, runtime.bak, nodes-index, revisions)`、Build/Commit、热重载失败回滚）；`cmd/root.go` 传 stdin；`cmd/dnscmd.go` 改用 `configx.HasProxyAAAAFilter`。
  - 单测：`customrules_test.go`、`configx/custom_rules_test.go`、`cmd/rulescustomcmd_test.go`。
- **daemon / 诊断**：
  - `daemon/server.go`：`execAllowed` 放行 `rules custom list` 与 `rules custom apply --stdin`；`handleExec` 增加 `usesCustomRulesStdin` 校验；`server_test.go` 补正反例。
  - `diagnosex/diagnose.go`：`diagJSON("config/custom-rules.json", ...)`；`diagnose_test.go` 覆盖 missing/ok/corrupt。
- **控制器 App**：
  - `core/Models.kt`：`CustomRule`；`core/ModuleRepository.kt`：`customRulesList` / `customRulesApply`。
  - `AppViewModel.kt`：`UiState` 新增 `customRules*` 字段、`loadCustomRules`、`saveCustomRules`（整份提交、失败重新读取回滚）、中文错误映射。
  - `feature/settings/RouteRulesScreen.kt`（新）：列表/空态/卡片/开关/编辑/删除确认/添加编辑弹窗（类型与匹配方式 `SelectionTabs`、多行输入、示例提示、cn_ip 提示、前端归一化与校验）。
  - `SettingsScreen.kt` 加「路由规则」入口；`MainActivity.kt` 加 `Route.RouteRules`；`strings.xml` 新增文案。
  - `module/module.prop`：v1.2.0 / 20261250。

### 33.3 验证

- Go：`go test -count=1 ./...` 全通过、`go vet ./...` exit 0（含新增 `customrules` 包与 daemon/diagnose 用例）。
- 控制器：Gradle 9.8.0 `assembleRelease` 成功（正式签名不变）。
- 真机（vivo V2217A，Android 16，KernelSU，`su` 可用）：
  - 隔离目录（`/data/local/tmp/miobpf-v120` + 真实核心 + v1.2.0 CLI）：核心关闭时 apply 成功（`validated: true`、`hot_reloaded: false`）；归一化与注入顺序、DNS 联动、双栈 off/on 增删 `disable-qtype-28=true`、禁用项不注入、非法输入（3gpp / 冲突 / 未知字段）拒绝且状态不变、`init` 重跑保留均验证通过。
  - 隔离核心运行中（PID 21706）：`DST-PORT,443,REJECT` 生效时经 mixed-port 访问 HTTPS 被拒；禁用后 `hot_reloaded: true`、PID 不变、curl 恢复 HTTP 200。
  - 生产模块升级到 v1.2.0（模块文件覆盖 + daemon 重启 + `adb install -r` v1.2.0 APK）：App 免 root 完成列表加载、添加（`Test2.Example.COM` → `test2.example.com`、ID `r_b312d521a2bf`）、开关停用、删除；均经 UDS daemon 落盘，无 su 弹窗。测试后已删除 `custom-rules.json` 并 `merge` 恢复 runtime，核心保持停止。
  - 踩坑记录：模块文件用 `cp -a` 从 `/data/local/tmp` 覆盖时保留了 0644 权限，导致 `mihomo -t` 报 `permission denied`；已 `chmod 755` + `chown -R root:root` 修复。正式 ZIP 刷入由安装器处理权限，不受影响。另 `uiautomator dump` 在该机被系统 Killed，改用 `screencap` + 坐标点击完成 UI 验收。
  - 未复测：v1.0.x 迁移、纯 IPv6 环境、长期稳定性。
- 规则格式踩坑：mihomo 规则为 `TYPE,VALUE,ACTION[,no-resolve]`（如 `DOMAIN-SUFFIX,example.com,PROXY`），初版误写为 `ACTION,TYPE,VALUE`，被真机 `mihomo -t` 捕获并修正，单测已覆盖。

### 33.4 产物与发布状态

- `dist/MioBPF-v1.2.0.zip`：29,160,346 B，SHA-256 `37bcb520de59192791c89c446ce2134622b21742819b8dd8f7c624abfe760a99`，19 条目。
- 包内 `bin/mihomoctl`：`d7f76c2c504473c45f25a7b189bb1f4601b7dd455e336e7b790ee953686024b8`（`cli.version=1.2.0` 注入）；`controller/MioBPF-Controller.apk`：`6556212893fd39f7c37f624d411c4f15b8ecff6d8acfc620685eb9e054348513`（badging 1.2.0 / 20261250）；`bin/mihomo`：`d4057220…`（未变）。
- 提交：`5687121`（CLI 后端）、`808d5f5`（daemon + 诊断）、`c2376a3`（控制器 App + 文档 + 版本）已推 `origin/main`；附注 tag `v1.2.0`（tag 对象 `b65f9ea`）已推。
- GitHub Release：id `491195710`，2026-12-21T12:44:15Z 发布（draft=false），唯一附件 `MioBPF-v1.2.0.zip`（asset id `915822321`，state `uploaded`，29,160,346 B，digest `sha256:37bcb520…` 与本地一致）；`releases/latest` 回读为 v1.2.0，回读存档 `build/v1.2.0-release-api.json`（gitignore）。
- 已知边界：`bypass-rule-set: [cn_ip]` 下解析到国内 IP 的目标对 `PROXY` 与 `REJECT` 均不生效（仅 `DIRECT` 结果一致）；纯 IPv6 nameserver 兼容性仍为后续项。

---

## 34. v1.2.1：路由规则界面打磨（2026-12-21）

### 34.1 背景与范围

- v1.2.0 发布后用户反馈 7 条 UI/UX 问题，全部集中在 `RouteRulesScreen.kt`（App 侧），CLI / daemon / 配置逻辑零改动。
- 评审取舍：① 匹配方式用 `FlowRow` 自动换行（不用 `OverlayDropdownPreference`——项目未在 `OverlayDialog` 内嵌套过下拉 Popup，定位风险未验证）；② 删除入口收进编辑弹窗按钮行三列 `删除 | 取消 | 保存`（只加宽不加高），列表卡片只留开关；③ 输入框只加 `minLines/maxLines`（3/6），不改 Miuix 统一圆角；④ 选中态用 `SelectionTabs(emphasized = true)` 可选参数，避免波及节点页/设置页已验收观感；⑤ 提前处理弹窗加高 + 键盘弹起溢出（内容 `verticalScroll`）。

### 34.2 实现

- `ui/component/SelectionTabs.kt`：新增 `wrap: Boolean = false`（`FlowRow` 两排换行）与 `emphasized: Boolean = false`（选中背景 0.16→0.28、未选中文字 `onSurface 78%`）；默认行为不变。
- `feature/settings/RouteRulesScreen.kt`：
  - 弹窗 action tabs `emphasized = true`；type tabs `wrap = true, emphasized = true`；
  - 删除确认：标题 `route_rules_delete_title`（删除规则）、正文 `route_rules_delete_confirm_fmt`（`确定删除「%1$s · %2$s」%3$s？`）、按钮 `ButtonDefaults.textButtonColors(textColor = colorScheme.error)`；
  - 抽 `actionLabelOf` / `typeLabelOf` 供卡片与删除确认共用；`RuleCard` 去掉 `onDelete` 与垃圾桶 `IconButton`，徽章背景 alpha `0.12→0.20`；
  - `RuleEditorDialog` 新增 `onDelete` 回调；编辑态按钮行三列（删除为 error 色紧凑 `TextButton`，取消/保存 `weight(1f)`）；内容 `Column` 加 `verticalScroll`；
  - 输入框 `singleLine = isEdit, minLines = if (isEdit) 1 else 3, maxLines = if (isEdit) 1 else 6`；
  - 保存按钮 `textButtonColorsPrimary(disabledTextColor = colorScheme.onSurface.copy(alpha = 0.4f))`（参数名由 Miuix 0.9.4 `ButtonDefaults` 字节码确认：`color, disabledColor, textColor, disabledTextColor`）；
  - 提示分层：`typeHint` 与 `cn_hint` 包 `Column(spacedBy(4.dp))`，`cn_hint` 加 `• ` 前缀 + 琥珀色 `0xFFE0A030`。
- `res/values/strings.xml`：新增 `route_rules_delete_title`、`route_rules_delete_confirm_fmt`（替换 `route_rules_delete_confirm`）。
- `module/module.prop`：v1.2.1 / 20261251。

### 34.3 验证

- 控制器 Gradle 9.8.0 `assembleRelease` 成功（正式签名不变）。
- 真机（vivo V2217A，Android 16，KernelSU）逐态截图验收：添加弹窗（匹配方式 3+2 两排完整、输入框 3 行、hint 分层琥珀色 `• `）、键盘弹起态（弹窗上移不遮挡、保存按钮启用态清晰）、列表卡片（仅开关、徽章加深）、编辑弹窗（三列 `删除 | 取消 | 保存` 不挤）、删除确认（标题「删除规则」、带类型文案、红色删除按钮）；App 添加 `alpha.example.com` 落盘，删除两条后 `custom-rules.json` 为 `{"schema":1,"rules":[]}`、`runtime/config.yaml` 无 `example.com` 残留。验收后测试规则已清理。
- 未复测：核心运行中的规则生效（v1.2.0 已验）、其他页面（仅 `SelectionTabs` 默认参数未变，节点页/设置页无行为变化）。

### 34.4 产物与发布状态

- `dist/MioBPF-v1.2.1.zip`：29,170,207 B，SHA-256 `e8ac669d8d0033cdf7d97e3ed4541d938ac55e54aa4639f98c1f7f84fff411a6`。
- 包内 `bin/mihomoctl`：`50204f2c4a0df256f76c5972413a79a0ce11445816eb32b8f62cb2d720aea0fc`（版本注入 1.2.1，代码未改，故与 v1.2.0 的 `d7f76c2c…` 不同）；`controller/MioBPF-Controller.apk`：`4b57502c2e73bc2f1cbecf922dfb3a9914565c5f9ad5c8679ad13b2588ee4dd0`；`bin/mihomo`：`d4057220…` 未变。
- 提交 `c79f22c`（v1.2.1: polish route rules UI）已推 `origin/main`，附注 tag `v1.2.1`（对象 `813d300…`）已推。
- GitHub Release 已发布：https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.2.1（id `491210853`，draft=false，正文取自 `docs/release-notes-v1.2.1.md`），唯一附件 `MioBPF-v1.2.1.zip`（asset `915866182`，29,170,207 B，digest `sha256:e8ac669d…` 与本地一致）；`releases/latest` 回读为 v1.2.1，回读存档 `build/v1.2.1-release-api.json`。

---

## 35. v2.0.0 分支：订阅自动更新调度（2026-12-22，基于 v1.2.1）

> 按负责人确认的「仅核心运行时由 `service.sh --rules-watch` 调度」实施；代码分支 `v2.0.0` 从 `40a7114`（v1.2.1）切出，只落这一项修复，尚未执行 v2.0.0 的换核/热重载/瘦身其余 Phase，`module.prop` 仍为 v1.2.1 / 20261251；未 push。

### 35.1 根因（v1.3.0 上排查的结论，同样适用于 v1.2.1 基线）

`subscriptions/meta.json` 的 `auto_update` / `update_interval_hours` 只被 App/CLI 保存，后端没有任何调度：`--rules-watch` 只做 rules/rules packs（v1.3.0 才有后者）/shared/system-dns；Go 没有 `sub update --if-due`/订阅 next 状态/定时器；Kotlin 只在编辑页读写字段。v1.3.0 的完整排查报告在 `chore/core-v1.19.35-baka.1` 分支的 `docs/sub-auto-update-investigation-2026-12-22.md`；v2.0.0 基线没有 rule-packs，所以只补订阅 + rules 的既有 watch，不引入 rule-packs。

### 35.2 实现（提交 `3508c06 feat(sub): schedule subscription auto-update via core-running watch`）

- `mihomoctl/internal/paths/paths.go`：新增 `SubAutoUpdateState()`=`data/sub-auto-update.json`、`SubAutoUpdateNext()`=`data/sub-auto-update.next`、`SubAutoLock()`=`cache/sub-auto-update.lock`。
- `mihomoctl/internal/subx/auto.go`（新）：
  - `SubAutoEntry{FailCount,LastAttempt,LastSuccess,NextAttempt,LastErrorCategory,LastError}` + `SubAutoState{Schema:1,Subscriptions}`；`Load/Save`（缺失=空、JSON 损坏报 corrupt、schema 校验）。
  - 到期 `subAutoDueAt` = `time.Parse(RFC3339, LastUpdated) + UpdateIntervalHours`（缺失/非法视为 1）；失败 `NextAttempt` 晚于它则取代；`subAutoNext` = 全部 auto 订阅最早时刻（没有 auto → 0）；`RefreshSubAutoNextLocked` 原子写 next。
  - `UpdateDue`/`updateSubDue`：due 为空 → `skipped:"not_due"`（顺手补写 next）；`proc.IsRunning` 为假或无 `$RT/stopped` 保护 → `skipped:"core_stopped"`；`fsx.TryAcquireLock(SubAutoLock)`（忙 `busy`）→ 重读 meta/state 复查 → 每个到期订阅走 **`UpdateOne`**（与手动完全同一路径：fetch 不持全局锁，commit 在 `withLock` 的 `cache/mihomoctl.lock` 内；因此手动与自动写同一把锁）。
  - 成功 hook 在 `commitUpdate`：hot reload 成功后 `clearSubAutoBackoffLocked` 清 `fail_count/next_attempt/last_error/last_error_category`、写 `last_success`、重算 next（手动成功也能清退避）；自动失败 `recordSubAutoFailureLocked` 累计 `fail_count++`、`next_attempt=now+{1,2,4,6}h`、`last_error_category` 按 timeout/dns/tls/connect/http_status/invalid_content/other 归类、`last_error` 经 redact 截断。
  - `sub add/edit/remove` 成功收尾 `refreshSubAutoNextQuiet`；改名 `moveSubAutoEntryLocked` 迁移 state，删除时移除；错误只记日志（missing next 由下次 watch 触发自愈）。
  - 自动日志 `[sub-auto-update] name=%q ok=true mode=direct duration_ms=…` / `ok=false mode=proxy duration_ms=… error_category=…`：只打订阅名、模式、耗时、错误类别；不打印完整 URL/token。既有 `[subscription] … error=` 仍由 `redact.String` 脱敏（URL→`https://***`）。
- `mihomoctl/internal/cmd/subcmd.go` + `root.go`：`sub update` 的 nest 解析加 `if-due` bool flag；`--if-due` 不可与目标名/`--mode` 同用；调用 `subx.UpdateDue(p)`，返回含 `ok/skipped/results/succeeded/failed/next_attempt(_epoch)` 的 JSON；help 和 usage 更新。
- `module/service.sh --rules-watch`：在 rules 块后、`shared sync` 前增加 `sub_next` 门控（`data/sub-auto-update.next`，缺失或 `now >= next` 才 `$CTL sub update --if-due`，`|| true` 静默）；未改其它启动/自启/停止逻辑，也没有引入 rule-packs。
- `mihomoctl/internal/subx/auto_test.go`（新，约 330 行）：`TestSubAutoDueAtAndNextUsesPerSubscriptionInterval`、`TestUpdateDueNotDueDoesNotFetchAndWritesNext`、`TestUpdateDueSuccessUpdatesMetaAndClearsState`、`TestUpdateDueFailureBacksOffThenSuccessResets`、`TestManualUpdateSuccessClearsBackoffAndRecomputesNext`、`TestUpdateDueSkipsWhenCoreStopped`、`TestSubAutoErrorCategory`（测试用 `MIHOMO_USER_IDS`/`MIHOMO_SAFETY_DIR`/`MIHOMO_PM_DIR` 夹具避免 pm/cmd，并复制 module defaults 的五段 config + fake core 文件）。

### 35.3 单测（全量）

- `go vet ./...` exit 0；`go test -count=1 ./...` 全部 `ok`（含新增 `internal/subx` 7 个测试；其余包原有测试通过）。工作目录 `mihomoctl`；Go `D:\AgentTools\_toolchain\go\bin\go.exe`（1.26.11），`GOMODCACHE/GOCACHE/GOPATH` 指向 `_toolchain`，`GOPROXY=off`。
- 构建（仅测试用，未发布）：arm64 `build/core-upgrade/v2-subauto/mihomoctl-arm64` 8,454,306 B / SHA-256 `b1594fc71afc54c24c686188c80283f06518c3e305b07137d90d9d220059f086`；host `mihomoctl-host.exe` 11,803,648 B；`help` 已显示 `sub update --if-due`。

### 35.4 真机 next=1 自动触发验证（隔离数据；证据 `build/core-upgrade/v2-subauto/device/`）

- 设备 vivo V2217A / Android 16 / KernelSU（USB `10AC7C1BAW000NP`；期间也完成无线调试配对，但连接列表未出现该 mDNS 端点，实际用 USB）。**生产数据不动**：先把 `/data/adb/mihomo-ebpf`、`/dev/mihomo-ebpf` 复制到 `/data/local/tmp/v2subtest/{data,runtime}`，CLI/service.sh 用 v2 构建放在设备 `/data/local/tmp/v2subtest/module/`（`MIHOMO_MODULE_DIR/DATA_DIR/RUNTIME_DIR/CORE_BIN` 环境变量指向测试副本；`CORE_BIN` 指向设备上已装的 v1.19.35-baka.1 core，仅用于 `BuildFast` 存在性/CoreVersion）。隔离副本中：删除 v2 不认识的 `config/custom-rules.json`（schema2），把 `吹雪云` 的 `last_updated` 回拨为 `2026-12-21T20:35:54Z`（已到期），`data/sub-auto-update.next=1`，`runtime/mihomo.pid=1`（`kill -0 1` 作为「核心在跑」的活 PID），runtime `stopped` 标记删除。
- 生产 core 为提供 `PUT /providers/proxies/<name>` 的真实控制器临时 `mihomoctl start`（pid 27872、reachable），测试结束后已 `stop` 恢复原 `running=false / stopped_by_user=true`。隔离 watch 由 `setsid sh …/service.sh --rules-watch` 启动（`service.log`: `2026-12-22 18:34:31 rules-watch started pid=28115`），`mihomoctl.log` 清空后观察。
- **第 1 次触发（失败退避实机路径）**：18:34:31–39（10:34:39Z）watch 自动调用 `--if-due`，日志
  `2026-12-22T10:34:39Z [sub-auto-update] name="吹雪云" ok=false mode=proxy duration_ms=8049 error_category=timeout`
  （底层 `[subscription] … result=error … https://***` 仍脱敏）；`sub-auto-update.json` 写 `fail_count:1,last_attempt:10:34:31Z,next_attempt:1797939271`；`sub-auto-update.next` 变为 **1797939271**（≈ +1h），meta `last_updated` 仍是 2026-12-21T20:35:54Z；期间 core DNS/代理节点请求超时，属当时网络并已验证退避生效（**不是代码失败**）。
- 清除隔离测试的 state 并再写 `next=1`（等 watch 下一轮 ≤15s；没有修改生产数据）：**18:35:11（10:35:11Z）自动成功**：
  `[sub-auto-update] name="吹雪云" ok=true mode=direct duration_ms=1884`
  `[subscription] update name="吹雪云" mode=direct result=ok nodes=25 hot_reloaded=true validated=false`
  测试 meta `last_updated` 变为 `2026-12-22T10:35:11Z`；state `吹雪云` 只剩 `last_success:"2026-12-22T10:35:11Z"`（`fail_count/next_attempt/last_error` 已清）；`sub-auto-update.next=1797949060` = min(免流云机场 14:17:40Z, 水牛云 14:17:48Z, 吹雪云 22:35:11Z) 中最早的 **2026-12-22T14:17:40Z**（免流云机场），证明成功清零后退避已解除并 next 取全量最早。
- 测试清理：kill 测试 watch pid 28115（lock 清理）；stop 生产 core（`stopped:true`）；删除设备 `/data/local/tmp/v2subtest` 与 v2 临时文件；生产 `subscriptions/meta.json`/`config/base.yaml`/`runtime/config.yaml` 的 SHA-256 在测试前后逐一相同（`80bbd449…`/`fff32dd8…`/`ed03e369…`，见 `device/prod-hashes-before.txt`/`after.txt`）。
- 证据文件：`device/test-data_data_logs_mihomoctl.log`（含上述 4 行）、`test-data_data_logs_service.log`、`test-data_data_sub-auto-update.json`、`test-data_data_sub-auto-update.next`、`test-data_subscriptions_meta.json`、`test-meta-before/modified.json`、`device/run-watch.sh`。**未做**：没有等真实 12h 自然到期（用 next=1 + 回拨 last_updated 加速），没有在 v2 完整换核/瘦身之后重新跑整机回归；这些属于后续 v2.0.0 Phase。

---

## 36. v2.0.0 第 1 批：换核 v1.19.35-baka.1 与版本 20261270（2026-12-22）

> 从 `a498a53` 的 v2.0.0 分支继续；只做此前确认的 4 批中的第 1 批：换核、同步 pin 元数据、版本升级；未带入 v1.3.0/feature 分支的 rule-packs/customgroups/规则包/custom-rules schema2，也没有改 Smart `sticky` 生成。**未 push、未发布**。证据在 gitignored `build/v2-batch1/`（含真实依赖/配置，禁止提交）。

### 36.1 改动

- `module/bin/mihomo`：替换为 v1.19.35-baka.1 ELF（70,166,808 B，SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`；同 `build/core-upgrade/assets/mihomo-android-arm64-v8-v1.19.35-baka.1`）。
- `mihomoctl/internal/corex/core.go`：`PinnedVersion=v1.19.35-baka.1`、`PinnedCommit=4174f46363aa5b91d3d2162d7ab935891f76ea90`、`PinnedSHA256=a05434f3…2882868`、`PinnedSourceURL=.../v1.19.35-baka.1/mihomo-android-arm64-v8-v1.19.35-baka.1.gz`；`tests/integration.sh` 的 pinned 断言同步为新版本/新 SHA。
- `module/module.prop`：`version=v2.0.0`、`versionCode=20261270`（严格大于设备已装 v1.3.0 的 `20261260`）；`module/defaults/inbound.yaml` 核版本注释同步。控制器版本由 `module.prop` 驱动，随版本重编为 2.0.0/20261270，没有 App 业务代码改动。
- `docs/development.md`：固定核心哈希/§2.1 核心表更新为 v1.19.35-baka.1；注明新核 `sticky` 缺省为 false（v1.3.0 的 `sticky:true` 兼容写入**没有**带进 v2.0.0；显式 `sticky:false` + `prefer-ipv6` 联动仍属第 3 批）。
- 本批没有新增 Go 代码；`v2` 之前的订阅自动更新改动（`3508c06`、`a498a53`）不变。

### 36.2 构建与门禁

- `go vet ./...` exit 0；`go test -count=1 ./...` 全通过（日志 `build/v2-batch1/logs/go-vet.log`、`go-test.log`）。
- Gradle：`testDebugUnitTest assembleRelease` BUILD SUCCESSFUL；APK `aapt2` 实测 `versionName=2.0.0`、`versionCode=20261270`，`apksigner` V2 正式证书 `dce609…26e9`。
- **`lintRelease` 仍失败**：5 errors / 58 warnings / 3 hints，全部为 `RouteRulesScreen.kt:367/375/386/401/511` 的 `LocalContextGetResourceValueCall`（v2.0.0 基线代码没有 v1.3.0 分支里改用 `LocalResources.current` 的顺带修改；本批未改该文件，未擅自改业务代码）。因此本批不能宣称“全门禁绿”，发布前需决定是否把该 5 处机械修复纳入或独立处理。日志 `logs/gradle-v2.0.0-batch1.log`。
- 产物（暂存 `build/v2-batch1/out/`，没有留在 `dist/`，避免被当正式发布包）：
  `MioBPF-v2.0.0.zip` 29,849,232 B `26cea59e5a9d2dd5b25f78fd7c4e4fbbb7eb37df4a8765e2906110d926a6a4d5`；
  `MioBPF-Controller-v2.0.0.apk` 3,230,431 B `c74103691341a163f055b217281b20e8b14b03a1e7ca78fd57690f839c405d74`；
  `mihomoctl-arm64` 8,454,306 B `1666e300672eab04f0b49d714c5ae4cf44c057f2751a4a1c51d9a26c61eb0ef9`；host CLI `bc2adfd6…1fcb`。
- 构建环境：Go 1.26.11（`D:\AgentTools\_toolchain\go\bin\go.exe`）；JDK17 `D:\AgentTools\jdk-17.0.2`；Gradle 9.9.1；`GRADLE_USER_HOME=D:\AgentTools\gradle-home`（首次用 `_toolchain\gradle-home` 无 AGP 缓存失败，已改对）；MinGit 的 `sh.exe` 执行 `build.sh`，PATH 需带 `build\shims`（chmod/sha256sum 兜底，zip 模式由 Python 固定）。

### 36.3 真机安装、卡启动与恢复（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM）

- **安装前**：设备 v1.3.0 / 20261260，App 1.3.0 / 20261260；`/data/adb/mihomo-ebpf` 的 config/data 哈希、模块副本和设备端完整 tar 备份在 `build/v2-batch1/device/before/`（`device-adb-before.tar` 89,217,536 B，SHA-256 `1e635aba…83c1`）。生产核心原本停止。
- `ksud module install` 推送的 v2 zip SHA 与本地一致，安装输出 `Module installed successfully!`；customize 自动把 App 升到 **2.0.0 / 20261270**（`firstInstallTime` 仍 2026-12-20 20:45:33，`lastUpdateTime=2026-12-22 18:44:47`）。但 **`mihomoctl init` 返回 1**：`custom-rules.json schema 2 is not supported (want 1)` —— v1.3.0 时代留下的 `config/custom-rules.json` 是 `{"schema":2,"rules":[]}`，v2.0.0 基线只认 schema1。此时文件内容/哈希未变。
- **首次重启未起系统**：安装后执行 root `sync; reboot`，超过 4 分钟 ADB 未回；用户手动进 fastboot。`fastboot devices` 可见 `10AC7C1BAW000NP`；`fastboot boot <stock>` 被拒绝 `remote: 'unknown command'`。改用 `D:\backup\boot-16.5.18.0.W10.img`（唯一同版本原厂 boot，SHA-256 `35b0f3b6…3496bf`）刷 boot 分区（只写 boot，不动 /data）→ 83s 后 ADB/系统恢复，App 仍 2.0.0，数据完整。**`boot` 分区曾短暂被刷成原厂，随后已刷回带 KernelSU 的 `D:\workspace\2026-12-17-03-26-10\device-survey\boot-current.img`（SHA-256 `b64fd15c…0bc36`）**。
- **安全模式抢救**：普通 `adb shell setprop persist.sys.safemode 1` 被 SELinux 拒绝；于是离线复制 `boot-current.img` 的 ramdisk，改 `system/etc/ramdisk/build.prop` 加 `ro.sys.safemode=1`，按 `android_bootimg` patcher 同样规则把 0x6c0 的 AVB header 迁到新位置（0x3550000）并更新 footer 的 original_image_size/vbmeta_offset，重新压 LZ4-legacy（本次用纯 literal block，脚本 `recovery/make_safe_boot.py`）。第一次忘了迁 AVB header 被 bootloader 打回 fastboot；修正后 `boot-ksu-safemode.img` SHA-256 `9901a32f…ea2841d9` 启动成功，24s ADB 上线。KernelSU logcat：`safemode: true`、`safe mode, skip post-fs-data scripts and disable all modules!`。
- **安全模式内操作**：`ksud module uninstall altdb`（用户说的 `altab`，实际模块 id `altdb`，ADB over TCP/vsock v0.4.0）→ `remove` 标记；重新启用其余 10 个原模块（`aot_compiler auditpatch hma_oss_zygisk packageinstaller tricky_store wifiturbo xiaocaiye yt-morphe zygisk_lsposed zygisksu`），仅 `mihomo-ebpf` 保留 `disable`；再刷回 `boot-current.img`。恢复后普通启动 24s、系统/桌面正常、root 正常。
- **受控复测**：随后仅 `ksud module enable mihomo-ebpf` 并以系统 `adb reboot` 重启 → **22s ADB 上线、16s 后 `sys.boot_completed=1`、无 safe 属性、无 `disable`**；`service.log` 新增 `19:13:35 autostart disabled ... leaving core stopped`。之后 `mihomoctl stop` 完再 `adb reboot` → 30s ADB、boot_completed=1。**最初那次卡启动在复测中未复现**；倾向是安装更新后的首次过渡/此前 `su reboot` 非正常重启的偶发状态，但**没有确证根因**，不能把“安全模式能救”当成问题已修。复测成功说明当前已安装的 v2 模块可正常连续重启。
- **数据兼容处理（仅设备数据，不改代码）**：备份后在设备上把空规则从 `{"schema":2,"rules":[]}` 无损改成 `{"schema":1,"rules":[]}`；原文件保留为 `config/custom-rules.json.v13-schema2`（`a7e735d9…`）。随后 `mihomoctl merge` 成功 `validated=true`、`warnings=[]`、runtime SHA `6f6e5b05…bb95a`；`start --timeout 30` 成功：pid **13496**、`running=true`、`reachable=true`、`controller_version=v1.19.35-baka.1`、`/ebpf` inbounds mode=hybrid；`mihomoctl status` 显示 `runtime_sha256=6f6e5b05…bb95a`、`dns_ipv6.enabled=true`、`shared.state=active`、`reachable=true`。之后已 `stop`，当前 core 停止、autostart=off。说明：v2.0.0 覆盖装有 v1.3.0 数据时，旧 schema2 文件会挡 `init/merge`；本次是人工无损降级空文件，**未在代码里加迁移**（是否纳入后续需负责人定）。
- **当前设备状态**：模块 **v2.0.0 / 20261270 已启用**、App 2.0.0/20261270；其余 10 个模块已恢复启用，**`altdb` 已卸载**；`mihomo-ebpf` 的 `disable` 不存在（复测后），core 当前停止（`stop`→第二次 reboot 后 autostart off），`ro.sys.safemode`/`persist.sys.safemode` 均为空。`final-state.txt`、`final-core-status.json`、`after-retest-*` 在 `build/v2-batch1/device/`。
- **未做**：第 2–4 批（cn_ip 异步热重载、sticky:false+prefer-ipv6、diagnose /ebpf）、v2.0.0 其他瘦身项、version/tag/GitHub Release/push、Node import（已定 v2.1.0）、v1.3.0 feature 数据迁移的代码实现；没有把事故中临时 safe boot 镜像/脚本放进产品路径。

---

## 37. v2.0.0 第 2 批：cn_ip 异步热重载（2026-12-22）

> 承接 `09f1ba4`（第 1 批）；只做已确认的“cn_ip 异步热重载 + 测试断言”，未 push。证据：`build/v2-batch2/{logs,out,device}`（真实订阅/配置，忽略目录）。

### 37.1 改动

- `mihomoctl/internal/rulesx/rules.go`：
  - `UpdateResult` 新增 `ProviderUpdated bool`（`json:"provider_updated,omitempty"`）和 `BPFSync string`（`json:"bpf_sync,omitempty"`）；`Restarted` 字段保留兼容但不再置真。新增 `BPFSyncAsync = "async"`。
  - `runtimeOps` 移除 `restart`；`defaultRuntimeOps` 不再绑定 `restartCore`。`applyDownloaded` 在核心运行、内容变化时统一调用 `ops.hotReload`（`PUT /providers/rules/<name>`）——**cn_ip 与 cn_domain 走同一路径，不再 `proc.RestartIfNotStopped`**。
  - 热更新成功：`hot_reloaded=true`、`provider_updated=true`；`bypassReferenced` 为真时再记 `bpf_sync="async"`，不写 `synced`。失败仍回滚旧文件；停止守卫/取消的错误路径保留并统一到热重载文案（`ErrStoppedByUser` → `core_stopped`，不进退避）。
- `mihomoctl/internal/rulesx/bypass.go`：保留 `parseBypassRuleSets` / `loadBypassRuleSets`（runtime + `config/inbound.yaml` 并集、local/shared scope 均解析）；现在仅用于给结果标注 `bpf_sync=async`，不再用于决定重启。删除不再使用的 `restartCore` 与 `time`/`proc` import。
- 语义依据（新核源码）：`ruleSetProvider.Update()` 返回 204 前已更新内存 strategy 并调用 `tunnel.RuleUpdateCallback().Emit(rp)`；`Callback.Emit` 对每个注册回调执行 `go element.Value(item)`，eBPF inbound 的 `updateBypassRuleSet → refreshBypassCIDRsLocked` 在异步 goroutine 中写编译后的 bypass policy（失败由核心的 interface-update retry scheduler 处理）。所以 CLI 只能确认 provider 已更新，不能声称 BPF map 已同步。
- 测试：`internal/rulesx/auto_test.go`（helper 改为返回 ops+reload 计数；due 成功 `reloaded=2`；`cn_ip` 断言 HotReloaded+ProviderUpdated+BPFSyncAsync+非 Restarted，`cn_domain` 断言 HotReloaded+ProviderUpdated 且无 `bpf_sync`；stop-before-reload 等测试改名/改写）、`update_test.go`（`TestUpdateOneBypassRuleHotReloadsAsync`、普通规则 hot reload、bypass/普通 reload 失败回滚）、`lock_test.go` 去掉 restart 字段；`tests/integration.sh` 第 361–384 行断言改为 PID 不变、`provider_updated` 与 `bpf_sync=="async"`、无 `restarted`，`cn_domain` 仍 PID 不变。`sh -n tests/integration.sh` 通过。
- 文档：`docs/development.md` §4.7/§3.x 描述、`README.md` 规则集功能行、`docs/controller.md` 历史更新注记改为异步语义（历史 `cn_ip` 重启注记标注 v2.0.0 已替代）。

### 37.2 单测/构建

- `go vet ./...` exit 0；`go test -count=1 ./...` 全通过（`go vet` 空日志、`go-test.log` 在 `build/v2-batch2/logs/`）。本批只改 Go/tests/docs，没有 App 代码，未重跑 Gradle。
- `build.sh`（`CONTROLLER_APK=build/v2-batch1/out/MioBPF-Controller-v2.0.0.apk`）BUILD exit 0；产物留在 `build/v2-batch2/out/`（未放 `dist/`）：
  - `mihomoctl-arm64` 8,454,306 B，SHA-256 `e888e79ba15182b0de0d0d310c6f026d205059772e715763ec3300b334418b45`；
  - `mihomoctl-host.exe` 11,798,016 B，SHA-256 `dc976e55e8e1cca41cd8736a8c7e79fc35b4f3b15d0a5c052448afe49ad903dd`；
  - `MioBPF-v2.0.0.zip` 29,847,898 B，SHA-256 `6340e4329a5262be5e6f508771f167f4a548bf538698e6f42fa87c3ae658c7e1`（只在本批 staging；最终包待第 4 批后重建）；
  - 控制器 APK 未变（`c7410369…`），core 未变（`a05434f3…`）。

### 37.3 真机（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM；USB `10AC7C1BAW000NP`）

- 用 `adb push /data/local/tmp/mihomoctl-v2batch2` → `/data/adb/modules/mihomo-ebpf/bin/mihomoctl.new` → `chmod 755` → `mv` 替换；旧 CLI 备份 `/data/local/tmp/mihomoctl-v2batch1.bak`（SHA `1666e300…`）。随后用 **`adb shell svc power reboot`** 正常重启：32s 后 ADB 回来，`sys.boot_completed=1`；模块 CLI SHA 为 `e888e79b…418b45`，`core status` 仍 `matches_pin=true`、`v1.19.35-baka.1`、`running=false`（autostart off），`service.log` 新增 `19:22:44 autostart disabled ... leaving core stopped`。
- `mihomoctl start --timeout 30` 成功：pid **8308**、`running=true`、`reachable=true`；更新前 `rules/cn_ip.mrs` SHA `aa4ca144…eab7`，测试用合法备用 ipcidr mrs 为 `build/p2-mrs/gp_tg_ip.mrs`（145 B，SHA `d121af95…c527b3`，push 到 `/data/local/tmp/cn_ip_test_alt.mrs`）。
- 真实执行 `/data/adb/modules/mihomo-ebpf/bin/mihomoctl rules update cn_ip --url file:///data/local/tmp/cn_ip_test_alt.mrs`，返回（`device/cn-ip-update-result.json`）：
  `"ok": true, "hot_reloaded": true, "provider_updated": true, "bpf_sync": "async"`，`sha256=d121af95…c527b3`、`bytes=145`，无 `restarted`；目标文件 SHA 变为 `d121af…`，`cn_ip.mrs.bak` 为原 `aa4ca144…eab7`。
- 更新后 `mihomoctl status`：`pid=8308`、`reachable=true`、`running=true`、`runtime_sha256=6f6e5b05…bb95a` 不变；**PID 未变，无核心重启**（`device/after-update.txt`）。`mihomo.log` 无新的 EBPF refresh 错误行（核心异步 callback 无成功/失败同步回执，CLI 不等待它）。
- 测试后从 `.bak` 还原 `rules/cn_ip.mrs` → SHA `aa4ca144…eab7`（`.bak` 同为原 SHA），`mihomoctl stop` 返回 `stopped:true`（pid 8308），删除临时备用 mrs fixture；最终 `core status` running=false、`matches_pin=true`、模块 enabled、`sys.boot_completed=1`、`ro.sys.safemode` 为空。最终快照 `build/v2-batch2/device/final-state.txt`。
- 说明：`tests/integration.sh` 本轮只做 `sh -n` 语法检查；没有在 Windows 主机跑完整 integration harness，等价行为以真实设备手动验证 + Go 单测覆盖；未重测设备上 `cn_domain` 的实际请求（同函数热路径已有 Go 单测与旧版集成断言）。

---

## 38. v2.0.0 第 3 批：Smart 原生 sticky:false + 双栈联动 prefer-ipv6（2026-12-22）

> 承接 `d63bfce`（第 2 批）；只做第 3 批，未 push。证据在 `build/v2-batch3/{logs,out,device}`（忽略目录）。

### 38.1 改动

- `mihomoctl/internal/configx/subgroups.go`：`Smart · <sub_name>` 生成 map 显式写 `"sticky": false`；`"prefer-ipv6"` 取 `preferIPv6 := !proxyAAAAOff(mapOf(merged["dns"]))`（放在组生成循环外只算一次）。`proxyAAAAOff` 与 `custom_rules.go` 自定义 DNS 注入及 `dns ipv6` 开关用同一套探测：存在带 `disable-qtype-28=true`/`disable-ipv6=true` 的 `#PROXY` nameserver 即双栈 OFF → `prefer-ipv6:false`，无过滤（双栈 ON）→ `true`。`mihomoctl dns ipv6 on/off` 的既有 `Build→Commit→ReloadConfig` 流程会从 `dns.yaml` 重新生成并热重载 Smart 组，不需要单独写状态文件。
- 设置结果始终是显式 bool（不是省略字段）：ON 组为 `sticky:false, prefer-ipv6:true`；OFF 组为 `sticky:false, prefer-ipv6:false`；`sticky:false` 不再依赖新核未写字段时的默认值。
- `mihomoctl/internal/configx/build_test.go`：既有 `TestApplySubscriptionOverlayAllMountedNativeLayout` 的 Smart 断言加入 `g["sticky"] == false`；新增 `TestApplySubscriptionOverlayPreferIPv6FollowsDualStack`，两个子用例 `dual_stack_on`（`#PROXY` 无过滤 → `prefer-ipv6:true`）与 `dual_stack_off`（`#PROXY&disable-qtype-28=true` → `prefer-ipv6:false`），两者都断言 `sticky` 显式 false。
- `module/defaults/proxy-groups.yaml` 头部注释同步（`sticky:false`、`prefer-ipv6` 跟双栈开关）；`docs/development.md` Smart 字段说明、`README.md` 全局双栈功能行补充联动；历史段落未改语义。

### 38.2 单测/构建

- `go vet ./...` exit 0；`go test -count=1 ./...` 全通过（`build/v2-batch3/logs/go-vet.log`、`go-test.log`）；本批仍无 Android 业务代码，未重跑 Gradle（`lintRelease` 的 5 条历史错误留第 4 批处理）。
- `build.sh` exit 0，`build/v2-batch3/out/`：`mihomoctl-arm64` 8,454,306 B `57eb1fcb5e46889c6bad1f1555a8db2c8f31d01b4c2167e312850830139b1ee5`；`mihomoctl-host.exe` 11,798,016 B `aa1bbbb9fe4d788ac86180974167084dfddaa3fd6bbd36f5a15b6c2b469b1525`；`MioBPF-v2.0.0.zip` 29,848,128 B `9555bc0a4ea06d96b5b6a661dbacdd1b0ac3e4ef2fbd94f84287fde7ba0475a4`。core（`a05434f3…`）与控制器 APK（`c7410369…`）未变；zip 仍只是本批 staging，最终包等第 4 批收口重建。

### 38.3 真机验证（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM）

- 接第 2 批结束状态（core stopped、模块 enabled、`cn_ip` 已还原原 SHA）。`adb push` 新 CLI → `/data/adb/modules/mihomo-ebpf/bin/mihomoctl.new` → `chmod 755` → `mv` 覆盖；备份旧 CLI 为 `/data/local/tmp/mihomoctl-v2batch2.bak`（SHA `e888e79b…418b45`）。`adb shell svc power reboot`：30s ADB 回、18s 后 `sys.boot_completed=1`；模块 CLI SHA `57eb1fcb…b1ee5`，`matches_pin=true`，`running=false`（autostart off）。
- `mihomoctl merge`：`ok=true, validated=true, warnings=0`，`runtime_sha256=d5a56fa551ff18d65ad30f4ba60a91a177256485bf4e67c5b1a30d75220704ac`；runtime 中 3 个 Smart（免流云机场、吹雪云、水牛云）均 `sticky: false`、`prefer-ipv6: true`（当时 `dns ipv6` 显示 enabled=true/ipv6=true）。`start --timeout 30` 成功：pid **8525**、`reachable=true`。
- **OFF**：`mihomoctl dns ipv6 off` → `changed=true, dual_stack=false, hot_reloaded=true, validated=true, runtime_sha256=ae2c4bc9…6620dd`；PID 仍 **8525**、reachable=true；runtime `sticky: false`=3、`prefer-ipv6: false`=3、`prefer-ipv6: true`=0；`dns ipv6` 返回 `enabled:false, ipv6:true`。
- **ON**：`mihomoctl dns ipv6 on` → `changed=true, dual_stack=true, hot_reloaded=true, validated=true, runtime_sha256=d5a56fa5…704ac`（回到切换前）；PID 仍 8525、reachable=true；runtime `sticky: false`=3、`prefer-ipv6: true`=3、`prefer-ipv6: false`=0；`dns ipv6` 返回 `enabled:true, ipv6:true`。最终 `config/dns.yaml` SHA 回到第 1 批前记录 `69a20ea9…5b9`（无残留），runtime 回到 `d5a56fa5…704ac`，随后 `mihomoctl stop` 返回 `stopped:true`（pid 8525）。
- 证据：`build/v2-batch3/device/{merge-result-on.json,merge-and-inspect.txt,start-before-toggle.txt,ipv6-off.json,ipv6-off-state.txt,ipv6-on.json,ipv6-on-state.txt,final-state.txt}`。**未做**：未长时间观测 Smart 按 `prefer-ipv6` 的选路效果（仅验证配置生成、开关热重载、PID 不变、核心 reachable）；未重新跑整机回归/第 4 批。

---

## 39. v2.0.0 第 4 批：diagnose 接 GET /ebpf + lintRelease 收口 + 最终候选包（2026-12-22）

> 承接 `bd5a734`（第 3 批）；这是 v2.0.0 的最后一批。按用户决定，`RouteRulesScreen.kt` 的 5 个 `lintRelease` errors 在本批顺手修绿。**未 push、未 tag、未 GitHub Release**。

### 39.1 改动

- `mihomoctl/internal/apix/client.go`：新增 `EbpfDiagnostics(ctx)` → `GET /ebpf`（返回 `status int, map[string]any, error`；非 2xx 的 HTTP status 保留给调用方区分 429，2xx 非 JSON/空对象返回 `CodeCorrupt`）。`EbpfSummary()` → `/ebpf/summary` 保持不动，`proc.APIStatus`/`status`/Dashboard 仍用它。
- `mihomoctl/internal/diagnosex/diagnose.go`：Bundle 新增 `ebpf` 段（`EBPF *EBPFDiag`，字段 `status, http_status, error, data`）。仅当 `proc.IsRunning(p)` 为真时用 `2s` 超时调 `GET /ebpf`，成功 `status=ok`、`http_status=200`、`data` 经 `redact.Any`；降级值：未运行 `core_not_running`、429 `busy`、连接失败 `unreachable`、非 2xx `http_error`、2xx 非法响应 `invalid_response`；失败带 redacted error 但不影响诊断包生成。
- `mihomoctl/internal/diagnosex/diagnose_test.go`：新增 4 个测试：核心未运行时的 `ebpf` 段（`core_not_running` 且 Bundle JSON 有 `ebpf`）、成功路径（断言请求确实是 `GET /ebpf`、Bearer secret、data 含 inbounds/resources、token 被脱敏为 `***`）、HTTP 429→`busy` 且无 data、不可达→`unreachable`。
- `controller/app/src/main/java/com/miobpf/manager/feature/settings/RouteRulesScreen.kt`：`LocalContext.current` → `LocalResources.current`，5 处 `context.getString(...)` → `resources.getString(...)`（与 v1.3.0 分支已有改法一致，无逻辑/文案变化）；`LocalContext` import 改为 `LocalResources`。此前 `lintRelease` 的 5 errors 即此文件 367/375/386/401/511 行。
- `docs/development.md` 诊断/诚实状态段落补充 `ebpf` 段语义与降级；本段记录最终包。

### 39.2 门禁与最终产物

- `go vet ./...` exit 0；`go test -count=1 ./...` 全通过（`build/v2-batch4/logs/go-vet.log`、`go-test.log`）。
- Gradle `--offline --console=plain -p controller testDebugUnitTest lintRelease assembleRelease` **BUILD SUCCESSFUL in 27s**；lint 报告 **0 errors / 58 warnings / 3 hints**（`build/v2-batch4/logs/gradle-batch4.log`、`lint-results-release.txt`；`RouteRulesScreen.kt` 的 5 条 `LocalContextGetResourceValueCall` 已消失）。
- 控制器 APK 3,230,431 B，SHA-256 `febfaa0891a610a8a607fe9c06f320af657724e71d866a79c61fe3e6ec2cafc4`（versionName 2.0.0 / versionCode 20261270，`apksigner` V2 正式证书 `dce609…26e9`）。
- 最终候选产物已放入 `dist/`（并复制到 `build/v2-batch4/out/`）：
  `dist/MioBPF-v2.0.0.zip` **29,849,064 B**，SHA-256 `7c27e00efac4f0157746cc9dd097d4db636d4ea5ef510b4ec2a7909b006bfb5f`；
  `dist/MioBPF-Controller-v2.0.0.apk` 3,230,431 B，SHA-256 `febfaa08…fc4`；
  `build/v2-batch4/out/mihomoctl-arm64` 8,454,306 B，SHA-256 `359f1010c1e67a2e1e933abcbc19d4cd35e9801d1db5034c5430ce5e4697827d`；host CLI 11,801,600 B，SHA-256 `0d83a4c03a79802d541c557e2bf102937baa41de4fa17db51efda2538b1d2f66`。
- zip 内容核对：`module.prop` version=v2.0.0/code=20261270；`bin/mihomo` `a05434f3…`；`bin/mihomoctl` `359f1010…`；`controller/MioBPF-Controller.apk` `febfaa08…`；`controller/version.txt` 2.0.0/20261270。

### 39.3 最终真机验收（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM）

- 新控制器同版本（20261270）此前预览版也是同号，`customize.sh` 按版本比较会跳过；先 `adb install -r dist/MioBPF-Controller-v2.0.0.apk`（成功），从 `pm path` 拉回已安装 APK 得 SHA-256 `febfaa08…fc4`，`lastUpdateTime=19:29:50`、`firstInstallTime=20:45:33` 保持。
- 推 `dist/MioBPF-v2.0.0.zip` 到 `/data/local/tmp/MioBPF-v2.0.0-final.zip`（设备端 SHA 与本地一致），`ksud module install` 成功（`controller App 已是 v2.0.0（code 20261270），跳过安装`；其余包覆盖）；`svc power reboot` 后 **32s ADB 回来、`sys.boot_completed=1`**。重启后模块 `v2.0.0/20261270`，`bin/mihomo`=`a05434f3…`、`bin/mihomoctl`=`359f1010…`、内置 controller=`febfaa08…`；本次 `mihomoctl init` 成功（`install.log` 最新 v2.0.0 @ 19:30:00 条目 `"ok": true`，无 schema2 报错；数据仍是第 1 批手改后的 schema1）。核心 `running=false`（autostart off）。
- **诊断停核降级**：核心未启动时 `mihomoctl diagnose --out /data/local/tmp/v2b4-diag-stopped.json` exit 0，Bundle 85,822 B，`ebpf.status="core_not_running"`（无 data），其余 probe/core/process/files/logs 照常产出；拉回 `build/v2-batch4/device/diagnose-stopped.json`。
- **诊断核心运行/详细 /ebpf**：`mihomoctl start --timeout 30` 成功（pid **10009**、running/reachable true）。启动后立即诊断一次返回 86,283 B、`ebpf.status=ok/http_status=200` 但 `inbounds=0`（注册短窗口）；**等待 2 秒后重跑**：`mihomoctl diagnose --out /data/local/tmp/v2b4-diag-running2.json` exit 0，Bundle **105,415 B**，`ebpf.status=ok`、`http_status=200`、`ebpf.data.inbounds[0]` `mode=hybrid`、`resources` 存在、`programs=8`、`maps` 对象存在；`process.running=true,pid=10009`。`diagnose` 单次约 <1s。诊断包检查：runtime 的 48 位 secret 原值不在 bundle 文本中（`secret_leaked=False`）。证据：`device/diagnose-stopped.json`、`diagnose-running.json`、`diagnose-running2.json`、`diagnose-*.out.json`、`start-core.json`。
- **Dashboard/status 保持 summary 路径**：`apix.EbpfSummary` 与 `proc.APIStatus` 未改（`status`/Dashboard 仍 GET `/ebpf/summary`），本批只新增 `EbpfDiagnostics` 给 diagnose；`mihomoctl status` 在核心运行时正常 reachable。
- 最后 `mihomoctl stop`（pid 10009 → stopped:true），清理 `/data/local/tmp` 的诊断临时文件；`final-state.txt`：core stopped、`matches_pin=true`、`dns ipv6 enabled:true`、runtime `sticky:false`=3、`prefer-ipv6:true`=3、module enabled、boot_completed=1、`ro.sys.safemode` 空。设备最终仍装 v2.0.0 / 20261270 最终包（App 与模块同号），`altdb` 保持卸载。

### 39.4 收口状态

- v2.0.0 四批代码/文档均已落 `v2.0.0` 分支；最终候选包已在 `dist/`，**未 push、未打 tag、未发 Release**。README 仍保留 v1.2.1 的正式发布文案（发布时需再单独更新）；下一版若发布以 `dist/MioBPF-v2.0.0.zip` 为准。
- 未做/保留：真实并发触发 429 的真机请求（单测已覆盖 429、unreachable、core_not_running、详细 payload）；Smart 选路效果的长时间观测；`tests/integration.sh` 全量 harness 未在 Windows 主机执行（本轮改了用法并 `sh -n` 通过，真机手动验了对应路径）；`nodeimport` 不在 v2.0.0（定 v2.1.0）。

---

## 40. v2.0.0 正式发布记录（2026-12-22，已完成 push / tag / GitHub Release）

- `docs/release-notes-v2.0.0.md` 与 README v2.0.0 文案提交 `05c5d8e2d38b4aff218e97f4baac0db948b834fe`（`docs: prepare v2.0.0 release notes and README`）；`main` 从 `40a7114` fast-forward 到 `05c5d8e`，本地与远端 `v2.0.0` 分支同为 `05c5d8e`。
- annotated tag `v2.0.0`：tag 对象 `77d3ece240bb0db32456697f2c9de5554c35209d`，peel 到提交 `05c5d8e2d38b4aff218e97f4baac0db948b834fe`；`origin` 已 push `main`、`v2.0.0` 分支与该 tag。push 使用临时 git HTTP Basic header（token 未写进 `.git/config` 或仓库；事后检查 `git grep ghp_` 无命中）。
- GitHub Release：id `492717400`，URL <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v2.0.0>，`tag_name=v2.0.0`，`draft=false`、`prerelease=false`、`make_latest=true`，target `05c5d8e`；`releases/latest` 回读为 v2.0.0。Release 正文取 `docs/release-notes-v2.0.0.md`。
- 唯一附件：asset id `921270560`，名称 `MioBPF-v2.0.0.zip`，状态 `uploaded`，大小 **29,849,064 B**，API `digest=sha256:7c27e00efac4f0157746cc9dd097d4db636d4ea5ef510b4ec2a7909b006bfb5f`；从 `browser_download_url` 重新下载后本地 SHA-256 与大小均一致（`downloaded-MioBPF-v2.0.0.zip` 在 `build/release/`）。`MioBPF-Controller-v2.0.0.apk`（`febfaa08…cafc4`）按 v1.x 发布约定不单独做 Release 附件，保留本地 `dist/` 归档；README 的 Release 唯一附件声明与 `releases/latest` 链接已按 v2.0.0 更新。
- 内部 `chore/core-v1.19.35-baka.1`（仍 `db33757`）与 `feature/v121-precise-routing`（仍 `b7e1269`）未合入、未改动、未推送到远端分支；`build/`、`dist/`、`.release-signing/` 等全部仍在 `.gitignore`，`git ls-tree -r --name-only HEAD` 无这些路径。公开版本线以 `v1.2.1` 为基线（见 release notes）；不将内部 v1.3.0 功能或归档带入 v2.0.0。
- 说明：本 §40 是发布完成后的交接记录提交（只更新 handover），tag/release 仍固定在代码/文档发布提交 `05c5d8e`；`main` 可以比 tag 多这一笔 docs 记录。README 已在 `05c5d8e` 指向 v2.0.0 的 zip、大小与 SHA-256。`build/release/` 留存 `v2.0.0-release-create.json`、`v2.0.0-asset-upload.json`、`v2.0.0-release-readback.json` 与回读下载件（均忽略，不含 token）。

---

## 41. v2.1.0：核心管理只读化（2026-12-22，本批由用户确认的纯减法）

> 注：§41 记录了第一版“独立只读核心信息页”的实现；用户随后要求按设计截图把核心收成设置页内联只读「核心版本」行，最终设置页 UI、验证和产物哈希以 §42 为准。
>
> 从 `main`（`48b850c`，即 v2.0.0 发布后的发布记录）切出本地分支 `v2.1.0`。`v2.0.0` tag/Release 与 `main` 未动。**未 push、未打 tag、未发 Release**。

### 41.1 实施内容

- **corex 减法**：`mihomoctl/internal/corex/core.go` 由 564 行缩到只读实现；仅保留 `PinnedVersion` / `PinnedCommit` / `PinnedSHA256`、`Status`、`StatusOf`。新增 `Status.PinnedCommit`（JSON `pinned_commit`），移除 `Record/Meta/LoadMeta/SaveMeta/VerifyELFArm64/UpdateOptions/UpdateResult/downloadToFile/Update/Rollback/verifyELFArm64File/copyFileAtomic`，移除 `PinnedSourceURL`。`Status` 去掉 `BackupPresent/BackupSHA256/Meta/MetaError`，只保留 `Path/SHA256/Version/PinnedVersion/PinnedCommit/PinnedSHA256/MatchesPin/Running`。
- **CLI**：`corecmd.go` 只有 `core status`；`root.go` help 同步；`core update` / `core rollback` 返回 `usage`。`tests/integration.sh` §9 改为拒绝断言（解析 `error.code=="usage"`）与 `pinned_commit` 断言，保留 `sh -n` 检查。
- **daemon**：`server.go` `execAllowed` 的 `case "core"` 只剩 `len(argv)==2 && argv[1]=="status"`；`server_test.go` 允许表去掉 update/rollback，拒绝表新增 `core update`、`core update https://…`、`core update x --sha256 abc`、`core rollback`、`core rollback x`；错误策略测试也显式覆盖 `core rollback`。
- **App**：`SettingsDetails.kt` 的 `CoreScreen` 重写为只读信息页（标题「核心信息」；设置行 `settings_core` 也改「核心信息」）：运行状态、PID、API 可达（直接用 `state.status.running/pid/reachable`）、核心版本（只显示版号）、内置版本、内置 commit、内置校验（一致/不一致）、完整 ELF SHA-256 + 复制按钮；底部说明。删除两个 `OverlayDialog`、URL/本地核心输入、更新/回滚按钮与状态；新增 `LocalClipboardManager` 复制和 `已复制 SHA-256/commit` Toast（使用 `LocalResources.current`，lint 0 errors）。
- App 数据层：`AppViewModel` 删除 `updateCore/rollbackCore`；`ModuleRepository` 删除 `coreUpdate/coreRollback`、`coreStatus` 增读 `pinned_commit` 并移除 `backupPresent`；`CoreStatus` 增 `pinnedCommit`、去 `backupPresent/shortSha`。`common_confirm` 及旧核心按钮文案删除，新增 `core_pid/core_reachable*/core_pinned_commit/core_pin_check/core_copy/core_copied/core_readonly_note` 等。
- **死代码**：`txn/snapshot.go` 去掉 `diskEntry`/`DiskSnapshot`/`CaptureDisk`/`linkFile`（保留 `Snapshot/Capture/Restore`）；`snapshot_test.go` 只留 `TestCaptureReadErrorDoesNotDeleteOnRestore`；删 `core_stream_test.go`、`update_lock_test.go`；`proc.ParseCoreMeta`、`paths.CoreBak/CoreMeta`、`diagnose` 的 `data/core-meta.json` 文件条目一并移除。`core_test.go` 改为 SHA/AArch64 ELF 头断言 + `StatusOf` 的 pinned 身份/commit 断言。
- 版本：`module/module.prop` → `v2.1.0` / `20261280`；README 当前版本、升级/回滚、下载校验、文档索引；`docs/development.md`、`docs/controller.md` 的当前说明；新建 `docs/release-notes-v2.1.0.md`。
- **残留搜索**：`mihomoctl controller module` 无上述旧写路径符号；`tests/integration.sh` 仅在拒绝断言里出现；当前文档只在“已移除/不再支持”的说明里出现。历史 `handover`、`release-notes-v2.0.0.md`、`real-device-test-2026-12-18.md` 中的历史描述保留不改。

### 41.2 门禁与最终产物

- `go vet ./...` exit 0；`go test -count=1 ./...` 全通过；`gofmt -l` 空；`sh -n tests/integration.sh` exit 0。日志：`build/v2.1.0/logs/{go-vet.log,go-test.log,gradle.log,lint-results-release.txt,build-sh.log}`。
- Gradle `--offline --console=plain -p controller testDebugUnitTest lintRelease assembleRelease`：`BUILD SUCCESSFUL in 19s`；lint **0 errors / 58 warnings / 3 hints**。尝试 Toast 文案时一度用 `context.getString` 触发 2 个 `LocalContextGetResourceValueCall` lint errors，改为 `LocalResources.current` 后回到 0 errors（最终包以该次成功构建为准）。
- 最终产物（`dist/` + 同份 `build/v2.1.0/out/`）：
  - `dist/MioBPF-v2.1.0.zip` **29,828,115 B**，SHA-256 `8ac35f923ff2d9f1c3912bed8a5e42ecaceeb51469bf273597aeff04018ca7ef`；
  - `dist/MioBPF-Controller-v2.1.0.apk` **3,232,387 B**，SHA-256 `9a6013a0df12ff69e0899873ceacc2656aa1c7d67f5f0e669ea273bb1df82b13`（badging 2.1.0 / 20261280，正式签名 `dce609…26e9`）；
  - `bin/mihomoctl` 8,388,770 B，SHA-256 `ee4efbc257cc0aa464ce9f7a0d284d7402626665e4a71e46559d0b197ff999cd`；
  - `bin/mihomo` 70,166,808 B，SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（未变）；
  - `module.prop` version=v2.1.0 / versionCode=20261280。
- README 的 v2.1.0 大小/哈希已与产物一致；release notes 内 zip/CLI/APK/core 哈希已核对。

### 41.3 真机验收（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM，从 v2.0.0 升级）

- 升级前是已发布 v2.0.0：module 2.0.0/20261270、CLI `359f…`、APK `febfaa…`。为测旧文件行为，停核后临时创建两个哨兵：`/data/adb/modules/mihomo-ebpf/bin/mihomo.bak`（`LEGACY-BACKUP-SENTINEL-V210`，SHA `89c30d13…`）与 `/data/adb/mihomo-ebpf/data/core-meta.json`（合法 JSON，SHA `eaa4f58e…`）。
- 第一次 `ksud module install dist/MioBPF-v2.1.0.zip` 成功、**自动安装控制器 2.1.0**；`svc power reboot` 后约 32s ADB 回来、`sys.boot_completed=1`；模块 2.1.0/20261280、CLI/APK 哈希对应当时构建（最终构建后续又替换过一次）。
- 最终构建（上述哈希）用 `adb install -r dist/MioBPF-Controller-v2.1.0.apk`（同版本号，手动）后 `ksud module install` 最终 zip 并 `svc power reboot`（约 47s 到 boot_completed=1）；`pm path` 拉回的已安装 APK SHA=`9a6013…`，module 2.1.0/20261280，CLI `ee4efb…`，核心 `a05434…`。第一次自动升级路径已验证 `customize.sh` 能在 20261270→20261280 自动升级控制器。
- **App UI 截图**（`build/v2.1.0/device/`）：`ui-final-settings.png`（设置行「核心信息」+「查看版本、SHA-256 与运行状态（只读）」）、`ui-final-core-stopped.png`（已停止/PID—/不可达/commit/SHA-256/内置校验一致/只读说明，无更新回滚按钮）、`ui-final-core-running.png`（运行中/PID 14540/API 可达，直接随 status 轮询变化）、`ui-final-copy-toast.png`（已复制 SHA-256）、`ui-final-copy-commit-toast.png`（已复制 commit）。
- `mihomoctl core update x` 与 `core rollback` 在设备上返回 `{"ok":false,"error":{"code":"usage","message":"usage: mihomoctl core status"}}`，`adb shell` exit **1**（`removed-cli-update-exit.txt`/`removed-cli-rollback-exit.txt`；host CLI 同样 exit 1）。`mihomoctl version` = **2.1.0**。
- 最终 `core status`：`sha256=a054…`、`version=Mihomo Meta v1.19.35-baka.1 android arm64 with go1.26.12 …`、`pinned_version=v1.19.35-baka.1`、`pinned_commit=4174…`、`pinned_sha256=a054…`、`matches_pin=true`、`running=false`；**没有** `backup_present/backup_sha256/meta/meta_error`。
- 启动 `mihomoctl start --timeout 30` 成功 PID **14540**、`running=true/reachable=true`；`diagnose --out /data/local/tmp/v210-final-diag.json` 成功（Bundle **107,471 B**，`files=30` 不含 `core-meta.json`；`core.pinned_commit=4174…`，`ebpf.status=ok`、`http_status=200`、`inbounds=1`；ebpf resources 仍在）。随后停止核心。
- **旧文件实测（重要）**：`data/core-meta.json` 哨兵经多次覆盖升级仍存在、SHA `eaa4f58e…` 未变。`bin/mihomo.bak` 在 `ksud module install` 替换模块目录后消失（两次升级均如此），不是新代码删除（仓库内已无任何读写/删除它的代码）；升级后重新创建 `mihomo.bak`（SHA `42a828fc…`），执行 `core status` / `diagnose` / `start` 后它仍在且 hash 未变，说明新代码不读不写不主动删。文档与 release notes 已按该实测写明：`data/core-meta.json` 升级保留；模块目录中的 `bin/mihomo.bak` 可能被安装器替换目录时移除，需留存请升级前备份。
- 测试完已删除两个哨兵及 `/data/local/tmp/v210*` 临时文件；`final-state.txt`：core stopped、`matches_pin=true`、`dns ipv6` enabled=true、autostart=off、module enabled、boot_completed=1、无旧文件；设备最终安装 v2.1.0 / 20261280（app `lastUpdateTime=2026-12-22 20:03:50`、`firstInstallTime` 保留）；`build/v2.1.0/device/installed-controller-final.apk` hash=`9a6013…`。
- 观察：最终 reboot 后立刻 `am start` 曾返回 `Activity class … does not exist` 一次，`pm list`/`cmd package resolve-activity` 随即显示包/Activity 正常，数秒后 `am start` 成功；属 boot 后包管理解析时序，不是 App 崩溃。自动化操作重启后建议等 resolve-activity 稳定再点 UI。
- **未做**：完整 `tests/integration.sh` harness 仍未在 Windows 主机执行（本轮做 `sh -n`，只读/拒绝路径由 Go 单测、host CLI 与真机直接验证）；未在 OnePlus PKG110 复测；不再需要「旧文件读取」的行为属有意删除，无回退 UI。

### 41.4 状态

- 本地分支 `v2.1.0` 从 `48b850c` 切出，代码/文档/版本已按三笔提交（`77a5686` Go 收口、`d91cc5d` App 只读、`88e63fa` v2.1.0 版本与文档）；`main` 仍 `48b850c`、远端/`v2.0.0` tag 与已发布 v2.0.0 Release 未动。**未 push、未打 v2.1.0 tag、未发 Release**。
- 下一步（待用户确认）：审阅后 push 分支/合入 main/打 `v2.1.0` tag/创建 GitHub Release（上传 `dist/MioBPF-v2.1.0.zip`，回读 SHA-256 应为 `8ac35f92…ca7ef`）。

---

## 42. v2.1.0 设置页终稿：核心只读状态行内联（仅 App UI）

> 发布状态：本节/§41 中“未 push/tag/Release”为准备阶段状态；2026-12-22 已完成正式发布，见 §43。
>
> 用户 2026-12-22 第二轮给定设计截图/清单：删除独立 CoreScreen 二级页，在设置「核心」分组内联只读「核心版本」行；只动 App UI，不碰 Go/CLI。本批是 §41 的设置页终稿，最终哈希以本节为准（§41 的 `8ac35f92…` / `9a6013…` 中间候选已被覆盖）。

### 42.1 改动（全部 controller）

- `SettingsScreen.kt`
  - 新增 `CoreSummaryRow`（设置页内联只读、不可点击、无箭头）：右侧 `v1.19.35-baka.1 · 运行中` / `v1.19.35-baka.1 · 已停止`；版本取当前 `state.core.version`（去 `Mihomo Meta `/`Mihomo ` 前缀后取版号），依次回退 `state.status.controllerVersion` / `pinnedVersion` / `—`；运行态用 `state.status.running`（复用现有 2s `status` 轮询）。
  - 正常不显示副标题；异常才出副标题：运行中 `reachable=false` → 黄色 `CoreWarningAmber #E39A20`「API 不可达」；`coreLoaded && !matchesPin` → 红色 `CoreErrorRed #F05252`「与内置版本不一致」；两者同时出现时同列显示（红色）。`coreLoaded` 用 `pinnedVersion.isNotBlank()` 判断，避免初始默认 false 误报。
  - 抽出 `internal fun coreRowWarnings(running, reachable, coreLoaded, matchesPin): List<CoreRowWarning>` 及 enum，便于单测；`CoreRowWarningsTest` 新增 **6 个** 用例：健康运行无提示、停止不误报 API、运行不可达黄色提示、停止时 pin 不一致仍红、未加载不误报 pin、双异常同时报告。
  - 设置页 `LaunchedEffect(state.rootGranted, state.moduleReady)` 在 ready 后调用 `viewModel.loadCore()`（原先仅 CoreScreen 调用；确保从设置页进入也能读到版本/`matches_pin`，不新增 API 探活）。
  - 代理分组移除 `probe`，仅剩 4 项（代理范围/应用代理/规则集/路由规则）；`probe` 移到「通用」、位列主题和日志之间；通用顺序=主题、运行环境、日志、导出诊断包。
  - 关于：删除重复「核心版本」`InfoRow`；新增 `versionLabel()` 给控制器（BuildConfig.VERSION_NAME）和模块版本统一加 `v` 前缀（已带 `v` 不重复加），结果 `v2.1.0`。
  - 文案：`settings_probe`「运行环境」+「检查内核、eBPF 与网络环境」；`settings_apps_summary`「按应用分流或绕过」；`settings_rules_summary`「管理离线 cn_ip / cn_domain」；`settings_route_rules_summary`「自定义代理、直连或拦截」；`settings_autostart_summary`「重启设备后自动启动服务」；`settings_dns_ipv6`「全局双栈」+「关闭时海外仅 IPv4；开启同时优先 IPv6 节点」；`settings_logs_summary`「核心日志与服务日志」；`settings_diagnose`「导出诊断包」+ `settings_diagnose_summary`「脱敏后用于排障反馈」；`about_desc`「mihomo eBPF 透明代理管理器」；`about_github_summary`「源码、更新与问题反馈」。
  - 新增 `core_api_unreachable`「API 不可达」；保留 `core_version` / `core_running` / `core_stopped` / `core_pin_mismatch`；删除 CoreScreen 专用的 `core_title` / `core_state` / `core_pid` / `core_reachable*` / `core_pinned*` / `core_sha` / `core_pin_check` / `core_pin_match` / `core_copy` / `core_copied` / `core_readonly_note` / `settings_core` / `settings_core_summary`。
- `MainActivity.kt`：删除 `import CoreScreen`、`Route.Core`、`Route.Core -> CoreScreen(...)`、`onOpenCore = { push(Route.Core) }` 与 `MainPager(onOpenCore=...)` 参数传递；`SettingsScreen` 调用不再传 `onOpenCore`。
- `SettingsDetails.kt`：删除整个 `CoreScreen` composable（约 102 行）及仅其使用的 `Toast` / `LocalClipboardManager` / `LocalResources` / `AnnotatedString` import（`LocalContext` 仍被其他页面使用保留）。
- `CoreRowWarningsTest.kt`：新增设置页核心行异常逻辑单测（6/6）。
- 未改任何 Go/CLI 文件与 `module.prop`；`corex` / daemon 白名单 / `core status` 字段 / 诊断 / CLI 哈希与 §41 完全一致。

### 42.2 构建与最终产物（覆盖 §41 的中间构建）

- Gradle `--offline --console=plain -p controller testDebugUnitTest lintRelease assembleRelease`：`BUILD SUCCESSFUL in 31s`；lint **0 errors / 58 warnings / 3 hints**；`CoreRowWarningsTest` 6/6。日志：`build/v2.1.0/logs/gradle-settings.log`、`lint-results-release.txt`。
- **最终产物（`dist/` 与 `build/v2.1.0/out/` 同份）**：
  - `dist/MioBPF-v2.1.0.zip` **29,824,675 B**，SHA-256 `60bca42b16000e07bbd52e438949142444a7d35c7a19739fc1a2e743d9bc7ca2`；
  - `dist/MioBPF-Controller-v2.1.0.apk` **3,209,603 B**，SHA-256 `4e1c28461a7342ff77792179e2a0c392a1f03884fd0ef3a30169c81679c90168`（badging 2.1.0 / 20261280，正式签名）；
  - `bin/mihomoctl` 8,388,770 B，SHA-256 `ee4efbc257cc0aa464ce9f7a0d284d7402626665e4a71e46559d0b197ff999cd`（未变）；
  - `bin/mihomo` 70,166,808 B，SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（未变）。
- README、`docs/release-notes-v2.1.0.md`、`docs/controller.md`、`docs/development.md` 已按设置页终稿更新并核对上述最终哈希。

### 42.3 真机最终验收（v2.1.0 UI，vivo V2217A / Android 16 / KernelSU）

- 同版本号最终 APK `adb install -r` 成功、`ksud module install` 最终 zip（检查 `boot_completed=1`，约 49s 回来）后：`/data/adb/modules/mihomo-ebpf/controller/MioBPF-Controller.apk` SHA-256=`4e1c2846…90168`，`pm path` 拉回 installed APK hash 相同；module/App 仍 `2.1.0 / 20261280`（`lastUpdateTime=2026-12-22 20:22:05`），CLI `ee4efb…`，核心 `a05434…` 且 `matches_pin=true`。
- 最终截图（`build/v2.1.0/device/`）：
  - `ui-settings-v210-final-top.png`：顶部「代理」仅 4 项（代理范围/应用代理/规则集/路由规则），「核心」内联 `核心版本  v1.19.35-baka.1 · 已停止` 无箭头；`开机自启动` 副标题「重启设备后自动启动服务」；`全局双栈` 标题+副标题按清单；「通用」起始主题。
  - `ui-settings-v210-final-bottom.png`：「通用」主题/运行环境（检查内核、eBPF 与网络环境）/日志/导出诊断包；「关于」MioBPF 副标题「mihomo eBPF 透明代理管理器」、控制器版本 **v2.1.0**、模块版本 **v2.1.0**、GitHub 与短副标题；**无**重复核心版本行。
  - 启动核心后（PID 13756）`ui-settings-v210-final-running.png`：同一行只读变为 `v1.19.35-baka.1 · 运行中`（无需进二级页，复用 status 轮询）。点该行前后截图 `ui-settings-v210-final-running.png` 与 `ui-settings-v210-after-core-row-tap.png` 的 SHA-256 完全相同（`76b02e54…`），确认不可点击、无导航。
- 异常副标题（黄色 API 不可达/红色校验不一致）由 `CoreRowWarningsTest` 6 个用例覆盖；未在真机做破坏核心/断网的异常截图（避免为 UI 验证破坏设备状态）。
- 收尾：`mihomoctl stop` 成功（pid 13756 → stopped）；`build/v2.1.0/device/final-state-settings.txt`：core stopped、`matches_pin=true`、`dns ipv6 enabled=true`、autostart off、module v2.1.0/20261280、boot_completed=1、无旧哨兵/临时文件；设备最终安装最终 APK。
- 仍未 push、未打 v2.1.0 tag、未发 Release；`main` 仍 `48b850c`，`v2.0.0` branch/tag/Release 未动。设置页终稿改动已提交到本地 `v2.1.0` 分支（提交见 `git log`）。

---

## 43. v2.1.0 正式发布记录（2026-12-22，已完成 push / tag / GitHub Release）

- `main` 从 `48b850c` fast-forward 到 `fff149670d0b275dec229b61cc5e349c0b65f702`；远端 `refs/heads/main`、`refs/heads/v2.1.0` 均为 `fff1496…`。
- annotated tag `v2.1.0`：tag 对象 `9a03e401ecdb38597b6c8a129fc3baf2cb26037d`，peel 到提交 `fff149670d0b275dec229b61cc5e349c0b65f702`；已 push（`refs/tags/v2.1.0` 与 peeled ref 回读一致）。`v2.0.0` tag 仍 `77d3ece…` 未动。
- GitHub Release：id `492830356`，URL <https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v2.1.0>，`tag_name=v2.1.0`，`draft=false`、`prerelease=false`、`make_latest=true`，target `fff1496…`；`releases/latest` 回读为 **v2.1.0**。正文取 `docs/release-notes-v2.1.0.md`（已含设置页终稿）。
- 唯一附件：asset id `921588853`，名称 `MioBPF-v2.1.0.zip`，`state=uploaded`，大小 **29,824,675 B**，API `digest=sha256:60bca42b16000e07bbd52e438949142444a7d35c7a19739fc1a2e743d9bc7ca2`；与本地 `dist/MioBPF-v2.1.0.zip` SHA-256/大小完全一致。`MioBPF-Controller-v2.1.0.apk`（`4e1c2846…90168`，3,209,603 B）按既有约定留本地归档，不单独做 Release 附件。
- 额外整包二次下载：GitHub 资产 CDN 对本次连接限速至约十几 KB/s，恢复下载中途 `curl (56) Connection reset`，未完成完整回读；残片已删除，不据其宣称校验通过。按用户“回读 digest 一致”口径，以 API 的 release asset digest 与本地 SHA 相等为发布校验。
- 发布证据：`build/release/v2.1.0/{v2.1.0-release-create.json,v2.1.0-asset-upload.json,v2.1.0-release-readback.json,v2.1.0-latest-readback.json}`；token 使用临时 git HTTP Basic header（未写 `.git/config`/仓库）。本 §43 为发布后 handover 记录（main 可领先 tag 一笔 docs commit），tag/Release 固定在代码发布提交 `fff1496`。
