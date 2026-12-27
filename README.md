# MioBPF

[English](README.en.md) | [Русский](README.ru.md) | 中文

**Android Root 设备上的 mihomo eBPF 透明代理模块**，配套 NetProxy 风格控制器 App。

[![Release](https://img.shields.io/github/v/release/fuuuuckuwhobanmyacc/MioBPF)](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest)
[![License: GPL-3.0-only](https://img.shields.io/badge/License-GPL--3.0--only-blue)](LICENSE)

无需开启 VPN / TUN，基于 eBPF 在内核层接管本机（及热点）流量；国内直连、海外走代理，支持订阅、智能选路、分应用策略与状态栏快捷开关。

- 模块显示名：`MioBPF`　·　Magisk 模块 id：`mihomo-ebpf`（兼容既有安装）
- 当前版本：**模块 v3.1.0**（内置控制器 v3.1.0，versionCode 20261283，与模块同版本号；正式发布签名，证书与 v2.1.1 一致）· [版本历史](CHANGELOG.md)
- 许可证：**GPL-3.0-only**（见 [LICENSE](LICENSE)）
- 适用：**Android 11+ / API 30+** · arm64-v8a · 已 Root（Magisk / KernelSU / APatch）· 内核提供 eBPF/cgroup v2 能力
- 核心：`liuran001/mihomo` smart + eBPF 固定构建

## 界面速览

真机截图（OnePlus Ace 5 · 控制器 v3.0.0；节点名、订阅名与内网 IP 已脱敏）：

| ![仪表盘](docs/assets/dashboard.png) | ![节点](docs/assets/nodes.png) | ![订阅](docs/assets/subscriptions.png) |
|---|---|---|
| **仪表盘**：服务状态 / eBPF 徽标 / CPU 内存 / 出站模式 | **节点**：订阅切换、Smart 组与节点延迟 | **订阅**：卡片管理、更新与操作面板 |

四页（仪表盘 / 节点 / 订阅 / 设置）功能详述与状态栏磁贴说明见 [docs/controller.md](docs/controller.md)。

## 功能对比：MioBPF vs VPN/TUN 类代理模块

| 能力 | MioBPF（eBPF） | 传统 VPN/TUN 类模块 |
|---|---|---|
| **无 VPN** | 不需系统 VPN、无 TUN 设备、无 VPN 图标 | 占用系统 VPN，易与其他 VPN/应用冲突 |
| **eBPF 接管** | 内核层 cgroup/BPF hook 接管 TCP/UDP/DNS，国内 IP 自动旁路 | TUN 虚拟网卡全量接管，分流依赖路由规则 |
| **热点共享** | 代理范围三档（仅本机 / 仅热点 / 两者），后出现的热点网卡自动挂载 | 多数 ROM 限制热点客户端流量走 VPN，支持不稳 |
| **分应用排除** | 三层 UID 策略 + 动态 DIALER/SMS/IMS 边界，fail-closed；Google Play 已修复 | 分应用路由名单，通话/短信边界依赖系统默认 |
| **熔断救援** | breaker 滑动窗口失败率自动 trip → 回退全排除 + 冷却锁；`rescue --ttl` 一键临时全排除窗口 | 无对应机制，异常靠手动排查 |

## 快速开始

### 前置条件（三项，刷入前必读）

1. **Root 与内核**：arm64-v8a、Android 11+；Magisk / KernelSU / APatch 可用，且内核提供 eBPF / cgroup v2 能力（**只有 Root 不等于支持**，详见下方「兼容性」）。
2. **私人 DNS 关闭**：系统设置 → 网络 → 私人 DNS → **关闭**（不要选“自动”）；改完建议开关一次 Wi-Fi。
3. **无冲突模块**：NetProxy、FlClash 模块、其他 eBPF 接管或 TUN/VPN 代理不可同时运行（含占用 `127.0.0.1:9090` 等模块端口），请先停用或卸载对方。

### 三步开始使用

1. **下载刷入**：[Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) 下载 `MioBPF-v3.1.0.zip`（29,951,905 B，SHA-256 `B89512…3EF9`，完整校验见 [GitHub Release v3.1.0](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v3.1.0)），用 Magisk / KernelSU / APatch 刷入并重启；控制器 App 已内置在模块包中，刷入时自动安装/升级，无需单独下载 APK。
2. **添加订阅**：启动 **MioBPF** →「订阅」→ `+`，粘贴订阅链接（名称可留空，自动使用机场名）→「保存并更新」；所有已导入订阅默认挂载，无需启用。
3. **开始使用**：「节点」页顶部选择订阅或具体节点；仪表盘或状态栏磁贴启停代理。日常使用无需给 App 授 Root（控制操作由模块的常驻 UDS daemon 代理）；仅当 daemon 不可达回退 RootShell 时，才需要在 Root 管理器中允许 App 取得 Root。

> **升级与卸载**：同一正式发布签名可覆盖升级——直接刷入新版 ZIP，配置、订阅、规则与 App 本地数据保留（**v3.0.0 含破坏性行为变更**，升级前必读 [docs/upgrade-v3.md](docs/upgrade-v3.md)，刷入后用 `mihomoctl status` / `diagnose` 核对）；真正卸载会停止核心、清理 BPF / TC 并删除 `/data/adb/mihomo-ebpf/` 全部持久数据（含配置、订阅、规则与日志，删除前请自行备份），卸载模块不会自动卸载控制器 App。目录结构与卸载细节见 [docs/development.md](docs/development.md)，回滚见下方 FAQ。

## 兼容性（刷入前必读）

| 项目 | 说明 |
|---|---|
| **设备架构 / 最低系统** | 仅 **arm64-v8a（AArch64）**、**Android 11 / API 30** 及以上；不支持 armeabi-v7a、x86 或纯 32 位系统（旧 Android 8/9 回退已移除） |
| **Root 与 Root 管理器** | **Magisk / KernelSU / APatch** 均支持（模块与核心自身需要 Root）；控制器 App 日常操作与仪表盘显示通过常驻 UDS daemon 完成，**无需给 App 授 Root**；仅 daemon 不可达/协议不匹配回退 RootShell 时才需要允许 App 取得 Root |
| **内核 eBPF 能力** | 内核必须启用 cgroup v2、BPF 系统调用和 cgroup BPF hook（通常需要 `CONFIG_BPF`、`CONFIG_BPF_SYSCALL`、`CONFIG_CGROUP_BPF`），并能加载 mihomo eBPF 所需的 hooks、maps 与 helpers；Root 进程需能加载 BPF 并调整 cgroup/网络配置（涉及 `CAP_BPF` 或 `CAP_SYS_ADMIN`、`CAP_NET_ADMIN` 等）。**只有 Root 不等于支持**：厂商裁剪内核、未启用 cgroup v2 或缺少相应 hook/helper 的设备可能无法启动核心，本模块不修改内核 |
| **热点 / USB 共享** | 基础本机代理使用 `local.data-plane: cgroup`；共享模式还依赖可用的下游网卡及所选共享数据面所需的 netns / TC / `bpf_sk_assign` 等能力，缺失时只能使用仅本机模式 |
| **私人 DNS** | 必须设为**关闭**（不要选“自动”），否则 DNS 可能绕过 eBPF 劫持；修改后建议开关一次 Wi-Fi |
| **冲突软件** | 不可同时运行 NetProxy、FlClash 模块、其他 eBPF 接管或 TUN/VPN 代理；也不要占用 `127.0.0.1:9090` 等模块端口，请先停用或卸载对方 |
| **已验证机型** | vivo V2217A（ARM64，Android 16，内核 `5.10.246-gki-g02b2e21da816`，KernelSU）；OnePlus Ace 5 PKG110（ColorOS 17 / Android 17，内核 `6.1.157-android14-11`，KernelSU）。其他 ROM / 内核即使同架构也需自行确认 eBPF 能力，未验证设备不保证可用 |
| **核心** | 固定 liuran001/mihomo eBPF 构建，请勿混用官方主线 |
| **WebUI** | 已移除（v1.0.8+），请用控制器 App |
| **磁贴** | 部分 ROM 的 `cmd statusbar click-tile` 不触发点击，需实体点按 |
| **自动更新** | v2.0.0 起订阅自动更新由 `service.sh --rules-watch` 仅在核心运行时、按 `auto_update` / `update_interval_hours` 调度；离线规则集仍按各自的 24 小时自动更新开关调度，核心停止时不触发 |

> 本模块面向高级用户：需要自行刷入 ZIP、授予 Root、确认内核能力并排查代理规则。首次使用请完整阅读「快速开始」与本表。

## 常见问题（FAQ）

**Q：核心日志出现 `connectivitycheck.gstatic.com` 等 DIRECT 超时警告？**
A：Android 系统连接性检查域名，直连 Google 被阻断必然超时；警告级、无功能影响，非模块回归（v3 规则与 v2.1.1 逐字节一致）。可忽略；介意时可为该域名添加直连规则。

**Q：订阅更新失败 / 节点不更新？**
A：更新方式三档 `auto` / `direct` / `proxy`：`auto` 先直连，仅网络/TLS/超时错误且核心运行时经本机 mixed-port 重试一次；失败保留旧节点、不丢配置。自动更新由 `service.sh --rules-watch` 仅在核心运行时按 `auto_update` / `update_interval_hours` 调度；手动更新用订阅页 `↻` 或顶栏刷新图标。

**Q：如何回滚到旧版本？**
A：v2.0.0+ 已移除运行时核心更新/回滚，模块级回滚 = 刷回旧版 zip 并重启。注意 App versionCode 单调递增：刷回旧 zip 后可能需手动卸载当前 App 再重装对应旧版 APK（旧模块会跳过安装已有更高 versionCode 的 App）；升级前请备份 `/data/adb/mihomo-ebpf/`。

**Q：如何排查问题？**
A：`mihomoctl status` 看状态与 eBPF 概要；`mihomoctl diagnose` 生成诊断包（含 core / ebpf / cli 与 low-AID 快照段，脱敏、仅落本地）；设置页可「导出诊断包」；ColorOS/Oplus GMS 限制用 `mihomoctl oplus-gms status | clear`。详见 [docs/development.md](docs/development.md)。

## 文档

| 文档 | 内容 |
|---|---|
| [CHANGELOG.md](CHANGELOG.md) | 版本历史全量（v3.1.0 → v1.1.1，含各版升级必读与下载校验链接） |
| [docs/controller.md](docs/controller.md) | 控制器 App 使用说明（页面功能、状态栏磁贴、安装与已知限制） |
| [docs/development.md](docs/development.md) | 架构、CLI 全量命令、构建与测试、工程细节、目录与卸载 |
| [docs/release-signing.md](docs/release-signing.md) | 正式 Release 签名、keystore 备份/恢复与发布注意事项 |
| [docs/upgrade-v3.md](docs/upgrade-v3.md) | v3 升级说明（破坏性变更与恢复路径） |
| [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md) | v3.0.0 Release Notes（改动、验证摘要与下载校验） |
| [docs/real-device-test-2026-12-18.md](docs/real-device-test-2026-12-18.md) | 真机测试覆盖矩阵 |
| [docs/handover.md](docs/handover.md) | 项目交接文档 |

历史版本（v2.1.1 … v1.1.1）的 Release Notes 见 [CHANGELOG.md](CHANGELOG.md) 各条目内链接。

## 许可证

本项目以 **GNU General Public License v3.0 only**（SPDX：`GPL-3.0-only`，仅适用第 3 版，不含“或任何更新版本”）授权，完整条款见 [LICENSE](LICENSE)；随项目分发或引用的第三方组件（包括 mihomo 核心、Go 依赖及 Android 组件）仍遵循各自上游许可证。

核心：[liuran001/mihomo](https://github.com/liuran001/mihomo)（smart + eBPF）· 界面风格参考：NetProxy · 组件库：Miuix。

**MioBPF** — 让 Root 手机上的透明代理简单可控。