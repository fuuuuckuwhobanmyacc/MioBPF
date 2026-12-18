# MioBPF v1.0.6 — 订阅启用/单选管理验收记录

- 时间：2026-12-18 08:44–08:52（GMT+8）
- 设备：vivo V2217A（PD2217A），Android 16 / SDK 36，KernelSU，arm64-v8a
- 模块：`v1.0.6`（`versionCode=20261218`）
- 控制器：仍为 `v1.0.3`（`versionCode=4`）；本轮未改 App
- 产物：
  - `dist/MioBPF-v1.0.6.zip`，SHA-256 `02227d70f7b668d63451accf36b13988172375baa8106ecb490b6a5752803c18`，27,923,029 B
  - `build/mihomoctl-arm64`，SHA-256 `9b3f48b9665d2251c10f328ca68576f7154744fa9877162d976bd34a7532a035`，7,340,192 B

## 代码改动

- 新增 `mihomoctl/internal/submeta/submeta.go`（及测试）：只读解析 `subscriptions/meta.json` 的 enabled 状态，供 `configx` / `nodesx` 使用，避免导入环。
- `mihomoctl/internal/configx/build.go`：合并后按 meta 过滤 `proxy-providers`，移除 `enabled=false` 的订阅；meta 缺失时不过滤，meta 损坏时报错；不在 meta 中的自定义 provider 保留。
- `mihomoctl/internal/nodesx/index.go`：`Node` 增加 `enabled`；索引全部本地订阅节点。停用订阅节点进入 `nodes` 表但**不进入** PROXY/SMART 的 `members`；provider 节点记录 `provider` 与 `enabled`。
- `mihomoctl/internal/subx/sub.go`：
  - 新增 `Use(p, name)` 与统一 `applyActiveSubsWithOps` 流程；
  - `SetEnabled` / `Use` 统一流程：最后启用保护 → 保存 meta → 补齐所有订阅的源 `proxy-providers` 定义 → 重写 PROXY/SMART 的显式 `use` → 清理 `include-all` / `include-all-providers` → `configx.Build` → 预选节点回退 → `Commit`；
  - 核心运行中执行 stop+start 并输出 `restarted`；核心停止时绝不自动启动；
  - 重启失败回滚 meta/配置/runtime/index/revisions，并尝试恢复旧核心；
  - `sub disable` 仅剩最后一个启用订阅时返回 `last_enabled` / `至少保留 1 个启用订阅`；
  - `UpdateOne` 对停用订阅跳过运行态 provider 热重载；
  - `OpResult` 增加 `restarted` 字段。
- `mihomoctl/internal/cmd/subcmd.go`、`root.go`：增加 `sub use <name>` 与帮助文本；`sub use/enable/disable` 输出 `restarted` 与 `warnings`。
- `module/module.prop`：版本升至 `v1.0.6`。
- 未改 `sub add` / `sub remove` 的现有热重载路径，仍未改控制器 App。

## 真机验收结果

> 验证前设备实际状态：3 个订阅（订阅 A 40 节点、订阅 B 25 节点、订阅 C 51 节点）全部启用，`PROXY.default-selected = TW-台湾 02`，核心运行中，开机自启动为关闭。验证前已备份整个数据目录；验证后已恢复上述源配置与 `meta.json`，核心重新运行。

| 验收点 | 结果 | 证据 |
|---|---|---|
| 停服时执行 `sub use` 不启动核心 | 通过：先 `stop` 确认 `running=false/pid=0`，执行 `sub use 订阅 A` 返回 `restarted:false`；等待 5 秒后仍为 `pid=0/running=false`；runtime 已只剩订阅 A | `23-stop-before-use.json`、`24-stopped-use-A.json`、`25-stopped-after-state.txt` |
| 单选：`sub use 订阅 A` | 通过（核心运行时）：meta 仅该订阅 enabled=true；源 `use` 仅该订阅；runtime 只注册该 provider；核心重启日志只初始化订阅 A provider | `10-initial-use-A.json`、`10b-initial-use-A-start.log`、`27-current-groups-A-only.yaml` |
| 多选：`sub enable 订阅 B` | 通过：A+B 同时启用；runtime provider A+B；nodes-index 116 个节点中 65 个 enabled（A40+B25），PROXY/SMART 成员均只含 A+B；核心重启 | `12-enable-B.json`、`13-enable-B-state.txt`、`14-enable-B-groups.json`、`15-enable-B-nodes.json` |
| 预选节点回退：`sub use 订阅 B` | 通过：原默认节点 `TW-台湾 02` 属订阅 A，切到仅订阅 B后自动回退为 SMART；命令返回告警 `group PROXY: default-selected "TW-台湾 02" no longer exists; fell back to "SMART"`，`mihomo -t` 校验通过；运行态 PROXY/SMART 只含订阅 B 25 节点；核心重启 | `16-use-B-fallback.json`、`17-use-B-state.txt`、`18-use-B-nodes.json`、`19-use-B-groups.json` |
| 最后一个启用订阅保护 | 通过：仅订阅 B启用时执行 `sub disable 订阅 B` 返回 `last_enabled` / `至少保留 1 个启用订阅`；meta、proxy-groups、runtime 哈希与核心 pid 均未变化 | `20-last-enabled-pre-hashes.txt`、`21-last-enabled-error.json`、`22-last-enabled-after.txt` |
| 节点索引包含停用订阅 | 通过：116 个节点全部在索引中；停用 2 个订阅时 `enabled` 分别为 true/false（40/76），停用订阅节点的 `provider` 保留；PROXY/SMART 成员只含启用订阅节点 | `18-use-B-nodes.json`、`26-stopped-nodes.json` |
| 源 `proxy-groups.yaml` 格式 | 通过：只改动 `default-selected` 和 `use` 列表；`proxy-providers` 保留全部订阅定义；注释、缩进（2 空格）、其他字段保持不变，diff 仅涉及这些行 | `27-current-groups-A-only.yaml`、`28-pretest-groups.yaml`、`29-groups-diff.txt` |
| `include-all` 清理 | 当前设备与模块默认配置均无 `include-all` / `include-all-providers`；新流程会删除这两个字段，主机单测覆盖 | `mihomoctl/internal/subx/sub_test.go`、`40-go-test.txt` |
| 停用订阅更新保护 | 已实现（停用时跳过运行态 provider reload）；本轮未单独做真机在线更新回归 | `mihomoctl/internal/subx/sub.go` |

### 主机测试

- `go test ./...`：全部通过（`40-go-test.txt`）。
- `gofmt -l .`：无输出（`41-gofmt.txt`）。
- 新增/扩展测试：`submeta` 读取、`configx` runtime 过滤、`nodesx` 全部订阅节点索引、`subx` 的 `Use`/`Enable`、最后启用保护、回退、重启与回滚测试。

### 恢复后的最终状态

- 模块 `v1.0.6`，控制器 `v1.0.3`（未重装）。
- 3 个订阅全部启用（订阅 A 40 / 订阅 B 25 / 订阅 C 51）。
- `proxy-groups.yaml`、`meta.json` 已恢复为验证前内容，SHA-256 分别为 `2e03c111…`、`3f04704d…`。
- `PROXY.default-selected` 恢复为 `TW-台湾 02`。
- 核心运行中（`pid 19149`，running/reachable）；`cgroup active` 日志正常。
- 开机自启动保持验证前的**关闭**状态（`autostart.enabled=false`）。
- 数据备份保留：`/data/local/tmp/v106-backup/data-20261218-084637.tar.gz`、`/data/local/tmp/v106-pretest/pre-20261218-084851.tar.gz`（权限已收紧为 600，目录 700）。

## 说明与遗留

- App 未改：现有“启用/停用”按钮已走新的后端语义；`sub use` 单选命令目前只能通过命令行执行，现有 App 节点页也不会直接展示停用订阅的节点（虽然已进入 `nodes-index`，需后续加 App 入口）。
- `sub remove` 删除最后一个启用订阅未拦截（按原规格仅拦截 `sub disable`）；如需同样保护需另加规则。
- `include-all` 字段在现状配置中不存在；“删除”由流程中的防御性清理和单元测试覆盖。
- `UpdateOne` 停用订阅跳过热重载的改动已实现，但本轮真机未做对应在线更新用例。
- 未更新 `docs/handover.md` 与 `README.md` 的版本/产物哈希；未执行提交/推送。
