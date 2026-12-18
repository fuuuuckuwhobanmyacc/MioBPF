# MioBPF v1.0.7 — 订阅单选、无停用验收记录

- 时间：2026-12-18 09:06–09:14（GMT+8）
- 设备：vivo V2217A（PD2217A），Android 16 / SDK 36，KernelSU，arm64-v8a
- 模块：`v1.0.7`（`versionCode=20261219`）
- 控制器：`v1.0.4`（`versionCode=5`）
- 产物：
  - `dist/MioBPF-v1.0.7.zip`，27,920,324 B，SHA-256 `f45a1180e74be32775304470ea2d568b78ea1ccd41551512d0ac5bfa6a854057`
  - `dist/MioBPF-Controller-v1.0.4.apk`，12,748,313 B，SHA-256 `36510ab2c9c13faf6fed7e182e639cce2ff1bc579c6c69cf53365a88498633b6`
  - `build/mihomoctl-arm64`，7,340,192 B，SHA-256 `0669addc1e05b739263c9e754c8237eb7e117278e871a7408689a435ee8ddf9a`

## 代码改动

### 后端 / CLI

- `mihomoctl/internal/subx/sub.go`
  - `sub use <name>` 与 `sub enable <name>` 统一为“切换为该唯一启用订阅”。
  - 移除 `sub disable`、多选启用语义和“最后启用保护”。
  - `Add`：添加前有 0 个订阅时，新订阅自动启用；已有订阅时，新订阅默认不启用。源 `proxy-providers` 仍保留所有订阅定义，runtime 继续按 `enabled` 过滤。
  - `Remove`：删除后只剩 1 个订阅且未启用时，自动启用它；删除当前启用订阅且还剩多个时，不自动替用户选择。
  - 组同步在 0 个启用订阅时保持 SMART 的 `REJECT` 占位，不静默回退 DIRECT。
- `mihomoctl/internal/cmd/subcmd.go`、`root.go`：移除 `sub disable`；`sub use` / `sub enable` 走同一切换逻辑；帮助文本更新。
- 单测：`mihomoctl/internal/subx/sub_test.go` 更新为覆盖单选切换、首个/后续新增默认状态、删除后唯一订阅自动启用、无启用时 SMART 占位等。

### App

- `ModuleRepository.kt`：新增 `subUse(name)`（`mihomoctl sub use`），删除 `subSetEnabled`。
- `AppViewModel.kt`：
  - “启用”操作改为 `useSubscription(name)` → `sub use`，成功后刷新状态、订阅列表和节点列表。
  - 新增订阅时按 `subscription.enabled` 给出“已添加”或“未启用，点击启用后切换”的提示。
  - 加载订阅时若只有一个订阅且未启用，自动启用一次（历史遗留状态自愈）。
- `SubscriptionsScreen.kt`：未启用显示“启用”，已启用显示“使用中”（不可点击），不再提供“停用”。
- `strings.xml`：未启用状态由“已停用”改为“未启用”，移除停用按钮文案。
- 控制器版本升至 `1.0.4`（`versionCode=5`）。

## 真机验收

### App 订阅页与切换

基线：3 个订阅，仅订阅 C启用，`PROXY.default-selected=SMART`，核心运行。

- 订阅页每个未启用订阅只显示“启用”，已启用订阅显示“使用中”且禁用按钮，没有“停用”按钮：`screen-subs.png`。
- 点“订阅 A”的“启用”后：
  - `sub list` 只有订阅 A enabled=true，订阅 B、订阅 C变为 false；
  - 核心重启（pid 10229 → 14124）；
  - App 显示“已切换到订阅 订阅 A”，其余订阅显示“启用”；
  - 节点页显示 `PROXY (40)`、`SMART (40)`，只包含订阅 A节点；
  - 证据：`screen-subs-after-click.png`、`03-switch-to-A-state.txt`、`screen-nodes-after-switch.png`。
- 点“订阅 C”的“启用”后，`sub list` 仅订阅 C enabled=true，核心再次重启；节点页显示 `PROXY (51)`、`SMART (51)`，只包含订阅 C节点。最终重新检查时设备已回到“订阅 C唯一启用、SMART、核心运行”（最终截图见 `screen-final.png`、`screen-final-nodes.png`）。
- `sub disable` 在 CLI 中已不存在，返回 `unknown sub subcommand "disable"`（`06-final-state.txt`）。

### 新增 / 删除默认规则（隔离数据根）

通过环境变量把 `mihomoctl` 指向独立的 data/runtime 目录，不触碰生产配置，测试输出见 `05-isolated-test.txt`：

- 空列表添加 `sub_a`：`enabled=true`；
- 已有订阅时添加 `sub_b`：`enabled=false`；
- `sub use sub_b`：切换后仅 `sub_b` 启用；
- 删除唯一启用订阅之外的最后一个订阅场景：删除 `sub_b` 后只剩 `sub_a`，自动变为 `enabled=true`；
- 再添加并切换到中间订阅后删除它，剩余两个订阅均保持 `enabled=false`（不自动替用户选择），`mihomoctl merge` 校验通过；
- `sub disable` 返回未知子命令。

### 主机检查

- `go test ./...` 全部通过（`08-go-test.txt`）；
- `gofmt -l .` 无输出（`09-gofmt.txt`）；
- 控制器 `gradle test` 与 `assembleRelease` 成功（`10-controller-test.txt`）。

## 最终设备状态

- 模块 `v1.0.7`，控制器 `v1.0.4`。
- 3 个订阅：订阅 A、订阅 B、订阅 C；仅订阅 C启用。
- `PROXY.default-selected=SMART`，核心运行中。
- 源 `proxy-groups.yaml`、`subscriptions/meta.json`、`autostart.conf` 的 SHA-256 与验证前完全一致：
  - `65ad979a56165ce4b6bfe42806362bdfaf0d115e7c388046dde9060818e0f441`
  - `3570ea1b823d07cbbf8daef95ee5c132194e5d1639b2c4aa2f5cf06912d3980a`
  - `b470b84cf0cd3189e10615bffea7d5cbd9f61134ba1c2cfd513ddd45b776a5f6`
- 开机自启动保持关闭（验证前设置）。
- 数据备份保留：`/data/local/tmp/v107-pretest/pre-20261218-090855.tar.gz`（目录 700，文件 600）。

## 证据文件

```text
00-baseline.txt                     验证前状态
01-baseline-hashes.txt              验证前哈希
01-baseline-groups.yaml             验证前 proxy-groups 片段
02-after-install-boot.txt           刷入 v1.0.7 + 控制器 v1.0.4 后状态
03-switch-to-A-state.txt            切换到订阅 A后的后端状态
04-switch-back-state.txt            切回订阅 C后的后端状态
05-isolated-test.txt                隔离数据根的新增/删除/切换测试
06-final-state.txt                  最终设备状态（含 disable 已移除验证）
07-final-hashes.txt                 最终哈希
08-go-test.txt                      Go 测试
09-gofmt.txt                        gofmt
10-controller-test.txt              控制器测试
11-artifacts-sha256.txt             产物哈希
screen-subs.png                     基线订阅页（无停用）
screen-subs-after-click.png         点击启用订阅 A后的订阅页
screen-nodes-after-switch.png       切换后节点页（只显示订阅 A 40 个节点）
screen-subs-back.png                切回订阅 C后的订阅页
screen-final.png                    最终订阅页（订阅 C使用中，无停用）
screen-final-nodes.png              最终节点页（只显示订阅 C 51 个节点）
screen-now.png                      验证中设备手动切到订阅 A/固定 TW-台湾 02 时的页面
screen-nodes-back.png               上述手动切换期间的节点页
```

## 说明

- 验证过程中设备上出现过手动切换（订阅 A、`TW-台湾 02`）；最终检查时已回到验证前的“订阅 C唯一启用 + SMART”状态，源配置与 meta 哈希一致。
- 新增/删除的默认规则通过隔离数据根验证；App 的新增对话框本身未单独做 UI 点击测试，但 App 与验证使用同一个 `mihomoctl sub add/remove` 实现。
- 当前设备在新版本安装前只有 1 个启用订阅；若历史数据已存在多个启用订阅，新代码不再产生多启用，但未自动猜测保留哪一个。
- 旧版 `sub enable/disable` 多选能力已按本次要求移除；新的启用入口为 `sub use` / `sub enable`（两者都是单选切换）。
- 本轮未执行 git 提交，也未更新 `docs/handover.md` 或旧的 `README.md` 版本信息。
