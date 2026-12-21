# MioBPF v1.1.3

> **升级前必读**：v1.1.3 与 v1.1.1 / v1.1.2 使用同一正式发布签名，直接刷入本 ZIP 覆盖升级即可（无需卸载 App；配置、订阅、规则保留）。v1.0.x（含 v1.0.27）的 debug 签名 App 仍不能直接覆盖安装：先卸载旧版 MioBPF 控制器 App（只清 App 本地数据，`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 `MioBPF-v1.1.3.zip` 并重启。

## 本次更新

纯 CLI 补丁版本，控制器 App 与模块其余部分未改动（仅随版本号重编并沿用正式签名）。

- **修复核心关闭时订阅导入失败**：此前在核心停止状态下添加/更新域名订阅会报 `direct dial: resolve "..."`，根因是静态 Go 二进制在 Android 上没有 `/etc/resolv.conf`，`net.DefaultResolver` 回退到无人监听的 `127.0.0.1:53` / `[::1]:53`（核心运行时被 eBPF 的 53 劫持掩盖）。本次修复让 `direct` 解析在核心停止时完全自给自足：
  - **默认网络 DNS 优先**：`dumpsys connectivity` 报告的系统 DNS 按当前默认网络（通常 wlan0）优先排序，避免先踩到蜂窝 / IMS 的慢 DNS（真机现场：IMS `2408:8663::1` 曾排在 wlan0 `192.168.1.1` 前）。
  - **公共 DNS 兜底**：网络 DNS 不可用时回退 `223.5.5.5` / `119.29.29.29` 的标准 UDP/TCP 53 查询；Android 上不再落回坏的 `net.DefaultResolver`，非 Android 环境仍用标准解析器。
  - **超时分层**：dumpsys 5s→1s、单台 DNS 5s→1.5s、dial 3s→1s；候选 DNS 并发查询、按优先级取首个成功，命中即取消其余慢查询，避免 4s 父预算被首台慢 DNS 吃光而饿死回退链。
- **诊断包新增 CLI 身份**：`diagnose` 输出新增 `cli` 段（version / sha256 / size），哈希取自运行中的二进制自身，排查旧二进制不再靠猜；`mihomoctl version` 与 `cli.version` 均由构建脚本注入真实模块版本（本版为 `1.1.3`）。
- **补齐 Google Play 的 DNS 例外**：此前 `rules.yaml` 有 8 条 Play 例外，但 `dns.yaml` 的 `nameserver-policy` 与 `mihomoctl init` 的迁移表都只有 6 条，漏了 `+.gvt0.com`、`+.googleusercontent.com`——这两个域名可能解析到国内不可达 GGC IP。本版三处一并补齐（defaults、init 迁移表、一致性测试），老用户升级后 `init` 也会补上，且新测试保证两份例外清单不再漂移。
- **首订阅 PROXY=DIRECT 提示条**：导入首个订阅并启动核心后，若 `PROXY` 仍停在 `DIRECT`，仪表盘与节点页会显示克制提示条「当前为直连…点此切换到 Smart · <订阅名>」，点击即切。**不自动切换**，尊重用户手动选择。
- **文档补充**：`docs/development.md` 说明 `bypass-rule-set: [cn_ip]` 的边界（解析到中国 IP 的连接在入站层旁路、到不了规则引擎）与 `config/custom.yaml` 的合并语义（list 整体替换，需抄全默认规则）。
- **其余不变**：沿用 v1.1.2 的全部功能与正式签名，控制器功能、规则、eBPF 数据面、全局双栈、免 Root UDS daemon 等均未改动。

## 验证摘要（2026-12-21，OnePlus PKG110 / Android 17 / KernelSU）

- Go：`go test -count=1 ./...` 全部包通过、`go vet ./...` 通过；新增单测覆盖「首台超时不饿死回退」「默认网络 DNS 优先」「全失败后走公共 DNS 兜底」「命中成功即取消慢查询」「去重」「诊断包 CLI 哈希」「Play 规则与 DNS 例外一一对应」「defaults dns.yaml 含全部例外」。
- 控制器：Gradle 9.8.0 `:app:assembleRelease` BUILD SUCCESSFUL（含 DIRECT 提示条改动），正式签名不变。
- 真机（核心全程关闭，隔离数据目录，生产数据零改动）：新 arm64 CLI 对 `www.baidu.com`、`www.google.com`、真实订阅域名三类请求均不再报 `direct dial: resolve`——分别返回 `HTML not YAML`（HTTP 全通）、`connect 69.171.235.22:443 i/o timeout`（已解析出真实 IP）、`HTTP 403`（解析+连接+TLS 全通），证明 direct 解析链路修复生效。
- 现场确认：`settings get global private_dns_mode = null`（ROM 从未手动切换时的常见返回，等同自动）；`dumpsys connectivity` 显示默认网络 103=wlan0、IMS 蜂窝 102 的 IPv6 DNS 排在后面（新排序修复的对象）。
- 诊断包 `cli` 段核对：version `1.1.3`、sha256 与设备二进制一致。
- 未改动核心二进制（SHA-256 `d4057220…`，与 pinned 一致）；未做控制器 UI、核心启停、eBPF 转发、热点、分应用等回归——本版仅改 CLI 解析路径，建议用户按需要自行验证。

## 下载

- `MioBPF-v1.1.3.zip`（29,122,626 B）
  SHA-256 `6e64ff43e8d4f9ac5cabe5fe21cd1180a6ce8b562bad4642d7af2545c9e80c2b`
- Release 唯一附件；控制器 APK 已内置在模块包中（`controller/MioBPF-Controller.apk`，v1.1.3 / 20261243，SHA-256 `0da49e0bcb5cbe1085355db3da3a2f19ded2f3c392d8f3e61e984706ce33decf`），不单独发布 APK。
- 内置 `mihomoctl` SHA-256 `047f8452733f3e66fc8428263c58d58a99b61f1d19b7608046584f7e36bb6a09`（含 `cli.version=1.1.3` 注入）；核心 `mihomo` SHA-256 `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`（未变）。
