package com.miobpf.manager

import android.app.Application
import android.content.ComponentName
import android.os.Build
import android.service.quicksettings.TileService
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.miobpf.manager.core.AppPolicyEntry
import com.miobpf.manager.core.AppsPolicy
import com.miobpf.manager.core.CoreStatus
import com.miobpf.manager.core.DiagnosticResult
import com.miobpf.manager.core.MihomoApi
import com.miobpf.manager.core.ModuleRepository
import com.miobpf.manager.core.NodesData
import com.miobpf.manager.core.ProbeItem
import com.miobpf.manager.core.RootShell
import com.miobpf.manager.core.RuleFileInfo
import com.miobpf.manager.core.ServiceStatus
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.core.UserInfo
import com.miobpf.manager.service.MioBpfTileService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Locale

data class UiState(
    val loading: Boolean = true,
    val rootGranted: Boolean = false,
    val moduleReady: Boolean = false,
    val status: ServiceStatus = ServiceStatus(),
    val mode: String = "rule",
    val sharedMode: String = "local",
    val nodeHint: String? = null,
    val traffic: MihomoApi.Traffic? = null,
    val uploadSpeed: Long = 0,
    val downloadSpeed: Long = 0,
    val trafficSamples: List<Pair<Long, Long>> = emptyList(),
    val cpuPercent: Float = 0f,
    val memPercent: Float = 0f,
    val memBytes: Long = 0,
    val totalMemBytes: Long = 0,
    val lanIp: String = "",
    val subs: List<SubInfo> = emptyList(),
    val nodes: NodesData = NodesData(),
    val delays: Map<String, Long> = emptyMap(),
    val testingGroup: String? = null,
    val testingNode: String? = null,
    val failedDelays: Set<String> = emptySet(),
    val core: CoreStatus = CoreStatus(),
    val rules: List<RuleFileInfo> = emptyList(),
    val appsPolicy: AppsPolicy = AppsPolicy(),
    val probe: List<ProbeItem> = emptyList(),
    val logs: String = "",
    val logsTarget: String = "core",
    val busy: Boolean = false,
    val transition: Boolean = false,
    val moduleVersion: String = "",
    val noticeId: Long = 0,
    val notice: String? = null,
)

class AppViewModel(app: Application) : AndroidViewModel(app) {
    private val repo: ModuleRepository = Graph.repo
    private val _state = MutableStateFlow(UiState())
    val state: StateFlow<UiState> = _state.asStateFlow()

    private var noticeSeq = 0L
    private var pollJob: Job? = null
    private var refreshing = false
    private var lastTicks: Long = 0
    private var lastTicksAt: Long = 0
    private var lastUp: Long = 0
    private var lastDown: Long = 0
    private var lastTrafficAt: Long = 0
    private var lastModeAt: Long = 0
    private var lastLanAt: Long = 0
    private var soleSubscriptionFixRunning = false

    private fun update(block: (UiState) -> UiState) {
        _state.value = block(_state.value)
    }

    private fun notify(message: String?) {
        if (message.isNullOrBlank()) return
        noticeSeq += 1
        update { it.copy(notice = message, noticeId = noticeSeq) }
    }

    /** Keep the Quick Settings tile's cached state fresh while the app is open. */
    private fun syncTileCache(status: ServiceStatus) {
        val running = status.tileConfirmed ?: return
        val key = MioBpfTileService.PREF_TILE_RUNNING
        val value = running.toString()
        if (Graph.prefs.getString(key, null) != value) {
            Graph.prefs.edit().putString(key, value).apply()
        }
    }

    private fun requestTileRefresh() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            TileService.requestListeningState(
                getApplication(),
                ComponentName(getApplication(), MioBpfTileService::class.java),
            )
        }
    }

    fun consumeNotice() = update { it.copy(notice = null) }

    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (isActive) {
                refresh(silent = true)
                delay(2000)
            }
        }
    }

    fun stopPolling() {
        pollJob?.cancel()
        pollJob = null
    }

    fun refresh(silent: Boolean = false) {
        if (refreshing) return
        refreshing = true
        viewModelScope.launch {
            try {
                doRefresh(silent)
            } finally {
                refreshing = false
            }
        }
    }

    private suspend fun doRefresh(silent: Boolean) {
        if (!silent) update { it.copy(loading = it.status.pid == 0 && !it.moduleReady) }
        val (root, module) = if (!silent || !_state.value.rootGranted || !_state.value.moduleReady) {
            repo.probeRoot()
        } else {
            true to true
        }
        if (!root || !module) {
            update { it.copy(loading = false, rootGranted = root, moduleReady = module) }
            return
        }
        try {
            val status = repo.status()
            syncTileCache(status)
            val now = System.currentTimeMillis()
            val running = status.running && status.reachable
            val nodeHint = if (running) MihomoApi.selectedNode() else null
            val traffic = if (running) MihomoApi.traffic() else null
            val metrics = if (status.pid > 0) procMetrics(status.pid) else null
            val mode = if (now - lastModeAt > 10_000 || !silent) {
                lastModeAt = now
                runCatching { repo.mode() }.getOrDefault(_state.value.mode)
            } else {
                _state.value.mode
            }
            val lan = if (now - lastLanAt > 30_000 || _state.value.lanIp.isBlank()) {
                lastLanAt = now
                localIpv4()
            } else {
                _state.value.lanIp
            }

            // speed deltas
            var upSpeed = 0L
            var downSpeed = 0L
            if (traffic != null) {
                if (lastTrafficAt > 0 && now > lastTrafficAt) {
                    val dt = (now - lastTrafficAt) / 1000.0
                    upSpeed = ((traffic.uploadTotal - lastUp).coerceAtLeast(0) / dt).toLong()
                    downSpeed = ((traffic.downloadTotal - lastDown).coerceAtLeast(0) / dt).toLong()
                }
                lastUp = traffic.uploadTotal
                lastDown = traffic.downloadTotal
                lastTrafficAt = now
            } else {
                lastTrafficAt = 0
            }

            var cpu = _state.value.cpuPercent
            var memP = _state.value.memPercent
            var memB = _state.value.memBytes
            var totB = _state.value.totalMemBytes
            if (metrics != null) {
                memB = metrics.rssKb * 1024
                totB = metrics.totalKb * 1024
                memP = if (totB > 0) memB * 100f / totB else 0f
                val elapsed = SystemClockNow()
                if (lastTicksAt > 0 && metrics.ticks >= lastTicks && elapsed > lastTicksAt) {
                    val dtSec = (elapsed - lastTicksAt) / 1000.0
                    val dticks = metrics.ticks - lastTicks
                    val cores = Runtime.getRuntime().availableProcessors().coerceAtLeast(1)
                    cpu = (dticks / 100.0 / dtSec / cores * 100.0).toFloat().coerceIn(0f, 100f)
                }
                lastTicks = metrics.ticks
                lastTicksAt = elapsed
            } else {
                lastTicksAt = 0
                cpu = 0f
                memP = 0f
                memB = 0
                totB = 0
            }

            val modVer = _state.value.moduleVersion.ifBlank {
                runCatching { repo.moduleVersion() }.getOrDefault("")
            }
            val samples = if (running) {
                (_state.value.trafficSamples + (upSpeed to downSpeed)).takeLast(32)
            } else {
                emptyList()
            }
            update {
                it.copy(
                    loading = false,
                    rootGranted = true,
                    moduleReady = true,
                    status = status,
                    mode = mode,
                    sharedMode = status.sharedMode.ifBlank { "local" },
                    nodeHint = nodeHint,
                    traffic = traffic,
                    uploadSpeed = upSpeed,
                    downloadSpeed = downSpeed,
                    trafficSamples = samples,
                    cpuPercent = cpu,
                    memPercent = memP,
                    memBytes = memB,
                    totalMemBytes = totB,
                    lanIp = lan,
                    moduleVersion = modVer,
                )
            }
        } catch (e: Exception) {
            update { it.copy(loading = false) }
            if (!silent) notify(e.message ?: "刷新失败")
        }
    }

    // ---- service actions ----

    fun toggleService() {
        if (_state.value.busy || _state.value.transition) return
        val running = _state.value.status.running
        viewModelScope.launch {
            update { it.copy(busy = true, transition = true) }
            try {
                if (running) repo.stop() else repo.start()
                update { it.copy(busy = false, transition = false) }
                requestTileRefresh()
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false, transition = false) }
                notify(e.message ?: "操作失败")
                runCatching { doRefresh(true) }
            }
        }
    }

    fun setMode(mode: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setMode(mode)
                update { it.copy(busy = false) }
                notify("出站模式已切换为 $mode")
                lastModeAt = 0
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "切换模式失败")
            }
        }
    }

    fun setSharedMode(mode: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setSharedMode(mode)
                update { it.copy(busy = false) }
                val label = when (mode) {
                    "shared" -> "仅热点与共享网络"
                    "both" -> "本机网络与共享网络"
                    else -> "仅本机网络"
                }
                notify("代理范围已切换为 $label")
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "切换代理范围失败")
            }
        }
    }

    fun setAutostart(enabled: Boolean) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setAutostart(enabled)
                update { it.copy(busy = false, status = it.status.copy(autostart = enabled)) }
                notify(if (enabled) "已开启开机自启动" else "已关闭开机自启动，重启后不会自动启动服务")
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "设置开机自启动失败")
            }
        }
    }

    // ---- nodes ----

    fun loadNodes(onDone: (() -> Unit)? = null) {
        viewModelScope.launch {
            try {
                val nodes = repo.nodes()
                update { it.copy(nodes = nodes) }
                onDone?.invoke()
            } catch (e: Exception) {
                notify(e.message ?: "读取节点失败")
            }
        }
    }

    fun selectNode(group: String, node: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                val switched = if (group == "PROXY") repo.selectProxy(node) else repo.selectInGroup(group, node)
                val freshNodes = runCatching { repo.nodes() }.getOrNull()
                update { it.copy(busy = false, nodes = freshNodes ?: it.nodes) }
                val suffix = if (switched) "" else "（核心未运行或未即时切换，将在下次启动生效）"
                notify("已选择 $node$suffix")
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "选择节点失败")
            }
        }
    }

    fun testGroup(group: String) {
        if (_state.value.testingGroup != null) return
        if (!_state.value.status.running || !_state.value.status.reachable) {
            notify("核心未运行，请先启动服务再测速")
            return
        }
        val target = if (group == "PROXY") "SMART" else group
        viewModelScope.launch {
            update { it.copy(testingGroup = group) }
            try {
                val delays = repo.delayGroup(target)
                update {
                    it.copy(
                        delays = it.delays + delays,
                        testingGroup = null,
                    )
                }
                if (delays.isEmpty()) notify("未获取到延迟数据")
            } catch (e: Exception) {
                update { it.copy(testingGroup = null) }
                notify(e.message ?: "测速失败")
            }
        }
    }

    /** Single-node latency test, triggered by tapping the latency area of a node card. */
    fun testSingleNode(node: String) {
        val s = _state.value
        if (s.testingNode != null || s.testingGroup != null) return
        if (!s.status.running || !s.status.reachable) {
            notify("核心未运行，请先启动服务再测速")
            return
        }
        viewModelScope.launch {
            update { it.copy(testingNode = node) }
            try {
                val d = repo.delayProxy(node)
                update {
                    if (d != null) {
                        it.copy(
                            testingNode = null,
                            delays = it.delays + (node to d),
                            failedDelays = it.failedDelays - node,
                        )
                    } else {
                        it.copy(
                            testingNode = null,
                            delays = it.delays - node,
                            failedDelays = it.failedDelays + node,
                        )
                    }
                }
                if (d == null) notify("$node 测速超时")
            } catch (e: Exception) {
                update {
                    it.copy(
                        testingNode = null,
                        delays = it.delays - node,
                        failedDelays = it.failedDelays + node,
                    )
                }
                notify(e.message ?: "测速失败")
            }
        }
    }

    // ---- subscriptions ----

    fun loadSubscriptions(silent: Boolean = false) {
        viewModelScope.launch {
            try {
                val subs = repo.subList()
                update { it.copy(subs = subs) }
                if (subs.size == 1 && !subs[0].enabled) {
                    repairSoleSubscription(subs[0].name, silent)
                }
            } catch (e: Exception) {
                if (!silent) notify(e.message ?: "读取订阅失败")
            }
        }
    }

    private suspend fun repairSoleSubscription(name: String, silent: Boolean) {
        if (soleSubscriptionFixRunning) return
        soleSubscriptionFixRunning = true
        try {
            repo.subUse(name)
            val fixed = repo.subList()
            update { it.copy(subs = fixed) }
            runCatching { doRefresh(true) }
            loadNodes()
            if (!silent) notify("已自动启用唯一订阅：$name")
        } catch (e: Exception) {
            if (!silent) notify(e.message ?: "自动启用唯一订阅失败")
        } finally {
            soleSubscriptionFixRunning = false
        }
    }

    fun addSubscription(name: String, url: String, interval: Int, ua: String, onDone: () -> Unit) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                val res = repo.subAdd(name, url, interval, ua)
                val added = res.optJSONObject("subscription")
                val subName = added?.optString("name") ?: name
                val addedEnabled = added?.optBoolean("enabled", true) ?: true
                update { it.copy(busy = false) }
                notify(if (addedEnabled) "已添加订阅：$subName" else "已添加订阅：$subName（未启用，点击启用后切换）")
                runCatching { doRefresh(true) }
                loadSubscriptions(true)
                loadNodes()
                onDone()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "添加订阅失败")
            }
        }
    }

    fun updateSubscription(nameOrAll: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.subUpdate(nameOrAll)
                update { it.copy(busy = false) }
                notify(if (nameOrAll == "all") "订阅已全部更新" else "订阅 $nameOrAll 已更新")
                runCatching { doRefresh(true) }
                loadSubscriptions(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "更新订阅失败")
                loadSubscriptions(true)
            }
        }
    }

    fun useSubscription(name: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.subUse(name)
                update { it.copy(busy = false) }
                notify("已切换到订阅 $name")
                runCatching { doRefresh(true) }
                loadSubscriptions(true)
                loadNodes()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "切换订阅失败")
            }
        }
    }

    fun deleteSubscription(name: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.subRemove(name)
                update { it.copy(busy = false) }
                notify("已删除订阅 $name")
                runCatching { doRefresh(true) }
                loadSubscriptions(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "删除订阅失败")
            }
        }
    }

    // ---- rules ----

    fun loadRules() {
        viewModelScope.launch {
            try {
                val (files, _) = repo.rulesList()
                update { it.copy(rules = files) }
            } catch (e: Exception) {
                notify(e.message ?: "读取规则集失败")
            }
        }
    }

    fun updateRule(name: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.rulesUpdate(name)
                update { it.copy(busy = false) }
                notify("规则集 $name 已更新")
                loadRules()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "更新规则集失败")
            }
        }
    }

    // ---- apps ----

    fun loadAppsPolicy() {
        viewModelScope.launch {
            try {
                val policy = repo.appsPolicy()
                update { it.copy(appsPolicy = policy) }
            } catch (e: Exception) {
                notify(e.message ?: "读取分应用策略失败")
            }
        }
    }

    fun setAppPolicy(spec: String, mode: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.appsSet(spec, mode)
                update { it.copy(busy = false) }
                notify("已保存策略 $spec → $mode")
                loadAppsPolicy()
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "保存策略失败")
            }
        }
    }

    fun removeAppPolicy(spec: String) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.appsRemove(spec)
                update { it.copy(busy = false) }
                notify("已移除策略 $spec")
                loadAppsPolicy()
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "移除策略失败")
            }
        }
    }

    // ---- probe / core / logs / diagnose ----

    fun loadProbe() {
        viewModelScope.launch {
            try {
                val items = repo.probe()
                update { it.copy(probe = items) }
            } catch (e: Exception) {
                notify(e.message ?: "环境探测失败")
            }
        }
    }

    fun loadCore() {
        viewModelScope.launch {
            try {
                val core = repo.coreStatus()
                update { it.copy(core = core) }
            } catch (e: Exception) {
                notify(e.message ?: "读取核心状态失败")
            }
        }
    }

    fun rollbackCore(onDone: () -> Unit = {}) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.coreRollback()
                update { it.copy(busy = false) }
                notify("核心已回滚并重启")
                loadCore()
                runCatching { doRefresh(true) }
                onDone()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "回滚失败")
            }
        }
    }

    fun updateCore(url: String, sha256: String, onDone: () -> Unit = {}) {
        if (_state.value.busy) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.coreUpdate(url, sha256)
                update { it.copy(busy = false) }
                notify("核心已更新并重启")
                loadCore()
                runCatching { doRefresh(true) }
                onDone()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: "核心更新失败")
            }
        }
    }

    fun loadLogs(target: String) {
        viewModelScope.launch {
            update { it.copy(logsTarget = target) }
            try {
                val text = repo.logs(target)
                update { it.copy(logs = text) }
            } catch (e: Exception) {
                notify(e.message ?: "读取日志失败")
            }
        }
    }

    suspend fun generateDiagnoseFile(): File? {
        return try {
            val res = repo.diagnose()
            val text = repo.readFile(res.bundlePath, 40)
            val out = withContext(Dispatchers.IO) {
                File(getApplication<Application>().cacheDir, "MioBPF-diagnose.json").apply {
                    writeText(text)
                }
            }
            notify("诊断包已生成（${res.bytes} 字节 / ${res.files} 个文件，已脱敏）")
            out
        } catch (e: Exception) {
            notify(e.message ?: "生成诊断包失败")
            null
        }
    }

    // ---- helpers ----

    private data class ProcMetrics(val ticks: Long, val rssKb: Long, val totalKb: Long)

    private suspend fun procMetrics(pid: Int): ProcMetrics? {
        val cmd = "cat /proc/$pid/stat 2>/dev/null; echo ___STATUS; cat /proc/$pid/status 2>/dev/null; echo ___MEM; head -1 /proc/meminfo 2>/dev/null"
        val out = RootShell.raw(cmd, 10).stdout
        val statPart = out.substringBefore("___STATUS")
        val statusPart = out.substringBetween("___STATUS", "___MEM")
        val memPart = out.substringAfter("___MEM", "")
        val rparen = statPart.lastIndexOf(')')
        if (rparen < 0) return null
        val tokens = statPart.substring(rparen + 2).trim().split(Regex("\\s+"))
        if (tokens.size < 13) return null
        val utime = tokens[11].toLongOrNull() ?: return null
        val stime = tokens[12].toLongOrNull() ?: return null
        val rss = Regex("""VmRSS:\s+(\d+)\s+kB""").find(statusPart)?.groupValues?.get(1)?.toLongOrNull() ?: 0
        val total = Regex("""MemTotal:\s+(\d+)\s+kB""").find(memPart)?.groupValues?.get(1)?.toLongOrNull() ?: 0
        return ProcMetrics(utime + stime, rss, total)
    }

    private fun localIpv4(): String {
        return runCatching {
            NetworkInterface.getNetworkInterfaces().toList()
                .filter { it.isUp && !it.isLoopback }
                .flatMap { it.inetAddresses.toList() }
                .filterIsInstance<Inet4Address>()
                .firstOrNull { !it.isLoopbackAddress && !it.isLinkLocalAddress }
                ?.hostAddress
        }.getOrNull() ?: ""
    }

    private fun SystemClockNow(): Long = android.os.SystemClock.elapsedRealtime()

    private fun String.substringBetween(start: String, end: String): String {
        val i = indexOf(start)
        if (i < 0) return ""
        val from = i + start.length
        val j = indexOf(end, from)
        return if (j < 0) substring(from) else substring(from, j)
    }
}
