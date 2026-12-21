# MioBPF v1.2.0 — 自定义路由规则

> **升级前必读**：v1.2.0 与 v1.1.1 / v1.1.2 / v1.1.3 使用同一正式发布签名（证书 SHA-256 `DC:E6:09:9E:35:F0:1D:40:B0:6B:23:D9:00:66:44:7C:56:5D:6F:0A:0A:B5:F7:91:1D:54:8B:61:08:0F:26:E9`），直接覆盖刷入即可，无需卸载 App；配置、订阅、规则、App 本地数据全部保留。v1.0.x（含 v1.0.27）的 debug 签名 App 仍无法直接覆盖安装：请**先卸载旧版 MioBPF App**（卸载会清除 App 本地数据；`/data/adb/mihomo-ebpf` 的模块配置、订阅、规则不受影响，仍建议先备份），再刷入 v1.2.0 模块并重启。

## 本次更新

### 1. 自定义路由规则（设置 → 代理 → 路由规则）

- 入口：设置 → 代理 → **路由规则**（副标题「自定义代理、直连或拦截的域名、IP 与端口」，已配置时显示「N 条生效」）。
- 列表页：空态引导；卡片显示规则类型标签（代理 / 直连 / 拦截）、匹配方式、匹配值与启用开关；点击卡片编辑，垃圾桶图标删除（二次确认）；操作期间禁用保存防连点。
- 添加/编辑弹窗：
  - 规则类型：**代理 / 直连 / 拦截**（默认代理）
  - 匹配方式：**域名及子域名**（`DOMAIN-SUFFIX`）、**完整域名**（`DOMAIN`）、**域名关键词**（`DOMAIN-KEYWORD`）、**IP / 网段**（`IP-CIDR` / `IP-CIDR6`，自动识别 v4/v6 并补 `/32`、`/128`）、**目标端口**（`DST-PORT`，支持单端口与 `8000-8080` 范围）
  - 多行输入框：每行一个匹配值；粘贴完整 URL / 带端口 / 前导 `+.` `*.` / 尾随点会自动归一化为纯域名；统一小写；重复值去重；同 `type + value` 冲突时提示
  - 动态示例提示与校验：非 ASCII 域名提示改用 Punycode、端口范围校验、`3gppnetwork.org` 拒绝自定义
  - 选择「代理」时提示：**国内 IP 目标可能受 `cn_ip` 旁路影响仍直连**
- 失败回滚：保存/开关失败时 UI 重新读取磁盘确认状态，并给出中文 Toast（不直接展示原始 CLI 英文）。

### 2. 存储与注入（单一事实源）

- 新建 `config/custom-rules.json`（schema 1，原子写入，0600），与 `config/custom.yaml` **彻底隔离**：UI 只读写 `custom-rules.json`，手写高级 YAML 不受影响；文件不存在等同于空规则列表，升级/`init` 保留。
- 注入顺序（`mihomoctl merge` 时写入 `runtime/config.yaml`）：
  1. **自定义规则**（按列表顺序，仅 `enabled: true`，先匹配先命中）
  2. Google Play 置顶例外（8 条 `DOMAIN-SUFFIX`）
  3. `RULE-SET,cn_domain,DIRECT`
  4. 私网 / 局域网 / IPv6 保留段（`no-resolve`）
  5. `RULE-SET,cn_ip,DIRECT,no-resolve`
  6. `MATCH,PROXY`
- IP 规则自动追加 `no-resolve`。

### 3. DNS 自动联动

| 规则 | DNS 行为 |
|---|---|
| `DOMAIN-SUFFIX` + 代理 | 写 `rules` + `dns.nameserver-policy` 键 `+.value`（海外 `#PROXY` DoH） |
| `DOMAIN-SUFFIX` + 直连 | 写 `rules` + `dns.nameserver-policy` 键 `+.value`（国内 DoH） |
| `DOMAIN` + 代理 / 直连 | 写 `rules` + `dns.nameserver-policy` 键 `value`（同上） |
| `DOMAIN-KEYWORD` | 仅写 `rules`（mihomo 的 `nameserver-policy` 不支持关键词；UI 已提示「仅作用于流量分流，不改写 DNS 上游」） |
| `IP-CIDR` / `IP-CIDR6` / `DST-PORT` | 仅写 `rules` |
| 拦截（`REJECT`） | 仅写 `rules`（不写 DNS） |

- **双栈联动**：关闭「全局双栈（海外 AAAA）」时，自定义 `PROXY` 域名的海外 DoH 条目自动追加 `&disable-qtype-28=true`；重新开启后自动移除；`DIRECT` 国内 DoH 不受影响。
- **同名 key 覆盖**：用户规则命中 `dns.yaml` 已有 key（如 Play 例外）时，以用户规则为准。
- **`3gppnetwork.org` 保护**：该域名由系统动态移动数据 DNS 管理（保障 VoLTE/IMS），校验层直接拒绝自定义，merge 时也不会被用户规则覆盖。

### 4. 事务、校验与安全

- CLI 仅暴露两个命令（与 `apps apply` 同构）：`mihomoctl rules custom list`、`mihomoctl rules custom apply --stdin`（整份替换）。
- `apply --stdin`：严格 JSON 解码（`DisallowUnknownFields` + schema=1 + 无尾随数据）、最多 500 条、字段长度上限、ID 唯一校验、重复/冲突校验。
- 事务流程：`withLock` → `txn` 快照（`custom-rules.json`、`runtime/config.yaml`、`runtime/config.yaml.bak`、`cache/nodes-index.json`、`cache/revisions.json`）→ 原子写 → `configx.Build`（含 `mihomo -t` 预检）→ `configx.Commit` → 核心运行中热重载（失败回滚），核心停止时只落盘不拉起核心。
- Daemon 白名单精确放行 `rules custom list` 与 `rules custom apply --stdin`（大小写敏感、拒绝额外 flag），`--stdin` 必须携带 `params.stdin`；App 全程免 root。
- 诊断包收录 `config/custom-rules.json`（JSON 校验，损坏标 `corrupt` 并省略内容）。

### 5. 已知边界

- `inbound.yaml` 默认开启 `bypass-rule-set: [cn_ip]`：解析到中国 IP 的连接在 eBPF 入站层直接旁路、不进入规则引擎。因此**对解析到国内 IP 的目标**，自定义「代理」规则不会生效（仍直连），自定义「拦截」规则同样无法拦住（仍直连）；仅「直连」结果一致。添加「代理」规则时弹窗已给出提示。需要拦截国内 IP 目标时可后续提供关闭 `cn_ip` 旁路的可选开关。
- 纯 IPv6 环境的 `default-nameserver` / `proxy-server-nameserver` 兼容性仍为后续项，本版未改动。

### 6. 其余不变

控制器既有功能、订阅、分应用、核心启停、eBPF 数据面、全局双栈默认开启、免 Root UDS daemon、正式签名等均未改动。

## 验证摘要

- **Go 单测**：`go test -count=1 ./...` 全部包通过、`go vet ./...` 通过。新增覆盖：域名 URL 归一化、非 ASCII / 非法字符 / 3gpp 拒绝、IP 单地址补全与 v4/v6 自动归类、端口范围与非法值、去重与冲突、条数上限、规则注入顺序、DNS 联动矩阵（SUFFIX/DOMAIN × PROXY/DIRECT/REJECT/KEYWORD/IP/端口）、双栈开关 `disable-qtype-28` 联动、同名 key 覆盖、3gpp 保护、损坏文件 fail-closed、事务回滚、daemon 白名单正反例、诊断包收录与损坏标记。
- **真机**（vivo V2217A，Android 16，KernelSU，隔离目录 + 真实核心）：
  - 核心关闭时 `rules custom apply` 成功（`validated: true`、`hot_reloaded: false`）；输入 `https://Example.COM:8443/path?q=1` 归一化为 `example.com`，`1.2.3.4` 归一化为 `1.2.3.4/32`；禁用项不注入。
  - `runtime/config.yaml` 规则顺序为自定义规则 → Play 例外 → `cn_domain` → 私网 → `cn_ip` → `MATCH`；`+.example.com` 走海外 `#PROXY` DoH、`direct.example` 走国内 DoH。
  - 双栈开关：`dns ipv6 off` 后自定义 PROXY 条目带 `&disable-qtype-28=true`、DIRECT 条目不带；`dns ipv6 on` 后恢复。
  - 核心运行中（隔离核心 PID 21706）：`DST-PORT,443,REJECT` 生效时经 mixed-port 访问 HTTPS 被拒；禁用该规则后 `hot_reloaded: true`、PID 不变、curl 恢复 HTTP 200。
  - 非法输入（3gpp、同值冲突、未知字段）均被拒绝且状态不变；`init` 重跑后 `custom-rules.json` 与注入规则保留。
  - 生产模块升级到 v1.2.0 后，App 免 root 完成列表加载、添加（`Test2.Example.COM` → `test2.example.com`）、开关停用、删除，全部通过 UDS daemon 落盘，无 su 弹窗。
- **未复测**：v1.0.x 卸载迁移路径、纯 IPv6 环境、长期稳定性（本版仅新增自定义规则链路）。

## 下载与校验

| 文件 | 说明 |
|---|---|
| `MioBPF-v1.2.0.zip` | 模块包（含核心、CLI、规则、内置控制器 APK），Release 唯一附件；29,160,346 B |

- `MioBPF-v1.2.0.zip`
  `37bcb520de59192791c89c446ce2134622b21742819b8dd8f7c624abfe760a99`
- 包内 `bin/mihomoctl`
  `d7f76c2c504473c45f25a7b189bb1f4601b7dd455e336e7b790ee953686024b8`
- 包内 `controller/MioBPF-Controller.apk`
  `6556212893fd39f7c37f624d411c4f15b8ecff6d8acfc620685eb9e054348513`
- 包内 `bin/mihomo`（核心，未变）
  `d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19`
