# MioBPF v2.0.0 Release Notes

> 基线：**v1.2.1**（`40a7114` / tag `v1.2.1`）。本版是 v2 精简线的首个版本：核心升级、订阅自动更新调度、`cn_ip` 异步热重载、Smart 参数与诊断增强；未合入内部未发布的 v1.3.0 分支能力。
> 模块 / 控制器：**v2.0.0**，`versionCode=20261270`（高于 v1.2.1 的 `20261251` 与内部测试版 v1.3.0 的 `20261260`）。

## 改动

### 核心

- 固定核心升级为 `liuran001/mihomo v1.19.35-baka.1`：
  - commit：`4174f46363aa5b91d3d2162d7ab935891f76ea90`
  - ELF（arm64-v8a，70,166,808 B）：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`
  - gz 资产：`mihomo-android-arm64-v8-v1.19.35-baka.1.gz`（23,759,240 B，SHA-256 `32ba6e82922c1a29451822fc01ec57747d3fbf765fbb63cee13d768be42122e8`）
- `mihomoctl core status` 的 `pinned_version` / `pinned_sha256` 同步；`matches_pin=true`。
- `module.prop`：`version=v2.0.0`、`versionCode=20261270`；控制器同版本重编、正式签名不变（`dce609…26e9`）。

### 订阅自动更新调度（修复）

- v1.2.1 只有 `auto_update` / `update_interval_hours` 的保存与展示，没有后台调度。v2.0.0 由 `service.sh --rules-watch` 在**核心运行**时驱动 `sub update --if-due`；核心停止不联网、不计失败。
- 状态：`data/sub-auto-update.json`（`schema:1`）、`data/sub-auto-update.next`（最早到期 epoch）、`cache/sub-auto-update.lock`（单实例）。
- 失败退避 **1h → 2h → 4h → 6h**；成功/手动成功清零 `fail_count` / 退避 / `last_error`，并重算所有 auto 订阅的最早到期点。
- `sub add/edit/remove` 同步维护 state/next；自动与手动共用同一把 CLI 写锁。自动日志仅含订阅名、模式、耗时、错误类别，URL/token 脱敏。

### `cn_ip` 异步热重载

- `cn_ip` 内容变化不再重启核心：`rules update` 与手动/自动共用 provider 更新路径 `PUT /providers/rules/<name>`，`cn_domain` 等同样热更新。
- 结果字段：`hot_reloaded:true`、`provider_updated:true`；被 `bypass-rule-set` 引用时 `bpf_sync:"async"`（不写 `synced`、`restarted` 不置真）。`PUT` 204 仅确认 provider 已更新；新核通过 `RuleUpdateCallback().Emit` 的 goroutine 刷新 eBPF bypass policy。
- 保留 `bypassRuleSets` 解析（runtime + `inbound.yaml` 并集、local/shared scope）用于标注 `bpf_sync`；`core stopped`、失败回滚旧文件、退避与开关语义不变。

### Smart 组参数

- 生成 `Smart · <sub_name>` 时**显式写 `sticky: false`**（新核不再使用旧的隐式 sticky 行为）。
- `prefer-ipv6` 联动全局双栈（海外 AAAA）开关：开启=`true`，关闭=`false`（`disable-qtype-28=true` 过滤存在时为 false）。`mihomoctl dns ipv6 on/off` 通过既有 `Build → Commit → hot reload` 重新生成 Smart，无需额外重启核心。

### 诊断

- `mihomoctl diagnose` bundle 新增 `ebpf` 段：核心运行时 best-effort 调 `GET /ebpf`（2s 超时，成功 `status:"ok"` / `http_status:200` / `data` 含 resources/programs/maps，经 `redact.Any`）。
- 降级：核心未运行 `core_not_running`、429 `busy`、连接失败 `unreachable`、非 2xx `http_error`、非法响应 `invalid_response`；任何失败都不影响诊断包生成。
- **Dashboard / `status` 继续使用轻量 `GET /ebpf/summary`**。

### 保持精简（相对内部 v1.3.0 分支）

- 无规则包（rule-packs）、无自定义策略组编辑器，不引入 custom-rules schema 2。
- 无 Tailscale、无 TUN；继续使用 eBPF 入站（`cgroup` + `hijack` + `redir-host` + sniffer）与 `bypass-rule-set: [cn_ip]`。
- 保留 `exclude-uid` 中的 UID `0` 与 `GET /dns/query` 真实 DNS 查询路径。
- v2.0.0 首次公开升级基线是 v1.2.1（`schema:1`）；内部 v1.3.0 从未公开发版，不为其未发布的 schema 2 数据增加兼容代码。

## 破坏性与回滚

- **不再支持运行时回滚到 v1.2.1 旧核心**：v2.0.0 不随包提供旧核心，升级后 `backup_present=false`；`core rollback` 只针对之后通过 `core update` 生成的 `bin/mihomo.bak`，不能作为回到 v1.2.1 的途径。
- **回滚到 v1.2.1**：刷回 `MioBPF-v1.2.1.zip` 后，**必须手动卸载 v2 App 并重装 v1.2.1 APK**；v2 App 的 versionCode（20261270）高于 v1.2.1（20261251），v1.2.1 模块会跳过已有 App。模块数据目录 `/data/adb/mihomo-ebpf` 仍在，回滚配置前建议先备份。
- 从 v1.2.1 升级：与 v1.1.1 起使用同一正式签名，直接刷入 `MioBPF-v2.0.0.zip` 即可，配置/订阅/规则/App 数据保留。v1.0.x debug 签名 App 仍需先卸载旧 App。

## 验证摘要

- `go vet ./...` 退出 0；`go test -count=1 ./...` 全部通过（包括新增订阅自动更新、`cn_ip` 异步热重载、Smart `prefer-ipv6` 双栈联动与 `diagnose` `/ebpf` 测试）。
- Gradle `testDebugUnitTest lintRelease assembleRelease`：`BUILD SUCCESSFUL`；`lintRelease` **0 errors / 58 warnings / 3 hints**（v1.2.1 基线遗留的 5 个 `RouteRulesScreen` lint errors 已在 v2.0.0 修复）。
- 真机（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM）：
  - 最终候选 zip 经 `ksud module install` + `svc power reboot`，32s 恢复 ADB、`sys.boot_completed=1`，模块/App 均为 v2.0.0 / 20261270、正式签名，`matches_pin=true`。
  - 新核启动成功：`v1.19.35-baka.1`、`reachable=true`；`dns ipv6 off/on` 热重载 PID 不变，3 个 Smart 的 `prefer-ipv6` 随开关 true↔false，`sticky:false` 始终存在。
  - `rules update cn_ip` 真机返回 `provider_updated:true`、`bpf_sync:"async"`、`hot_reloaded:true`，PID 不变；测试后已恢复原 `cn_ip.mrs` 并停核。
  - 订阅自动更新在隔离数据 `next=1` 下由 watch 自动触发（失败退避 +1h、成功清零并重算 next；日志脱敏；生产数据零污染）。
  - `diagnose`：停核 85,822 B（`ebpf.status="core_not_running"`）；运行核心 105,415 B（`ok` / 200 / `inbounds=1` / `resources` 存在、`programs=8`）；runtime secret 未泄露。
  - 本轮未在 OnePlus PKG110 等其他设备复测；v2.0.0 的真机验收范围为上述 vivo 设备。

## 下载校验

- `MioBPF-v2.0.0.zip`（29,849,064 B）
  `7c27e00efac4f0157746cc9dd097d4db636d4ea5ef510b4ec2a7909b006bfb5f`
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B，`v1.19.35-baka.1`）
- 包内 `bin/mihomoctl`：`359f1010c1e67a2e1e933abcbc19d4cd35e9801d1db5034c5430ce5e4697827d`（8,454,306 B，`cli.version=2.0.0`）
- 包内 `controller/MioBPF-Controller.apk`：`febfaa0891a610a8a607fe9c06f320af657724e71d866a79c61fe3e6ec2cafc4`（3,230,431 B，badging 2.0.0 / 20261270，正式签名；本地归档 `dist/MioBPF-Controller-v2.0.0.apk`，不单独作为 Release 附件）
- `module.prop`：`version=v2.0.0` / `versionCode=20261270`。
