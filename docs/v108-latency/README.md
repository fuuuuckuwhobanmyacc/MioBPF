# MioBPF v1.0.8 — 切换延迟优化与移除模块 WebUI

- 时间：2026-12-18 09:18–09:25（GMT+8）
- 设备：vivo V2217A（PD2217A），Android 16 / SDK 36，KernelSU，arm64-v8a
- 模块：`v1.0.8`（`versionCode=20261220`）
- 控制器：保持 `v1.0.4`（本次未改 App）
- 产物：`dist/MioBPF-v1.0.8.zip`，27,916,849 B，SHA-256 `1273cfc4777a003e0c80302f76c41d06232274a363be7f18973a5f99020e6a08`
- 构建的 `mihomoctl-arm64`：7,340,192 B，SHA-256 `f0467b74d860c7d4d7c7d9ff1649ea2af6d8d9f4c342ab57a55ea375a4e1ece7`

## 延迟优化

### 根因

切换订阅的延迟主要来自重复的完整配置校验。`configx.Build` 内的 `mihomo -t` 实测约 1.0 秒/次：

- `sub use` 切换前先做一次完整 Build（必需）。
- PROXY 预选节点失效时，`applySelectFallbacks` 后还会再做一次完整 Build（可避免，原本只是字段级回退）。
- 核心启动后，`proc.Start` 为了计算生效状态里的 `shared_state`，又做一次完整 Build（可避免）。
- 核心停/启本身约 0.2 秒；`status`/`sub list`/`nodes list` 约 40–70 毫秒/次，不是主因。

### 改动

- `mihomoctl/internal/proc/proc.go`：`Start` 成功后读取共享状态改用 `configx.BuildFast`，不再重复跑 `mihomo -t`。
- `mihomoctl/internal/subx/sub.go`：首次完整 Build 已校验通过后，`applySelectFallbacks` 仅改 `default-selected` 的回退重建改用 `configx.BuildFast`；覆盖 `Use`、`Add`、`Remove`、`UpdateOne` 的回退分支。
- `mihomoctl/internal/subx/sub_test.go`：新增回退路径只用一次完整 Build 的单测。
- 仍保留：切换前一次完整校验、核心运行中 stop+start、启动失败回滚、停止状态不启动核心。

### 真机对比

相同场景：当前订阅为订阅 C，PROXY 预选 `[Hy2]美国-11|IPV6`，切换到订阅 A（预选节点失效，回退 SMART）。

| 版本 | 耗时 |
|---|---|
| v1.0.7（优化前） | 3948 ms |
| v1.0.8（优化后） | 2131 ms |

- 两次都是同一个命令：`mihomoctl sub use 订阅 A`。
- 计时包含 `adb shell` / `su` 开销，不包含 App 自己的刷新渲染；两次都返回 `restarted=true` 和相同的回退告警。
- 剩余的主要成本是一次必需的 `mihomo -t` 完整校验和核心重启；如还要继续压缩，只剩跳过首次校验或改成热重载，会牺牲现有的安全语义，本次未做。

## 移除模块 WebUI

- 删除 `module/webroot/index.html`；模块源目录、构建包和安装目录均无 `webroot`。
- `module/customize.sh` 增加覆盖安装时清理残留 `webroot` 的语句。
- 清理 `README.md`、`docs/handover.md`、`docs/v106-subs/README.md` 中的 WebUI/`webroot` 描述。
- v1.0.8 安装包内无 `webroot`/`webui` 条目；重启后 `/data/adb/modules/mihomo-ebpf/webroot` 不存在（`WEBROOT_ABSENT`）。
- 历史 `dist` 旧版本压缩包未删除；新包起不再包含 WebUI。

## 测试与最终状态

- `go test ./...` 通过，`gofmt -l .` 无输出。
- 最终设备状态：
  - 模块 `v1.0.8`，控制器 `v1.0.4`；
  - 3 个订阅，仅订阅 C启用；
  - `PROXY.default-selected = [Hy2]美国-11|IPV6`；
  - 核心运行中；
  - 开机自启动保持关闭；
  - `proxy-groups.yaml`、`subscriptions/meta.json`、`autostart.conf` 哈希与测试前一致。
- 验证期间为了测量做过切换，结束后已从备份恢复；测量前后哈希见 `01-pretest-hashes.txt` 与 `12-final-check.txt`。
- 备份保留：`/data/local/tmp/v108-pretest/pre-20261218-092129.tar.gz`（目录 700、文件 600）。

## 证据

```text
00-before-state.txt         优化前设备状态（v1.0.7）
01-pretest-hashes.txt       测试前配置哈希
02-before-switch-output.txt 优化前 sub use 输出
03-after-before-restore.txt 优化前测量后恢复状态
04-after-install-boot.txt   安装 v1.0.8 并重启后的状态（无 webroot）
05-start-core.json          启动核心结果
06-after-switch-output.txt  优化后 sub use 输出
07-final-state.txt          本轮最终状态（v1.0.8）
08-go-test.txt              Go 测试
09-gofmt.txt                gofmt
10-latency-summary.txt      前后延迟对比摘要
11-artifacts-sha256.txt     产物哈希
12-final-check.txt          最终状态复核
```
