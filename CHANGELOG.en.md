# Changelog

English | [中文](CHANGELOG.md)

> Full version history moved from README.md (2026-12-27, task packet #038 README slimming). Current version **v3.2.0**; for each version's full changes, verification and download checksums see the docs/release-notes-*.md or GitHub Release linked inside each entry; release packages at [GitHub Releases](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases).

## v3.2.0 Release Notes

> **Read before upgrading**: same official release signature as v3.1.1; flash directly over it — configuration, subscriptions, rules and app data are preserved, and the bundled controller auto-upgrades to 3.2.0 (versionCode 20261285). To roll back, fully uninstall the module and controller app first, then install the old version; do not flash an old module over this one (old versions reject custom-group rules and refuse to start the proxy).

- **Business policy groups**: six built-in groups (AI / YouTube / GitHub / Google / Streaming / Telegram), each with its own node selection (following PROXY by default) and bundled MetaCubeX rule-sets, so specific services no longer drift with auto-selection.
- **Custom policy groups**: create your own groups with freely picked members (groups or concrete nodes) in a full-screen manage/edit/member-picker UI; groups referenced by rules cannot be deleted.
- **One-stop routing rules**: add domain rules (auto-generated DOMAIN-SUFFIX) right in the group editor; group and rules save atomically, renames sync rule targets, and unrelated rules are preserved.

## v3.1.0 Release Notes

> **Read before upgrading**: v3.1.0 shares the same official release signature as v3.0.0 and v2.1.1. You can flash the v3.1.0 ZIP directly over v3.0.0; configuration, subscriptions, rules and the app's local data are preserved, and the bundled controller auto-upgrades to 3.1.0 (versionCode 20261283). No breaking changes; data-plane and settings behavior unchanged.

- **New Russian locale (values-ru)**: full 332-string Russian translation; tri-locale (zh/en/ru) key-set and placeholder consistency unit test (LocaleStringsConsistencyTest); the app follows the system language, no in-app language switcher.
- **New English locale (values-en)**: hardcoded Chinese strings externalized and fully translated (task #045).
- **Multi-region direct-connect bypass rule-sets**: region picked at install via volume-key; pages show only the active region's rule-sets; the ru rule-set auto-updates every 3 h, the others every 24 h (task #047).
- **Root-permission copy**: aligned with the daemon-first design (task #046).
- **Build guard**: build.sh verifies arm64 ELF magic/e_machine so a GOOS/GOARCH misbuild can never reach the zip.
- **Unchanged**: the core remains liuran001/mihomo v1.19.35-baka.1 (ELF SHA-256 `a05434f3…2882868`); DNS hijack+redir-host+sniffer, the rule engine, subscription auto-update scheduling, Smart routing, and the protection/circuit-breaker mechanisms are unchanged.

Full changes, verification and download checksums: [GitHub Release v3.1.0](https://github.com/fuuuuckuwhobanmyacc/MioBPF/releases/tag/v3.1.0) (Chinese/English/Russian notes); device acceptance: vivo V2217A / Android 16 / KernelSU flash + reboot, module/App/daemon/core end-to-end OK, 0 crashes.

## v3.0.0 Release Notes (historical)

> **Read before upgrading**: v3.0.0 and v2.1.1 share the same official release signature. You can flash the v3.0.0 ZIP directly over v2.1.1; configuration, subscriptions, rules and the app's local data are preserved, and the bundled controller auto-upgrades to 3.0.0 (versionCode 20261282). **This version contains breaking behavioral changes** (see below and docs/upgrade-v3.md): the fixed-protection overlay is split, a critical AID set replaces the 0:9999 blanket exclusion, and uid 0 is no longer force-excluded. After flashing, verify per-app policies and call boundaries with `mihomoctl status` / `diagnose`; the first init/merge auto-migrates app-policy (schema 2, drops old redundant exclusion rows and leaves a record).

- **Protection rework (breaking)**: the fixed-protection overlay is split — the controller (com.miobpf.manager) keeps force-exclusion; phone/SMS packages move to the dynamic discovery layer (DIALER/SMS roles + ImsService/CarrierService queries) plus a static four-package fallback (never fail-open); root tools (Magisk/KernelSU/APatch) are no longer force-excluded and their traffic goes through the proxy under normal UID policy (fixes KSU manager update downloads timing out on direct connections).
- **Critical AID set replaces the 0:9999 blanket exclusion (breaking)**: uid 0 is no longer force-excluded (root traffic goes through the proxy per policy); a fixed critical set {1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051} plus DRM/OTA package-name dynamic matching (AID<10000, vendor AIDs not pinned); the remaining 1:9999 follow normal UID policy.
- **cgroup / socket-cookie self-bypass**: the core's own connections stay unblocked via a dedicated cgroup + socket-cookie self-bypass (replacing the old "exclude uid 0"); there is no loopback on real devices, and core upstream connections do not enter inbound counters.
- **app-policy schema 2 migration**: init/merge (including all daemon rebuild/rescue/breaker paths) auto-migrate; old exclusion rows superseded by the automatic safety layer are dropped, with evidence written to cache/app-policy-migration.json + service.log — never silent; schema>N is explicitly rejected; write failures roll back the transaction.
- **Stricter fail-closed**: when the package manager is unavailable and a package-name boundary list is configured, core startup aborts (never fail-open).
- **Protection circuit breaker + TTL rescue**: the breaker's sliding-window failure rate auto-trips → falls back to the full-exclusion overlay + cooldown lock + state persistence; `rescue on [--ttl 1m..60m]` opens a one-tap temporary full-exclusion window (auto-revoked on TTL expiry, daemon watch actively rebuilds); breaker and rescue do not clear each other; `breaker inject` is a root-only diagnostic CLI (not in the daemon whitelist).
- **Low-AID diagnostic snapshot**: `diagnose` generates data/logs/low_aid_snapshot.json (a platform AID presence report, not a policy exclusion set; platform packages only, sanitized, local-only, no uploads).
- **Subscription fetch self-bypass (fix, behavior preserved)**: mihomoctl direct-fetch sockets (including no-resolver direct dials) are registered in the core self-bypass map, so the core no longer mistakenly blocks subscription/rule/diagnostic direct connections; fetch behavior and direct semantics unchanged.
- **Unchanged**: the core remains liuran001/mihomo v1.19.35-baka.1 (ELF SHA-256 `a05434f3…2882868`); DNS hijack+redir-host+sniffer, the rule engine, subscription auto-update scheduling, Smart routing, the UI and settings screens are unchanged.

Full changes, verification and download checksums: [docs/release-notes-v3.0.0.md](docs/release-notes-v3.0.0.md); breaking changes and recovery paths: [docs/upgrade-v3.md](docs/upgrade-v3.md).

## v2.1.1 Release Notes (historical)

> **Read before upgrading**: v2.1.1 shares the same official release signature as v2.1.0, v2.0.0 and v1.1.1+. You can flash the v2.1.1 ZIP directly over v2.1.0; configuration, subscriptions, rules and the app's local data are preserved, and the bundled controller auto-upgrades to 2.1.1 (versionCode 20261281). No breaking changes; settings and data-plane behavior unchanged.

- **Error-code boundary fix**: `ErrorInfo` now unwraps with `errors.As` — errors wrapped by `FetchError` or `%w` chains no longer degrade to `internal_error` at the CLI and daemon RPC boundary; M3-whitelist local subscription rejections correctly return `path_not_allowed` (message includes the allowed-directory hint). New CLI boundary unit tests added.
- **Security hardening (full-project review fixes)**: PID-reuse mis-kill fix (verify core process identity before signaling; on mismatch treat it as already exited, never TERM/KILL); redirect cap of 10 hops, https→http downgrade rejected, all headers except `User-Agent` stripped across hosts; local subscription sources and local rule-set sources whitelisted to user storage directories (out-of-range rejected with `path_not_allowed`).
- **Module and daemon reliability**: daemon supervisor fast-fail circuit breaker (5 consecutive exits <10s stop restarts, auto-recovers next session); module install removes `pm install -g`, init failures are surfaced via the `initPending` marker; controller `RootShell` output capped at 8MiB, su path trusted only after `uid=0` verification.
- **Unchanged**: the core remains `liuran001/mihomo v1.19.35-baka.1` (ELF SHA-256 `a05434f3…2882868`); the UI, settings screens, CLI command surface, subscription auto-update and the eBPF data plane are unchanged.

Full changes, verification and download checksums: [docs/release-notes-v2.1.1.md](docs/release-notes-v2.1.1.md).

## v2.1.0 Release Notes (historical)

> **Read before upgrading**: v2.1.0 shares the same official release signature as v1.1.1 and later versions. You can flash the v2.1.0 ZIP directly over v2.0.0 or v1.2.1; configuration, subscriptions, rules and the app's local data are preserved, and the bundled controller auto-upgrades to 2.1.0. v1.0.x debug-signed apps still need to uninstall the old app before flashing.
>
> **Breaking changes and rollback**: v2.1.0 permanently removes runtime core update and rollback (no app entry; the CLI/daemon also reject `core update` / `core rollback`); the core ships fixed with the module package — to change the core, publish a new module zip. To revert to an older version, flash the old zip, then manually uninstall the current app and reinstall the matching older APK (the new versionCode is higher, and the old module skips installing an app that already exists).

- **Settings page consolidation**: the standalone "Core info" secondary page and `Route.Core` are removed; the "Core" group inlines a read-only "Core version" row showing `v1.19.35-baka.1 · Running` / `· Stopped` on the right (no arrow, not tappable). On anomalies only the subtitle shows hints: running but API unreachable is yellow, `matches_pin=false` is red (covered by `CoreRowWarningsTest`). The runtime environment moved into "General" and was renamed "Runtime environment"; the proxy group keeps only 4 high-frequency items; subtitles are slimmed overall, the About page drops the duplicate core-version row, controller/module versions uniformly carry `v`, and the MioBPF subtitle becomes "mihomo eBPF transparent proxy manager".
- **Read-only data retained**: `core status` still returns `pinned_commit` and `matches_pin`; `diagnose` still keeps the `core` and `GET /ebpf` sections.
- **Write paths fully consolidated**: the app's "Update core from URL" / "Roll back to backup core" buttons and dialogs and `updateCore` / `rollbackCore` are removed; the CLI keeps only `core status`; the daemon whitelist allows only the exact `core status`, and `core update` / `core rollback` return usage / `not_allowed`.
- **Dead-code cleanup**: `corex.Update/Rollback`, `PinnedSourceURL`, download/unpack/ELF replacement, `mihomo.bak` backup switching, `txn.CaptureDisk/DiskSnapshot`, `VerifyELFArm64`, `ParseCoreMeta` and the `data/core-meta.json` entry in `diagnose` are removed.
- **Old-file handling**: existing `bin/mihomo.bak` and `data/core-meta.json` on devices are no longer read or written by v2.1.0 code, and are **not actively deleted by code**. `data/core-meta.json` lives in the persistent data directory and survives overlay upgrades; `bin/mihomo.bak` lives in the module directory and may be removed when the module installer replaces the module directory (KernelSU verified to remove it) — back it up yourself before upgrading if you want to keep it. The core, subscription auto-update, `cn_ip` async hot-reload, Smart dual-stack linkage and the eBPF data plane are unchanged.

Full changes, verification and download checksums: [docs/release-notes-v2.1.0.md](docs/release-notes-v2.1.0.md).

## v2.0.0 Release Notes (historical)

> **Read before upgrading**: v2.0.0 shares the same official release signature as v1.1.1 and later versions; you can flash the v2.0.0 ZIP directly over v1.2.1 (configuration, subscriptions, rules and the app's local data preserved; the bundled controller auto-upgrades to 2.0.0). v1.0.x (including v1.0.27) debug-signed apps still cannot be overwritten directly: uninstall the old MioBPF app first, then flash the v2.0.0 module and reboot.
>
> **Breaking changes and rollback**: v2.0.0 no longer supports runtime rollback to the old v1.2.1 core (the old core is not shipped with the package; after upgrading, `backup_present=false`). To revert to v1.2.1, flash `MioBPF-v1.2.1.zip`, then **manually uninstall the v2 app and reinstall the v1.2.1 APK**; the v2 app's versionCode (20261270) is higher than v1.2.1's (20261251), and the old module skips installing an app that already exists.

- **Core upgrade**: the fixed core is upgraded to `liuran001/mihomo v1.19.35-baka.1` (commit `4174f463…`, ELF SHA-256 `a05434f3…2882868`).
- **Subscription auto-update scheduling**: driven by `service.sh --rules-watch` while the core is running, per the subscription's `auto_update` / `update_interval_hours`, invoking `sub update --if-due`; failures back off 1h→2h→4h→6h, and a manual success clears the backoff and recomputes the next due point.
- **`cn_ip` async hot-reload**: content changes now go through provider hot-update (`provider_updated:true`, `bpf_sync:"async"`, no core restart); rule sets like `cn_domain` hot-update the same way; unchanged content neither writes to disk nor reloads.
- **Smart group**: explicitly writes `sticky:false` at generation; the `prefer-ipv6` linkage toggles the global dual-stack (overseas AAAA) switch — on=`true`, off=`false`, auto-rebuilt after hot-reload.
- **Diagnostic bundle**: the `mihomoctl diagnose` bundle adds an `ebpf` section (best-effort `GET /ebpf` with `resources`/programs/maps details and degradation status); the Dashboard and `status` keep using the lightweight `GET /ebpf/summary`.
- **Kept slim**: this version is based on v1.2.1; no rule pack / custom policy-group editor, no Tailscale / TUN; keeps UID `0` in `exclude-uid` and real DNS queries via `GET /dns/query`.

Full changes, verification and download checksums: [docs/release-notes-v2.0.0.md](docs/release-notes-v2.0.0.md).

## v1.2.1 Release Notes (historical)

> **Read before upgrading**: v1.2.1 shares the same official release signature as v1.1.1 and later versions; overlay flashing works without uninstalling the app; configuration, subscriptions, rules and the app's local data are preserved. v1.0.x (including v1.0.27) debug-signed apps still cannot be overwritten directly: **uninstall the old MioBPF app first** (uninstalling clears app local data; module config, subscriptions and rules under `/data/adb/mihomo-ebpf` are unaffected, but a backup is still recommended), then flash the v1.2.1 module and reboot; the built-in installer automatically installs the release-signed v1.2.1 controller.

- **Routing-rule UI polish** (UI/UX fixes for the v1.2.0 feature; CLI and config logic unchanged):
  - **Match type no longer truncated**: the "match type" in the add/edit dialog now wraps automatically (FlowRow), with all 5 options fully visible across two rows.
  - **Delete confirmation more prominent**: the title changed to "Delete rule", the copy includes the type and match value (`Delete "Proxy · domain and subdomains" example.com?`), and the confirm button uses the red warning color.
  - **Delete entry folded into the edit dialog**: list cards keep only the enable toggle; tapping a card opens editing, where the button row shows `Delete | Cancel | Save` (delete as a compact red button), avoiding one-handed mis-taps.
  - **Multi-line input**: the add-mode input grows to 3 lines (up to 6), making batch paste obvious at a glance; dialog content scrolls and the keyboard no longer covers it.
  - **Selection state and semantic colors**: dialog option selected-state contrast enhanced; list-card "Proxy / Direct / Block" badge backgrounds deepened for quick scanning.
  - **Hint hierarchy**: example copy and the `cn_ip` bypass reminder are shown in layers (4.dp spacing + amber `• ` prefix); the disabled save-button text contrast is improved.
- **Everything else unchanged**: carries over all v1.2.0 features, CLI logic and the release signature (certificate SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`). `mihomoctl` only becomes `1.2.1` (`cli.version`) via build-time version injection; the code is unchanged.

## v1.2.0 Release Notes (historical)

> **Read before upgrading**: v1.2.0 shares the same official release signature as v1.1.1 / v1.1.2 / v1.1.3; overlay flashing works without uninstalling the app; configuration, subscriptions and rules are preserved. v1.0.x (including v1.0.27) debug-signed apps still cannot be overwritten directly: **uninstall the old MioBPF app first** (uninstalling clears app local data; module config, subscriptions and rules under `/data/adb/mihomo-ebpf` are unaffected, but a backup is still recommended), then flash the v1.2.0 module and reboot; the built-in installer automatically installs the release-signed v1.2.0 controller.

- **Custom routing rules**: Settings → Proxy → **Routing rules**; add proxy / direct / block rules with match types: domain and subdomains, exact domain, domain keyword, IP / CIDR (v4/v6 auto-detected with `/32`, `/128` appended), target port (supports ranges like `8000-8080`); supports multi-line batch add, URL paste auto-normalization, enable toggles, editing and deletion (with confirmation).
- **Separate storage**: rules are saved in `config/custom-rules.json` (schema 1, atomic writes), fully isolated from hand-written `config/custom.yaml`; preserved across upgrades / `init`; missing equals an empty list.
- **Injection order**: custom rules (list order, first match wins) → Google Play exceptions → `cn_domain` → private networks → `cn_ip` → `MATCH,PROXY`; IP rules automatically carry `no-resolve`.
- **DNS auto-linkage**: `DOMAIN-SUFFIX` / `DOMAIN` proxy and direct rules auto-write into `dns.nameserver-policy` (proxy via overseas `#PROXY` DoH, direct via domestic DoH); domain keywords / IP / port / block do not write DNS. With "global dual-stack (overseas AAAA)" off, custom proxy domains' overseas DoH automatically appends `&disable-qtype-28=true`, removed again when re-enabled; `3gppnetwork.org` is managed by the system and cannot be overridden.
- **Validation and transactions**: strict JSON (schema=1, unknown fields rejected, ≤500 entries, field length caps), `mihomo -t` pre-check, full rollback on failure; hot-reload while the core runs (no restart, no disconnect), and when the core is stopped only writes to disk without starting the core.
- **Root-free**: the daemon whitelist precisely allows `rules custom list` and `rules custom apply --stdin` (same shape as `apps apply`); the app operates entirely through the UDS daemon, no su needed.
- **Diagnostic bundle**: includes `config/custom-rules.json` (JSON-validated, marked `corrupt` if damaged).
- **Known boundary**: with `bypass-rule-set: [cn_ip]` enabled, targets resolving to domestic IPs are bypassed at the inbound layer — a custom "proxy" rule does not take effect and a custom "block" rule cannot block them either (only "direct" matches); the add-proxy-rule dialog already warns about this.
- **Everything else unchanged**: carries over all v1.1.3 features and the release signature (certificate SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`).

## v1.1.3 Release Notes (historical)

> **Read before upgrading**: v1.1.3 shares the same official release signature as v1.1.1 / v1.1.2; overlay flashing works without uninstalling the app; configuration, subscriptions and rules are preserved. v1.0.x (including v1.0.27) debug-signed apps still cannot be overwritten directly: **uninstall the old MioBPF app first** (uninstalling clears app local data; module config, subscriptions and rules under `/data/adb/mihomo-ebpf` are unaffected, but a backup is still recommended), then flash the v1.1.3 module and reboot; the built-in installer automatically installs the release-signed v1.1.3 controller.

- **Fixed subscription import failing when the core is stopped**: adding/updating domain subscriptions while the core is stopped no longer reports `direct dial: resolve`. The static Go binary has no `/etc/resolv.conf` on Android, and the old logic fell back to `127.0.0.1:53` / `[::1]:53` where nothing listens (masked while the core runs by the eBPF port-53 hijack). This version makes `direct` resolution self-sufficient while the core is stopped: **default network DNS first** (avoiding slow cellular/IMS DNS), **public DNS fallback** (`223.5.5.5`/`119.29.29.29`, no longer falling back to the broken `net.DefaultResolver`), **layered timeouts** (1.5s per server, hitting one cancels the remaining slow queries so a slow first server cannot eat the whole 4s parent budget). Verified on a real device (OnePlus PKG110, core fully stopped): all three request types no longer stall on resolve.
- **Diagnostic bundle adds CLI identity**: the `diagnose` output adds a `cli` section (version / sha256 / size, hash taken from the running binary), so diagnosing old binaries no longer relies on guessing; `mihomoctl version` gets the real module version injected by the build script (this version `1.1.3`).
- **Everything else unchanged**: controller features, rules, the eBPF data plane, global dual-stack, the root-free daemon etc. are unchanged; the release signature is carried over (certificate SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`).

> v1.1.2 (released) fixed false Toast reports without subscriptions, missing-index hints and duplicate Toasts/requests; v1.1.1 is the first officially release-signed version. See the corresponding Release Notes for history.

---

## v1.1.2 Release Notes (historical)

> **Read before upgrading**: v1.1.2 shares the same official release signature as v1.1.1. v1.0.x (including v1.0.27) debug-signed apps cannot be overwritten directly; uninstall the old app first, then flash.

- **No more false alarms without subscriptions**: on a fresh install / with no subscriptions added, `mihomoctl nodes list` returns a normal empty structure for the missing `cache/nodes-index.json` (`groups: []`, `nodes: {}`, `empty_reason: no_subscriptions`); entering the dashboard, nodes and subscriptions pages shows 0 error Toasts, and the empty-state guidance works normally.
- **Real missing-index prompts, in plain language**: a genuinely missing index now uses the distinct error code `nodes_index_missing` (`corrupt_data` unchanged); only when "subscriptions exist but the index is missing" does the app prompt "Node index not generated yet — update your subscription once", instead of showing raw CLI English; updating a subscription once rebuilds the index.
- **Removed duplicate Toasts / duplicate requests**: the main Pager loads only on the settled page (`settledPage`), removing the duplicate `LaunchedEffect(Unit)` on the nodes/subscriptions sub-pages; `loadNodes` only accepts the latest request's result/hint; `notify` adds 1.5-second same-text dedup. On cold start restoring the subscriptions page, loading retries after root permission / module readiness.