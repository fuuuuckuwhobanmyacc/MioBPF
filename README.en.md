# MioBPF

English | [中文](README.md)

**mihomo eBPF transparent proxy module for rooted Android devices**, with a NetProxy-style controller app.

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

## Requirements

| Requirement | Detail |
|---|---|
| Architecture | **arm64-v8a (AArch64)** only |
| Android version | **Android 11 / API 30** or newer |
| Root | **Magisk / KernelSU / APatch** (module and core need root; the controller app does not need a root grant in daily use) |
| Kernel eBPF | cgroup v2, BPF syscall and cgroup BPF hooks enabled (e.g. `CONFIG_BPF_SYSCALL`, `CONFIG_CGROUP_BPF`); vendor-trimmed kernels may not work — the module does not modify the kernel |
| Private DNS | Must be set to **Off** (not "Automatic"), otherwise DNS may bypass the eBPF hijack |
| Conflicts | Do not run NetProxy, FlClash module, other eBPF/TUN takeover tools or VPN proxies at the same time |

Verified devices: vivo V2217A (Android 16, KernelSU) and OnePlus PKG110 (ColorOS 17 / Android 17). Other ROMs/kernels must confirm their own eBPF support.

## Quick start

1. **Download** the latest `MioBPF-v3.0.0.zip` from the [Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases) page.
2. **Flash** the ZIP with Magisk / KernelSU / APatch and reboot. The controller app ships inside the module and is installed automatically.
3. **Open the MioBPF app** — no root grant needed for daily use.
4. **Turn off Private DNS**: Settings → Network → Private DNS → **Off** (not "Automatic"), then toggle Wi-Fi once.
5. **Add a subscription**: Subscriptions → `+`, paste your subscription URL → "Save & update". All imported subscriptions are mounted by default.
6. **Done** — watch live rates on the dashboard, switch nodes, or use the status-bar tile to start/stop.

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

## License

**GPL-3.0-only** (GNU General Public License v3.0, version 3 only, no "or later" option). See [LICENSE](LICENSE). Bundled third-party components (mihomo core, Go dependencies, Android components) keep their upstream licenses.

## Credits

- Core: [liuran001/mihomo](https://github.com/liuran001/mihomo) (smart + eBPF)
- UI style inspired by: NetProxy
- Component library: Miuix

---

**MioBPF** — a simple, controllable transparent proxy for rooted Android phones (Magisk / KernelSU / APatch), powered by mihomo and eBPF, no VPN needed.