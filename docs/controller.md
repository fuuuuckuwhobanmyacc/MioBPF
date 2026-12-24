# MioBPF 控制器（Android App）

> **v2.1.1 更新（模块/控制器 v2.1.1 / 20261281）**：界面布局零改动。安全与稳定性：`RootShell` 流式输出封顶 8MiB，su 路径仅在 `uid=0` 核验后信任；daemon RPC 错误分类修复后，本地订阅源范围外拒绝在 App 侧正确显示 `path_not_allowed`（此前降级为 `internal_error`）。详见 [docs/release-notes-v2.1.1.md](release-notes-v2.1.1.md)。
>
> **v2.1.0 更新（模块/控制器 v2.1.0 / 20261280）**：删除独立「核心信息」二级页、`Route.Core` 与 `CoreScreen`；设置页「核心」分组第一行改为不可点击的只读「核心版本」行，右侧显示 `v1.19.35-baka.1 · 运行中/已停止`（无箭头）。异常只在副标题提示：运行中 API 不可达为黄色、`matches_pin=false` 为红色。同步删除「从 URL 更新核心」「回滚到备份核心」按钮/对话框及 `updateCore`/`rollbackCore` 路径；CLI/daemon 同样只保留 `core status`。设置页精简：代理组只留 4 个高频项，运行环境移入「通用」并更名，多个副标题缩短，关于页移除重复核心版本行且控制器/模块版本统一带 `v`，MioBPF 副标题改为「mihomo eBPF 透明代理管理器」。旧 `bin/mihomo.bak` / `data/core-meta.json` 不再读写，也不由代码主动删除；data 下旧文件升级保留，模块目录中的 `bin/mihomo.bak` 可能随安装器替换模块目录消失，需留存请先备份。
>
> **v1.0.23 更新（模块/控制器 v1.0.23，2026-12-19）**：免 Root UDS 守护进程（`mihomoctl daemon run`，抽象 `@miobpf_ctl`，`SO_PEERCRED` 校验 App UID，帧协议 v1 + `meta.version` 握手 + 命令白名单）；控制器新增 `DaemonClient`，状态/启停/测速/订阅/规则/日志/诊断/`api.request` 与 `metrics.proc`（仪表盘 CPU/内存）优先走 daemon，日常零 `su`、不给 App 授 Root 也可用；daemon 不可达/协议不匹配回退 RootShell，恢复后自动切回。`service.sh` 在 autostart 判断前启动常驻 daemon（单实例锁 + 崩溃退避），autostart=off 时 daemon 仍常驻供 App 启停核心；`dns-guard.sh` IPv4/IPv6 按网卡独立 MARK 并校验规则/状态；`RootShell` 超时与核心更新回滚等稳定性修复。
>
> **v1.0.22 更新（模块/控制器 v1.0.22，2026-12-19）**：修复全新安装（默认关闭自启）手动启动核心时，热点/USB 下联网卡晚出现后无法自动代理的问题。模块侧 `service.sh --rules-watch` 每 15 秒无条件静默调用 `mihomoctl shared sync`（不解析 YAML，由 `iface.ModeOf(cfg)` 判断 eBPF listener 模式，local 快速 no-op）；`shared sync` 同时比对 detected 与 inbound declared 及 runtime `shared.interface`，任一缺失即 `Build→Commit→ReloadConfig` 热重载（不重启核心）。控制器界面无改动，版本随模块同号 1.0.22 / 20261234。
>
> **v1.0.21 更新（控制器 v1.0.21，2026-12-19）**：规则集页新增「每 24 小时自动更新」开关与状态：仅在核心运行且 API 可达、距上次成功满 24 小时时自动检查；下载走直连→本机 mixed-port 兜底，先比对 SHA-256（未变化不写盘、不重载、不重启；手动更新也提示「已是最新」）；`cn_domain` 变化走热重载，`cn_ip` 被 `bypass-rule-set` 引用且内容变化才重启核心（**v2.0.0 已改为异步热更新，`bpf_sync:"async"`**）；失败按 1h→2h→4h→6h 退避；核心停止/未就绪/锁繁忙静默跳过；全新安装/升级首个自动检查在 24 小时后（`init` 写基线）。同版本二级页 UI 统一：规则集/运行环境/核心管理/日志改用单行顶栏（← + 标题 + 右侧操作）并提高顶栏不透明度；规则集页顶栏 ↻ 更新全部、规则卡改为左标题+摘要/右 36dp 圆形 ↻（18dp 转圈）、隐藏「有效」徽章仅缺失/失败显示红徽章；运行环境改为 2 张分组卡 + 细分割线、取消底部按钮、顶栏 ↻ 重新探测；核心管理固定版本 ✓ 与文本同行、核心版本去掉 `Mihomo Meta ` 前缀完整展示；日志页 2 等分 Tab（核心/服务）与顶栏 ↻（最终改为最新在上：核心日志按行倒序、服务日志按块倒序且多行 JSON 整块保序；等分 Tab 固定在顶栏下方不再随日志滚动，日志页顶栏改纯不透明 surface，刷新 ↻ 成功或切 Tab 后自动回顶）；设置页主题改为与代理范围同款 Miuix 下拉；设置/二级页顶栏滚动不再透字（其它二级页仍为 0.92f，仅日志页 1.0f）。
>
> **v1.0.20 更新（控制器 v1.0.20，与模块同版本号，2026-12-19）**：订阅页空态极简——去掉浅灰卡片与主色按钮，内容区居中略偏上仅显示「暂无订阅」淡灰文字与更小副文案「点击右上角 + 添加」，顶栏右上角 `+` 常驻（无订阅时仍隐藏 `↻`）；添加/编辑订阅页去掉底部全宽「保存并更新」按钮，恢复右上角 `✓` 作为唯一确认入口——URL 为空 / 载入中 / 提交中置灰禁用，提交时同位置换成 20dp 主题色 `InfiniteProgressIndicator`；新建订阅 `✓` 走 `sub add` 直接保存并下载首份快照（提示「已添加并更新」），编辑订阅 `✓` 只保存（`sub edit`，不再自动拉取更新，提示「已保存」返回列表，更新由卡片 `↻` 触发）；自动更新关闭时「更新间隔」行收起不渲染；开机自启动默认关闭（全新刷入不再自启核心）；控制器版本号改为读取 `module/module.prop`，与模块同号；应用图标改为 Adaptive Icon：纯色背景 `#EFF6F6` + 居中透明前景 M 图形（54dp，位于 66dp 安全区内，不再整张方图硬塞导致双重裁切）；GitHub Release 不再单独发布控制器 APK（随模块内置）。
>
> **v1.0.19 更新（控制器 v1.0.11，2026-12-19）**：新增 Root 权限引导：首次探测分层区分「未获得 Root（含 KernelSU/APatch 需手动授权与设备无 su）」和「已有 Root 但模块未就绪」；未授权时 `MainActivity` 顶层弹出 `OverlayDialog`（说明 KernelSU/APatch 与 Magisk 差异），提供「请求 / 重新检测」（60s 超时兼容 Magisk 授权弹窗，期间忽略外点误关）与「暂不」（仅本次会话有效）；未授权期间不每 2 秒探测 `su`、读取类接口静默返回、写操作快速提示；回到前台自动重测，授权成功后自动收起弹窗并补拉订阅/节点；仪表盘未授权提示条可点击重新检测。
>
> **v1.0.14 更新（控制器 v1.0.9，2026-12-18）**：编辑页压缩纵向布局：自定义请求头框 `minLines=1, maxLines=6`（空/单行只占一行，按内容展开、最多 6 行），标签缩短为「自定义请求头（每行 Name: Value）」，并收紧区块间距与底部留白；1080×2400 设备首屏完整显示「高级请求设置」输入框，无需滚动。订阅页把「更新全部」从单独一行文字按钮改为顶栏 `+` 左侧的刷新图标按钮；列表为空时仅显示 `+`，操作中禁用。
>
> **v1.0.13 更新（控制器 v1.0.8，2026-12-18）**：节点页移除 Smart 说明文字；选中 DIRECT 不再把订阅 Tab 重置为第一个，浏览 Tab 与 `PROXY` 当前选中解耦。订阅新增/编辑改为 NetProxy 风格全屏二级页：顶栏返回 + 唯一 ✓「保存并更新」，无底部保存/取消按钮与弹窗；表单按「基本信息 / 筛选与连接 / 高级请求设置」分组，更新间隔/更新方式为下拉，headers 多行回填（仅 `sub get` 私有编辑读取，`sub list` 仍脱敏）。编辑保存后总是更新，新增由 `sub add` 完成首次下载校验。
>
> **v1.0.12 更新（控制器 v1.0.7，2026-12-18）**：当前版本已改为订阅/节点解耦——订阅页只管源（无启用/停用开关、“使用中”徽章、无 sub use/enable/disable）；节点页顶部为订阅切换栏，展示每个订阅专属的 `Smart · <sub_name>` 及节点列表；运行时一次本机 `PUT /proxies/PROXY` 乐观切换（真机约 7–16ms、PID 不变），停服选择防抖预切换、启动时统一生效。订阅新增/编辑复用表单，含自动更新、更新间隔 1–720h、三档更新方式（自动/直连/代理）、正/反向过滤、headers；底部「保存」「保存并更新」，停服保存绝不启动核心。卡片展示流量/到期/更新方式/状态；无更新历史。R8 Release APK 约 1.50MB（旧版 12.75MB）。**下文仍保留旧版 1.0.6 界面/操作描述作为历史资料，与 v1.0.7 冲突处以本节及 [handover.md](handover.md) 第 14 节为准。**

面向 MioBPF（mihomo eBPF 模块）的图形化控制器，界面与布局参照 NetProxy（`Fanju6/NetProxy-Magisk`，用户设备上的 v8.6.2）的仪表盘 / 节点 / 订阅 / 设置四页结构，并支持状态栏快捷磁贴。

- 包名：`com.miobpf.manager`　显示名：`MioBPF`　版本：`1.1.2`（versionCode 20261242，与模块同号，统一由 `module/module.prop` 驱动）
- 产物：`dist/MioBPF-Controller-v1.0.23.apk`（debug 签名，1,604,991 B，SHA-256 `facf307cfe24e61c7a9ab10088828a9dac86afaaf7709ffb7e4467a34edcb894`）；仅为 `build.sh` 打包的本地中间产物，**不随 GitHub Release 单独发布**。
- 已内置于模块：`dist/MioBPF-v1.0.23.zip` 内含 `controller/MioBPF-Controller.apk` 与 `controller/version.txt`；刷入/升级模块时自动安装或升级控制器，已安装同版本或更高版本则跳过。
- 源码：`controller/`（Kotlin + Jetpack Compose + Miuix 0.9.4，与 NetProxy 同款组件库）
- 最低系统：Android 11（API 30）；targetSdk 37；arm64 设备通用（纯 Kotlin，无 native 库）

## 安装与首次使用

```sh
# 常规方式：直接刷入模块，控制器会随模块自动安装/升级，无需单独下载 APK
# 仅本地开发时手动安装（从模块 zip 解压或使用本地构建产物）：
adb install -r dist/MioBPF-Controller-v1.0.23.apk
# 或把 APK 拷到手机点击安装
```

1. 先刷入 `dist/MioBPF-v1.0.23.zip`（Magisk / KernelSU / APatch）并重启；安装日志会显示控制器安装/跳过状态。
2. 打开 **MioBPF**。模块常驻的 root UDS daemon 会接管日常管理（状态/启停/测速/订阅/规则/日志/诊断与 CPU/内存指标），**无需给 App 授 Root**。只有 daemon 不可达/协议不匹配回退 RootShell 时才会申请 Root 授权（KernelSU / APatch 在管理器「超级用户」中手动开启；Magisk 点「请求 / 重新检测」）。
3. **Android 设置 → 网络 → 私人 DNS 设为“关闭”**；若此前是“自动”，修改后建议开关一次 Wi-Fi 让解析器立即切回 53 端口劫持（否则可能出现 DoT 泄露或解析到 IPv6 后首包失败）。App「设置 → 通用 → 运行环境」里 `私人 DNS` 显示 `off` 即为正确。
4. 在「订阅」页点右上角 `+` 添加订阅，或在「节点」页直接选择已有节点。

> 内置控制器安装失败时模块安装仍会继续，常见原因是已有同包名但不同签名的 App；先卸载 `com.miobpf.manager` 再重新刷入模块即可。卸载 MioBPF 模块不会自动卸载控制器 App；如需移除请自行在系统中卸载。

> 与 NetProxy / FlClash 等模块或 VPN 不能同时运行：它们会争用 `127.0.0.1:9090` 并同时接管 eBPF。使用 MioBPF 前请停止并禁用其它代理模块（`touch /data/adb/modules/netproxy/disable`）。

## 页面与功能

| 页面 | 功能 |
|---|---|
| 仪表盘 | 服务状态开关（启动/停止，显示运行时长、实时速率与折线）、CPU/内存占用（核心进程 pid / RSS）、内网 IP 与累计流量、出站模式（原版 Miuix `OverlayDropdownPreference` 下拉菜单：规则/全局/直连，持久化到 `config/base.yaml` 并在运行中热重载）、当前节点（`ArrowPreference`，点击跳到节点页）。无订阅卡（订阅信息只在订阅页）、顶栏无刷新按钮（2 秒轮询自动更新） |
| 节点 | `PROXY` / `SMART` 组标签切换；双列节点卡（协议、延迟按阈值绿/橙/红着色、选中青色描边且始终只有一个选中框）；**点击延迟数字或“测速”标签执行 `delay proxy <节点>` 单节点测速**（不切换选中），右上文字按钮「测速」执行 `delay group` 整组测速；`PROXY` 标签含 `SMART` / `DIRECT` 特殊卡与订阅节点，点击即快速 `nodes preselect PROXY <node>` + 运行中 API 立即切换（约 0.2s 生效）；`SMART` 标签展示自动选路结果与实际节点延迟 |
| 订阅 | 卡片显示 使用中/已停用、`Profile-Title`、已用/总量、到期日、更新时间与节点数、最近错误；右上仅 `+` 添加，多于 1 个订阅时列表顶部出现「更新全部」；卡片操作：更新 / 启停 / 删除；**名称留空自动使用机场名称**（`Profile-Title`（含 `base64:`）→ `Content-Disposition` 文件名 → URL 主机名 → “订阅”，重名自动追加 ` (2)`） |
| 设置 | **代理**：代理范围（本机 / 热点共享 / 两者）、应用代理、规则集、路由规则；**核心**：只读「核心版本」行（版号 · 运行中/已停止；异常副标题提示，无箭头不可点击）、开机自启动、全局双栈；**通用**：主题、运行环境（内核/cgroup2/BPF/TC/SELinux/私人 DNS/默认路由/架构；底部重新探测）、日志、导出诊断包；**关于**：MioBPF、控制器/模块版本（带 v 前缀）、GitHub 仓库 |

## 状态栏磁贴

- 组件：`com.miobpf.manager/.service.MioBpfTileService`；在「设置 → 状态栏磁贴」点击后按系统提示添加，或手动编辑快捷开关把 **MioBPF** 拖入面板。
- 状态：`ACTIVE`（明确运行且控制器可达，显示带下划线的 M 图标）/ `INACTIVE`（明确停止）/ `UNAVAILABLE`（模块缺失、daemon 不可达且回退 Root 未授权或过渡态）。
- 点击：先确认当前状态再执行 `start` / `stop`，避免状态过期造成反向操作；结果未知时只回读状态不重发。操作后轮询状态更新磁贴。
- 防闪烁（v1.0.6）：上次已知状态持久化到 SharedPreferences；`onStartListening()` 不再先重置为 `INACTIVE/UNAVAILABLE`，而是立即恢复缓存状态并在后台校验；只有 state/label/icon 变化时才调用 `updateTile()`，并取消旧刷新任务防止竞态覆写。
- 长按磁贴会打开 App（`QS_TILE_PREFERENCES`）。
- 说明：vivo OriginOS 上 `adb shell cmd statusbar click-tile` 不会触发 `onClick`，真实触摸点按可正常启停（已实测）。

## 构建

```sh
bash build-controller.sh
# 产物：dist/MioBPF-Controller-v1.1.2.apk（需要正式 Release 签名配置，缺钥会 fail-fast）
bash build.sh
# 产物：dist/MioBPF-v1.1.2.zip（内含 controller/MioBPF-Controller.apk）
# 单测：JAVA_HOME=... GRADLE_USER_HOME=D:/AgentTools/gradle-home \
#        D:/AgentTools/_toolchain/gradle-9.9.1/bin/gradle --offline -p controller :app:testDebugUnitTest
```

Release 签名通过 `MIOBPF_RELEASE_*` 环境变量或未跟踪的 `controller/keystore.properties` 提供（详见 [release-signing.md](release-signing.md)）；`:app:testDebugUnitTest` 不需要密钥。

工具链（本机已缓存可离线构建）：Gradle 9.9.1、AGP 9.4.1、Kotlin 2.4.20、Compose BOM 2026.09.00、Miuix 0.9.4、JDK 17、Android SDK 37.2 / build-tools 37.0.0。构建脚本会自动生成 `controller/local.properties`（已忽略提交）。

## 变更记录

- **v1.0.6**：修复状态栏磁贴下拉时“先闪关闭再变开启”的问题：缓存上次状态、禁止 `onStartListening()` 重置默认态、仅在状态/文案/图标变化时 `updateTile()`、取消旧刷新任务避免竞态；代理范围入口从仪表盘移到设置页“代理”分组。
- **v1.0.5**：仪表盘新增与出站模式同款交互的“代理范围”下拉（仅本机网络 / 仅热点与共享网络 / 本机网络与共享网络），对应模块 v1.0.10 的 `shared mode local/shared/both`。
- **v1.0.4**：订阅改为全局单选、无“停用”（未启用显示“启用”，当前订阅显示“使用中”）；节点页只显示当前启用订阅；模块 v1.0.9 起把本 APK 内置到 `controller/`，刷入模块时自动安装/升级。
- **v1.0.2**：移除仪表盘「当前订阅」卡与 `sub current` 轮询；仪表盘/节点/订阅/设置子页右上角去除圆形刷新控件（节点改「测速」文字按钮；订阅仅 `+`，多订阅时列表内「更新全部」；Apps/Core 无刷新；Rules 内联「更新全部」；Probe 底部「重新探测」；Logs 内联「刷新」）；节点卡延迟/「测速」区域可点击做单节点 `delay proxy` 测速；切换节点底层改为模块 v1.0.3 的快速 preselect（跳过 `mihomo -t`，约 1.25s → 0.2s）。
- **v1.0.1**：修复节点页从 SMART 切到具体节点时出现两个选中框（PROXY 仅按持久化选择唯一高亮，切换后重载节点索引）；出站模式改为 NetProxy 原版 Miuix `OverlayDropdownPreference` 下拉菜单并采用默认配色（移除居中按钮弹窗）；当前节点改为 `ArrowPreference`。
- **v1.0.0**：首版（四页布局、当前订阅卡、分应用/规则/探测/核心/日志/诊断、状态栏磁贴、主题切换）。

## 已知限制（v1.0.6）

- 切换“代理范围”会重建 eBPF listener，当前连接会中断；这是内核数据面切换，不属于平滑热重载。
- 模块与核心仍需 Root；控制器 App 日常通过免 Root UDS daemon 控制，无需给 App 授 Root。仅 daemon 不可达/协议不匹配回退 RootShell 时才需要一次授权。
- 订阅抓取由 `mihomoctl` 直接发起（不经代理）；若订阅域名在当前网络被阻断，请用可直连的机场地址或本地文件导入。`sub update` 失败时保留旧节点与旧用量。
- 订阅用量/到期信息来自机场响应头 `Subscription-Userinfo`，只在添加或更新订阅时刷新，不是实时计费；机场不返回时显示“未提供”。
- SMART 组实际节点由核心内部启发式决定，`/proxies/SMART` 的 `now` 在分叉版中返回占位串 `Smart - Select`，控制器只能识别为“SMART（自动选路）”；订阅归属优先按 PROXY 选中节点或 `default-selected` 推断。
- 分应用策略当前从已安装的启动器应用中选取（user 0），多用户/分身可继续用 CLI `apps set <user>:<pkg> <proxy|bypass>` 维护。
- 未实现 NetProxy 的代码编辑器、sing-box 内核 JSON 编辑、Wi-Fi 匹配、路由规则可视化编辑等 MioBPF 无对应能力的页面。
- APK 为 debug 签名；后续接入正式发布签名后可覆盖升级（同签名才能覆盖安装）。
