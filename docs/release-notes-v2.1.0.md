# MioBPF v2.1.0 Release Notes

> 基线：**v2.0.0**。本版是纯减法版本：核心管理改为只读展示，彻底移除运行时核心更新/回滚、下载链路与相关死代码；核心、订阅自动更新、`cn_ip` 异步热重载、Smart 双栈联动和 eBPF 数据面不做行为改动。
> 模块 / 控制器：**v2.1.0**，`versionCode=20261280`。

## 改动

### 核心信息只读

- 设置 → **核心信息**（原「核心管理」）现为只读页，展示：
  - 运行状态、PID、API 是否可达（直接复用现有 `status` 轮询的 `state.status.pid` / `reachable`，`core status` 不做额外 API 探活）；
  - 当前核心版本、内置版本、内置 commit（`pinned_commit`）、完整 ELF SHA-256；
  - 与内置版本的校验结果（`matches_pin`）。
- 完整 SHA-256 提供「复制」按钮；点按内置 commit 行或 SHA-256 复制按钮有「已复制 …」确认。
- `core status` 新增 `pinned_commit`，移除 `backup_present` / `backup_sha256` / `meta` / `meta_error` 字段；`diagnose` 的 `core` 段随之变简，`GET /ebpf` 诊断段不变。

### 写路径彻底收口

- App：删除「从 URL 更新核心」「回滚到备份核心」按钮/对话框，以及 `updateCore` / `rollbackCore`、`coreUpdate` / `coreRollback`、`backupPresent` 字段和相关文案。
- CLI：`mihomoctl core` 只保留 `core status`；`core update` / `core rollback` 返回 `usage` 错误。
- daemon：`execAllowed` 只允许精确的 `core status`；`core update` / `core rollback` 被拒绝为 `not_allowed`（含 `server_test.go` 拒绝断言）。
- 删除 `corex.Update/Rollback`、`UpdateOptions/UpdateResult`、下载/解压、ELF 替换、`mihomo.bak` 备份切换与 `PinnedSourceURL`，以及仅服务写路径的测试。

### 死代码清理

- 删除 `txn.CaptureDisk/DiskSnapshot`（保留 `txn.Snapshot/Capture` 与配置事务回滚）；
- 删除 `corex.VerifyELFArm64`、`proc.ParseCoreMeta`、`paths.CoreBak/CoreMeta`；
- `diagnose` 文件清单不再包含 `data/core-meta.json`（Bundle 文件数由 31 降为 30）。

### 旧文件处理（重要）

- v2.1.0 代码不再读取或写入 `bin/mihomo.bak` / `data/core-meta.json`，也不由代码主动删除。
- `data/core-meta.json` 位于持久数据目录 `/data/adb/mihomo-ebpf/`，覆盖升级会保留（v2.0.0 → v2.1.0 真机实测 hash 不变）。
- `bin/mihomo.bak` 位于模块目录 `/data/adb/modules/mihomo-ebpf/`；**KernelSU `ksud module install` 替换模块目录时会将其移除（真机实测）**。如需留存，请在升级前自行备份。不再使用的旧文件可直接忽略或手动清理。

### 保持不变

- 定位不变：固定核心 + 订阅制 + 纯 eBPF 透明入站；不含多格式节点导入，不含规则包/自定义策略组编辑器，不含 Tailscale/TUN。
- 核心仍为 `liuran001/mihomo v1.19.35-baka.1`，ELF SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`。
- `diagnose` 的 `core` 与 `GET /ebpf` 诊断段保留；Dashboard/`status` 继续使用轻量 `GET /ebpf/summary`。
- `exclude-uid` 中的 UID `0`、`GET /dns/query`、订阅自动更新调度与一切数据面配置均不变。

## 破坏性与回滚

- **永久移除运行时核心更新/回滚**：不再支持 `core update` / `core rollback`；核心只能随模块整包发版。换核需重新构建并发布模块 zip，开发调试也直接走 `module/bin/mihomo` 替换 + 构建验证。
- 升级：v2.1.0 与 v1.1.1 及之后的版本使用同一正式发布签名。从 v2.0.0 或 v1.2.1 可直接刷入 v2.1.0 ZIP，配置、订阅、规则与 App 数据保留，内置控制器自动升级到 2.1.0（20261280）。
- 如需退回旧版：刷回旧版 zip 后，因旧版 versionCode 更低会跳过安装已有 App，需**手动卸载当前 App 再重装对应旧版 APK**。`data/core-meta.json`、`bin/mihomo.bak` 等旧文件不作为回滚手段。
- 如果外部脚本读取 `core status` 的 `backup_present` / `backup_sha256` / `meta` / `meta_error` 字段，需同步调整；`pinned_commit` 为新增字段。

## 验证摘要

- `go vet ./...` 退出 0；`go test -count=1 ./...` 全部通过（含新增 `pinned_commit` 断言与 daemon `core update` / `core rollback` 拒绝表用例）。
- Gradle `testDebugUnitTest lintRelease assembleRelease`：`BUILD SUCCESSFUL`；**0 errors / 58 warnings / 3 hints**。
- 真机（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM，从已发布 v2.0.0 直接覆盖升级）：
  - `ksud module install` 自动安装控制器 v2.1.0，`svc power reboot` 后 `sys.boot_completed=1`；模块/App 均为 2.1.0 / 20261280，正式签名不变，核心仍 `matches_pin=true`。
  - 只读页运行/停止两态截图：运行中显示 PID `14540`、API 可达；停止态显示 PID `—`、不可达；点「复制」出现「已复制 SHA-256」，点 commit 行出现「已复制 commit」；无更新/回滚按钮。
  - `mihomoctl core update …` / `core rollback` 返回 `{"code":"usage","message":"usage: mihomoctl core status"}`、exit 1；`mihomoctl version` 为 2.1.0。
  - `core status` 输出含 `pinned_commit=4174f46363aa5b91d3d2162d7ab935891f76ea90`，无 `backup_*` / `meta` 字段。
  - `diagnose` Bundle 107,471 B，`files=30` 且不含 `core-meta.json`；`ebpf.status=ok`、`http_status=200`、`inbounds=1`。
  - 旧文件实测：`data/core-meta.json` 哨兵跨升级 hash 不变；`bin/mihomo.bak` 在 `ksud module install` 后被安装器替换模块目录移除（见上）；新代码在 `core status` / `diagnose` / 启停操作后均未改动它们。
  - 未在 OnePlus PKG110 等其他设备复测；真机范围仅上述 vivo 设备。

## 下载校验

- `MioBPF-v2.1.0.zip`（29,828,115 B）
  `8ac35f923ff2d9f1c3912bed8a5e42ecaceeb51469bf273597aeff04018ca7ef`
- 包内 `bin/mihomoctl`：`ee4efbc257cc0aa464ce9f7a0d284d7402626665e4a71e46559d0b197ff999cd`（8,388,770 B，`cli.version=2.1.0`）
- 包内 `controller/MioBPF-Controller.apk`：`9a6013a0df12ff69e0899873ceacc2656aa1c7d67f5f0e669ea273bb1df82b13`（3,232,387 B，badging 2.1.0 / 20261280，正式签名；本地归档 `dist/MioBPF-Controller-v2.1.0.apk`，不单独作为 Release 附件）
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B）
- `module.prop`：`version=v2.1.0` / `versionCode=20261280`。
