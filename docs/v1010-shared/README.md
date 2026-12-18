# v1.0.10 代理范围三选项真机验证

时间：2026-12-18 10:00–10:03（GMT+8）  
设备：vivo V2217A / PD2217A，Android 16，KernelSU，arm64-v8a，内核 `5.10.246-gki-g02b2e21da816`。

## 结论

- 模块 v1.0.10、控制器 v1.0.5 安装成功；模块内置控制器 APK 随安装自动升级为 versionCode 6。
- `mihomoctl shared mode [local|shared|both]` 三种模式均可切换，`status.shared.data_paths` 正确反映当前选择。
- `both` 对应底层 `mode: hybrid`，运行中热重载成功；核心日志同时出现：
  - `[EBPF] cgroup active: mode=local, ...`
  - `[EBPF] TC active: mode=hybrid, local_data_plane=cgroup, shared_data_plane=packet_rewrite, ...`
- 共享侧 TC filter 实际挂载在 `wlan1`：
  - ingress：`sb_share_in`
  - egress：`sb_share_out`
- 切回 `local` 后，`shared` 状态为 disabled，TC filter 消失，核心仍运行，`curl http://www.google.com/generate_204` 返回 `204`。
- App 仪表盘显示与出站模式同款“代理范围”下拉，三项为：
  - 仅本机网络
  - 仅热点与共享网络
  - 本机网络与共享网络

## 验证明细

| 项目 | 结果 | 证据 |
|---|---|---|
| 模块安装 | 通过 | KernelSU 安装日志显示 `Module installed successfully`，内置控制器 App v1.0.5（code 6）安装完成 |
| 重启后激活 | 通过 | 重启后 `/data/adb/modules/mihomo-ebpf/bin/mihomoctl` SHA-256 为新构建 `4f70c0cf…58a0f` |
| `shared mode local` | 通过 | 返回 `data_paths=local`、`raw_mode=local`；status.shared.state=disabled |
| `shared mode shared` | 通过 | 返回 `data_paths=shared`、`raw_mode=shared`；runtime `mode: shared`；`shared.interface` 自动补齐候选接口 |
| `shared mode both` | 通过 | 返回 `data_paths=both`、`raw_mode=hybrid`；runtime `mode: hybrid` |
| 运行中切换 | 通过 | `hot_reloaded:true`；核心 pid 8933 不变；`/ebpf` 显示 `local_data_plane=cgroup`、`shared_data_plane=packet_rewrite` |
| cgroup + TC 共存 | 通过 | 日志显示 `cgroup active` 与 `TC active ... local_data_plane=cgroup, shared_data_plane=packet_rewrite`；`tc filter show dev wlan1` 有 `sb_share_in/out` |
| 回滚到 local | 通过 | `hot_reloaded:true`；TC filter 清空；`shared.state=disabled`；g204 返回 204 |
| App UI | 通过 | 仪表盘“代理范围”下拉显示三选项与当前项勾选，样式与“出站模式”一致 |

## 截图

- `app-dashboard.png`：仪表盘显示“代理范围：仅本机网络”
- `app-scope-menu3.png`：代理范围下拉展开，显示三选项

## 限制

- 热点/USB 客户端经代理访问互联网已由用户手动验证可用（2026-12-18）；本轮自动化验证只覆盖到内核层（cgroup + shared packet_rewrite 共存、TC filter 挂载、hybrid 热重载），未做抓包级取证。
- 设备当前 `wlan1` 为 DOWN 状态，但共享 TC ingress/egress 程序已成功挂载；其余候选热点接口不存在时核心按预期输出 warning，不影响本机模式。
- 热点客户端实际访问互联网由用户手动验证，结果为可用。
- 真机验证结束后已恢复为 `local`，核心保持运行，网络连通性正常。

## 备份

- 配置备份：`/data/local/tmp/v1010-pretest-0955/config`
- 模块版本备份：`/data/local/tmp/v1010-pretest-0955/module.prop`
