# v1.0.10 订阅更新交互验证（2026-12-19）

## 改动

- `AppViewModel.UiState` 新增 `updatingIds: Set<String>` 与 `updatingAll: Boolean`；订阅更新不再抢占全局 `busy`。
- 单点更新：只把该 id 加入 `updatingIds`，完成即移除并单独刷新该卡。
- 「全部更新」：拆成 N 个 `sub update <name>` 子进程，`Semaphore(3)` 限流；入口统一 `flushPendingSelection()` 一次；每家完成各自刷新并收圈；结束弹汇总（已更新 x/N，y 个失败）。
- `SubscriptionCard`：更新按钮位置用 Miuix `InfiniteProgressIndicator(18.dp)` + `Crossfade(150ms)` 原地转圈；仅该卡 updating 时禁用编辑/删除；**整卡不置灰**。
- `LazyColumn items(key = { it.name })` 保持既有稳定 key。

## 并发前提（已核实）

`UpdateOne = prepareUpdate（无锁，网络+解析）→ commitUpdate（withLock 仅落盘+提交+PUT）`。N 个子进程并发下载，只有极短的提交段在文件锁上串行，不会退回串行 ~8s。

## 真机验证（vivo V2217A / Android 16 / KernelSU）

- `sub_updating.png`：点「免流云机场」更新后，仅该卡转圈、该卡编辑/删除禁用；其余两卡完全高亮可点。
- `sub_done.png`：更新完成转圈收起，该卡「更新于」09:10→09:21 刷新，其余卡不变。
- `sub_all2.png`：点顶部「全部更新」，顶栏图标与三张卡同时转圈；各卡内容保持可读。
- `sub_all3.png`：完成后全部收圈，三卡「更新于」均刷新到 09:22，节点数同步（水牛云 51→50）；一家走 proxy 回退，功能正常。
- 核心全程 `reachable:true`，`shared mode=both` 未变。

## 构建

- `:app:compileDebugKotlin` + `:app:testDebugUnitTest` 通过；`:app:assembleRelease` 通过；APK 已装真机验证。
