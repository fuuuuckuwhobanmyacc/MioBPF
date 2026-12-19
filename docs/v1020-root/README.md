# 根权限引导真机验证（2026-12-19）

设备：vivo V2217A / Android 16 / KernelSU（管理器 v3.3.2）。模块 v1.0.18、控制器构建未升版本（versionCode 11 / v1.0.10）。APK 通过 `adb push` + `su -c pm install -r` 静默安装。

## 实现摘要

- `RootShell`：新增分层 `RootProbe(root, module, suAvailable)` 与 `probe(timeoutSec)`；`RawResult.noSu` 区分「su 启动被拒（error=13 Permission denied，KernelSU 未授权）」与「找不到 su 文件」。
- `AppViewModel`：
  - `UiState` 新增 `rootChecked / rootChecking / suAvailable / rootPromptDismissed`。
  - 首轮探测完成即 `rootChecked=true`；未授权/模块缺失时轮询不再每 2 秒调 `su`。
  - `requestRoot()` 手动重测（超时 60s，兼容 Magisk 授权弹窗等待），成功拉取状态 + 订阅 + 节点；失败保留弹窗并提示。
  - `dismissRootPrompt()` 仅本次会话生效。
  - ON_RESUME 的 `doRefresh` 检测到「已探测过未授权 → 授权成功」时补 `loadSubscriptions(true)` + `loadNodes()`。
  - 写操作入口统一 `readyOrHint()` 快速返回；读取类在未就绪时静默返回，不撞 `su` 报错。
- `RootPermissionDialog`：`OverlayDialog` 弹窗，按 `suAvailable` 切两种文案；`rootChecking` 期间忽略外部点击并禁用按钮；「请求 / 重新检测」/「暂不」。
- 挂载点：放在 `MainActivity` 的 `Scaffold` 内容 `Box` 内（`OverlayDialog` 基于 `Popup`，必须位于有布局父节点内，放在根级不会显示——真机踩坑后已修正）。
- 仪表盘未授权 `HintCard` 可点击重新检测；文案补 APatch。

## 真机步骤与结果

| 场景 | 结果 | 证据 |
|---|---|---|
| 已授权正常启动 | 不弹窗，仪表盘/核心状态正常 | `v-root-granted.png` |
| KernelSU 撤销 MioBPF 授权后冷启动 | 弹出「需要 Root 权限」；因 su 执行被拒（error=13）判定 `suAvailable=true`，展示 KernelSU/APatch/Magisk 说明文案 | `dlg-dialog.png` |
| 点「暂不」 | 弹窗关闭，仪表盘保留「未获得 Root 授权…点此重新检测」提示条，界面不死锁 | `dlg-later.png` |
| 在 KernelSU 管理器重新授予 Root 后切回 App（不杀进程） | ON_RESUME 自动探测成功，弹窗自动消失，仪表盘恢复运行状态与当前节点 | `recovered.png` |
| 授权恢复后切到订阅页 | 三张订阅卡片数据正常（自动加载生效） | `recovered-subs.png` |

测速过程中的日志确认：未授权时 `su` 尝试失败一次后不再被 2 秒轮询反复触发。

## 备注

- 验证完成后 KernelSU 中 MioBPF 的超级用户权限已恢复为开启，设备核心运行中（`reachable: true`）。
- 设备 /sdcard 上的临时截图已清理。
