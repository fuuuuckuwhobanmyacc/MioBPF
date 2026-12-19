# v1.0.18 控制器 UI 改版真机验证（2026-12-19）

设备：vivo V2217A / Android 16 / KernelSU，控制器升级到 v1.0.10（versionCode 11）。
本轮为纯 UI / 交互改版，唯一数据层改动是 `MihomoApi.Traffic` 解析 `/connections[].chains`。

## 验证项与截图

| 项 | 结果 | 截图 |
|---|---|---|
| 四页单行顶层大标题（仪表盘/节点/订阅/设置） | 通过：全部左对齐大标题，操作图标同行，切换 Tab 基线一致 | `dash.png`、`nodes2.png`、`subs.png`、`settings.png` |
| 仪表盘 CPU/内存卡去 pid/MB、加粗放大百分比；副标题去掉重复「运行中 ·」 | 通过：仅标题 + 大号加粗百分比；副标题 `已运行 16m` | `dash.png` |
| 设置页移除「状态栏磁贴」入口，清理 `onRequestAddTile` 链 | 通过：通用分组仅 主题/日志/生成诊断包 | `settings2.png` |
| 关于页：MioBPF + 副标题、InfoRow 三行版本、GitHub 仓库行 | 通过 | `settings2.png` |
| 节点页顶栏闪电测速图标，测速中原地转圈（主题色 20dp） | 通过：空闲为 `ic_speed` 闪电；测速中显示指示器 | `nodes.png`、`nodes2.png` |
| 自定义订阅切换栏（主题色柔和底 + 加粗选中，浅灰未选中） | 通过 | `nodes2.png` |
| Smart 卡片副文案 | 通过：手动直选时为 `自动`；切到 Smart 并产生长连接后显示 `KR-韩国 01`（已去 `[机场]` 前缀、只统计含 `Smart · <sub>` 的 chains） | `nodes2.png`、`nodes4.png` |
| 延迟阈值 `<300 绿 / 300–600 橙 / >600 红` | 通过：288 绿、336 橙、844/1598/1621 红 | `nodes2.png` |
| 订阅卡片（方案 A）：标题 + 仅异常徽章、3dp 细进度条、两行摘要（用量·节点数 / 到期天数·更新时间）、右侧两个 36dp 圆形按钮（`↻` 更新 + `⋯` 操作面板） | 通过：三张卡一屏内全部可见，正常状态无徽章；`↻` 更新中原地转圈、容器常驻；`⋯` 弹出 OverlayDialog（编辑 / 复制订阅链接红字删除 / 取消）；复制成功提示「已复制订阅链接」；点卡片主体进入编辑页 | `subs.png`、`sub-updating.png`、`subs-menu.png`、`subs-copied.png` |
| 订阅编辑页改版：顶栏改 `SmallTopAppBar`（仅返回 + 紧凑标题）、去右上 ✓、底部唯一按钮「保存并更新」、输入框中性底色 + 淡占位符、自动更新→更新间隔(关闭置灰)→更新方式 顺序、高级选项默认折叠（点击展开 只包含/排除/自定义请求头） | 通过：折叠/展开两态与编辑态（自动更新开启时更新间隔可点）截图确认 | `editor-collapsed.png`、`editor-expanded.png` |
| 统一延迟 `unified-delay: true`：新装默认写入 `module/defaults/base.yaml`；旧配置由 `mihomoctl init` 幂等补写 | 通过：真机原 `base.yaml` 无该键，运行新 CLI `init` 返回 `unified_delay_added:true`，`config/base.yaml:22` 与 `runtime/config.yaml:214` 均出现 `unified-delay: true`，第二次 `init` 返回 `false`，热重载后核心 `reachable:true` | — |

## 刷入 v1.0.18 模块包验证（真机）

- 安装前：模块 v1.0.16 / App v1.0.9（code 10）/ CLI 已是 `6377ed2b…96ef` / `unified-delay: true` 已存在。
- `ksud module install MioBPF-v1.0.18.zip`：安装日志显示「安装内置控制器 App v1.0.10（code 11）→ 控制器 App 安装完成」；模块升级成功。
- 重启后（`sys.boot_completed=1`）核对：
  - `/data/adb/modules/mihomo-ebpf/module.prop`：`version=v1.0.18` / `versionCode=20261230`；无 `webroot`；`controller/version.txt` 为 1.0.10/11。
  - App：`versionName=1.0.10` / `versionCode=11`（由模块自动升级）。
  - CLI SHA-256 `6377ed2b692f19f6a848a01f66088da732ebff82ba63d8ec6f9b8c72618296ef`。
  - `config/base.yaml:22` 与 `runtime/config.yaml:214` 的 `unified-delay: true` 在覆盖升级后保留。
  - 自启动按既有配置关闭（`autostart.conf`，重启后核心未自动拉起，符合预期）；手动 `mihomoctl start` 后 `pid 8927`、`ebpf hybrid`（local cgroup + shared packet_rewrite）、核心 API `/version` 正常，`g204=204`、`baidu=200`。
  - 关于页截图：`flash-about.png`（控制器 1.0.10 / 模块 v1.0.18 / 核心 alpha-smart-319c9cd-ebpf）。

## 备注

- 打开 `nodes2.png` 前设备处于手动选中节点（TW-台湾 02），Smart 卡片显示 `自动`；测试中临时切到 Smart 组验证副文案，随后已恢复 `PROXY = [免流云机场] TW-台湾 02`。
- 订阅卡片改为方案 A 后：正常状态不显示徽章；到期 ≤7 天橙 / 过期红 / 用量 ≥90% 进度条橙；复制链接用 `ClipData` + `IS_SENSITIVE` 扩展位（Android 13+ 隐藏预览），提示只显示「已复制订阅链接」不回显 URL。
- 订阅编辑页底部唯一按钮「保存并更新」（保存中原地转圈）；新增订阅时 `sub add` 本身会完成首次下载校验。
- 验证过程中真机 CLI 已原子替换为带 `EnsureUnifiedDelayFragment` 的新版本（SHA-256 `6377ed2b692f19f6a848a01f66088da732ebff82ba63d8ec6f9b8c72618296ef`），并执行过 `mihomoctl init`；`PROXY` 已恢复为 `[免流云机场] TW-台湾 02`。
- 尚未重新打包模块 zip / 未升控制器版本 / 未提交推送。
