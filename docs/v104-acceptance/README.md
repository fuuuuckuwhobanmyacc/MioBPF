# MioBPF v1.0.4 刷入验收报告

- 时间：2026-12-18 07:54–08:10（GMT+8；初始验收 07:54–07:58，缺陷修复与复验见第 8 节）
- 设备：vivo V2217A（PD2217A），Android 16 / SDK 36，内核 `5.10.246-gki-g02b2e21da816`，KernelSU 3.3.2（ksud 3.3.2, uapi 7），arm64-v8a
- 模块：`mihomo-ebpf` / MioBPF，设备原版本 v1.0.3 → 刷入 v1.0.4
- 产物：初始 `dist/MioBPF-v1.0.4.zip`，SHA-256 `f4a8006d592ebc44c49770821b55339b7c1b44bc689f127e1439eb91a1471a05`，27,291,995 B；**修复后重建**为 SHA-256 `8a44a03b511b61a53be4680540ed411f6ce609f8b9aff9254dd6b83bd18145c3`，27,917,551 B（详见第 8 节）
- 操作方式：`adb push` → `ksud module install`（写入 `modules_update`）→ `adb reboot` → 等待 `sys.boot_completed=1` 与 `service.sh` 拉起核心
- 证据文件：本目录下 `00-*` 基线、`10-*`~`15-*` 刷入后、`21-*`~`27-*` rules update、`30-*`~`34-*` 迁移测试、`40-*`~`50-*` 初始最终状态、`60-*`~`68-*` 修复后复验

---

## 1. 结论摘要

| 验收项 | 结果 | 说明 |
|---|---|---|
| A 版本刷入 | **通过** | 重启后 `module.prop` = v1.0.4，`bin/mihomoctl`/`bin/mihomo` 时间戳更新为 12-18 07:54；新 `rules update` 输出字段（`hot_reloaded`/`restarted`）在真机可用 |
| B 配置/订阅保留 | **通过** | 覆盖升级前后 5 个 `config/*.yaml` SHA-256 完全一致；订阅 `订阅 B` 仍在、25 节点、sha 未变；PROXY 与 `default-selected` 均为 `🇯🇵日本•移联01`；Play 规则 8 条、DNS 例外 6 个域名，无重复 |
| C 运行状态 | **通过** | 重启后核心自动拉起（`pid 8135`，07:55:34）；`status` 为 running/reachable；日志 `[EBPF] cgroup active ... local_data_plane=cgroup`；`bypass [cn_ip]`、`hijack` 与基线一致 |
| D 代理连通 | **通过** | 设备内 `curl https://www.google.com/generate_204` 返回 `204`（在 `cn_domain` 更新与 `cn_ip` 重启之后再次验证仍为 `204`） |
| E IMS/电话 | **部分通过（间接证据）** | `dumpsys telephony.registry`：Phone1 `IN_SERVICE`、LTE、`VOICE,SMS,VIDEO`；IMS APN `IMS`（46001）`state: CONNECTED`；**当前 dumpsys 输出中未出现交接文档所列的 `mIsImsRegistered` 字段**，无法按该字段直接复核 |
| F `rules update` 分级 | **初始失败，修复后通过（见第 8 节）** | 初始默认执行 `rules update` 在设备上因 TLS 证书校验失败（`x509: certificate signed by unknown authority`）；设置 `SSL_CERT_DIR=/system/etc/security/cacerts` 后成功：`cn_domain` 热重载（`hot_reloaded:true`，pid 不变），`cn_ip` 重启核心（`restarted:true`，pid 8135→18057，重启后 cgroup active）。修复后不设任何环境变量默认路径通过 |
| G 选项 B 迁移 | **初始有格式差异，修复后通过（见第 8 节）** | 隔离目录用“去掉 Play 条目的旧配置”执行 `mihomoctl init`：补写 8 条规则 + 6 个 DNS 例外，其余字段/值/注释/顺序保留；二次 init 无变化；生产配置未被触碰。初始迁移后 YAML 缩进由 2 空格变为 4 空格；修复后保持 2 空格（仅 yaml.v3 仍会丢一个空行） |

**总评（初始验收）：v1.0.4 模块可刷入、配置与订阅保留、核心运行正常；新 `rules update` 功能在真机默认环境因 HTTPS 证书信任问题不可用，迁移时 YAML 缩进会变化。上述两项已在第 8 节修复并复验通过。**

---

## 2. 操作记录

1. 只读预检：设备在线、root 可用，v1.0.3 运行中（pid 30307），`cgroup + hijack + bypass-rule-set: [cn_ip]`。
2. 备份：`/data/adb` 下 `mihomo-ebpf` 打包为 `/data/local/tmp/v104-backup/data-20261218-075427.tar.gz`（740,064 B，sha256 `a34efbc79113d8083804c6342d6b00ac0b1d457415f925ad96c8863cac2904e7`）。
3. `adb push dist/MioBPF-v1.0.4.zip /data/local/tmp/`；设备侧 sha256 校验为 `f4a8006d…`。
4. `ksud module install /data/local/tmp/MioBPF-v1.0.4.zip`：输出 `Module installed successfully!`，安装到 `/data/adb/modules_update/mihomo-ebpf`（`module.prop` 已是 v1.0.4），`customize.sh` 执行了 `mihomoctl init`，安装后、重启前 5 个配置 SHA-256 与基线一致。
5. `adb reboot`；07:55:20 `sys.boot_completed=1`；`service.sh` 自动启动核心，07:55:34 `core started pid=8135`。
6. 重启后逐项验收（见下）；`rules update` 首次默认失败，查明原因后用 `SSL_CERT_DIR` 复测通过。
7. 隔离目录迁移测试；完成后清理 `/data/local/tmp` 下迁移测试临时文件，保留 `/data/local/tmp/v104-backup/` 与 `/data/local/tmp/MioBPF-v1.0.4.zip`。

---

## 3. 关键基线对比

覆盖升级前后配置 SHA-256 完全一致（`04-baseline-config-sha256.txt` 与 `13-after-config-sha256.txt`）：

```
be92a167a4a60367dac0b16487dabc66ba2727e76b3b2349689beccec9c1671b  base.yaml
a96df4590420cd1d643aabcd5949d63986aa8774f6273760c36ce068a8a511b5  dns.yaml
28f62dc831e13e6efda9d3398bc98217d095ba0429a065aaf37aa0e2b1a74da5  inbound.yaml
d31dbaeafeae4ec24603eec9d24f7441e6692eff6c2c812a9dbb02b923422c4c  proxy-groups.yaml
c770598ec56dfe789acb89a152576215ad1c652db146ed135cc962e3c73f3db5  rules.yaml
```

- 订阅：`订阅 B`、25 节点、`sha256=df5158cc145365e6a33b620b303db4f509da5861473fa1fade660dff846842b7`，与基线一致（`last_status=error`，源仍为本地临时地址，属交接文档已知情况）。
- 节点：API `/proxies/PROXY` → `"now":"🇯🇵日本•移联01"`；`nodes list` 的 `default_selected` 相同。
- 数据面：`status` 中 `local_data_plane=cgroup`，日志 07:55:35 `cgroup active: mode=local, ... local_uid_exclude=[1001]`。
- DNS（日本节点下，经本地 API）：`services.googleapis.cn` → `142.251.23.110`；`play-fe.googleapis.com` → `142.251.15x.7`；`xn--ngstr-lra8j.com` A 无应答、Authority 为 Google NS（`ns1.google.com`），与交接文档一致。

---

## 4. 验收项详情

### 4.1 `rules update` 验收（F）

**默认路径失败（缺陷）**：

```text
$ mihomoctl rules update cn_domain
{"error":{"code":"fetch_failed","message":"download rule set: Get \"https://***\": tls: failed to verify certificate: x509: certificate signed by unknown authority"},"ok":false}
```

补充复现：

- `--url https://cdn.jsdelivr.net/...`：同样 `x509: certificate signed by unknown authority`
- `GODEBUG=x509usefallbackroots=1`：同样失败
- 设备 `curl -sI https://raw.githubusercontent.com/...` 返回 `HTTP/1.1 200 OK`（TLS 链正常），排除网络/代理问题

**绕过方式验证（功能逻辑本身正确）**：

```text
$ SSL_CERT_DIR=/system/etc/security/cacerts mihomoctl rules update cn_domain
{"ok":true,"result":{"name":"cn_domain","ok":true,"sha256":"0b8c7c4d…","bytes":532882,"hot_reloaded":true}}
$ SSL_CERT_DIR=/system/etc/security/cacerts mihomoctl rules update cn_ip
{"ok":true,"result":{"name":"cn_ip","ok":true,"sha256":"aa4ca144…","bytes":24712,"restarted":true}}
```

- `cn_domain` 热重载：pid 保持 `8135` 不变（`23-after-cn_domain-status.json`）。
- `cn_ip` 重启：pid `8135 → 18057`；`status` running/reachable；07:57:04 日志再次出现 `cgroup active`；`rules/` 下生成 `cn_domain.mrs.bak`、`cn_ip.mrs.bak`；两文件内容与更新前一致（源内容未变）。
- 更新后再次 `curl` 返回 `204`。

**根因（已定位，未修改代码）**：

- `build.sh` 使用 `CGO_ENABLED=0 GOOS=linux GOARCH=arm64` 构建。
- Go 1.27 `crypto/x509/root_linux.go` 仅在 `goos.IsAndroid == 1`（即 `GOOS=android`）时把 `/system/etc/security/cacerts`、`/data/misc/keychain/certs-added` 加入 `certDirectories`；`GOOS=linux` 构建不会加载 Android 系统 CA。
- 因而纯 Go 二进制在设备上默认没有可信根证书；设置 `SSL_CERT_DIR` 指向系统 CA 目录即可。`build/mihomoctl-arm64` 经 `go version -m` 确认由 go1.27.0 构建。
- 影响面不限于 `rules update`：所有由 `mihomoctl` 发起的 HTTPS 下载（HTTPS 订阅、核心更新等）预计同样受影响；当前订阅源为本地 HTTP，因此此前未暴露。

### 4.2 选项 B 迁移真机验收（G）

- 测试目录：`/data/local/tmp/v104-migtest`（隔离 `MIHOMO_DATA_DIR`/`MIHOMO_RUNTIME_DIR`，未触碰生产配置）。
- 旧配置构造：从当前 `rules.yaml` 删除 8 条 Play 规则与相关注释、从 `dns.yaml` 删除 6 个 Play 名称策略，其余内容保持；其余 4 个配置文件复制生产版本。
- `init` 第 1 次（`32-migtest-init1.json`）：`play_migration.rules_added` 8 条、`dns_added` 6 个；`preserved` 含全部已有配置；`secret_generated:false`。
- `init` 第 2 次（`33-migtest-init2.json`）：`play_migration:{}`，`initialized:[]`；rules/dns SHA-256 未变 → 幂等。
- 生产配置 SHA-256 在测试后仍与基线一致。
- 差异说明（`34-migtest-diff.txt`）：迁移仅插入缺失节点，字段值、规则顺序、注释均保留；但 `yaml.v3` 重新编码后**整文件缩进由 2 空格变为 4 空格**，文本 diff 很大（语义等价）。这会给旧配置升级后的 git/diff 审阅带来噪音，建议后续评估是否保持原缩进（如使用 yaml.Node 编码设置 indent=2）。

### 4.3 IMS/电话（E）

- 重启后 `dumpsys telephony.registry`（`44-final-service-state.txt`）：
  - Phone0：`mVoiceRegState=1(OUT_OF_SERVICE), mDataRegState=1(OUT_OF_SERVICE)`（占位卡，与基线一致）。
  - Phone1：`mVoiceRegState=0(IN_SERVICE), mDataRegState=0(IN_SERVICE)`, LTE, `availableServices=[VOICE,SMS,VIDEO]`。
- `45-final-ims-apn.txt`：`Pair{1 [ApnSetting] IMS, 872, 46001, ims, ...}= state: CONNECTED`。
- 与基线一致，但本次未做真实通话/短信操作；`mIsImsRegistered` 字段在 `dumpsys telephony.registry`/`dumpsys phone`/`telephony_ims` 中均未输出，无法按交接文档字段直接比对。

---

## 5. 发现的缺陷与建议

| 编号 | 严重度 | 问题 | 说明/建议 |
|---|---|---|---|
| 1 | 高 | `mihomoctl` 在 Android 上默认无法完成 HTTPS 证书校验 | `rules update` 默认失败，`SSL_CERT_DIR=/system/etc/security/cacerts` 可绕过。建议修复后再发布 v1.0.4：在 `mihomoctl` 启动/HTTPS 客户端处显式加载 Android CA（`/system/etc/security/cacerts`、`/apex/com.android.conscrypt/cacerts`），或为此构建设置相应环境；或评估使用 `GOOS=android` 构建并回归全部命令。修复后需真机复测 `rules update` 与 HTTPS 订阅 |
| 2 | 低 | 迁移后 YAML 缩进 2→4 空格 | 语义/注释/顺序保留，但文本 diff 噪音大；可选优化 yaml 编码缩进或仅对新增片段做字节级插入 |
| 3 | 信息 | `mIsImsRegistered` 当前不可见 | 不影响本次结论（IN_SERVICE + IMS APN CONNECTED），但交接文档的验收口径建议更新为可复现的字段/命令 |

---

## 6. 回滚方法

设备上备份与安装包均已保留：

- 数据备份：`/data/local/tmp/v104-backup/data-20261218-075427.tar.gz`
- 旧模块包：`/data/local/tmp/MioBPF-v1.0.3.zip`（设备上原有）

```sh
# 仅回滚模块二进制/版本
su -c '/data/adb/ksu/bin/ksud module install /data/local/tmp/MioBPF-v1.0.3.zip'
adb reboot

# 如需数据回滚（root shell）
cd /data/adb && tar xzf /data/local/tmp/v104-backup/data-20261218-075427.tar.gz
```

当前设备状态：模块 v1.0.4，核心 pid 18057 运行中，数据面 cgroup，默认节点 `🇯🇵日本•移联01`。

---

## 7. 说明

- 初始验收未修改仓库源码与 `dist/` 产物，仅新增 `docs/v104-acceptance/` 下的验收记录与证据文件；第 8 节的修复改动之后，`mihomoctl/` 源码与 `dist/MioBPF-v1.0.4.zip` 已更新。
- 生产 `rules/` 目录新增了 `cn_domain.mrs.bak`、`cn_ip.mrs.bak`（`rules update` 的正常备份行为）。
- 交接文档中“尚未刷入/未提交”的状态项，其中“刷入”已完成；提交/推送仍未执行。

---

## 8. 修复后复验（2026-12-18 08:00–08:10 CST）

### 8.1 代码改动

| 文件 | 改动 |
|---|---|
| `mihomoctl/internal/httpc/httpc.go`（新增） | 公共 `httpc.Client(timeout)`：克隆 `http.DefaultTransport`，`TLSClientConfig.RootCAs` 使用 `x509.SystemCertPool()`，并在未设置 `SSL_CERT_DIR`/`SSL_CERT_FILE` 时追加读取 `/apex/com.android.conscrypt/cacerts` 与 `/system/etc/security/cacerts` 下的 PEM |
| `mihomoctl/internal/rulesx/rules.go` | `fetchRule` 改用 `httpc.Client(60 * time.Second)` |
| `mihomoctl/internal/subx/sub.go` | 订阅 `fetch` 改用 `httpc.Client(45 * time.Second)` |
| `mihomoctl/internal/corex/core.go` | 核心下载由 `http.DefaultClient` 改用 `httpc.Client(timeout)` |
| `mihomoctl/internal/yamlutil/yamlutil.go` | `Marshal` 改为 `yaml.NewEncoder` + `enc.SetIndent(2)` |
| `mihomoctl/internal/httpc/httpc_test.go`（新增） | 覆盖 CA 目录加载（含跳过非证书文件/子目录/缺失目录）与客户端根池 |
| `mihomoctl/internal/yamlutil/yamlutil_test.go` | 增加 2 空格缩进回归测试 |
| `mihomoctl/internal/configx/play_migration_test.go` | 增加迁移后保持 2 空格缩进断言 |

- `go test ./...` 全部通过（`67-go-test.txt`）；`gofmt -l .` 无输出。
- 未改版本号（仍 v1.0.4），重新构建：
  - `dist/MioBPF-v1.0.4.zip`：SHA-256 `8a44a03b511b61a53be4680540ed411f6ce609f8b9aff9254dd6b83bd18145c3`，27,917,551 B
  - `build/mihomoctl-arm64`：7,340,192 B，SHA-256 `dcb4a6a505e8953561f037434fbf497d2b7867b0c0a48a8d55b3ea7c0a317764`
- 本机没有 bash/WSL 发行版，`tests/integration.sh` 未重跑。

### 8.2 二次刷入

- `adb push` 新包为 `/data/local/tmp/MioBPF-v1.0.4-fix.zip` → `ksud module install` → `adb reboot`。
- 08:05:25 核心启动 `pid=7990`；日志 `cgroup active`；配置 5 个 YAML SHA-256 与基线一致。
- 复验后，把设备上 `/data/local/tmp/MioBPF-v1.0.4.zip` 替换为修复后的新包（sha `8a44a03b…`），删除 `-fix.zip`；v1.0.3 zip 与 `/data/local/tmp/v104-backup/` 保留。

### 8.3 验证结果

| 验证项 | 结果 | 证据 |
|---|---|---|
| 不设 `SSL_CERT_DIR`/`SSL_CERT_FILE` 直接 `rules update cn_domain` | **通过**：`ok:true`、`hot_reloaded:true`，pid 7990 不变 | `60-fix-cn_domain-update.json` |
| 不设环境变量直接 `rules update cn_ip` | **通过**：`ok:true`、`restarted:true`，pid 7990→11003；重启后 status running/reachable、`local_data_plane=cgroup`、日志 `cgroup active`（08:05:37） | `61-fix-cn_ip-update.json`、`62-fix-after-updates-status.json` |
| HTTPS 订阅拉取（隔离数据目录，不触碰生产） | **通过**：`sub add https-subtest`（`https://httpbin.org/base64/...` 返回的最小 Clash YAML）→ `ok:true`、`last_status:ok`、`node_count:1`；随后 `sub update https-subtest` → `ok:true`、`node_count:1` | `63-fix-https-sub-add.json`、`64-fix-https-sub-update.json` |
| 迁移缩进（隔离旧配置 + 新二进制） | **通过**：补写 8 条规则 + 6 个 DNS 例外；diff 仅新增条目，缩进保持 2 空格；二次 init 幂等（`play_migration:{}`，rules/dns sha256 前后均为 `a6e9c6b8…` / `3622f55f…`） | `65-fix-migtest-init1.json`、`66-fix-migtest-diff.txt`、`69-fix-migtest2-init2.json`、`fix-mig-out-*.yaml` |
| 生产配置未受影响 | **通过**：5 个配置 SHA-256 与基线一致；订阅仍为 `订阅 B`/25 节点；核心 pid 11003 运行中 | `68-fix-final-state.txt` |
| 连通性 | **通过（IPv4）**：`curl -4 https://www.google.com/generate_204` → 204；`https://raw.githubusercontent.com/...` → 200 | 见本节备注 |

备注/残留观察：
- 迁移仍会丢掉 `rules:` 前的一个空行（yaml.v3 不保留空行，属编码器固有行为；字段/注释/顺序/缩进均保持）。
- 设备上默认 `curl https://www.google.com/generate_204` 在 08:07 曾优先使用 fake IPv6 `2001::1` 导致 TLS 握手失败；加 `-4` 返回 204。核心二进制与 DNS 配置本次均未改动，疑为既有 fake-ip IPv6 行为，未在本轮处理。
- 修复后未重跑 `tests/integration.sh`（本机无 bash）。
- 交接文档第 2.3 节的产物 SHA-256/大小仍为修复前数值，尚未更新，需要确认后再改。
