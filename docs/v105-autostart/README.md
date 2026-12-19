# MioBPF v1.0.5 / 控制器 v1.0.3 — 开机自启动开关

- 时间：2026-12-18 08:20–08:37（GMT+8）
- 设备：vivo V2217A（PD2217A），Android 16 / SDK 36，KernelSU，arm64-v8a
- 构建产物：
  - `dist/MioBPF-v1.0.5.zip`，SHA-256 `fa4ff042e17972e2a3002bfa9ac77a827cb924ead7f89248e9746ed97dd67c02`，27,918,112 B
  - `dist/MioBPF-Controller-v1.0.3.apk`，SHA-256 `a1f142e5c97f497c6950bafb1d787f872ca48b16685e260a706d1087db6aa0ec`，12,748,701 B
  - `build/mihomoctl-arm64`，SHA-256 `81f50b151e21b3c4cb4f07ee004bbb2832fbdc7e26e4c0a36e8a8be41a514bfd`，7,340,192 B

## 功能行为

- App 新增开关：**设置 → 核心 → 开机自启动**，默认开启。
- 持久化文件：`/data/adb/mihomo-ebpf/config/autostart.conf`，内容 `on` / `off`；文件缺失或非 `off` 时视为开启。
- 关闭时：`service.sh` 在开机早期读取文件并退出，不启动核心，也不进入巡检循环。
- 切换仅影响下次开机；当前运行中的核心不会被停止。
- 关闭后，`service.sh` 的开机后台巡检、崩溃自动重启不运行；App 内手动“开启服务”仍可正常启动核心并加载 eBPF。（v1.0.22 起：`mihomoctl start/restart` 拉起的常驻 `service.sh --rules-watch` 每个 tick 无条件静默执行 `mihomoctl shared sync`，热点/USB 网卡自动同步不再依赖开机主循环；主循环的其它巡检/崩溃重启仍不运行。）
- 不使用模块的 `disable` 文件；覆盖升级/重启保留该设置。

## 代码改动

- `mihomoctl/internal/paths/paths.go`：新增 `AutostartFile()`。
- `mihomoctl/internal/cmd/autostart.go`（新增）：`autostart` 查询与 `autostart on|off` 写入，原子写文件、默认开启。
- `mihomoctl/internal/cmd/root.go`：注册 `autostart` 命令、补充 usage、`status` 的 `configured.autostart` 输出。
- `mihomoctl/internal/cmd/autostart_test.go`（新增）：默认值、on/off 切换、非法参数、status 输出测试。
- `module/service.sh`：启动早期检查 `config/autostart.conf`，为 `off` 时记录日志并 `exit 0`。
- `module/module.prop`：版本升至 `v1.0.5`。
- `controller/.../core/Models.kt`：`ServiceStatus.autostart`。
- `controller/.../core/ModuleRepository.kt`：解析 `configured.autostart.enabled`，新增 `setAutostart`。
- `controller/.../AppViewModel.kt`：新增 `setAutostart` 动作（busy、提示、状态更新）。
- `controller/.../feature/settings/SettingsScreen.kt`：在“核心”分组增加开关行。
- `controller/app/src/main/res/values/strings.xml`：新增开关标题/说明。
- `controller/app/build.gradle.kts`：`versionCode=4`、`versionName=1.0.3`。
- `build-controller.sh`：`APP_VERSION` 默认值 1.0.3。

## 构建与测试

- `go test ./...`：全部通过（`10-go-test.txt`）；`gofmt -l .` 无输出。
- 控制器 Gradle `test assembleRelease`：BUILD SUCCESSFUL；`FormatTest` 5 项、`ModelsTest` 3 项，共 8 项通过、0 失败；生成 `app-release.apk`。
- 本机无 bash，因此按 `build.sh` / `build-controller.sh` 的等价步骤使用 PowerShell + Go/Gradle 构建；控制器通过 `adb push` + `pm install -r` 安装（最初 `adb install` 挂起，已终止后改用该方式）。

## 真机验证

| 项目 | 结果 | 证据 |
|---|---|---|
| 安装 v1.0.5 后首次启动（无 autostart.conf） | 通过：默认开启，`persisted:false`；核心自动启动（pid 8019），cgroup 正常 | `00-baseline.txt`、`01-after-install-boot.txt` |
| App 显示与切换 | 通过：设置 → 核心可见“开机自启动”开关；截图 `screen-settings.png` 显示开启；App 点击开关后文件 `off`→`on` 变化 | `12-app-switch-off.txt`、`13-app-switch-on.txt`、`screen-settings.png` |
| 关闭后重启 | 通过：`service.log` 记录 `autostart disabled by config/autostart.conf; leaving core stopped`；无核心进程/pid；`status` running=false、pid=0；autostart 仍为 false | `02-autostart-off-before-reboot.txt`、`03-after-reboot-off.txt` |
| 关闭状态下手动启动 | 通过：`mihomoctl start` 成功（pid 11821），status running/reachable，cgroup active；随后可手动 stop | `04-manual-start.json`、`05-manual-start-status.json` |
| 重新开启后重启 | 通过：`autostart on` 写入，重启后核心自动启动（pid 7837），status running/reachable，autostart=true | `06-autostart-on.json`、`07-final-after-on-boot.txt` |
| 配置/订阅保留 | 通过：base/dns/inbound/proxy-groups/rules 五个 YAML SHA-256 与升级前一致；安装前存在的 3 个订阅（订阅 A 40、订阅 B 25、订阅 C 51）均保持启用 | `00-baseline.txt`、`07-final-after-on-boot.txt`、`08-final-state.txt` |
| 版本 | 模块 v1.0.5（versionCode 20261218）；控制器 v1.0.3（versionCode 4） | `08-final-state.txt`、`09-app-version.txt` |

最终设备状态（2026-12-18 08:36）：模块 v1.0.5、控制器 v1.0.3、`autostart on`、核心 pid 7837 运行中、数据面 cgroup。

## 说明与遗留

- 新控制器开关依赖新模块的 `mihomoctl autostart` 命令，模块与 APK 需同步升级；旧模块下新 App 切换会报未知命令。
- 关闭开机自启动后 `service.sh` 直接退出：没有后台巡检/崩溃自动重启，也没有 shared 下联网卡同步；手动启动核心正常。
- 旧产物与旧备份仍保留在 `dist/` 及设备 `/data/local/tmp/`；本次未更新 `docs/handover.md` 与 `README.md` 中的版本/产物哈希，也未提交/推送。
- 截图：`screen-now.png`（仪表盘，核心运行）、`screen-settings.png`（设置中开机自启动开关开启）。
