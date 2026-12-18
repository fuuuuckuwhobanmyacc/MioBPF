# MioBPF 项目交接文档

更新时间：2026-12-18 17:04（GMT+8）  
适用对象：接手继续开发、真机验证或发布的人员。

---

## 1. 项目一句话现状

**最新状态（2026-12-18 17:00）：模块 v1.0.11、控制器 v1.0.6；代码与产物已推送 `origin/main`，GitHub Release `v1.0.11` 已发布；仓库已由私有改为公开（https://github.com/fuuuuckuwhobanmyacc/MioBPF）。**

**最新待落地（2026-12-18 17:04 记录，尚未实施）：第 13 节列出 6 项改动需求；落地前，当前发布状态与行为仍以下文为准。**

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
- 发布渠道：GitHub Releases；当前标签 `v1.0.11`（另有 `v1.0.10`、`v1.0.9`）。
- 工作区状态：干净（无未提交改动）。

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
| PROXY 当前选择 | `🇯🇵日本•移联01`（与 `proxy-groups.yaml` 的 `default-selected` 一致，属于当前启用的吹雪云）；订阅状态及选择可被 App 随时更改 |
| 私人 DNS | 此前验证为 `off`（本轮未重新核对） |
| 数据面 | `cgroup`（TC 实验已结束，未作为默认） |
| DNS 模式 / 入站旁路 | `hijack`；`bypass-rule-set: [cn_ip]` |
| Google Play 例外 | 8 条显式 PROXY 规则；6 个 Play 域名的代理 DoH `nameserver-policy`（在 `rule-set:cn_domain` 之前）；`fake-ip-filter` 不含 `cn_domain` |
| NetProxy | 此前确认已停用/模块 `disable`（本轮未复核） |
| 当前订阅 | 3 个：吹雪云（25 节点，启用）、免流云机场（40，未启用）、水牛云（51，未启用）；`sub list` 中只有一个 enabled=true |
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
- 同场景（水牛云预选 `[Hy2]美国-11|IPV6`，切换免流云机场并回退 SMART）实测 `3948ms → 2131ms`（主机侧统计 root CLI 端到端耗时，含 adb/su 开销）。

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

## 13. 最新待落地清单（6 项，尚未实施）

> 记录时间：2026-12-18 17:04（GMT+8）。来源：用户本轮提出的新增改动。**状态：仅记录为待落地需求，尚未开始实施，不代表当前已发布版本的行为。**
>
> 与现状的关系：第 5、6、7、9、11 节记录的仍是 v1.0.11 已发布的现状（订阅全局单选、启用/使用中、`sub use`/`sub enable`、切订阅会校验并重启核心）。本清单第 1 项落地后将取代上述订阅交互与切换语义，届时应同步订正这些章节和命令速查；未落地前仍以现有章节为准。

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
