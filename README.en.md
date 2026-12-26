# MioBPF

English | [中文](README.md)

**mihomo eBPF transparent proxy module for rooted Android devices**, with a NetProxy-style controller app.

[![Release](https://img.shields.io/github/v/release/fuuuuckuwhobanmyacc/MioBPF)](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest)
[![License: GPL-3.0-only](https://img.shields.io/badge/License-GPL--3.0--only-blue)](LICENSE)

No VPN, no TUN device: MioBPF uses eBPF to take over TCP/UDP and DNS traffic at the kernel level. Domestic (Chinese) traffic goes direct, overseas traffic goes through your proxy. Subscription management, smart routing, per-app policies and a status-bar quick tile are built in.

- Module display name: `MioBPF` · Magisk module id: `mihomo-ebpf`
- Current version: **module v3.0.0** (bundled controller app v3.0.0, versionCode 20261282, release-signed)
- License: **GPL-3.0-only** — see [LICENSE](LICENSE)
- Requirements: **Android 11+ / API 30+** · arm64-v8a · rooted device (**Magisk / KernelSU / APatch**) · kernel with eBPF and cgroup v2 support
- Core: [`liuran001/mihomo`](https://github.com/liuran001/mihomo) smart + eBPF build

## Highlights

- **No VPN required** — an eBPF transparent proxy intercepts traffic in the kernel; there is no VPN icon and no TUN device. Domestic IP ranges are bypassed automatically.
- **Works with Magisk, KernelSU and APatch** — flash the module ZIP like any other root module. The controller app is bundled inside the module and is installed/upgraded automatically, so no separate APK download is needed.
- **Root-free daily control** — the module runs a resident root daemon over a Unix domain socket; the controller app handles status, start/stop, latency tests, subscriptions and rules without being granted root (it falls back to `su` only when the daemon is unreachable).
- **Subscription & node management** — import any subscription URL, scheduled auto-updates (auto/direct/proxy), a per-subscription `Smart` auto-routing group, unified RTT latency tests, and filtering of fake/placeholder nodes.
- **Per-app proxy policies** — choose proxy or direct per app (including multi-user and cloned apps); calls, SMS and IMS are protected by fail-closed safety boundaries.
- **Custom routing rules** — proxy/direct/block rules by domain, domain keyword, IP/CIDR (IPv4/IPv6) or port; DNS name-server policies are kept in sync automatically.
- **Hotspot & USB tethering sharing** — optionally proxy the phone itself, tethered clients, or both.
- **Status-bar tile** — one-tap proxy start/stop from the quick-settings panel.
- **ColorOS / Oplus GMS fix** — automatically clears Oplus netd pinned-UID network restrictions for Google Play services when detected.

## Feature comparison: MioBPF vs VPN/TUN-style modules

| Capability | MioBPF (eBPF) | Traditional VPN/TUN-style modules |
|---|---|---|
| **No VPN** | No system VPN, no TUN device, no VPN icon | Occupies the system VPN; conflicts with other VPNs and some apps |
| **eBPF takeover** | Kernel-level cgroup/BPF hooks take over TCP/UDP/DNS; domestic IPs bypassed automatically | TUN virtual NIC takes over everything; splitting relies on routing rules |
| **Hotspot sharing** | Three proxy scopes (phone only / tethered clients only / both); late-appearing tether interfaces are mounted automatically | Many ROMs restrict tethered-client traffic from using the VPN; support is unreliable |
| **Per-app exclusion** | Three-tier UID policies + dynamic DIALER/SMS/IMS boundaries, fail-closed; Google Play downloads fixed | Per-app routing lists; call/SMS boundaries rely on system defaults |
| **Circuit-breaker rescue** | breaker sliding-window failure-rate auto-trip → fall back to full-exclusion overlay + cooldown lock; `rescue --ttl` one-tap temporary full-exclusion window | No equivalent mechanism; anomalies require manual investigation |

## Screenshots

Real-device screenshots (OnePlus Ace 5 · controller v3.0.0; node names, subscription names and local IPs are masked):

| ![Dashboard](docs/assets/dashboard.png) | ![Nodes](docs/assets/nodes.png) | ![Subscriptions](docs/assets/subscriptions.png) |
|---|---|---|
| **Dashboard**: service state / eBPF badge / CPU & memory / outbound mode | **Nodes**: subscription tabs, Smart group and node latency | **Subscriptions**: card management, update & action panel |

## Requirements

| Requirement | Detail |
|---|---|
| Architecture | **arm64-v8a (AArch64)** only |
| Android version | **Android 11 / API 30** or newer |
| Root | **Magisk / KernelSU / APatch** (module and core need root; the controller app does not need a root grant in daily use) |
| Kernel eBPF | cgroup v2, BPF syscall and cgroup BPF hooks enabled (e.g. `CONFIG_BPF_SYSCALL`, `CONFIG_CGROUP_BPF`); vendor-trimmed kernels may not work — the module does not modify the kernel |
| Private DNS | Must be set to **Off** (not "Automatic"), otherwise DNS may bypass the eBPF hijack |
| Conflicts | Do not run NetProxy, FlClash module, other eBPF/TUN takeover tools or VPN proxies at the same time |

Verified devices: vivo V2217A (Android 16, KernelSU, kernel `5.10.246-gki-g02b2e21da816`) and OnePlus Ace 5 PKG110 (ColorOS 17 / Android 17, KernelSU, kernel `6.1.157-android14-11`). Other ROMs/kernels must confirm their own eBPF support.

## Quick start

### Prerequisites (three items, read before flashing)

1. **Root & kernel**: arm64-v8a, Android 11+; Magisk / KernelSU / APatch working, and a kernel with eBPF / cgroup v2 support (having root alone does not guarantee support — see Requirements).
2. **Private DNS off**: Settings → Network → Private DNS → **Off** (not "Automatic"); toggle Wi-Fi once after changing.
3. **No conflicting modules**: NetProxy, FlClash module, other eBPF takeover or TUN/VPN proxies must not run at the same time (including anything occupying module ports such as `127.0.0.1:9090`).

### Three steps to go

1. **Download & flash**: get `MioBPF-v3.0.0.zip` from the [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) page, flash with Magisk / KernelSU / APatch and reboot; the controller app ships inside the module and installs/upgrades automatically.
2. **Add a subscription**: open **MioBPF** → Subscriptions → `+`, paste the subscription URL (the name may stay empty — the airport name is detected automatically) → "Save & update"; all imported subscriptions are mounted by default.
3. **Go**: pick a subscription or node on the Nodes page; start/stop from the dashboard or the status-bar tile. No root grant needed for daily use (the resident UDS daemon proxies control operations); allow app root in the root manager only when the daemon is unreachable and falls back to RootShell.

## Download

| Artifact | Detail |
|---|---|
| [MioBPF-v3.0.0.zip](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/latest) | Module package (core, CLI, rules, bundled controller APK); the only release asset; 29,917,886 bytes |

Checksum (current version):

- `MioBPF-v3.0.0.zip`: `7c483100ca12e3923c1a2517458d737b004cac98336dd88f9a83597c85e3bb61`

Older versions are on the [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) page.

## Documentation

Full documentation is maintained in Chinese — see the [中文 README](README.md) for detailed usage, upgrade notes, the compatibility matrix and the CLI reference. Key documents:

- [docs/controller.md](docs/controller.md) — controller app guide (中文)
- [docs/development.md](docs/development.md) — architecture, CLI, build & tests (中文)
- [docs/upgrade-v3.md](docs/upgrade-v3.md) — v3 upgrade notes and breaking changes (中文)
- [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md) — v3.0.0 release notes (中文)

## FAQ

**Q: Why do core logs show `connectivitycheck.gstatic.com` DIRECT timeout warnings?**
A: That is the Android system connectivity-check domain; a direct dial to Google is blocked, so the timeout is expected. It is warning-level, has no functional impact, and is not a module regression (v3 rules are byte-identical to v2.1.1). Ignore it, or add a direct rule for the domain if you prefer.

**Q: Subscription update fails / nodes do not refresh?**
A: Update modes are `auto` / `direct` / `proxy`: `auto` dials direct first and, on network/TLS/timeout errors while the core is running, retries once through the local mixed port. On failure the old nodes are kept (config is never lost). Scheduled auto-updates run via `service.sh --rules-watch` only while the core is running, per `auto_update` / `update_interval_hours`; manual updates use the subscription card `↻` or the top-bar refresh icon.

**Q: How do I roll back to an older version?**
A: Runtime core update/rollback was removed in v2.0.0+; a module-level rollback means flashing the older ZIP and rebooting. Note app versionCode only increases: after flashing an older ZIP you may need to uninstall the current app and reinstall the matching older APK (the old module skips installing an app with a higher versionCode). Back up `/data/adb/mihomo-ebpf/` before upgrading.

**Q: How do I troubleshoot?**
A: `mihomoctl status` for status and the eBPF summary; `mihomoctl diagnose` to generate a diagnostic bundle (core / ebpf / cli sections and a low-AID snapshot; sanitized, local-only); the settings page can export a diagnostic bundle; for ColorOS/Oplus GMS restrictions use `mihomoctl oplus-gms status | clear`. Details: [docs/development.md](docs/development.md).

## License

**GPL-3.0-only** (GNU General Public License v3.0, version 3 only, no "or later" option). See [LICENSE](LICENSE). Bundled third-party components (mihomo core, Go dependencies, Android components) keep their upstream licenses.

## Credits

- Core: [liuran001/mihomo](https://github.com/liuran001/mihomo) (smart + eBPF)
- UI style inspired by: NetProxy
- Component library: Miuix

---

**MioBPF** — a simple, controllable transparent proxy for rooted Android phones (Magisk / KernelSU / APatch), powered by mihomo and eBPF, no VPN needed.