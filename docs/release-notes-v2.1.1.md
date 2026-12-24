# MioBPF v2.1.1 Release Notes

> 基线：**v2.1.0**。本版是修复与加固版本：错误码边界修复、全项目审查安全修复（PID 复用误杀、重定向跨域头）、本地订阅/规则集源白名单（M3）、模块与守护进程可靠性（熔断、initPending 标记、RootShell 上限）。核心、订阅自动更新、eBPF 数据面、UI 与设置界面无行为改动。
> 模块 / 控制器：**v2.1.1**，`versionCode=20261281`。

## 改动

### 错误码边界修复（任务包 #015，`11ba06e`）

- 根因：`cmd.ErrorInfo` 用直接 `*errs.Error` 类型断言分类，被 `subx.FetchError` 或 `%w` 链包装的错误在 CLI JSON 与 daemon RPC 边界降级为 `internal_error`（M3 订阅侧拒绝设计意图为 `path_not_allowed`；既有缺陷，自 FetchError 包装引入，非 v2.1.0/v2.1.1 回归）。
- 修复：`ErrorInfo` 改用 `errors.As` 解包取最内层 `*errs.Error` 的 code/message/Exit；链中无类型错误的错误仍回退 `internal_error`/exit 1。CLI（`printResult`）与 daemon RPC（`handleExec` 共用 `ErrorInfo`）单点修复、两条边界同时生效。
- 审计：其余包装路径无同类降级——proxy/auto 再包装仅远程源可达且新建顶层 `fetch_failed`（本地源在 `fetchWithMode` 短路直读）；`fetchx.fetchError` 由 rulesx 再包装为顶层错误后才到边界；rulesx 本地拒绝本就是顶层 `path_not_allowed`。`sub.go` 以 `%w` 包装 `usage` 错误的同类降级一并修复并被单测覆盖。
- 新增单测：`TestErrorInfoUnwrapsWrappedErrors`（FetchError 链、%w 链、自定义 Exit、普通错误回退）与 `TestPrintResultPropagatesWrappedErrorCode`（CLI JSON 信封 code 透传）。

### 安全加固（全项目审查 #007，任务包 #008/#010/#011）

- **M1 PID 复用误杀**（`196c4d7`）：`proc` 发信号前核验核心进程身份（exe 链接或 cmdline argv0 指向核心路径），身份不符按「核心已退出」处理（清 pid 文件、写 stopped 标记），绝不进入 TERM/KILL 路径；`service.sh` 存活判断只认 `mihomoctl`/`service.sh` cmdline，探针不可用时回退 `kill -0`。
- **M4 重定向跨域头泄漏**（`58e0820`）：`httpc` 重定向上限 10 跳（第 11 跳拒绝）、https→http 降级拒绝、跨 host（完整 authority 含端口）剥除除 `User-Agent` 外全部头；同 host 重定向保持默认。
- **M3 本地订阅源白名单**（`ea901fc`）：本地订阅源限定用户存储目录（共享 `localpath` 实现，允许目录 `/sdcard/`、`/storage/emulated/0/`），范围外/符号链接逃逸/编码/方案错误分别返回 `path_not_allowed`/`usage`/`not_found` 等设计码，全部不可重试。
- **M3-rx 本地规则集源白名单**（`f694607`）：同一 `localpath` 实现约束本地规则集源；范围外拒绝返回 `path_not_allowed`。

### 模块与守护进程可靠性

- **daemon 熔断**（`add000e`）：守护进程监督器对快速失败熔断——连续 5 次 <10s 退出即停止重启，写 `daemon-circuit-open` 标记并清 `daemon.pid`，下次会话自动清除恢复。
- **initPending 标记 / 移除 `pm install -g`**（`f5a0c51`）：模块安装不再用 `pm install -g`；init 失败经 `initPending` 标记外显（`module.prop`/`service.log` 可查），正常路径无残留标记。
- **RootShell 输出上限与 su 路径信任**（`13df0b6`）：控制器 `RootShell` 流式输出封顶 8MiB；su 路径仅在 `uid=0` 核验后信任。
- **daemon 注释对齐**（`e1814c0`）：仅注释，无行为改动。

### 测试与文档

- `3235da4` / `0cc4e7a`：integration 断言更新到当前语义；注明 `recomp_mrs` 依赖 Python 3.14+（`compression.zstd`）。
- `2d30cc2`：记录 v2.1.0 GitHub Release 与附件 digest。

### 保持不变

- 核心仍为 `liuran001/mihomo v1.19.35-baka.1`（commit `4174f463…`），ELF SHA-256 `a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`，与 v2.1.0 一致。
- UI、设置界面、CLI 命令面、daemon 白名单命令形态均无改动。
- 订阅自动更新调度、`cn_ip` 异步热重载、Smart 双栈联动与 eBPF 数据面不变。

## 破坏性与回滚

- **无破坏性改动**（相对 v2.1.0）：`core status` 字段、CLI 输出结构、数据面配置均不变。唯一边界行为变化是错误 `code` 值恢复设计意图（订阅侧范围外拒绝由 `internal_error` 恢复为 `path_not_allowed`）——依赖旧降级值的脚本需自行核对，这属缺陷修复而非新行为。
- 升级：v2.1.1 与 v2.1.0、v2.0.0 及 v1.1.1+ 使用同一正式发布签名（证书 SHA-256 `dce609…26e9`）。从 v2.1.0 可直接刷入 v2.1.1 ZIP，配置、订阅、规则与 App 本地数据保留，内置控制器自动升级到 2.1.1（20261281）。
- 如需退回旧版：刷回旧 zip 后，旧 versionCode 更低会跳过安装已有 App，需**手动卸载当前 App 再重装对应旧版 APK**。

## 验证摘要

- **任务包 #014（v2.1.1 发布前验证，PASS + 缺陷备注）**：`go vet` 双平台（windows/amd64、linux/arm64）rc=0；`go test -count=1 ./...` 全通过；Gradle `:app:testDebugUnitTest`（离线、JDK17、gradle 9.9.1）BUILD SUCCESSFUL rc=0；`tests/integration.sh` 全量 **PASS=92 / FAIL=0**；APK 正式签名验证（证书 `dce609…26e9`）；vivo V2217A 真机：M1 伪造 PID 被拒（`already_stopped:true`、未发信号、进程存活）、M3 白名单行为（允许 `/sdcard`、拒绝 `/data`——当时拒绝码在边界降级为 `internal_error`，记录为缺陷 §7）、rulesx 拒绝码 `path_not_allowed` 正确、daemon 熔断触发并经重启 #2 恢复、正常路径无 initPending 标记；设备清理与状态恢复完成。
- **任务包 #015（错误码修复 + 重新打包 + 抽查）**：修复提交 `11ba06e`；`go vet` 双平台 rc=0；`go test -count=1 ./...` 25 包全过（含新增 CLI 边界单测）；`tests/integration.sh` 全量 **PASS=92 / FAIL=0**（核心 319c9cd-ebpf）；重新打包 zip 29,829,751 B / `0f016c3e…`，控制器 APK 字节与 #014 一致（控制器源码未变，`ca4f063c…`），签名验证 rc=0；vivo V2217A 真机抽查：设备二进制 SHA=`acfcb314…` 确认修复版刷入；M3 拒绝在 CLI 与 daemon RPC 两条边界均返回 `path_not_allowed`（消息含允许目录提示）；`/sdcard` 导入往返 3→4→3 正常、被拒订阅未创建；核心启停正常（pid 15335，`v1.19.35-baka.1`，running/reachable 两态正确）；清理完成，终态与刷前一致（autostart=off、核心停止、3 订阅、both/hybrid、daemon 健康）。
- 未在 OnePlus PKG110 等其他设备复测；真机范围仅上述 vivo 设备。

## 下载校验

- `MioBPF-v2.1.1.zip`（29,829,751 B）
  `0f016c3eb0ef09157c9ba443ad506c12805a41a5d920024a2e5c2df09b3192e6`
- 包内 `bin/mihomoctl`：`acfcb314dcdc1760ac18b03064375bfe8553005bd3abbe1d49eee3c104dd4605`（8,388,770 B，`cli.version=2.1.1`）
- 包内 `controller/MioBPF-Controller.apk`：`ca4f063c6747caaffe90f30c161d77f106e5fd03e9dc4680ec4711325ba63f68`（3,209,603 B，badging 2.1.1 / 20261281，正式签名证书 `dce609…26e9`；本地归档 `dist/MioBPF-Controller-v2.1.1.apk`，不单独作为 Release 附件）
- 包内 `bin/mihomo`：`a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868`（70,166,808 B，与 v2.1.0 一致）
- `module.prop`：`version=v2.1.1` / `versionCode=20261281`。