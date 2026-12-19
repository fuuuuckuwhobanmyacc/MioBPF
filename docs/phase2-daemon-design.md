# 阶段 2 daemon 设计基线（UDS + SO_PEERCRED）

状态：step 1（`69cbeed`）、step 2a（`b665600`）只读切片、step 2b 内置 RPC/写白名单与 step 2c
接入 `service.sh`/Android `DaemonClient` 均已实现（`feat/daemon-uds`）。本文固定 **帧协议**、
**读写锁分离** 与接入方式。

Step 2a（第 4 节）：`Dispatch(args, stdin)` 显式 stdin、帧编解码与长度先校验、`packages.list`
认证与冷却重读、`SO_PEERCRED`（`SyscallConn().Control`）、32 连接上限、`meta.version` 与只读
`exec` 白名单。Step 2b（第 5 节）：`api.request` / `logs.tail` / `file.read` 与写命令白名单，
以及 `autostart`/`rules auto-update`/`init` 的 `LockFile` 补齐。Step 2c（第 6 节）：`delay`
白名单、daemon 常驻 supervisor、`DaemonClient.kt` 与 `ModuleRepository`/`MihomoApi` 迁移（保留
RootShell fallback）。

## 0. Step 1 已完成的铺垫

- `cmd.Run(args) int` 仍是唯一 CLI 入口：无参数时打印 usage 到 stderr 并返回 2；`__logpipe` 仍只由
  `Run` 分派给 `runLogPipe`（它是长连接的 stdin→日志管道，不是 RPC 命令）。
- `cmd.Dispatch(args) (any, error)` 统一路由所有普通子命令，**不写 stdout/stderr**，也不调用
  `os.Exit`。`help` 返回纯文本类型 `cmd.HelpResult`，`version` 返回普通 JSON 值。
- （step 2a 更新）签名改为 `Dispatch(args []string, stdin io.Reader)`；`Run` 传 `os.Stdin`，
  daemon 传请求里的 `params.stdin`，`sub add/edit --headers-stdin` 不再读全局 `os.Stdin`。
- `printResult(out, val, err)` 是唯一的 CLI 打印层，保留原有文本/JSON 输出和退出码；
  `writeJSON` 接受 `io.Writer`。
- 错误分类共享：`cmd.PartialValue(err)` 取出 partialFailure 的载荷；`cmd.ErrorInfo(err)` 返回
  `(code, message, exit)`；daemon 的 `exec` 用它们得到与 CLI 一致的 error 对象，**不需要解析 CLI
  的 stdout 文本**。
- daemon 的输入是结构化 `argv`（不含二进制路径）；示例：`["status"]`、`["mode","rule"]`。

## 1. 传输与认证

- Linux **抽象 Unix 域流套接字**：名称 `@miobpf_ctl`（地址为 `\x00miobpf_ctl`）。仅允许
  `SOCK_STREAM`，由 root daemon `listen/accept`。
- `MIHOMO_DAEMON_SOCK` 可覆盖地址，供测试/调试：`@` 开头仍为抽象套接字，否则为文件系统路径
  （目录与文件权限 0700/0600）。仅在 daemon 启动和客户端建连时读取，不能由单个请求改写。
- **一条连接 = 一个请求 = 一个响应**，响应写完（或出错）即关闭；v1 不做多路复用、流式分块。
  `id` 只用于回显/排错。
- 每个连接启动后、读任何请求字节之前校验 `SO_PEERCRED`（`x/sys/unix.GetsockoptUcred`）：
  - 放行 `UID == 0`，或来自 `/data/system/packages.list` 中 `com.miobpf.manager` 的 UID（按
    `packages.list` 的 mtime 缓存；未命中/文件变化时重读，失败负缓存至少冷却 2 秒；解析失败绝不
    当成放行）。
  - 未命中直接关闭连接，不回任何帧（不泄露细节）；日志限速。
  - 白名单建立包列表的读取在锁内完成；缓存用互斥保护，避免多连接并发解析。
- 连接上限 32 个在处理中；超限直接关闭新连接。每个连接读取 header+body 共 5 秒 deadline，写响应
  15 秒 deadline。**命令执行本身不被帧 deadline 截断**：客户端超时断开后服务器仍会把变更型命令
  执行完，只是丢弃响应；客户端靠重新 `status` 收敛（与 1A RootShell 约定一致）。

## 2. 帧格式 v1

```
+----------------+------------------------------+
| uint32 BE (N)  | N bytes UTF-8 JSON object    |
+----------------+------------------------------+
```

- `1 <= N <= MaxFrame`，**`MaxFrame = 8 MiB`**（请求和响应同一上限）；0、超限、截断、非 JSON 对象
  → 能回则回 `bad_frame` / `bad_json`，否则直接关闭；超限回 `frame_too_large` 后关闭。
- JSON 对象未知字段忽略（前向兼容）；`v` 缺失或不等于 1 → `unsupported_version`。
- 响应序列化后超过 `MaxFrame`：丢弃结果，发一个小的
  `{"v":1,"id":...,"ok":false,"error":{"code":"response_too_large",...}}` 后关闭。
- 响应/请求共用同一信封；`id` 为可选字符串（最多 64 字节），原样回显；非字符串或过长视作
  `bad_params`。

### 2.1 请求

```json
{"v":1,"id":"c-1","method":"exec","params":{"argv":["status"],"stdin":null}}
```

| method | params | result（成功时） |
|---|---|---|
| `exec` | `argv`: 非空字符串数组（不含 `mihomoctl` 二进制名）；`stdin`: 可选字符串 | `cmd.Dispatch(argv)` 返回的 JSON 值（与 CLI 打印的值一致） |
| `meta.version` | 无 | `{"protocol":1,"version":"<cmd.Version>","pid":<daemon pid>}` |
| `api.request` | `method`: `GET` 或 `PUT`；`path`: 以 `/` 开头的 controller 路径；`body`: 可选字符串；`timeout_ms`: 可选，默认 5000，范围 100..15000 | `{"status":<HTTP status>,"body":"<响应文本>"}` |
| `logs.tail` | `target`: `core` / `service`；`lines`: 1..2000（默认 400） | `{"text":"<tail 文本>"}` |
| `file.read` | `path`: 绝对路径（必须命中白名单） | `{"text":"<文本>"}` |
| `metrics.proc` | `pid`: 当前核心 pid（必须等于 pid 文件记录的运行中核心） | `{"ticks":<utime+stime>,"rss_kb":<VmRSS>,"total_kb":<MemTotal>}` |

**方法限制**：

- `exec`: 显式 argv 白名单，默认拒绝。初始集合以控制器当前实际调用为准：
  `status/start/stop/restart/reload/mode/shared/autostart/nodes/sub/rules/core/delay/smart/apps/probe/diagnose`。
  `init/merge/cleanup/oplus-gms/help/__logpipe` 不开放给 App；`diagnose` 只允许默认输出路径（不带
  `--out` 任意路径）。白名单同时校验参数形态：例如 `shared status|mode|sync`、`sub` 的合法子命令
  等；不匹配 → `not_allowed`（未知命令仍是 `usage` 错误，由 `ErrorInfo` 给出）。
  `--headers-stdin` 所需的输入走 `params.stdin`；整个帧受 8 MiB 限制。
- `api.request`: 目标固定为本机 loopback controller `http://127.0.0.1:9090`；`path` 不得含
  `://`、空白或 CR/LF 且解析后的 host 必须仍是该固定 endpoint；**secret 由 daemon 用
  `configx.ControllerInfo`/`ControllerFromDisk` 读出并注入，永不下发到 App**。401 时强制从当前
  配置重读 secret 并重试一次；`timeout_ms` 只限制该 HTTP 请求，不经过任何命令写锁。响应 body
  上限 4 MiB。
- `file.read` 白名单仅两个形态：`/data/adb/modules/mihomo-ebpf/module.prop`，以及
  `/data/adb/mihomo-ebpf/data/logs/diagnose-*.json`（basename 必须匹配该模式；目标必须是常规文件；
  经 `EvalSymlinks` 后的规范化路径必须仍命中白名单，符号链接逃逸/`..` 越界被拒绝）。最多返回
  2 MiB，超限 `file_too_large`。其他路径 → `not_allowed`。
- `logs.tail` 只允许 `core` / `service` 两个固定日志文件，`lines` 1..2000、字节上限 1 MiB，
  复用 `fsx.TailFile`；不执行 shell，不持有写锁。

### 2.2 响应

成功：

```json
{"v":1,"id":"c-1","ok":true,"result":{"ok":true,"running":true}}
```

命令失败（`cmd.ErrorInfo` 的 code/message，语义与 CLI 的 `{"ok":false,"error":{...}}` 一致；
`exec` 的结果本身仍带它自己的 `ok` 字段）：

```json
{"v":1,"id":"c-1","ok":false,"error":{"code":"not_found","message":"..."}}
```

部分成功（`cmd.PartialValue` 命中时，例如 `sub update all`）：`ok:false`，错误码固定
`partial_failure`，**同时带 `result`**（即 CLI 打印的 partial 载荷，保留 `updated`/`failed` 等字段）：

```json
{"v":1,"id":"c-1","ok":false,"error":{"code":"partial_failure","message":"one or more items failed"},
 "result":{"ok":false,"failed":1,"updated":[],"total":2}}
```

RPC 层错误码（不走 `ErrorInfo`）：`bad_frame`、`frame_too_large`、`bad_json`、`bad_params`、
`unsupported_version`、`unsupported_method`、`not_allowed`、`response_too_large`、`internal`。
`exec` 的命令错误码/消息直接用 `cmd.ErrorInfo(err)`；`ok` 的语义是"本次 RPC 的命令结果是否
成功"，与 App 现有的 `RootShell.CmdResult` 对齐；客户端构造 `CmdResult` 只需读信封字段，
不再扫描 stdout。

## 3. 读写锁分离（并发规则）

### 3.1 结论

**不引入 daemon 全局串行锁，也不引入包住整个命令的全局 `sync.RWMutex`。** 规则是：

- **读/查询类 RPC 不获取任何命令写锁**，始终与写操作并发执行。它们依赖现有文件的原子替换
  （`fsx.AtomicWriteFile` / rename）读取"旧或新"的完整快照，容忍短暂不一致（例如 merge 进行中
  可能短暂看到 `fragments_changed_since_merge=true`）；不得等待写锁而阻塞。对外承诺是**最终
  一致，读不阻塞**。
- **写类命令沿用命令内部已有的细粒度锁**：`cmd.withLock` / `fsx.AcquireLock(p.LockFile())`
  （配置/订阅/规则/运行时提交）、`p.ServiceLock`（`proc.Start/Stop/RestartIfNotStopped`）、
  `p.RulesAutoLock`（规则自动更新）。daemon 只在每个连接 goroutine 里调用 `Dispatch(args)`，
  不额外加锁、不延迟加锁、不跨请求持锁。
- **长时间的等待/网络阶段不得持有配置写锁**：模式沿用 `sub update`/`rules update --if-due`：
  下载、校验、健康检查等外部等待放锁外，拿到锁后复查状态再提交。既有命令中 `core update`、
  `core rollback`、手工 `rules update` 目前在 `p.LockFile()` 内做网络/健康等待（既有行为）：
  - 它们**不会阻塞读查询/状态磁贴/`api.request`**（这些不取 `LockFile`），`proc.Stop` 也不取
    `LockFile`（只取 `ServiceLock`）；
  - 但其它写命令（如 `mode`、`nodes preselect`）在此期间可能等待 5 秒后报占用（与 CLI 并发
    时完全一致）。在 App 切到 daemon 的写路径之前，需要先把这些长操作移出 `LockFile`（或第一版
    先不把 `core update`/`core rollback`/手工 `rules update` 放进 App 白名单），**不得用全局锁
    掩盖**。
- 读写分类（daemon 侧按 argv 判断，单测固定）：

| 类别 | 命令（按子命令/参数形态） | 锁 |
|---|---|---|
| 只读/查询（无锁，可与任何操作并发） | `status`、`probe`、`version`、`mode`（无参数）、`autostart`（无参数）、`shared status`、`nodes list`、`sub list/get/current`、`rules list`、`core status`、`apps list`、`diagnose`（仅读+写新诊断文件，无命令锁）、`logs.tail`、`file.read`、`meta.version` | 不取命令锁 |
| 内核 API 转发/控制（无锁） | `delay group|proxy`、`smart weights|flush`、`api.request` | 不取命令锁（只与 mihomo HTTP API 交互） |
| 配置/运行时写（内部 `p.LockFile()`） | `mode <x>`、`shared mode <x>`、`shared sync`、`nodes preselect`、`sub add/edit/update/remove`、`rules update`、`apps set/remove`、`reload`、`merge` | 命令内部细粒度锁 |
| 生命周期（内部 `p.ServiceLock`） | `start`、`stop`、`restart` | 命令内部锁；彼此串行属预期 |
| 核心更新（现有 `p.LockFile()`，待拆分） | `core update`、`core rollback` | 现状整段持锁；见上，不改读路径 |
| 写（step 2b 已补 `LockFile`） | `autostart on|off`、`rules auto-update on|off`、`init`（安装期，不在 daemon 白名单） | 已在命令内部用 `withLock` 补锁；不加 daemon 全局锁 |

- 写写冲突：沿用现有锁语义（`AcquireLock` 等最多 5 秒后报占用/`another mihomoctl operation
  holds ...`）；**不要**给 daemon 增加"先等全局锁再进入 Dispatch"的入口，也不要让读操作为了
  "完整快照"去拿 `LockFile`。
- `Dispatch` 并发前提：所有包级可变缓存必须已同步。当前已确认：`configx.CoreVersion` 缓存有
  `sync.RWMutex`；`httpc` 证书池是 `sync.Once`；`apppolicy` resolver 有互斥；新增全局状态一律
  加锁或改为每请求局部。上线前跑 `go test -race`（可用平台）并给锁分类表加测试。
- 连接断开/客户端超时不取消已开始的写操作（同上）；`stop` 在 `start` 正持有 `ServiceLock`
  时仍会按现有语义等待，这属于生命周期操作之间的串行，不是读查询被阻塞。

### 3.2 Step 1 的边界

本步只落实 `Dispatch`/打印拆分和本文协议/锁决策；未新增 daemon 包、未改 `service.sh`、未改 App。
后续实现必须按本文：`exec` 白名单、peercred 先于读取、帧上限、partial 响应、只读无锁。

## 4. Step 2a 只读切片落地记录

- **stdin**：`Dispatch(args, stdin)`、`cmdSub(args, stdin)`、`parseHeadersFlags(a, stdin)`；
  显式 nil + `--headers-stdin` 返回 usage 错误。并发 RPC 只通过 `params.stdin` 传数据，不能使用
  `--headers-file`（该 flag 在写路径开放时从 daemon 白名单拒绝；CLI 行为不变）。
- **认证**（`internal/daemon/auth.go`）：仅接受 `fields[0] == "com.miobpf.manager"` 且
  `fields[1]` 为合法整数、且 **`appId >= 10000`** 的行；UID 0 或 `uid == appId` 或
  `uid >= 100000 && uid%100000 == appId` 放行。`packages.list` 按 mtime+size 缓存；
  UID 未命中时最多每 2 秒强制重读一次（冷却防止连接风暴刷盘）；读取/解析失败 fail-closed。
  `MIHOMO_PACKAGES_LIST` 可指向测试 fixture。
- **SO_PEERCRED**：在 accepted `*net.UnixConn` 上用 `SyscallConn().Control(...)` +
  `unix.GetsockoptUcred(fd, SOL_SOCKET, SO_PEERCRED)` 读取；**不使用 `UnixConn.File()`**
  （dup 会把 fd 切到阻塞模式，影响 netpoller/deadline）。认证在读取任何请求字节前完成。
- **帧**（`proto.go`）：`ReadFrame` 先 `io.ReadFull` 4 字节，判断 `n == 0`（`bad_frame`）或
  `n > MaxFrame`（`frame_too_large`）后才 `make([]byte, n)`；`MaxFrame = 8 MiB`。
  读 header+body 共 5s deadline；正常响应写 15s deadline；`frame_too_large` 等协议错误的
  错误帧使用 **1s** 短写 deadline。响应序列化超过 `MaxFrame` 时回小的 `response_too_large` 错误帧。
- **并发限制**：`Server.sem` 为容量 `MaxConns = 32` 的通道；满时 accept 后立即关闭新连接。
  每条连接一个 goroutine；上下文取消关闭 listener 并等待 handler 退出。
- **方法**（step 2a）：只实现 `meta.version` 与只读 `exec`。`exec` 白名单只接受精确只读形态：
  `status|probe|version|mode|autostart`（无参数）、`nodes list`、`sub list|get|current`、
  `rules list|auto-update`（无参数）、`core status`、`apps list`、`shared status|mode`；
  其余（含全部写命令、`diagnose`、`delay`、`smart`、`daemon`、`help`、`__logpipe`）→ `not_allowed`。
- **CLI 测试入口**：`mihomoctl daemon run [--socket ADDR] [--packages-list PATH]`、
  `mihomoctl daemon ping`、`mihomoctl daemon exec -- <argv...>`（后两者为手测/排障客户端，
  不经过 Dispatch 白名单，也不在 App 的 RPC 白名单中）。
- **真机验证（OnePlus PKG110 / Android 17 / KernelSU / SELinux Enforcing）**：
  daemon `u:r:ksu:s0`，App `u:r:untrusted_app:s0:c41,c256,c512,c768`；
  以 App UID（packages.list `10041`）连接 `@miobpf_ctl` 成功：`meta.version`、`exec status`
  均 `ok:true`；`exec stop` 返回 `not_allowed`；shell UID 2000 连接被关闭（无响应）；
  logcat 中无相关 `avc: denied`。该机的 untrusted_app→ksu 抽象 socket connectto 可直接通过；
  若其它 ROM 出现拒绝，再按 `sepolicy.rule` 补对应 domain 的 `unix_stream_socket connectto`。
- **清理**：临时 App 端探测 Activity 仅存在于临时 APK，验证后已删除并重新安装干净 1A APK；
  daemon 测试进程与 `/data/local/tmp/phase2a` 已删除，模块目录仍为 1A 二进制。

## 5. Step 2b 实现记录（内置 RPC、写白名单、补锁）

- **内置 RPC**（`api.go` / `logs.go`）：
  - `api.request`: 固定 `http://127.0.0.1:9090`（测试可替换的内部变量，生产常量不变）；仅 `GET`/`PUT`，
    path 必须 `/` 开头、无空白/CRLF，`url.Parse(base+path)` 的 host 必须等于 base host；`body`
    可选、timeout_ms 100..15000（默认 5000，总预算）；secret 从 `configx.ControllerFromDisk`
    （runtime → base）读出，`Authorization: Bearer …` 注入；401 时强制重读 `ControllerFromDisk`
    并重试一次；`body` 读取上限 4 MiB；网络/超时错误 → `api_error`，超大 → `response_too_large`。
    结果 `{"status":<int>,"body":"<text>"}` 即使 HTTP 4xx/5xx 也是 RPC `ok:true`。
  - `logs.tail`: 只允许 `core`/`service`；lines 默认 400，1..2000；`fsx.TailFile(path, lines, 1 MiB)`；
    结果 `{"text":"..."}`。
  - `file.read`: `module.prop` + `logs/diagnose-*.json` 白名单；`Lstat` 拒绝符号链接目标、要求常规
    文件；`EvalSymlinks` 后必须命中允许目录/精确 module.prop；先 `Stat` 大小，>2 MiB →
    `file_too_large`；读用 `LimitReader(max+1)` 防 TOCTOU；结果 `{"text":"..."}`。
- **写命令白名单**（`execAllowed`，显式、默认拒绝）：
  - `status|probe|version`（无参）、`start|restart`（无参或 `--timeout 1..120`）、`stop|reload`
    （无参）、`mode [rule|global|direct]`、`autostart [on|off]`、`shared status|mode [local|shared|both]`、
    `nodes list`、`nodes preselect PROXY <node>`、`sub list|get|current`、
    `sub add|edit|update|remove`（任意参数中含 `--headers-file`/`--headers-file=…` → not_allowed）、
    `rules list`、`rules update …`、`rules auto-update [on|off]`、`core status|update …|rollback`、
    `apps list|set …|remove …`、`diagnose`（无参，拒绝 `--out`）。
  - 仍拒绝：`init`、`merge`、`cleanup`、`help`、`__logpipe`、`daemon`、`smart`、`oplus-gms`、
    `shared sync` 及任何未列出的 argv 形态。`delay` 在 step 2c 加入（见第 6 节）；`smart` 仍未放行。
  - `--headers-stdin` 在 `handleExec` 中要求 `params.stdin` 非 nil，否则 `bad_params`；`Dispatch`
    对 nil reader 仍有 usage 兜底。`params.stdin` 来自帧内 JSON 字符串，绝不读 daemon 的 stdin。
- **补锁**：`cmdAutostart` 写分支、`cmdRules` 的 `auto-update on|off` 写分支、`cmdInit`
    整体（拆出 `cmdInitLocked` 后由 `withLock(p)` 包裹）都在命令内部获取 `p.LockFile()`；
    读分支不加锁。既有长持锁（`corex.Update/Rollback`、手工 `rulesx.updateOne` 网络/健康等待）
    暂未拆分，写写竞争仍按 CLI 语义；读/状态/`api.request` 不受影响。**App 切换前需再评估。**
- 测试：`api_test.go`（401 改密重试一次、secret 注入顺序、method/path/timeout 校验）、
  `builtins_test.go`（logs 行/字节限制与 target 枚举、file.read 白名单/穿越/symlink/大小）、
  `server_test.go`（2b 白名单表、写命令 now allowed 策略、headers-file 拒绝、缺 stdin → bad_params）。

## 6. Step 2c：service.sh 常驻 + Android DaemonClient 接入

### 6.1 Go 白名单
- `execAllowed` 加入 `delay`：仅 `delay group|proxy <target>`（3 个 argv）或
  `delay group|proxy <target> --timeout <正整数>`（5 个 argv）；其余 `delay` 形式仍拒绝。
  `smart` 尚未放行（按需再议）。

### 6.2 service.sh 生命周期 / uninstall
- `service.sh` 在 `--rules-watch` 分支与 autostart.conf 判断**之前**调用 `ensure_daemon`；
  即使 autostart=off、service.sh 主循环退出，daemon 仍保持常驻，App 可免 Root 启停核心。
- supervisor：`$RT/daemon-watch.lock/pid` 是 detached 子 shell 的 PID（原子 mkdir + PID 存活检查防
  重复）；子 shell 内 `trap '' HUP`、stdio 全部重定向 `/dev/null`；循环启动 `$CTL daemon run`，
  写 `$RT/daemon.pid`，`wait` 后按 `1→2→4→…→30s` 封顶退避重启；daemon 自身监听抽象 socket，
  第二实例 bind 失败自动退出（binding 即单实例保护）。
- `--rules-watch` 逻辑没有迁移，`cmdStart` 的 `spawnRulesWatch` 保留，不产生双 watcher。
- `uninstall.sh` 先 kill supervisor（防止重生），再 kill `$RT/daemon.pid`，之后才执行原有
  dns-guard disable / mihomoctl stop 等清理，避免卸载后 daemon 被重新拉起。
- 旧版部署无这些 pid 文件时 uninstall 为 no-op。

### 6.3 Android DaemonClient / Repository 迁移
- 新增 `controller/app/src/main/java/com/miobpf/manager/core/DaemonClient.kt`：
  - `android.net.LocalSocket`，`LocalSocketAddress("miobpf_ctl", Namespace.ABSTRACT)`；
  - 4 字节大端长度头 + JSON，请求/响应 8 MiB 上限，`soTimeout` 由调用方传入 timeout 预算；
  - 首次/30s 后缓存校验 `meta.version`（v=1 且 `result.protocol=1`）；失败负缓存 2s；
  - `exec`、`apiRequest`、`logsTail`、`fileRead`；`exec` 的响应映射为 `RootShell.CmdResult`
    （partial 保留 result 载荷；timeout 直接返回 error result，不重放可能已执行的写操作）。
- `ModuleRepository`：所有 `RootShell.runCli` 调用经私有 `cli()`：先走 `DaemonClient.exec`，
  仅当不可达/协议不匹配/不支持（`unsupported_method`/`not_allowed`/`unsupported_version`）才
  回退 `RootShell.runCli`；`probeRoot` 在 daemon 可用时直接视为 root/module ready（不再需要 su）；
  `logs`→`logs.tail`、`readFile`/`moduleVersion`→`file.read`，失败回退原 RootShell.raw。
- `MihomoApi.request`：先 `DaemonClient.apiRequest`；`ApiReply.Ok` 直接用，`Unavailable` 才回退
  原 HttpURLConnection + RootShell secret（含 401 重读）路径；`ApiReply.Error` 返回 null。
- RootShell fallback 完整保留；`AppViewModel.procMetrics` 仍使用 RootShell.raw（仅 CPU/内存指标；
  daemon 可用但无 su 时指标为空，不影响核心管理）。
- 旧 daemon（2a/2b）不支持 `delay` 等新方法时会回落 RootShell，不会报 not_allowed 卡死。

### 6.4 真机 smoke（OnePlus PKG110，Android 17，KernelSU，Enforcing）
- 替换 `module/bin/mihomoctl`、`service.sh`、`uninstall.sh` 为 2c 版本（旧文件本地备份）。
- `service.sh`（autostart=off）执行后返回；`service.log` 记录 `autostart disabled`，daemon 仍常驻
  （`daemon.pid`=31416，supervisor `daemon-watch.lock/pid`=31048）；重复执行 service.sh 返回
  343ms，supervisor/daemon pid 不变（单实例）。
- kill daemon 31050 后 1.6s 内自动重启为新 pid 31416（1s 退避，日志 `daemon exited rc=0; restarting in 1s`）。
- 模块新二进制 `mihomoctl daemon exec -- delay group PROXY --timeout 1000` 成功（ok:true，有 delays），
  验证 `delay` 白名单已在真机生效；核心仍运行 pid 28805。
- 干净 2c APK（sha `1ca9f2ac…2ab1`）安装后临时探测 Activity 调真实 DaemonClient：
  isAvailable=true；`exec status` ok=true；`api.request GET /version` 200；`logs.tail` 293 chars；
  `file.read` module.prop 249 chars；`Repository().probeRoot()` root=true/module=true（未调 su），
  `repo.status()` running=true pid=28805；`MihomoApi.traffic()` true，12 conns。
  清理临时 Activity 后重装干净 2c APK，启动 MainActivity 正常，仪表盘显示运行中（截图
  `D:\deepseek\phase2c-device\screen-main.png`，本地）。
- **vivo V2217A 复测**（Android 16 / SDK 36 / KernelSU / SELinux Enforcing）：
  - 部署 2c 的 module 三件（`mihomoctl`、`service.sh`、`uninstall.sh`）并启动 daemon：
    daemon pid 536、supervisor 535，context 均为 `u:r:ksu:s0`；root `daemon ping` 正常；
    shell UID 2000 使用可访问二进制连接仍被断连（connection reset）。
  - App（`com.miobpf.manager`，packages.list UID 10311，domain
    `u:r:untrusted_app:s0:c55,c257,c512,c768`）经临时探测 Activity 调真实 DaemonClient：
    `isAvailable=true`；`exec status` ok=true（pid 20708）；`api.request GET /version` 200；
    `logs.tail` 327 字符；`file.read module.prop` 249 字符；`probeRoot()` root=true/module=true；
    `repo.status()` running=true pid=20708；`MihomoApi.traffic()` true（58 conns）。
  - logcat 最近 2000 行中无涉及 `unix_stream`/`miobpf`/`ksu` 的 `avc: denied`；vivo 上也**不需要**
    `sepolicy.rule` 即通过（Android 16 + vivo 策略）。其余 avc 行是 launcher/lmkd 无关拒绝。
  - 清理临时 probe APK 后重装干净 2c APK（hash `1ca9f2ac…2ab1`）；MainActivity 冷启动正常，
    仪表盘显示运行中（截图 `D:\deepseek\phase2c-vivo\screen-main.png`，本地）。删除
    `/data/local/tmp/phase2c-vivo`；最终 vivo 状态：daemon 536、supervisor 535、mihomo pid 20708。

## 7. 收尾：metrics.proc 只读 RPC（仪表盘零 su 热路径）

- 新增 `internal/daemon/metrics.go` 与 RPC `metrics.proc`：
  - params `{"pid": <core pid>}`；仅当 `pid` 等于 `proc.ReadPID(p)` 且 `proc.Alive(pid)` 时读取，
    其它 pid → `not_found`（避免任意进程信息读取）。
  - 读取 `/proc/<pid>/stat`（从最后一个 `)` 后按字段切分，utime/stime = tokens[11]/[12]，
    兼容含空格/括号的 comm）、`/proc/<pid>/status` 的 `VmRSS:`、`/proc/meminfo` 的 `MemTotal:`。
  - 结果 `{"ticks": utime+stime, "rss_kb": VmRSS, "total_kb": MemTotal}`；无写锁、无 su。
- Android：
  - `DaemonClient.procMetrics(pid, timeoutMs=3000): ProcMetrics?`；解析 `ticks/rss_kb/total_kb`。
  - `AppViewModel.procMetrics(pid)` 先 `DaemonClient.procMetrics`，返回 `DaemonClient.ProcMetrics`；
    仅在 daemon 不可用/协议不匹配时回退原 `RootShell.raw`（GET /proc 命令）路径。
    日常路径的仪表盘打开/轮询不再调用 `RootShell.raw`。
- 验证：Go `metrics_test.go` 覆盖 comm 含空格/括号、非法 stat、VmRSS/MemTotal 解析与坏 pid；
  `go test -vet=off ./internal/daemon` 通过；Gradle testDebugUnitTest/assembleRelease 通过。
  vivo 上 2d 二进制（sha `78885c68…0a31`）`metrics.proc` RPC：pid=20708 → ok:true，
  ticks 6607 / rss_kb 71924 / total_kb 11603512；pid=1 → not_found。
  App UID 临时 probe（已移除）：DaemonClient.procMetrics → ticks=6671, rss=71924, total=11603512，
  两次调用一致且 status pid=20708；重装干净 2d APK（sha `bdb72930…ba0d`）后仪表盘截图显示
  CPU 0.1% / 内存 0.6%（`D:\deepseek\phase2d-device\screen-main-awake.png`，本地）。
  设备最终：vivo daemon pid 6754、supervisor 535、core pid 20708；测试目录已删除。

## 8. 合入前最后验证：RootShell fallback 与 daemon 自动恢复（vivo）

- 手动停掉 vivo supervisor 535 与 daemon 6754（确认两进程 dead；root `daemon ping` →
  `dial unix @miobpf_ctl: connect: connection refused`）。
- daemon 不可达时启动已安装的干净 8e667cc APK：仪表盘仍显示 **运行中**、CPU 0.3%、内存 0.6%、
  速率与累计流量、当前节点（截图 `D:\deepseek\phase2d-device\screen-fallback-daemon-down.png`，本地），
  证明 `probeRoot`、`ModuleRepository.status`、`MihomoApi.traffic` 与 `procMetrics` 的
  RootShell fallback 均可用；无 FATAL。
- 临时 RecoveryProbe Activity（已移除）记录：
  - 初始 `fallback available=false`、`status running=true pid=20708`、
    `traffic=true conns=63`、`probeRoot root=true module=true su=true`（此时确实是 su fallback）；
  - 通过 `service.sh` 重新拉起 daemon（新 daemon pid 12647，supervisor 12646）后，同一 App 进程
    在 **2006ms** 内 `available=true` 自动恢复；随后 `status running=true pid=20708`，
    `DaemonClient.procMetrics` 返回 `ticks=7654 rss=76072 total=11603512`。
- 重新安装干净 8e667cc APK（sha `bdb72930…ba0d`），删除 `/data/local/tmp/phase2d-recovery`；
  最终 vivo 状态：daemon 12647、supervisor 12646、core 20708。

### 8.1 OnePlus PKG110 重连后同步 8e667cc

- 重连时设备仍是上一轮 2c：模块 `mihomoctl` `a23fd444…`、App `1ca9f2ac…`、daemon 31416、
  supervisor 31048、core 28805。
- 刷入 8e667cc 的 `mihomoctl`（`78885c68…0a31`）并 kill 旧 daemon → supervisor 退避 2s 后
  自动拉起新 daemon **10091**（supervisor 31048 不变）；core 仍为 28805。
- `metrics.proc`（pid 28805）→ `ok:true`：`ticks=2300`、`rss_kb=91340`、`total_kb=11482992`。
- 安装 8e667cc APK（sha `bdb72930…ba0d`），force-stop 后冷启动 MainActivity 正常，无 FATAL；
  仪表盘显示运行中、CPU 0.1%、内存 0.7%（截图 `D:\deepseek\phase2d-device\screen-main-onep-8e667cc-cold.png`，本地）。
  最终清理 `/data/local/tmp/phase2d-onep`；OnePlus 最终 daemon 10091 / supervisor 31048 / core 28805，
  模块二进制 hash `78885c68…0a31`、APK hash `bdb72930…ba0d`。
