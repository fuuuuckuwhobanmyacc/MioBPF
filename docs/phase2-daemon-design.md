# 阶段 2 daemon 设计基线（UDS + SO_PEERCRED）

状态：step 1（`69cbeed`）已定稿；step 2a 只读切片已实现（`feat/daemon-uds`）。本文固定 **帧协议** 与
**读写锁分离**；`DaemonClient`、写 RPC、`service.sh` 接入是后续步骤。

Step 2a 已落地（详见第 4 节）：`Dispatch(args, stdin)` 显式 stdin、帧编解码与长度先校验、
`packages.list` 认证与冷却重读、`SO_PEERCRED`（`SyscallConn().Control`）、32 连接上限、
`meta.version` 与只读 `exec` 白名单。`api.request` / `logs.tail` / `file.read` 仍未实现。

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
| `logs.tail` | `target`: `core` / `service` / `mihomoctl`；`lines`: 1..2000（默认 400） | `{"text":"<tail 文本>"}` |
| `file.read` | `path`: 绝对路径（必须命中白名单） | `{"text":"<文本>"}` |

**方法限制**：

- `exec`: 显式 argv 白名单，默认拒绝。初始集合以控制器当前实际调用为准：
  `status/start/stop/restart/reload/mode/shared/autostart/nodes/sub/rules/core/delay/smart/apps/probe/diagnose`。
  `init/merge/cleanup/oplus-gms/help/__logpipe` 不开放给 App；`diagnose` 只允许默认输出路径（不带
  `--out` 任意路径）。白名单同时校验参数形态：例如 `shared status|mode|sync`、`sub` 的合法子命令
  等；不匹配 → `not_allowed`（未知命令仍是 `usage` 错误，由 `ErrorInfo` 给出）。
  `--headers-stdin` 所需的输入走 `params.stdin`；整个帧受 8 MiB 限制。
- `api.request`: 服务器从当前配置解析 controller 地址，只允许 loopback（`127.0.0.1`/`localhost`）；
  `path` 不得含 `://`、空白或 CR/LF；**secret 由 daemon 注入，永不下发到 App**。401 时强制从当前
  配置重读 secret 并重试一次；`timeout_ms` 只限制该 HTTP 请求，不经过任何命令写锁。
- `file.read` 白名单仅两个形态：`/data/adb/modules/mihomo-ebpf/module.prop`，以及
  `/data/adb/mihomo-ebpf/data/logs/diagnose-*.json`（basename 必须匹配该模式，无符号链接/`..`）。
  只读常规文件，最多返回 1 MiB。其他路径 → `not_allowed`。
- `logs.tail` 只读三个固定日志文件，不执行 shell，不持有写锁。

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
| 写但暂未持 `LockFile`（需在 daemon 开放写前补） | `autostart on|off`、`rules auto-update on|off`、`init`（安装期，不在 daemon 白名单） | 现状仅原子写；审计后在**命令内部**补锁，不加 daemon 全局锁 |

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
