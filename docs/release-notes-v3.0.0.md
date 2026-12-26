# MioBPF v3.0.0 Release Notes

> 基线：**v2.1.1**。本版是大版本：保护重构（固定保护 overlay 拆分、critical AID 集替代 `0:9999` 全排除、cgroup/socket-cookie 自绕过）、app-policy schema 2 迁移、保护熔断与 TTL 救援、低 AID 诊断快照、控制器冷启动快照。**本版含破坏性行为变更**，升级前必读下文「破坏性变更与升级注意」与 `docs/upgrade-v3.md`。
> 模块 / 控制器：**v3.0.0**，`versionCode=20261282`。

## 改动

### 保护重构（任务 #017–#023）

- **固定保护 overlay 拆分**（`77e7646`，#019）：v2 的 8 包 `ProtectedPackages` 拆分——控制器 `com.miobpf.manager` 为唯一保留成员（仍强制排除）；电话/短信四包（`com.android.phone` / `com.android.providers.telephony` / `com.android.mms` / `com.android.messaging`）移出 overlay，改由动态电话发现层（角色/服务查询）+ 静态四包兜底（查询失败/超时/为空时启用，永不 fail-open），边界以包名进 `exclude-package`、核心启动时解析为 UID；root 工具（`com.topjohnwu.magisk` / `me.weishu.kernelsu` / `me.bmax.apatch`）**不再强制排除**，按正常 UID 策略经代理（#017 根因：固定排除 KSU 管理器使其更新下载直连超时的缺陷随之消除）。
- **动态电话查询降级**（`21e683d`）：动态电话发现失败/超时/为空时降级为静态四包兜底。
- **critical AID 集替代 `0:9999` 全排除**（#020 stage 2）：uid 0 不再强制排除（root 发起的流量按正常 UID 策略走代理）；固定关键集 `{1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051}`（system_server、电话/radio、蓝牙、媒体、keystore、DRM 相邻平台服务）；DRM/OTA 动态匹配（包名含 `drm`/`ota` 且 AID < 10000 的 user-0 包）；其余 `1:9999` 不再 blanket 排除。
- **核心独占 cgroup + 自绕过**（`e82d109`，#020）：核心自身连接经独占 cgroup + socket-cookie 自绕过保持不被拦截（取代「排除 uid 0」旧做法）。本机 caveat：内核 5.10.246 未导出 `/proc/<pid>/ns/pid` → owner 解析失败 → 回退 `self_bypass=userspace_socket_cookie`（循环安全由 userspace socket-cookie 注册保证）；在导出 ns/pid 的内核上 `cgroup_socket_cookie` 自动生效，无需改代码。
- **排除表原子替换 + 包名电话边界**（`0064e32`）；**有效排除分层归因可见**（`391c26e`）：`status`/`diagnose` 暴露生效排除集及来源层。
- **fail-closed 更严**（#020）：包管理器不可用且设有包名边界列表时，核心启动中止（绝不 fail-open）。升级后若核心启动失败，先检查 `pm` 可用性。
- **保护熔断**（`92bdaab`/`9ff3ca9`，#021）：daemon monitor 滑动窗口判定失败率后自动 trip——重新应用全排除回退（uid 0 + `0:9999` 叠加于关键集）+ 冷却锁 + 状态持久化（`cache/circuit-breaker.json`）；`breaker status` / `breaker reset`（手动恢复）。`breaker inject` 为 root-only 诊断 CLI（合成信号，不在 daemon 白名单内，App 无法触发），不代表真实网络故障。
- **TTL 救援**（`2a6a3c2`/`5201fcb`，#022a）：`rescue on [--ttl 10m]`（1m..60m，默认 10m）打开临时全排除窗口，TTL 到期自动撤销（守护进程 watch 主动重建+热加载），`rescue off` 立即结束；`rescue status` 与 `status` 的 `ttl_rescue` 段可见。救援与熔断互不解除。
- **app-policy schema 2 迁移**（`fb3d4ec`/`0e93a51`，#022b）：`config/app-policy.conf` 引入 `# app-policy-schema: 2` 自声明指令，`init`/`merge` 全路径自动迁移——**丢弃**旧排除冗余行（电话/短信四包 + `com.miobpf.manager`），**显式记录**证据（`cache/app-policy-migration.json` + service.log 一行 + `status`/`diagnose`/`init` 可见，永不静默）；保留用户 per-app 选择行、自由注释、模式指令；幂等；`schema: N`（N>2）解析即明确拒绝；写入失败经 txn capture/restore 回滚。
- **低 AID 诊断快照**（`0a434a2`，#023）：`mihomoctl diagnose` 生成 `data/logs/low_aid_snapshot.json`（0600、原子覆盖；品牌/ROM/内核/low AID 存在性列表；取不到即显式标注原因，不猜测；仅本地落盘，无上传）。生成失败不阻断 diagnose 主流程。

### 订阅/规则抓取零接管（任务 #030/#031）

- `c05816d` / `4cb81cd`：直连出口 socket（订阅/规则抓取等）注册进核心自绕过 map，核心运行中更新订阅不再被接管/失败（task030 基线为修复前直连被接管；修复后功能证据见 task032 一加真机「核心运行中订阅更新成功」）。

### 控制器

- **冷启动快照**（`9de629c`，#033）：订阅/节点数据快照使冷启动首帧即数据态，无「暂无订阅」空态闪烁；订阅更新后快照同步（savedAt/lastUpdated 与 CLI 一致），端到端验证通过。

### 版本与文档

- `09096e1`：模块与控制器升 v3.0.0 candidate（versionCode 20261282）。
- `3b2f4e5`：`docs/upgrade-v3.md`（破坏性变更与恢复路径）；`1347db0`/`e20ec00`/`2bbb869`：README v3.0.0 版本行、更新说明、下载/升级路径、文档表与包 SHA/大小回填。

## 破坏性变更与升级注意

完整条目见 `docs/upgrade-v3.md`，摘要：

1. **root 工具与电话边界包接管行为与 v2 不同**：root 工具（KSU/Magisk/APatch）不再强制排除、按策略经代理；若依赖「某包绝对直连」，需改用 `app-policy.conf` 显式 bypass 行。
2. **uid 0 不再强制排除**、`1:9999` 不再 blanket 排除：低 AID 流量按正常 UID 策略处理；系统关键服务由固定 critical 集 + DRM/OTA 动态匹配保护。
3. **app-policy 首次 init/merge 自动迁移 schema 2**：旧排除冗余行被丢弃并留记录（`cache/app-policy-migration.json`），用户选择行保留；迁移永不静默。
4. **fail-closed 更严**：包管理器不可用且有包名边界列表时核心启动中止。
5. **升级**：v3.0.0 与 v2.1.1 同一正式发布签名（证书 SHA-256 `dce609…26e9`）。从 v2.1.1 可直接刷入 v3.0.0 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 3.0.0（20261282）。刷入后用 `mihomoctl status` / `diagnose` 核对分应用策略与电话边界。
6. **恢复路径**：代理路径不可用时 `mihomoctl rescue on` 一键全排除（TTL 自动恢复或 `rescue off` 立即撤销）；熔断后 `mihomoctl breaker reset` 手动恢复。
7. **回滚旧版**：刷回旧 zip 后旧 versionCode 更低会跳过安装已有 App，需**手动卸载当前 App 再重装对应旧版 APK**；旧 policy 文件兼容性与回滚步骤注意事项见 `docs/upgrade-v3.md` §4.3（旧 CLI 对 schema-2 文件的行为为代码级结论，未做旧二进制真机实测）。

## gstatic 警告说明（无害）

核心日志可能出现多条：

```
level=warning msg="[TCP] dial DIRECT (match Domain/connectivitycheck.gstatic.com) … i/o timeout"
```

这是 Android 连接性检查域名（`connectivitycheck.gstatic.com`）的探测流量：v3 起连接性检查 uid 不再 blanket 排除、进入规则引擎，命中 Domain 规则走 DIRECT，而直连 Google 被阻断必然超时。**判定为无害噪声、非 v3 回归**（task032 §5 分析）：规则文件（`rules.yaml`/`base.yaml`/`inbound.yaml`）合并范围零差异、刷入前后逐字节一致；同一代码谱系自 task028 起真机验证零降级；警告级、无功能影响（代理数据面用户+代理双重验证正常）。无需处理；如介意可在规则中自行处理该域名。

## 验证摘要

- **vivo V2217A（Android 16 / KernelSU）**：#019–#023 真机验证——overlay 拆分与电话边界不降级；关键集存在性勘察与排除表正确；uid 0 经代理（github 200 + 连接计数）；自绕过 userspace socket-cookie 无回环（核心 PID 稳定、无重连风暴）；schema-2 迁移（保留/丢弃+记录/幂等/未来版本拒绝/失败回滚）；熔断 trip→回退→reset；rescue on/off 与互不解除；low_aid_snapshot 落盘/字段/口径/脱敏/无上传。
- **一加 Ace 5（PKG110，task032/033）**：v3.0.0/20261282 刷入+重启后核心运行、daemon 新代码；核心运行中订阅更新成功（fetch socket 零接管功能证）；冷启动快照 S=3/G=4/N=117 与 CLI 一致；冷启动无空态闪烁；UI 数据 40/25/52 与更新时间戳同 CLI 逐条吻合；订阅更新→快照同步端到端证实；`firstInstallTime` 不变、数据保留。
- **包验证（task033）**：zip 19 条目核对，除控制器 APK 外 18 条与 task032 包逐字节一致；arm64 CLI `ebf72b24…` 复现、核心 `a05434f3…` 不变；APK badging 3.0.0/20261282、正式签名证书 `dce609…26e9`。
- **未验证 / caveat**（承自 `docs/upgrade-v3.md` §6）：热点真实第二客户端未验证（仅配置级冒烟）；B3 内核机制限制（内核 5.10.246 缺 6 个可选能力 → inbound 走 fallback，非本分支引入）；drm/OTA 动态匹配在测试设备无 AID<10000 命中样本。

## 下载校验

- `MioBPF-v3.0.0.zip`（29,917,886 B，Release 唯一附件）
  `7c483100ca12e3923c1a2517458d737b004cac98336dd88f9a83597c85e3bb61`
- 包内 `bin/mihomoctl`：`ebf72b247c575bc531fd46c74d77dcc43f3b621ec782a16af592e8d93a683586`（8,650,914 B，`cli.version=3.0.0`）
- 包内 `controller/MioBPF-Controller.apk`：`712121c9c5e06ab7116a5dd61a564c8f38b85e3c93e35277726914c5b1d7bd6a`（3,225,987 B，badging 3.0.0 / 20261282，正式签名证书 `dce609…26e9`；本地归档 `dist/MioBPF-Controller-v3.0.0.apk`，不单独作为 Release 附件）
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B，`liuran001/mihomo v1.19.35-baka.1`，与 v2.1.1 一致）
- `module.prop`：`version=v3.0.0` / `versionCode=20261282`。