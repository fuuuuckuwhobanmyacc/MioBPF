# v3 升级说明（破坏性变更与恢复路径）

> **状态**：本文档描述 `v3/protection-refactor` 分支（任务 #017–#023）的行为变更。该分支**尚未发布**：当前正式发布版为 v2.1.1（同一正式发布签名，覆盖升级规则见 `release-signing.md` 与各版 release notes）。v3 正式刷入包发布后，本说明升级为对应版本的 Release Notes；发布前的刷入签名/版本策略以发布任务为准（未定项，见第 7 节）。

## 1. 破坏性变更总述

### 1.1 固定保护 overlay 拆分（ProtectedPackages 移除旧名单，#019）

v2 时代的固定保护 overlay（`ProtectedPackages`，8 包）被拆分，**不再是"一律强制直连"语义**：

| v2 名单成员 | v3 去向 |
|---|---|
| `com.miobpf.manager`（控制器） | **保留**在 overlay（唯一成员），仍强制排除 |
| `com.android.phone` / `com.android.providers.telephony` / `com.android.mms` / `com.android.messaging`（电话/短信） | 移出 overlay，交给**动态电话发现层**（角色/服务查询）+ **静态四包兜底**（查询失败/超时/为空时启用，永不 fail-open）；边界以**包名**形式进 `exclude-package`，由核心启动时解析为 UID |
| `com.topjohnwu.magisk` / `me.weishu.kernelsu` / `me.bmax.apatch`（root 工具） | **不再强制排除**。#017 根因：固定排除 KSU 管理器（uid 10323）使其 GitHub 更新下载走直连而超时；v3 起其流量按正常 UID 策略经代理（真机双证：配置 + 行为） |

**影响**：root 工具与电话边界包的接管行为与 v2 不同；若你依赖"某包绝对直连"，需改用 `app-policy.conf` 的显式 bypass 行或白名单语义。

### 1.2 critical AID 集替代 0:9999 全排除（#020，v3 stage 2）

v2 的 blanket `0:9999` 低 AID 全排除被**显式关键集**替代：

- **uid 0 不再强制排除**：root 发起的流量（ksud/su/KSU 管理器更新等）按正常 UID 策略走代理。
- **固定关键集**（user 0，策略直连）：`{1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051}`（system_server、电话/radio、蓝牙、媒体、keystore、DRM 相邻平台服务及冒烟覆盖的平台 UID）。
- **DRM/OTA 动态匹配**：包名含 `drm`/`ota`（不区分大小写）且 AID < 10000 的 user-0 包，其 AID 加入关键集（不钉死厂商 AID）。
- **其余 1:9999 不再 blanket 排除**：按正常 UID 策略处理。

真机实测（vivo V2217A，#020）：1000（62 包）/1001（18 包）/1002/1027 实际存在；1013/1014/1021/1041/1047/1051 无包（排除不存在 UID 为 no-op，固定清单保持跨设备确定性）；该设备无 AID<10000 的 drm/ota 包（`com.vivo.cota` uid 10103 属非平台段，前后均不排除）。

### 1.3 cgroup / socket-cookie 自绕过（#020，v3 stage 2）

- 核心自身连接通过**独占 cgroup + socket-cookie 自绕过**机制保持不被拦截（取代"排除 uid 0"的旧做法）；mihomoctl 进程由 service.sh 与 cgroupx 放入 bypass cgroup。
- **本机 caveat（#020 实测）**：内核 5.10.246 未导出 `/proc/<pid>/ns/pid` → owner 解析失败 → cgroup socket 模式被拒 → `self_bypass=userspace_socket_cookie`（#019 生产机制，循环安全由 userspace socket-cookie 注册保证）。在导出 ns/pid 的内核上 `cgroup_socket_cookie` 将自动生效，无需改代码。
- 真机实测无回环：核心 PID 全程稳定、cgroup 成员保持、无重连风暴；userspace 自绕过使核心上游连接不入站计数（计数不虚增）。

### 1.4 policy_schema 2 迁移：丢弃旧排除字段并记录（#022b）

`config/app-policy.conf` 引入自声明版本指令 `# app-policy-schema: 2`，`init`/`merge`（含 daemon 重建/rescue/breaker 全路径）自动迁移：

- **丢弃**旧排除相关行（已被自动安全层取代的纯冗余行）：`com.android.phone`、`com.android.providers.telephony`、`com.android.mms`、`com.android.messaging`、`com.miobpf.manager`。
- **显式记录**丢弃证据：`cache/app-policy-migration.json`（from/to、丢弃条目、模式、时间）+ service.log 一行 + `status`/`diagnose`/`init` 输出可见；迁移**永不静默**。
- **保留**：用户 per-app 选择行、自由注释、模式指令（不补写，推断语义零变化）。
- 幂等（schema-2 文件二次迁移 no-op、字节稳定）；`app-policy-schema: N`（N>2）解析即**明确拒绝**（不猜测），文件与记录不动；写入失败经 txn capture/restore 回滚，原文件字节不变。
- 真机实测（#022b）：旧格式迁移丢弃 3 行/保留 1 行、幂等、未来版本拒绝、失败回滚全部通过。

## 2. fail-closed 更严（#020）

**包管理器不可用且设有包名边界列表时，核心启动中止**（fail-closed，绝不 fail-open）。此前（#019 时代）为降级运行。这是核心侧行为：`exclude-package` 无法解析时宁可不起核心，也不让安全边界失效。升级后若遇到核心启动失败，先检查包管理器状态（`pm` 可用性）。

## 3. 保护熔断（#021）与 TTL 救援（#022a）

### 3.1 熔断 breaker

- 守护进程内 monitor 持续观察核心存活/DNS 探测/portal 探测；滑动窗口判定失败率后**自动 trip**：重新应用 stage-2 前的全排除回退（uid 0 + `0:9999` overlay 叠加于关键集）+ 冷却锁 + 状态持久化（`cache/circuit-breaker.json`）。
- `breaker status`：tripped/reason/cooldown/locked + 近期信号馈送摘要；`breaker reset`：手动恢复（清熔断、恢复关键排除集）。熔断与救援**互不解除**（rescue off 不清熔断，breaker reset 不清救援窗口）。

### 3.2 `breaker inject` 是 root-only 诊断 CLI

- `breaker inject <signal> [--count N] [--detail TEXT]` 追加**合成信号事件**，用于验证/诊断熔断路径（信号：`dns-timeout|dns-ok|portal-detected|portal-ok|core-restart|core-disconnect`，count 1..200）。它**不代表真实网络故障**，不要用于日常操作。
- 该命令只存在于 root 工具链 CLI（模块 `bin/mihomoctl`，经 su 调用）；**不在 daemon exec 白名单内**，控制器 App 无法触发（白名单核对：daemon `server.go` exec 分发不含 breaker/rescue）。

### 3.3 TTL 救援 rescue on/off

- `rescue on [--ttl 10m]`（范围 1m..60m，默认 10m）：打开临时救援窗口，每次 Build 重新应用全排除 overlay（uid 0 + `0:9999`，机制同熔断回退）叠加于关键集之上。
- **自动撤销**：TTL 到期后下一次 Build/merge 不再应用 overlay，且守护进程救援 watch（10s 周期）主动触发一次重建 + 热加载，无需用户操作；`rescue off` 立即结束窗口。
- 可见性：`rescue status`（enabled/expires_at/remaining_sec/source）、`status` 的 `ttl_rescue` 段、diagnose bundle、快照 `rescue_reason`。
- 损坏状态文件降级为新窗口（不伪造旧状态）。

## 4. 恢复路径

### 4.1 一键全排除（代理路径不可用时）

`mihomoctl rescue on`（可加 `--ttl`）即一键全排除入口：所有应用临时直连（uid 0 + 0:9999 overlay），TTL 到期自动恢复关键集，或 `rescue off` 立即撤销。#022b 真机已验证：overlay 生效/撤销干净/与熔断互不解除。**无需新增入口，这是既有命令。**

### 4.2 熔断手动恢复

`mihomoctl breaker reset`：清熔断状态、恢复关键排除集（冷却锁内 reset 的行为以 `breaker status` 的 locked 字段为准）。

### 4.3 回滚旧版 / 旧 policy（步骤与注意事项）

1. **升级前备份**：`config/app-policy.conf`、`runtime/config.yaml(.bak)`、`cache/revisions.json`、`cache/nodes-index.json`（以及 `cache/app-policy-snapshot.json`/`app-policy-migration.json` 若存在）。
2. **回滚 CLI/模块**：恢复旧版二进制/模块（覆盖刷入旧 ZIP 或还原备份二进制），daemon 由 supervisor 以旧二进制重启。
3. **旧 policy 文件兼容性**：迁移后的 `app-policy.conf` 头部 `# app-policy-schema: 2` 是指令注释行；旧版 CLI 解析器忽略注释行、继续解析其余内容（代码级结论，未做旧 CLI 对 schema-2 文件的真机实测——caveat）。旧版不会自动恢复被丢弃的旧排除行；如需旧行为可手动加回（这些行在 v3 语义下为纯冗余，加回不影响 v3）。
4. **迁移记录**：回滚后 `cache/app-policy-migration.json` 仍留存（旧 CLI 忽略该文件）；如需彻底还原目录形态可手动删除。
5. **运行时配置**：旧 CLI 首次 merge/start 会重建运行时配置；回滚后以 `status`/`diagnose` 核对排除集与 generation。
6. 真机回滚演练参考：#020 F10（旧 CLI/旧 service.sh 回滚、配置重建、快照/熔断/cgroup 清理、autostart 未动、tmp 残留清零）与 #022b 恢复原状逐项 SHA 核对。

## 5. 新增诊断产物：low_aid_snapshot.json（#023）

- **触发**：`mihomoctl diagnose`（控制器 App 经 daemon 白名单触发 diagnose 时同样生成）。
- **落点**：`/data/adb/mihomo-ebpf/data/logs/low_aid_snapshot.json`（固定名、原子覆盖、0600；与轮换的 `diagnose-*.json` 同目录）。diagnose 输出与 bundle 内 `low_aid_snapshot` 段记录路径与状态；**生成失败不阻断 diagnose 主流程**（降级为 `status=error` + 原因可见）。
- **口径**：low AID = 设备上实际存在的平台 AID（<10000）：user-0 包表 UID（与 app-policy 解析同源：pm 捕获钩子 > `pm list` > `packages.list`）∪ /proc 观察到的运行中 UID。这是**存在性报告**，不是策略排除集（策略排除的是固定关键集 + DRM/OTA 匹配）。
- **内容**：品牌（`ro.product.brand`）、ROM/系统版本（`ro.build.version.release` + display id）、内核（`/proc/sys/kernel/osrelease`）、low AID 列表（uid → pkgs/comms）。**取不到即显式标注原因，不猜测**（pkg 缺失/comm 缺失/属性未设各有 reason 字段）；包管理器整体不可用 → `status=degraded` + notes。
- **脱敏**：仅 low AID 段（平台包），无用户 app 全量列表；无 serial/IMEI/订阅/节点/secret；**只落本地文件，无自动上传、无网络请求**。

## 6. 已验证 / 未验证清单

**已验证（真机 vivo V2217A / Android 16 / KernelSU，#019–#023 + #023）**：overlay 拆分与电话边界不降级；关键集存在性勘察与排除表正确；uid 0 经代理（github 200 + 连接计数）；自绕过 userspace socket-cookie 无回环；schema-2 迁移（保留/丢弃+记录/幂等/未来版本拒绝/失败回滚）；熔断 trip→回退→reset；rescue on/off 与互不解除；low_aid_snapshot 落盘/字段/口径/脱敏/无上传（#023：brand/ROM/内核与设备属性一致，low AID 抽查 4 项与 pm/ps 吻合，pkg 缺失显式标注）。

**未验证 / caveat**：
1. **热点真实第二客户端未验证**（#020 F7、#021 承继）：仅配置级冒烟（ap0 在共享面、`shared_data_plane=packet_rewrite`、status 暴露 self_bypass）；真实捆绑/热点客户端场景需第二台设备，未执行。
2. **B3 内核机制限制**（#020，非本分支引入）：内核 5.10.246 缺 6 个可选能力 → inbound 走 fallback 路径；热点接口（swlan0/ap0/rndis0/ncm0/usb0）不存在时警告。需内核/厂商配合。
3. **旧 CLI 对 schema-2 文件的行为**为代码级结论（指令注释行被忽略），未做旧二进制真机实测（见 4.3）。
4. **v3 发布签名/版本策略未定**：本分支未发版，正式发布前的签名与覆盖升级规则以发布任务为准。
5. **drm/OTA 动态匹配**在本设备无 AID<10000 命中样本（仅非平台段 com.vivo.cota）；其他厂商设备的命中行为未实测。

## 7. 证据索引

- 任务报告：`D:\Qwen4\reports\task019-overlay-split.md`、`task020-cgroup-stage2.md`、`task021-circuit-breaker.md`、`task022a-ttl-rescue.md`、`task022b-schema-migration.md`、`task023-low-aid.md`
- 代码：`internal/apppolicy`（CriticalSystemAIDs / CriticalDRMOTASubstrings / migration）、`internal/breakerx`、`internal/rescuex`、`internal/diagnosex/lowaid.go`、`internal/cmd/breakercmd.go` / `rescuercmd.go`
- 门禁与真机日志：`D:\Qwen4\logs\task019-*` … `task023-*`（构建门禁、integration、设备 prefix/flash/verify/restore）