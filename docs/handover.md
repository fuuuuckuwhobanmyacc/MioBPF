# MioBPF 项目交接文档

更新时间：2026-12-20 19:20（GMT+8）
适用对象：接手继续开发、真机验证或发布的人员。

---

## 1. 项目一句话现状

**v1.1.0 准备状态（2026-12-20 19:20，源码版本；未发布）：模块/控制器源码版本 v1.1.0（versionCode 20261240，见 `module/module.prop`）。提交 3 已在 v1.1.0 启动并完成本地实现：Release 改正式签名（证书 `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`，SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`，详见 `docs/release-signing.md`），缺钥/缺字段时在打包前 fail-fast，绝不回退 debug；`lintRelease` gate 已开启（基线 0 errors / 52 warnings / 1 hint）。本地已构建并验证 `dist/MioBPF-Controller-v1.1.0.apk`（3,162,643 B，SHA-256 `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`）与 `dist/MioBPF-v1.1.0.zip`（29,789,502 B，SHA-256 `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`）；尚未创建 tag / GitHub Release，线上 latest 仍为 v1.0.27，README 仍记 v1.0.27。正式 keystore 已生成并完成本机备份包恢复演练，但**离线介质副本仍待负责人手动复制/抽检**（本机 `MANIFEST.txt` 状态 `PENDING_USER_ACTION`）。发布前必须在 Release Notes 置顶：v1.0.x（debug 签名）不能覆盖安装 v1.1.0，需先卸载旧控制器 App 再重装（清除 App 本地数据，模块配置不受影响）。详见第 27 节。**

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
- Git 分支：`main`（与 `origin/main` 同步）
- 远端：https://github.com/fuuuuckuwhobanmyacc/MioBPF（**公开仓库**，2026-12-18 16:55 由私有改为公开）
- 最新提交：`83ab9ae`（`docs: record manual hotspot client verification as passed`）
- 近期关键提交：
  | 提交 | 说明 |
  |---|---|
  | `83ab9ae` | 文档：热点客户端手动验证通过 |
  | `a27a3ef` | 文档：记录 v1.0.11 发布状态 |
  | `9abdb7b` | v1.0.11 磁贴防闪烁 + 设置页代理范围 |
  | `0c561c1` | v1.0.10 代理范围三选项 |
  | `70821c1` | v1.0.9 模块内置控制器 APK |
  | `31afe68` | v1.0.8 + 控制器 v1.0.4 同步 |
- 发布渠道：GitHub Releases；当前标签 `v1.0.18`（最新，[Release](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v1.0.18)）。
- 工作区状态：v1.0.18 / 控制器 v1.0.10 改动与发布记录已提交推送至 `origin/main`；Release `v1.0.18` 已发布。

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

### 2.3 正式产物（可刷入/安装；已随本轮同步提交）

| 产物 | 版本 | SHA-256 | 大小 |
|---|---|---|---|
| `dist/MioBPF-v1.0.11.zip` | 模块 v1.0.11 / versionCode 20261223，内置控制器 v1.0.6、代理范围三选项、磁贴防闪烁 | `b1261b4a3b461c381e31c7f68614e39f93903e75aec107ba9551b372a4bf1b08` | 39,719,223 B |
| `dist/MioBPF-Controller-v1.0.6.apk` | 控制器 v1.0.6 / versionCode 7 | `1b3d5f8ea49f4ceed72eee38c24ed34b347912bec2ed53db36ba700b6cf334c2` | 12,749,969 B |

固定核心：`liuran001/mihomo` 提交 `319c9cd033d54082e13a4e715ba4448e9f336470`，ELF SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`。

> 上表为当前产物：模块 v1.0.11 + 控制器 v1.0.6，均已随代码推送到 `origin/main` 并上传到 Release `v1.0.11`。`dist` 下保留历史版本；历史模块包仍包含旧 WebUI 文件。

---

## 3. 真机当前状态（2026-12-18 最近一次验证后快照）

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

> 原“提交 3”挂起项随 v1.1.0 启动。本节记录**源码与本地构建准备**：尚未创建 `v1.1.0` tag / GitHub Release，线上 latest 仍为 `v1.0.27`；离线介质副本与真机卸载重装验收仍待负责人完成/确认。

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
- **本地恢复演练 PASS**：在受 ACL 限制的临时目录展开备份 ZIP，用单独凭据信封里的口令执行 `keytool -list -v`，成功读取 `miobpf-release` 且 SHA-256 指纹与正式证书一致；演练副本已删除。**真正的离线介质副本尚未完成**：需负责人把 keystore ZIP 复制到两块独立离线介质/位置、把凭据另行存入密码管理器或上锁地点、在离线介质上抽检恢复并私下登记；本机 `MANIFEST.txt` 仍为 `offline_media_copy_status=PENDING_USER_ACTION`。完成这些之前不得对外发布 v1.1.0。详细步骤见 `docs/release-signing.md`。

### 27.3 本地验收（2026-12-20）

- **Go**：`go vet ./...` 通过；`go test -count=1 ./...` 首次执行全包通过（`build/go-vet-v1.1.0.log`、`build/go-test-v1.1.0.log`，均被忽略）。本次未复现历史偶发 FAIL；历史未定位记录仍保留在 §26.8.2，发版闸门不放宽。
- **Gradle**：带本机凭据执行 `:app:testDebugUnitTest :app:lintRelease :app:assembleRelease`，BUILD SUCCESSFUL；JVM 单测 18 个（`AppsPolicyDraftTest` 5、`FormatTest` 7、`ModelsTest` 4、`RootShellAndApiTest` 2）全通过。`lintRelease` 改前摸底和启用阻断后均为 **0 errors / 52 warnings / 1 hint**（warning 未修，未加 baseline；无 lint error 可触发阻断，但配置与任务实际执行已确认）。
- **缺钥 fail-fast 实测**：临时隐藏 `controller/keystore.properties` 且不设 `MIOBPF_RELEASE_*` → `:app:assembleRelease` 退出码 1，日志含 `Official Release signing is not configured` 并列出缺失字段，已有 APK 的修改时间未变（未产出新包、未回退 debug）；同一缺钥状态 `:app:testDebugUnitTest :app:lintRelease` 仍 BUILD SUCCESSFUL，证明无密钥不会阻止测试/lint；`:app:assembleDebug` 也成功，签名者仍是 `CN=Android Debug`（只影响 debug，不进入 Release）。仅用 4 个环境变量（仍隐藏 properties）执行 `:app:assembleRelease --rerun-tasks` 成功。测试后已恢复凭据文件并清除临时环境变量。
- **正式签名 APK**：`apksigner verify --verbose --print-certs` → `Verifies`，APK Signature Scheme v2 true，1 个 signer，证书 DN `CN=MioBPF Release, OU=Android Release Signing, O=MioBPF, C=CN`，证书 SHA-256 `dce6099e35f01d40b06b23d90066447c565d6f0a0ab5f7911d548b61080f26e9`（不是 debug 证书）。
- **本地构建产物**（`dist/` 已忽略、未入库）：
  - `dist/MioBPF-Controller-v1.1.0.apk`：3,162,643 B，SHA-256 `b9cf07b9a5e128b9eb338ce4a8983024e28ef64f0e929aa83c34bfa232e2e116`。
  - `dist/MioBPF-v1.1.0.zip`：29,789,502 B，SHA-256 `553625231e48fda0a4c498991d2c4dbd42749aef855766c4bd693f68254ec19f`。共 19 个条目，无 keystore/凭据/备份文件；ZIP 内 `controller/MioBPF-Controller.apk` 与 `dist/MioBPF-Controller-v1.1.0.apk` 哈希一致，`module.prop` 为 `v1.1.0` / `20261240`，`controller/version.txt` 为 `1.1.0` / `20261240`。
  - 两个正式构建脚本 `build-controller.sh`、`build.sh` 均实际运行成功（为在 MinGit 缺 `sha256sum`/`chmod` 的本机跑通，测试时仅在忽略的 `build/toolshims/` 提供临时 shim，不改仓库脚本）。
- **真机覆盖路径只做了非破坏性验证**：连接的 vivo V2217A（Android 16）当前仍装 v1.0.27 / 20261239（debug 签名）。`adb install -r` 新正式签名 APK 被系统拒绝：`INSTALL_FAILED_UPDATE_INCOMPATIBLE: Existing package com.miobpf.manager signatures do not match newer version; ignoring!`；之后回读设备仍为 v1.0.27 / 20261239。**没有卸载旧 App，也未验证卸载重装后的完整流程**（会清 App 本地数据，待用户确认/手动验收）；Release Notes 必须先写清该破坏性变更。

### 27.4 尚未完成（对外发布 v1.1.0 前）

- 负责人手动完成真实离线备份（见 27.2）并抽检；当前仅完成本机备份包与恢复演练。
- 在真机/目标机确认卸载旧控制器后安装 v1.1.0 正式签名 APK 的流程，以及模块内置安装器遇签名冲突时的提示与手动安装路径。
- 决定是否/何时推送这些提交、创建 tag `v1.1.0` 与 GitHub Release，并更新 README 的“当前版本/下载/哈希”和 v1.1.0 Release Notes（置顶签名变更提示）。**本次未做这些对外动作。**
