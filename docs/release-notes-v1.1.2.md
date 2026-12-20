# MioBPF v1.1.2

> **升级前必读**：v1.1.2 与 v1.1.1 使用同一正式发布签名，v1.1.1 用户可直接刷入本 ZIP 覆盖升级（无需卸载 App；配置、订阅、规则保留）。v1.0.x（含 v1.0.27）的 debug 签名 App 仍不能直接覆盖安装：先卸载旧版 MioBPF 控制器 App（只清 App 本地数据，`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 `MioBPF-v1.1.2.zip` 并重启；内置安装器会装好正式签名的 v1.1.2 控制器。
>
> `v1.1.0` 为内部基线，未对外发布；`v1.1.1` 是首个对外正式签名版本，其全部功能包含在本版中。

## 本次更新

- **无订阅不再误报 `cache/nodes-index.json is missing`**：`mihomoctl nodes list` 在 `nodes-index.json` 不存在且没有任何订阅时返回正常空结构（`groups: []`、`nodes: {}`、`empty_reason: no_subscriptions`），不再返回错误。全新状态进入仪表盘、节点、订阅页均无错误 Toast，空态引导正常；只有不带 `--group` 的普通列表才走该空态分支。
- **真实索引缺失说人话**：索引缺失使用独立错误码 `nodes_index_missing`（损坏索引仍是 `corrupt_data`），App 只在已有订阅且索引缺失时提示「节点索引尚未生成，请更新一次订阅」；不再显示原始 CLI 英文/反引号文本。更新一次订阅即可重建索引。
- **重复 Toast / 重复请求修复**：主 Pager 只在停稳的页签 `settledPage` 加载数据（`onTabChanged(currentPage)` 独立保留），移除节点页、订阅页里重复的 `LaunchedEffect(Unit)` 加载。`loadNodes()` 以递增 `nodesRequestSeq` 只认最新请求，成功与失败路径都校验；`notify()` 增加 1.5 秒同文案去重。冷启动恢复订阅页时等根权限/模块就绪后重试加载（`LaunchedEffect(settledPage, ready)`）。
- **其余不变**：沿用 v1.1.1 的正式发布签名（证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`）、全局双栈默认开启、免 Root 开关及全部既有功能。v1.1.1 产物保持不动。

## 验证摘要（2026-12-20，vivo V2217A / Android 16 / KernelSU）

- Go：`go vet ./...`、`go test -count=1 ./...` 全通过；新增 3 个单测覆盖「无订阅 + 缺索引 → 空成功」「有订阅 + 缺索引 → `nodes_index_missing`」「损坏索引 → `corrupt_data`」。
- Gradle：`:app:testDebugUnitTest :app:lintRelease :app:assembleRelease` 成功；lint **0 errors / 52 warnings / 1 hint**。控制器 `apksigner` 验证通过，证书仍为 `dce609…26e9`。
- 真机从 v1.1.1 同签名覆盖到 v1.1.2（模块/控制器 v1.1.2 / versionCode 20261242，`firstInstallTime` 保持 20:45:33）；控制器与模块内 APK、mihomoctl 哈希与本地一致。
- 空订阅（无 `cache/nodes-index.json`）：冷启动 Dashboard、点击底栏进入订阅、横滑经节点进入订阅均为 0 条错误提示；`am kill` 后从保存状态直接恢复到订阅页也无提示。
- 添加 1 个测试订阅（25 节点）后正常生成索引，并显示订阅卡片与节点。手动移走 `cache/nodes-index.json` 后进入节点页：只出现 1 条中文提示「节点索引尚未生成，请更新一次订阅」，等待后无第二条；在订阅页刷新全部（`已更新 1/1 个订阅`）后索引重建，节点重新显示。
- 订阅页 `am kill` 冷启动后有订阅时正常加载卡片（证明 `ready` 重试生效）；打开订阅编辑页期间由 CLI 更新订阅，返回后卡片更新时间从 20:59 → 21:00（证明返回时重新加载）。
- 本轮未重复做核心启动/外网出口、IMS/VoLTE、Play 下载、分应用策略、热点/USB 与长期稳定性测试。

## 下载

- `MioBPF-v1.1.2.zip`（29,788,950 B）
  SHA-256 `aa81129066d17ed933d67ce8cc1972ad3fc6d6867a5527b7a98593f1cdd31497`
- Release 唯一附件；控制器 APK 已内置在模块包中（`controller/MioBPF-Controller.apk`，v1.1.2 / 20261242，SHA-256 `f1d62891f58bc68cec46140b3b6f05a4791d6d5e53c2973c176427382efc406b`），不单独发布 APK。
- 对照：v1.1.1 的 zip / 控制器未改动，SHA-256 仍为 `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c` / `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad`。
