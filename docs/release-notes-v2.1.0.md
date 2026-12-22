# MioBPF v2.1.0 Release Notes

> 基线：**v2.0.0**。本版是纯减法版本：核心管理收口为设置页里的只读状态行，彻底移除运行时核心更新/回滚、下载链路与相关死代码；核心、订阅自动更新、`cn_ip` 异步热重载、Smart 双栈联动和 eBPF 数据面不做行为改动。
> 模块 / 控制器：**v2.1.0**，`versionCode=20261280`。

## 改动

### 设置页收口

- 删除独立的「核心信息」二级页、`Route.Core` 与 `CoreScreen`；设置页「核心」分组第一行改为**不可点击的只读「核心版本」行**（无箭头）：
  - 右侧显示 `v1.19.35-baka.1 · 运行中`，停止时为 `v1.19.35-baka.1 · 已停止`，直接复用现有 `status` 轮询的运行状态；
  - 正常状态不显示副标题；仅在异常时显示：
    - 运行中但 API 不可达 → 黄色「API 不可达」；
    - 核心校验不一致（`matches_pin == false`）→ 红色「与内置版本不一致」；
    - 两种异常同时存在时同列显示（红色优先）。停止状态不会误报 API 不可达，首次核心状态尚未加载时不会误报校验不一致。判定逻辑由 `coreRowWarnings` 与 6 个 `CoreRowWarningsTest` 单测覆盖。
  - 页面进入/权限就绪时调用 `loadCore()` 读取核心版本与校验结果；运行状态实时来自既有 `state.status` 轮询。
- 运行环境移入「通用」并由「运行环境探测」更名「运行环境」，副标题收紧为「检查内核、eBPF 与网络环境」。
- 「代理」分组只保留 4 个高频项：代理范围、应用代理、规则集、路由规则。
- 副标题精简：
  - 应用代理 →「按应用分流或绕过」
  - 规则集 →「管理离线 cn_ip / cn_domain」
  - 路由规则 →「自定义代理、直连或拦截」
  - 开机自启动 →「重启设备后自动启动服务」
  - 全局双栈 → 标题去掉「（海外 AAAA）」，副标题「关闭时海外仅 IPv4；开启同时优先 IPv6 节点」
  - 日志 →「核心日志与服务日志」
  - 导出诊断包 → 标题由「生成诊断包」改为「导出诊断包」，副标题「脱敏后用于排障反馈」
  - GitHub 仓库 →「源码、更新与问题反馈」
- 「关于」：删除重复且可能显示 `—` 的「核心版本」行；控制器版本与模块版本统一带 `v` 前缀（均为 `v2.1.0`）；MioBPF 副标题改为「mihomo eBPF 透明代理管理器」。

### 写路径彻底收口

- App：删除「从 URL 更新核心」「回滚到备份核心」按钮/对话框，以及 `updateCore` / `rollbackCore`、`coreUpdate` / `coreRollback`、`backupPresent` 字段和相关文案。
- CLI：`mihomoctl core` 只保留 `core status`；`core update` / `core rollback` 返回 `usage` 错误。
- daemon：`execAllowed` 只允许精确的 `core status`；`core update` / `core rollback` 被拒绝为 `not_allowed`（含 `server_test.go` 拒绝断言）。
- 删除 `corex.Update/Rollback`、`UpdateOptions/UpdateResult`、下载/解压、ELF 替换、`mihomo.bak` 备份切换与 `PinnedSourceURL`，以及仅服务写路径的测试。
- `core status` 新增 `pinned_commit`，移除 `backup_present` / `backup_sha256` / `meta` / `meta_error` 字段；`diagnose` 的 `core` 段随之变简，`GET /ebpf` 诊断段不变。

### 死代码清理

- 删除 `txn.CaptureDisk/DiskSnapshot`（保留 `txn.Snapshot/Capture` 与配置事务回滚）；
- 删除 `corex.VerifyELFArm64`、`proc.ParseCoreMeta`、`paths.CoreBak/CoreMeta`；
- `diagnose` 文件清单不再包含 `data/core-meta.json`（Bundle 文件数由 31 降为 30）；
- 删除旧 CoreScreen 专用字符串/复制交互及未再用到的 `common_confirm`。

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

- `go vet ./...` 退出 0；`go test -count=1 ./...` 全部通过（含 `core status` 的 `pinned_commit` 断言、daemon `core update` / `core rollback` 拒绝表用例与 `StatusOf` 身份测试）。
- Gradle `testDebugUnitTest lintRelease assembleRelease`：`BUILD SUCCESSFUL`；**0 errors / 58 warnings / 3 hints**；新增 `CoreRowWarningsTest` **6/6** 通过（正常、停止不误报 API、运行不可达、pin 不一致、未加载不误报、双异常）。
- 真机（vivo V2217A / Android 16 / KernelSU 3.3.2 LKM，从已发布 v2.0.0 直接覆盖升级，最终构建再覆盖同号控制器并 ksud 重刷）：
  - 最终模块/App 均为 **2.1.0 / 20261280**，已安装 APK SHA-256 `4e1c2846…90168`，核心仍 `matches_pin=true`；重启后 `sys.boot_completed=1`。
  - 设置页截图：`build/v2.1.0/device/ui-settings-v210-final-top.png`、`ui-settings-v210-final-bottom.png`、`ui-settings-v210-final-running.png`。顶部代理仅 4 项；核心版本行显示停止/运行两态；通用显示主题/运行环境/日志/导出诊断包；关于两个版本均 `v2.1.0`、无重复核心版本行、MioBPF 副标题正确。
  - 点核心版本行前后截图 SHA-256 完全一致（`76b02e54…`），确认不可点击、无二级页跳转。
  - 异常副标题由 6 个纯逻辑单测覆盖；未做真机破坏二进制/断网异常态截图（未改动核心与网络）。
  - `mihomoctl core update …` / `core rollback` 返回 `{"code":"usage","message":"usage: mihomoctl core status"}`、exit 1；`mihomoctl version` 为 2.1.0。
  - `core status` 输出含 `pinned_commit=4174f46363aa5b91d3d2162d7ab935891f76ea90`，无 `backup_*` / `meta` 字段；此前最终 `diagnose` Bundle 107,471 B、`files=30`、`ebpf.status=ok`/`inbounds=1`（Go/CLI 在设置页收尾后未再改动）。
  - 旧文件实测：`data/core-meta.json` 哨兵跨升级 hash 不变；`bin/mihomo.bak` 在 `ksud module install` 后由安装器替换模块目录移除；新代码在 `core status` / `diagnose` / 启停后均未改动它们。测试后已停核并删除哨兵/临时文件。
  - 未在 OnePlus PKG110 等其他设备复测；真机范围仅上述 vivo 设备。

## 下载校验

- `MioBPF-v2.1.0.zip`（29,824,675 B）
  `60bca42b16000e07bbd52e438949142444a7d35c7a19739fc1a2e743d9bc7ca2`
- 包内 `bin/mihomoctl`：`ee4efbc257cc0aa464ce9f7a0d284d7402626665e4a71e46559d0b197ff999cd`（8,388,770 B，`cli.version=2.1.0`）
- 包内 `controller/MioBPF-Controller.apk`：`4e1c28461a7342ff77792179e2a0c392a1f03884fd0ef3a30169c81679c90168`（3,209,603 B，badging 2.1.0 / 20261280，正式签名；本地归档 `dist/MioBPF-Controller-v2.1.0.apk`，不单独作为 Release 附件）
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B）
- `module.prop`：`version=v2.1.0` / `versionCode=20261280`。
