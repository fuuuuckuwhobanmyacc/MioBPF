# MioBPF

English | [中文](README.md) | [Русский](README.ru.md)

**mihomo eBPF transparent proxy module for rooted Android devices**, with a NetProxy-style controller app.

[![Release](https://img.shields.io/github/v/release/fuuuuckuwhobanmyacc/MioBPF)](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest)
[![License: GPL-3.0-only](https://img.shields.io/badge/License-GPL--3.0--only-blue)](LICENSE)

No VPN, no TUN device: MioBPF uses eBPF to take over TCP/UDP and DNS traffic at the kernel level. Local traffic for your selected region (cn/ru/ir/mm/tm/by/pk) bypasses the proxy, other traffic goes through your proxy. Subscription management, smart routing, per-app policies and a status-bar quick tile are built in.

- Module display name: `MioBPF` · Magisk module id: `mihomo-ebpf` (compatible with existing installs)
- Current version: **module v3.1.0** (bundled controller v3.1.0, versionCode 20261283, same version number as the module; release-signed, same certificate as v2.1.1) · [version history](CHANGELOG.en.md)
- License: **GPL-3.0-only** — see [LICENSE](LICENSE)
- Requirements: **Android 11+ / API 30+** · arm64-v8a · rooted device (**Magisk / KernelSU / APatch**) · kernel with eBPF and cgroup v2 support
- Core: [`liuran001/mihomo`](https://github.com/liuran001/mihomo) smart + eBPF fixed build

## Screenshots

Real-device screenshots (OnePlus Ace 5 · controller v3.0.0; node names, subscription names and local IPs are masked):

| ![Dashboard](docs/assets/dashboard.png) | ![Nodes](docs/assets/nodes.png) | ![Subscriptions](docs/assets/subscriptions.png) |
|---|---|---|
| **Dashboard**: service state / eBPF badge / CPU & memory / outbound mode | **Nodes**: subscription tabs, Smart group and node latency | **Subscriptions**: card management, update & action panel |

Detailed descriptions of the four pages (Dashboard / Nodes / Subscriptions / Settings) and the status-bar tile: [docs/controller.md](docs/controller.md) (Chinese).

## Feature comparison: MioBPF vs VPN/TUN-style modules

| Capability | MioBPF (eBPF) | Traditional VPN/TUN-style modules |
|---|---|---|
| **No VPN** | No system VPN, no TUN device, no VPN icon | Occupies the system VPN; conflicts with other VPNs and some apps |
| **eBPF takeover** | Kernel-level cgroup/BPF hooks take over TCP/UDP/DNS; domestic IPs bypassed automatically | TUN virtual NIC takes over everything; splitting relies on routing rules |
| **Hotspot sharing** | Three proxy scopes (phone only / tethered clients only / both); late-appearing tether interfaces are mounted automatically | Many ROMs restrict tethered-client traffic from using the VPN; support is unreliable |
| **Per-app exclusion** | Three-tier UID policies + dynamic DIALER/SMS/IMS boundaries, fail-closed; Google Play downloads fixed | Per-app routing lists; call/SMS boundaries rely on system defaults |
| **Circuit-breaker rescue** | breaker sliding-window failure-rate auto-trip → fall back to full-exclusion overlay + cooldown lock; `rescue --ttl` one-tap temporary full-exclusion window | No equivalent mechanism; anomalies require manual investigation |

## Quick start

### Prerequisites (three items, read before flashing)

1. **Root & kernel**: arm64-v8a, Android 11+; Magisk / KernelSU / APatch working, and a kernel with eBPF / cgroup v2 support (having root alone does not guarantee support — see Compatibility below).
2. **Private DNS off**: Settings → Network → Private DNS → **Off** (not "Automatic"); toggle Wi-Fi once after changing.
3. **No conflicting modules**: NetProxy, FlClash module, other eBPF takeover or TUN/VPN proxies must not run at the same time (including anything occupying module ports such as `127.0.0.1:9090`); disable or remove the other side first.

### Three steps to go

1. **Download & flash**: get `MioBPF-v3.1.0.zip` (29,951,905 bytes, SHA-256 `B89512…3EF9`, full checksums in the [GitHub Release v3.1.0](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v3.1.0), trilingual notes) from the [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) page, flash with Magisk / KernelSU / APatch and reboot; the controller app ships inside the module and installs/upgrades automatically — no separate APK download.
2. **Add a subscription**: open **MioBPF** → Subscriptions → `+`, paste the subscription URL (the name may stay empty — the airport name is detected automatically) → "Save & update"; all imported subscriptions are mounted by default.
3. **Go**: pick a subscription or node on the Nodes page; start/stop from the dashboard or the status-bar tile. No root grant needed for daily use (the resident UDS daemon proxies control operations); allow app root in the root manager only when the daemon is unreachable and falls back to RootShell.

> **Upgrade & uninstall**: with the same release signature you can upgrade by overlay — just flash the new ZIP; configuration, subscriptions, rules and the app's local data are preserved (**v3.0.0 contains breaking behavioral changes** — read [docs/upgrade-v3.md](docs/upgrade-v3.md) (Chinese) first, then verify with `mihomoctl status` / `diagnose`). A real uninstall stops the core, clears BPF / TC state and deletes all persistent data under `/data/adb/mihomo-ebpf/` (config, subscriptions, rules and logs — back up anything you want to keep); uninstalling the module does not uninstall the controller app. Directory layout and uninstall details: [docs/development.md](docs/development.md) (Chinese); rollback: FAQ below.

## Compatibility (read before flashing)

| Item | Detail |
|---|---|
| **Architecture / minimum Android** | **arm64-v8a (AArch64)** only, **Android 11 / API 30** or newer; no armeabi-v7a, x86 or pure 32-bit systems (old Android 8/9 fallback removed) |
| **Root & root manager** | **Magisk / KernelSU / APatch** all supported (module and core need root); the controller app's daily operations and dashboard run through the resident UDS daemon, so **no root grant for the app** is needed — only when the daemon is unreachable or the protocol mismatches and it falls back to RootShell |
| **Kernel eBPF** | The kernel must enable cgroup v2, the BPF syscall and cgroup BPF hooks (typically `CONFIG_BPF`, `CONFIG_BPF_SYSCALL`, `CONFIG_CGROUP_BPF`) and be able to load the hooks, maps and helpers mihomo eBPF needs; the root process must load BPF and adjust cgroup/network configuration (`CAP_BPF` or `CAP_SYS_ADMIN`, `CAP_NET_ADMIN`, etc.). **Root alone does not guarantee support**: vendor-trimmed kernels, missing cgroup v2 or missing hooks/helpers may fail to start the core — the module does not modify the kernel |
| **Hotspot / USB tethering** | Basic on-device proxying uses `local.data-plane: cgroup`; shared mode additionally needs available downstream interfaces and the netns / TC / `bpf_sk_assign` capabilities the chosen shared data plane requires — without them, only the phone-only scope works |
| **Private DNS** | Must be set to **Off** (not "Automatic"), otherwise DNS may bypass the eBPF hijack; toggle Wi-Fi once after changing |
| **Conflicting software** | Do not run NetProxy, the FlClash module, other eBPF takeover or TUN/VPN proxies at the same time, and do not occupy module ports such as `127.0.0.1:9090`; disable or remove the other side first |
| **Verified devices** | vivo V2217A (ARM64, Android 16, kernel `5.10.246-gki-g02b2e21da816`, KernelSU); OnePlus Ace 5 PKG110 (ColorOS 17 / Android 17, kernel `6.1.157-android14-11`, KernelSU). Other ROMs/kernels must confirm their own eBPF support even on the same architecture; unverified devices are not guaranteed to work |
| **Core** | Fixed liuran001/mihomo eBPF build — do not mix with the official mainline |
| **WebUI** | Removed (v1.0.8+); use the controller app |
| **Tile** | On some ROMs `cmd statusbar click-tile` does not trigger a click — tap the tile physically |
| **Auto-update** | Since v2.0.0, subscription auto-updates are scheduled by `service.sh --rules-watch` only while the core is running, per `auto_update` / `update_interval_hours`; offline rule sets keep their own 24-hour auto-update switches and are not triggered while the core is stopped |

> This module targets advanced users: you flash the ZIP yourself, grant root, confirm kernel capabilities and troubleshoot proxy rules. For a first use, read Quick start and this table completely.

## FAQ

**Q: Why do core logs show `connectivitycheck.gstatic.com` DIRECT timeout warnings?**
A: That is the Android system connectivity-check domain; a direct dial to Google is blocked, so the timeout is expected. It is warning-level, has no functional impact, and is not a module regression (v3 rules are byte-identical to v2.1.1). Ignore it, or add a direct rule for the domain if you prefer.

**Q: Subscription update fails / nodes do not refresh?**
A: Update modes are `auto` / `direct` / `proxy`: `auto` dials direct first and, on network/TLS/timeout errors while the core is running, retries once through the local mixed port. On failure the old nodes are kept (config is never lost). Scheduled auto-updates run via `service.sh --rules-watch` only while the core is running, per `auto_update` / `update_interval_hours`; manual updates use the subscription card `↻` or the top-bar refresh icon.

**Q: How do I roll back to an older version?**
A: Runtime core update/rollback was removed in v2.0.0+; a module-level rollback means flashing the older ZIP and rebooting. Note app versionCode only increases: after flashing an older ZIP you may need to uninstall the current app and reinstall the matching older APK (the old module skips installing an app with a higher versionCode). Back up `/data/adb/mihomo-ebpf/` before upgrading.

**Q: How do I troubleshoot?**
A: `mihomoctl status` for status and the eBPF summary; `mihomoctl diagnose` to generate a diagnostic bundle (core / ebpf / cli sections and a low-AID snapshot; sanitized, local-only); the settings page can export a diagnostic bundle; for ColorOS/Oplus GMS restrictions use `mihomoctl oplus-gms status | clear`. Details: [docs/development.md](docs/development.md) (Chinese).

## Documentation

| Document | Content |
|---|---|
| [CHANGELOG.en.md](CHANGELOG.en.md) | Full version history (v3.1.0 → v1.1.1, upgrade notes and checksum links per version) |
| [docs/controller.md](docs/controller.md) | Controller app guide: pages, status-bar tile, install & known limits (Chinese) |
| [docs/development.md](docs/development.md) | Architecture, full CLI reference, build & tests, engineering details, directories & uninstall (Chinese) |
| [docs/release-signing.md](docs/release-signing.md) | Official release signing, keystore backup/restore & release notes (Chinese) |
| [docs/upgrade-v3.md](docs/upgrade-v3.md) | v3 upgrade notes: breaking changes & recovery paths (Chinese) |
| [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md) | v3.0.0 release notes: changes, verification & download checksums (Chinese) |
| [docs/real-device-test-2026-12-18.md](docs/real-device-test-2026-12-18.md) | Real-device test coverage matrix (Chinese) |
| [docs/handover.md](docs/handover.md) | Project handover document (Chinese) |

Release notes for older versions (v2.1.1 … v1.1.1) are linked inside each entry of [CHANGELOG.en.md](CHANGELOG.en.md).

## License

**GPL-3.0-only** (GNU General Public License v3.0, version 3 only, no "or later" option) — see [LICENSE](LICENSE). Bundled third-party components (mihomo core, Go dependencies, Android components) keep their upstream licenses.

Core: [liuran001/mihomo](https://github.com/liuran001/mihomo) (smart + eBPF) · UI style inspired by: NetProxy · Component library: Miuix.

---

**MioBPF** — a simple, controllable transparent proxy for rooted Android phones (Magisk / KernelSU / APatch), powered by mihomo and eBPF, no VPN needed.