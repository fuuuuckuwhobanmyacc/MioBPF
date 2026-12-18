# MioBPF

**Android Root 设备上的 mihomo eBPF 透明代理模块**，配套 NetProxy 风格控制器 App。

无需开启 VPN / TUN，基于 eBPF 在内核层接管本机（及热点）流量；国内直连、海外走代理，支持订阅、智能选路、分应用策略与状态栏快捷开关。

- 模块显示名：`MioBPF`　·　Magisk 模块 id：`mihomo-ebpf`（兼容既有安装）
- 当前版本：**模块 v1.0.11**（内置控制器 v1.0.6）
- 适用：arm64-v8a · Magisk / KernelSU / APatch · Android（已 Root）
- 核心：`liuran001/mihomo` smart + eBPF 固定构建

---

## 功能特性

| 能力 | 说明 |
|---|---|
| **eBPF 透明代理** | 内核层接管 TCP/UDP 与 DNS，不依赖 VPN 图标与 TUN 设备；国内 IP 自动旁路 |
| **智能分流** | 内置 `cn_ip` / `cn_domain` 离线规则集；可选 Smart 自动选路或手动指定节点 |
| **代理范围三档** | 仅本机网络 / 仅热点与共享网络 / 本机网络与共享网络（热点、USB 共享可代理） |
| **订阅管理** | 一键添加订阅；名称留空自动识别机场名；显示用量、到期时间；全局单选启用 |
| **节点切换** | 双列节点卡片、单节点/整组延迟测速、点击即切换；Smart 自动选路可一键切回 |
| **分应用代理** | 按应用（含多用户/分身）选择走代理或直连 |
| **出站模式** | 规则 / 全局 / 直连，下拉切换并即时生效 |
| **控制器 App** | NetProxy 同款 Miuix 界面：仪表盘、节点、订阅、设置四页 |
| **状态栏磁贴** | 下拉一键启停代理；状态缓存防闪烁，长按打开 App |
| **通话 / 应用兼容** | 默认豁免电话与 IMS；Google Play 下载已修复可完整安装 APK |
| **开机自启** | 可开关；关闭后重启不会自动拉起核心 |
| **安全与脱敏** | 订阅/诊断输出自动脱敏；配置校验失败自动回滚 |

---

## 界面速览

| 页面 | 你能做什么 |
|---|---|
| **仪表盘** | 启停核心、实时速率与流量、CPU/内存、内网 IP、出站模式、当前节点 |
| **节点** | 浏览当前订阅节点、点选切换、单节点测速、切到 Smart 自动选路 |
| **订阅** | 添加/更新/删除订阅，查看已用/总量/到期，切换当前使用中的订阅 |
| **设置** | **代理范围**、分应用代理、规则集、开机自启、运行环境、核心管理、日志、主题、诊断 |

状态栏磁贴：点击启停代理，图标随状态变为开启/关闭；长按打开 App。

更多截图与细节见 [docs/controller.md](docs/controller.md)。

---

## 快速开始

1. **下载**  
   [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) 页面下载最新 `MioBPF-v1.0.11.zip`。

2. **刷入模块**  
   用 Magisk / KernelSU / APatch 刷入 zip 并重启。  
   模块会自动安装/升级控制器 App（也可手动安装 `MioBPF-Controller-v1.0.6.apk`）。

3. **打开 App**  
   启动 **MioBPF**，在 Root 管理器中允许一次 Root 权限。

4. **关闭私人 DNS**  
   系统设置 → 网络 → 私人 DNS → **关闭**（不要选“自动”）。改完建议开关一次 Wi-Fi。

5. **添加订阅**  
   进入「订阅」→ `+`，粘贴订阅链接；名称可留空（自动使用机场名）→ 启用。

6. **开始使用**  
   仪表盘可查看状态与速率；点磁贴或开关即可启停代理。

> **冲突提示**：NetProxy 等同样占用 `127.0.0.1:9090` 或使用 eBPF 接管的模块不能同时运行，请先停用对方。

---

## 功能说明

### 代理范围（本机 / 热点）

设置 → 代理 → 代理范围，三选一：

| 选项 | 效果 |
|---|---|
| 仅本机网络 | 只代理手机自身流量 |
| 仅热点与共享网络 | 只代理热点 / USB 共享的下游设备 |
| 本机网络与共享网络 | 手机与热点客户端都走代理 |

切换会重建 eBPF 接管，正在进行的连接可能短暂中断。热点/USB 客户端经代理访问已验证可用。

### 订阅与流量

- 名称留空时按 `Profile-Title` / 文件名 / 域名自动取名，支持中文。
- 卡片显示**已用 / 总量 / 到期**（需订阅源返回 `Subscription-Userinfo`）。
- 同时只启用一个订阅；点其他订阅的「启用」即切换。
- 更新失败会保留旧节点，不会弄丢配置。

### 节点与测速

- 点节点卡片切换；延迟区可**单独测速**，也可整组测速。
- 选 **SMART** 由核心自动选路；失效节点会自动回退。

### 出站模式

- **规则**（默认）：国内直连，其余走代理  
- **全局**：全部走代理  
- **直连**：全部直连（临时关代理分流）

### 分应用

设置 → 分应用代理：可对微信等 App 单独指定走代理或直连；电话 / IMS 默认豁免，保障 VoLTE 通话与短信。

### 状态栏磁贴

- 下拉面板添加 **MioBPF** 磁贴后，一键启停。
- 已做防闪烁：进程被杀后再次下拉会先显示上次状态，后台校验后再校正。

---

## 命令行（可选）

控制器已覆盖日常操作。如需在 root shell 使用 CLI：

```sh
mihomoctl status
mihomoctl start | stop
mihomoctl mode [rule|global|direct]
mihomoctl shared mode [local|shared|both]
mihomoctl sub add --url "https://example.com/sub"
mihomoctl nodes preselect PROXY "节点名"
```

完整命令见 [docs/development.md](docs/development.md)。

---

## 下载

| 产物 | 说明 |
|---|---|
| [MioBPF-v1.0.11.zip](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest) | 模块包（含核心、CLI、规则、控制器 APK） |
| [MioBPF-Controller-v1.0.6.apk](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest) | 控制器 App（模块已内置，可选手动安装） |

校验（当前 Release）：

- `MioBPF-v1.0.11.zip`  
  `b1261b4a3b461c381e31c7f68614e39f93903e75aec107ba9551b372a4bf1b08`
- `MioBPF-Controller-v1.0.6.apk`  
  `1b3d5f8ea49f4ceed72eee38c24ed34b347912bec2ed53db36ba700b6cf334c2`

历史版本见 [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases)。

---

## 兼容性与限制

| 项目 | 说明 |
|---|---|
| 架构 | 仅 **arm64-v8a** |
| Root | 必需（Magisk / KernelSU / APatch） |
| 私人 DNS | 须设为「关闭」，否则 DNS 可能绕过接管 |
| 同类模块 | 不可与 NetProxy、FlClash 模块等 eBPF/TUN 方案同时开启 |
| 核心 | 固定 liuran001/mihomo eBPF 构建，请勿混用官方主线 |
| WebUI | 已移除（v1.0.8+），请用控制器 App |
| 磁贴 | 部分 ROM 的 `cmd statusbar click-tile` 不触发点击，需实体点按 |

---

## 构建（开发者）

```bash
bash build-controller.sh            # 产出控制器 APK
VERSION_CODE=20261223 bash build.sh  # 产出模块 zip（内置控制器）
```

依赖 Go 1.22+ 与 Android 构建环境。架构、CLI、测试与安全说明见 **[docs/development.md](docs/development.md)**。

---

## 文档

| 文档 | 内容 |
|---|---|
| [docs/controller.md](docs/controller.md) | 控制器 App 使用说明 |
| [docs/development.md](docs/development.md) | 架构、CLI、构建与测试、工程细节 |
| [docs/handover.md](docs/handover.md) | 项目交接文档 |
| [docs/real-device-test-2026-12-18.md](docs/real-device-test-2026-12-18.md) | 真机测试覆盖矩阵 |

---

## 致谢

- 核心：[liuran001/mihomo](https://github.com/liuran001/mihomo)（smart + eBPF）
- 界面风格参考：NetProxy
- 组件库：Miuix

---

**MioBPF** — 让 Root 手机上的透明代理简单可控。
