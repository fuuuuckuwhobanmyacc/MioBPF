# v1.0.11 状态栏磁贴防闪烁与设置页入口

时间：2026-12-18 10:07–10:18（GMT+8）  
设备：vivo V2217A / PD2217A，Android 16，KernelSU。

## 代码审查结论

原 `MioBpfTileService` 存在典型 QS Tile 首帧闪烁：

1. `onStartListening()` 先调用 `applyTileState(null)`，即 `STATE_UNAVAILABLE`；
2. 随后异步执行 `repository.status()`；
3. 得到 `running=true` 后再写 `STATE_ACTIVE` 并 `updateTile()`；
4. `applyTileState()` 每次都无条件 `updateTile()`；
5. `onClick()` 和异常路径也会把状态重置为 `null`，可能引入反向闪烁。

## 修复内容

- 在 SharedPreferences 中缓存上次已知状态：`tile_running = true|false`。
- `onStartListening()` / `onTileAdded()` 不再重置为 `INACTIVE/UNAVAILABLE`：
  - 有缓存时立即恢复缓存状态；
  - 无缓存时保持系统当前状态，不主动画一帧；
  - 后台再异步校验真实状态。
- `applyTileState()` 比较 `tile.state`、`tile.label`、图标资源，只有变化时才调用 `updateTile()`；确认状态才写入缓存。
- `syncTileState()` 查询失败或过渡态时保留上次状态，不再写 `UNAVAILABLE`。
- 保留并加强并发保护：
  - `refreshJob?.cancel()` 取消旧刷新；
  - `toggleJob` 防重入；
  - 旧任务取消后不会继续覆写新状态。
- App 侧在状态轮询时同步磁贴缓存，并在服务启停后 `requestListeningState()`，避免 App 内启停后缓存过期。

## 入口调整

- 代理范围三选项已从仪表盘移到“设置 → 代理 → 代理范围”。
- 交互仍与出站模式一致：Miuix `OverlayDropdownPreference`，默认配色，三选项为：
  - 仅本机网络
  - 仅热点与共享网络
  - 本机网络与共享网络

## 验证

| 项目 | 结果 | 证据 |
|---|---|---|
| Gradle release 构建 | 通过 | `dist/MioBPF-Controller-v1.0.6.apk` |
| 控制器 JVM 单测 | 通过 | `:app:testDebugUnitTest` BUILD SUCCESSFUL |
| 模块安装 | 通过 | KernelSU 安装日志显示控制器 v1.0.6（code 7）安装完成 |
| 设置页入口 | 通过 | `settings-page.png` |
| 设置页下拉三选项 | 通过 | `settings-scope-menu.png` |
| 从设置页切回 `local` | 通过 | CLI `shared mode` 返回 `data_paths=local` |
| 磁贴缓存随服务状态更新 | 通过 | App 打开时停止核心后 `tile_running=false`；启动后 `tile_running=true` |
| 进程重建后缓存保留 | 通过 | `am force-stop com.miobpf.manager` 后打开 QS，`tile_running` 仍为停止/启动前的值 |
| 最终状态 | 通过 | 核心运行，`shared mode=local` |

## 截图

- `settings-page.png`：设置页“代理”分组第一项为代理范围
- `settings-scope-menu.png`：代理范围下拉展开，显示三选项

## 备注

状态栏下拉动画期间 `screencap` 捕获到的首帧不稳定，因此本轮以 SharedPreferences 缓存写入/恢复行为、代码路径审查和设置页 UI 截图作为验证依据；核心状态与 CLI 代理范围均已在验证结束后恢复为 `local`。
