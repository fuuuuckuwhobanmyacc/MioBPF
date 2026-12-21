# MioBPF v1.1.3

> **升级前必读**：v1.1.3 与 v1.1.1 / v1.1.2 使用同一正式发布签名，直接刷入本 ZIP 覆盖升级即可（无需卸载 App；配置、订阅、规则保留）。v1.0.x（含 v1.0.27）的 debug 签名 App 仍不能直接覆盖安装：先卸载旧版 MioBPF 控制器 App（只清 App 本地数据，`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 `MioBPF-v1.1.3.zip` 并重启。

## 本次更新

纯 CLI 补丁版本，控制器 App 与模块其余部分未改动（仅随版本号重编并沿用正式签名）。

- **修复核心关闭时订阅导入失败**：此前在核心停止状态下添加/更新域名订阅会报 `direct dial: resolve "..."`，根因是静态 Go 二进制在 Android 上没有 `/etc/resolv.conf`，`net.DefaultResolver` 回退到无人监听的 `127.0.0.1:53` / `[::1]:53`（核心运行时被 eBPF 的 53 劫持掩盖）。本次修复让 `direct` 解析在核心停止时完全自给自足：
  - **默认网络 DNS 优先**：`dumpsys connectivity` 报告的系统 DNS 按当前默认网络（通常 wlan0）优先排序，避免先踩到蜂窝 / IMS 的慢 DNS（真机现场：IMS `2408:8663::1` 曾排在 wlan0 `192.168.1.1` 前）。
  - **公共 DNS 兜底**：网络 DNS 不可用时回退 `223.5.5.5` / `119.29.29.29` 的标准 UDP/TCP 53 查询；Android 上不再落回坏的 `net.DefaultResolver`，非 Android 环境仍用标准解析器。
  - **超时分层**：dumpsys 5s→1s、单台 DNS 5s→1.5s、dial 3s→1s；候选 DNS 并发查询、按优先级取首个成功，命中即取消其余慢查询，避免 4s 父预算被首台慢 DNS 吃光而饿死回退链。
- **诊断包新增 CLI 身份**：`diagnose` 输出新增 `cli` 段（version / sha256 / size），哈希取自运行中的二进制自身，排查旧二进制不再靠猜；`mihomoctl version` 与 `cli.version` 均由构建脚本注入真实模块版本（本版为 `1.1.3`）。
- **其余不变**：沿用 v1.1.2 的全部功能与正式签名，控制器功能、规则、eBPF 数据面、全局双栈、免 Root UDS daemon 等均未改动。

## 验证摘要（2026-12-21，OnePlus PKG110 / Android 17 / KernelSU）

- Go：`go test -count=1 ./...` 全部包通过、`go vet ./...` 通过；新增单测覆盖「首台超时不饿死回退」「默认网络 DNS 优先」「全失败后走公共 DNS 兜底」「命中成功即取消慢查询」「去重」「诊断包 CLI 哈希」。
- 真机（核心全程关闭，隔离数据目录，生产数据零改动）：新 arm64 CLI 对 `www.baidu.com`、`www.google.com`、真实订阅域名三类请求均不再报 `direct dial: resolve`——分别返回 `HTML not YAML`（HTTP 全通）、`connect 69.171.235.22:443 i/o timeout`（已解析出真实 IP）、`HTTP 403`（解析+连接+TLS 全通），证明 direct 解析链路修复生效。
- 现场确认：`settings get global private_dns_mode = null`（ROM 从未手动切换时的常见返回，等同自动）；`dumpsys connectivity` 显示默认网络 103=wlan0、IMS 蜂窝 102 的 IPv6 DNS 排在后面（新排序修复的对象）。
- 诊断包 `cli` 段核对：version `1.1.3`、sha256 与设备二进制一致。
- 未改动核心二进制（SHA-256 `d4057220…`，与 pinned 一致）；未做控制器 UI、核心启停、eBPF 转发、热点、分应用等回归——本版仅改 CLI 解析路径，建议用户按需要自行验证。

## 下载

- `MioBPF-v1.1.3.zip`（29,122,015 B）
  SHA-256 `49e0e233748ff6c9f3c8c99db92ac2e8369e3ff126075cb1f7918253dac986a5`
- Release 唯一附件；控制器 APK 已内置在模块包中（`controller/MioBPF-Controller.apk`，v1.1.3 / 20261243，SHA-256 `24500f314e306ffe94fc08df45b2950e5da9b5682d5b5e5cf33c4868c785b15e`），不单独发布 APK。
- 内置 `mihomoctl` SHA-256 `73279c5f283660cdc563b667eeed27f505a915215320b5c2ba887ac1bfeebb53`（含 `cli.version=1.1.3` 注入）；核心 `mihomo` SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`（未变）。
