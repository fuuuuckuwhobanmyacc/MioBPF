# MioBPF v1.1.1

> **升级前必读（v1.1.1）**：控制器 App 从本版起使用正式发布签名。v1.0.x（含 v1.0.27）的 debug 签名 App 无法直接覆盖安装。
>
> 1. **先卸载旧版 MioBPF 控制器 App**（卸载会清除 App 本地数据；`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份）。
> 2. 再刷入 `MioBPF-v1.1.1.zip` 并重启；内置安装器会自动装好正式签名的 v1.1.1 控制器。
> 3. 若旧 App 还在：模块仍会升级成功，安装器会输出「控制器 App 安装失败：请检查签名冲突」；此时手动卸载旧 App，再安装 `/data/adb/modules/mihomo-ebpf/controller/MioBPF-Controller.apk` 即可。
>
> **v1.1.0 为内部基线，未对外发布；v1.1.1 是首个对外正式签名版本。** 从 v1.1.0 内部构建升级到 v1.1.1 使用同一正式证书，可直接覆盖安装。

## 本次更新

- **全局双栈（海外 AAAA）默认开启**：全新安装默认移除 `#PROXY` DoH 上游的 `disable-qtype-28=true` 过滤，国内与海外代理均可解析 AAAA。仍可在 设置 → 核心「全局双栈（海外 AAAA）」或 `mihomoctl dns ipv6 off` 关闭，关闭后为「国内双栈、海外仅 IPv4」，保护 IPv4-only 节点。旧的无开关 `dns.ipv6: false` 配置由 `mihomoctl init` 迁移为开启；已有 `ipv6: true` 的旧配置（含旧版默认关闭的过滤）保留现状，升级后可在设置中开启。
- **双栈开关免 Root**：`dns ipv6 [on|off]` 已加入常驻 `@miobpf_ctl` daemon 的精确执行白名单（仅 `dns ipv6`、`dns ipv6 on`、`dns ipv6 off`），App 切换不再回退 `su`。核心运行时热重载（PID 不变），核心停止时只写配置；daemon 不可用时仍保留 RootShell 兜底。
- **正式发布签名**：控制器 APK 使用专用 Release keystore，证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`；缺密钥/字段时构建在打包前失败，不回退 debug 签名。`lintRelease` 阻断 gate 开启（0 errors / 52 warnings / 1 hint）。详见 [release-signing.md](release-signing.md)。
- **包含 v1.1.0 内部基线的全部改动**，以及 v1.0.27 及更早版本的功能：路线感知 AAAA、Android 11 / API 30+、分应用策略 v2、`hijack + redir-host + sniffer`、三层通话安全边界、免 Root UDS 守护进程、订阅 / 节点 / 规则集 / 日志等。

## 验证摘要（2026-12-20，vivo V2217A / Android 16 / KernelSU）

- `go vet ./...`、`go test -count=1 ./...` 全通过；`assembleRelease` 成功，`apksigner` 验证签名证书为上表正式指纹。
- 从 v1.1.0 内部构建同签名覆盖到 v1.1.1：控制器自动升级成功，配置、订阅、规则哈希保持不变。
- 撤销 KernelSU 对 MioBPF 的 Root 授权后，在 App 点全局双栈开关：关闭 → 开启 → 关闭 → 开启均成功，无 `su` 报错；核心 PID 不变，`status` 的 `dns_ipv6.enabled` 与配置/运行时一致，运行时修改时间随热重载更新。
- 隔离的全新数据目录执行 `mihomoctl init` 后，`dns ipv6` 读回 `enabled: true`。
- 安装器的两条签名迁移路径已在 v1.0.27 → 正式签名基线构建上真机补测：旧 debug App 存在时安装器会打印签名冲突提示但不阻断模块安装；仅卸载旧 App 后刷入会自动装好正式签名控制器；两条路径下模块配置、订阅与规则均保留。v1.1.1 沿用同一安装器逻辑与同一正式证书，本轮已实测 v1.1.0 内部基线同签名覆盖到 v1.1.1 成功。

## 下载

- `MioBPF-v1.1.1.zip`（29,787,912 B）
  SHA-256 `317412c052298bd23aad098fbbcf045222693eb9a05d1c2cafd8d969296cf09c`
- Release 唯一附件；控制器 APK 已内置在模块包中（`controller/MioBPF-Controller.apk`，v1.1.1 / 20261241，SHA-256 `bb4f0037daf727eeb7baefca30308310006579234ee29da9fa7e083841682aad`），不单独发布 APK。
