package com.miobpf.manager

import android.app.Application
import android.content.ClipData
import android.content.ClipboardManager
import android.content.ComponentName
import android.os.Build
import android.os.PersistableBundle
import android.service.quicksettings.TileService
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.miobpf.manager.core.AppsPolicy
import com.miobpf.manager.core.AppsPolicyDraft
import com.miobpf.manager.core.BUSINESS_GROUPS
import com.miobpf.manager.core.BypassRegion
import com.miobpf.manager.core.ColdStartSnapshot
import com.miobpf.manager.core.CoreStatus
import com.miobpf.manager.core.CustomGroup
import com.miobpf.manager.core.CustomRule
import com.miobpf.manager.core.DaemonClient
import com.miobpf.manager.core.DiagnosticResult
import com.miobpf.manager.core.editableDraft
import com.miobpf.manager.core.MihomoApi
import com.miobpf.manager.core.ModuleRepository
import com.miobpf.manager.core.NodesData
import com.miobpf.manager.core.ProbeItem
import com.miobpf.manager.core.RegionDetector
import com.miobpf.manager.core.RootShell
import com.miobpf.manager.core.RuleFileInfo
import com.miobpf.manager.core.RulesAutoStatus
import com.miobpf.manager.core.smartGroupName
import com.miobpf.manager.core.removeUnresolved
import com.miobpf.manager.core.ServiceStatus
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.core.SubscriptionDraft
import com.miobpf.manager.core.toggleUserApp
import com.miobpf.manager.core.UserInfo
import com.miobpf.manager.service.MioBpfTileService
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Locale

private const val PERSIST_DEBOUNCE_MS = 400L
/** Max concurrent `sub update <name>` processes for "update all". */
private const val SUB_UPDATE_CONCURRENCY = 3
/** Suppress the same transient notice fired twice by overlapping loads/actions. */
private const val NOTICE_DEDUPE_WINDOW_MS = 1500L
private const val NODES_INDEX_MISSING = "nodes_index_missing"

data class UiState(
    val loading: Boolean = true,
    val rootGranted: Boolean = false,
    val moduleReady: Boolean = false,
    /** True once the first layered probe has completed (drives the root dialog). */
    val rootChecked: Boolean = false,
    /** True while an explicit "re-check" probe is waiting for the su grant dialog. */
    val rootChecking: Boolean = false,
    /** False when no su binary could be launched at all (device has no root environment). */
    val suAvailable: Boolean = true,
    /** Session-scoped: user tapped "暂不" on the root prompt; do not auto-show again. */
    val rootPromptDismissed: Boolean = false,
    val status: ServiceStatus = ServiceStatus(),
    val mode: String = "rule",
    val sharedMode: String = "local",
    val proxyNow: String = "",
    /** Live/persisted selection per fixed business group (AI/YouTube/GitHub/Google). */
    val groupNow: Map<String, String> = emptyMap(),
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
    val rulesAuto: RulesAutoStatus = RulesAutoStatus(),
    /** Task #047: the active direct-connect bypass region (display only). */
    val rulesRegion: BypassRegion = BypassRegion(),
    /** Best-effort detected region shown as a hint when none is selected. */
    val detectedRegion: String = "",
    val rulesUpdating: Set<String> = emptySet(),
    val rulesUpdatingAll: Boolean = false,
    val appsPolicy: AppsPolicy = AppsPolicy(),
    /** Draft while it differs from [appsPolicy]; null means the screen shows the confirmed policy. */
    val appsPolicyDraft: AppsPolicyDraft? = null,
    val appsPolicyLoaded: Boolean = false,
    val appsPolicySaving: Boolean = false,
    val appsPolicyRequiresReload: Boolean = false,
    val appsPolicyError: String = "",
    val customRules: List<CustomRule> = emptyList(),
    val customRulesRevision: String = "",
    val customRulesLoaded: Boolean = false,
    val customRulesSaving: Boolean = false,
    val customGroups: List<CustomGroup> = emptyList(),
    val customGroupsLoaded: Boolean = false,
    val customGroupsSaving: Boolean = false,
    val probe: List<ProbeItem> = emptyList(),
    val logs: String = "",
    val logsTarget: String = "core",
    val busy: Boolean = false,
    val transition: Boolean = false,
    /** Subscriptions currently refreshing; only these cards show progress. */
    val updatingIds: Set<String> = emptySet(),
    /** True while the "update all" batch is running; guards the top-bar button. */
    val updatingAll: Boolean = false,
    val moduleVersion: String = "",
    val noticeId: Long = 0,
    val notice: String? = null,
)

class AppViewModel(app: Application) : AndroidViewModel(app) {
    private val repo: ModuleRepository = Graph.repo
    private val _state = MutableStateFlow(UiState())
    val state: StateFlow<UiState> = _state.asStateFlow()

    private var noticeSeq = 0L
    private var lastNotice: String? = null
    private var lastNoticeAt: Long = 0L
    /** Bumped by every loadNodes(); only the newest request may update state or notify. */
    private var nodesRequestSeq = 0L
    private var pollJob: Job? = null
    private var refreshing = false
    private var lastTicks: Long = 0
    private var lastTicksAt: Long = 0
    private var lastUp: Long = 0
    private var lastDown: Long = 0
    private var lastTrafficAt: Long = 0
    private var lastModeAt: Long = 0
    private var lastLanAt: Long = 0
    private var confirmedProxyNow: String = ""
    private var pendingSwitchTarget: String? = null
    private var switchLoopJob: Job? = null
    private var pendingPersistTarget: String? = null
    private var persistLoopJob: Job? = null
    private val persistMutex = Mutex()
    private var selectionDirty: Boolean = false
    private var selectionRevision: Long = 0
    private var appsConfirmed: AppsPolicy = AppsPolicy()
    private var appsDraft: AppsPolicyDraft? = null
    private var appsRequested: AppsPolicyDraft? = null
    private var appsMutationJob: Job? = null
    private val appsMutationMutex = Mutex()

    // ---- cold-start snapshot ----
    /** Persisted snapshot parts; seeded from disk in [init], updated on successful live loads. */
    private var snapSubs: List<SubInfo> = emptyList()
    private var snapNodes: NodesData = NodesData()
    private var snapProxyNow: String = ""
    private val snapshotMutex = Mutex()
    /** Startup prefetch fires once per process; guards duplicate loads. */
    private var prefetchDone = false

    init {
        // Seed the UI from the locally persisted snapshot BEFORE the first frame:
        // the nodes / subscriptions screens open in the data state instead of
        // flashing the empty hint while the first live CLI load is in flight.
        // A corrupt or missing snapshot is simply ignored (prefetch still runs).
        val snap = runCatching { Graph.snapshots.load() }.getOrNull()
        if (snap != null && snap.hasData) {
            snapSubs = snap.subs
            snapNodes = snap.nodes
            snapProxyNow = snap.proxyNow
            update { it.copy(subs = snap.subs, nodes = snap.nodes, proxyNow = snap.proxyNow) }
        }
    }

    private fun update(block: (UiState) -> UiState) {
        _state.value = block(_state.value)
    }

    private fun tr(id: Int, vararg args: Any): String =
        if (args.isEmpty()) getApplication<Application>().getString(id)
        else getApplication<Application>().getString(id, *args)

    private fun notify(message: String?) {
        if (message.isNullOrBlank()) return
        val text = message
        val now = System.currentTimeMillis()
        if (text == lastNotice && now - lastNoticeAt < NOTICE_DEDUPE_WINDOW_MS) return
        lastNotice = text
        lastNoticeAt = now
        noticeSeq += 1
        update { it.copy(notice = text, noticeId = noticeSeq) }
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

    /**
     * Explicit "请求 / 重新检测" action. Uses a longer timeout so a Magisk grant
     * dialog has time for the user to tap Allow. On success pulls status + subs
     * + nodes; on failure the prompt stays up with a short hint.
     */
    fun requestRoot() {
        if (_state.value.rootChecking) return
        viewModelScope.launch {
            update { it.copy(rootChecking = true, loading = false) }
            val probe = repo.probeRoot(timeoutSec = 60)
            if (probe.root) {
                update {
                    it.copy(
                        rootChecking = false,
                        rootChecked = true,
                        rootGranted = true,
                        moduleReady = probe.module,
                        suAvailable = true,
                        rootPromptDismissed = false,
                    )
                }
                if (probe.module) {
                    runCatching { doRefresh(true) }
                    // doRefresh already prefetches on success; this covers the
                    // case where it bailed out before the module was ready.
                    prefetchOnce()
                    notify(tr(R.string.notify_root_granted))
                } else {
                    notify(tr(R.string.notify_root_granted_no_module))
                }
            } else {
                update {
                    it.copy(
                        rootChecking = false,
                        rootChecked = true,
                        rootGranted = false,
                        moduleReady = false,
                        suAvailable = probe.suAvailable,
                    )
                }
                notify(
                    if (probe.suAvailable) {
                        tr(R.string.notify_root_not_granted_kernelsu)
                    } else {
                        tr(R.string.notify_root_env_missing)
                    }
                )
            }
        }
    }

    /** Session-only dismiss for the root prompt ("暂不"). */
    fun dismissRootPrompt() {
        if (_state.value.rootChecking) return
        update { it.copy(rootPromptDismissed = true) }
    }

    /** Fast-fail guard for root-dependent actions; avoids spawning su while unauthorized. */
    private fun readyOrHint(): Boolean {
        val s = _state.value
        if (s.rootGranted && s.moduleReady) return true
        if (!s.rootChecking) {
            notify(
                if (!s.rootGranted) tr(R.string.notify_need_root)
                else tr(R.string.notify_need_module)
            )
        }
        return false
    }

    /** True when root-dependent reads should run without touching su. */
    private fun ready(): Boolean = _state.value.rootGranted && _state.value.moduleReady

    /**
     * Startup prefetch: load subscriptions and nodes once, right after the
     * first successful root/module probe. The two loads launch independent
     * coroutines, so they run in parallel and the UI never waits on them —
     * the screens already render from the local snapshot. When the live data
     * lands, state and the persisted snapshot are refreshed together.
     */
    private fun prefetchOnce() {
        if (prefetchDone) return
        prefetchDone = true
        loadSubscriptions(true)
        loadNodes()
    }

    fun startPolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (isActive) {
                val s = _state.value
                // Do not poke `su` every 2s while unauthorized / module missing:
                // KernelSU fails silently per call and Magisk may re-show the grant
                // dialog. Re-checks happen on ON_RESUME refresh, requestRoot() and
                // tab-triggered loads instead.
                if (s.rootGranted && s.moduleReady) {
                    refresh(silent = true)
                }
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
        val probe = if (!silent || !_state.value.rootGranted || !_state.value.moduleReady) {
            repo.probeRoot()
        } else {
            com.miobpf.manager.core.RootShell.RootProbe(root = true, module = true, suAvailable = true)
        }
        if (!probe.root || !probe.module) {
            update {
                it.copy(
                    loading = false,
                    rootGranted = probe.root,
                    moduleReady = probe.module,
                    rootChecked = true,
                    suAvailable = probe.suAvailable,
                )
            }
            return
        }
        try {
            val status = repo.status()
            syncTileCache(status)
            val now = System.currentTimeMillis()
            val running = status.running && status.reachable
            val polledProxyNow = if (running) MihomoApi.proxyNow("PROXY") else null
            val polledGroupNow = if (running) {
                (BUSINESS_GROUPS + _state.value.customGroups.filter { it.enabled }.map { it.name })
                    .distinct()
                    .mapNotNull { g -> MihomoApi.proxyNow(g)?.let { g to it } }.toMap()
            } else emptyMap()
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
            val switchingNow = switchLoopJob?.isActive == true
            val resolvedProxyNow = if (running && !switchingNow) {
                val polled = polledProxyNow ?: _state.value.proxyNow
                if (polled.isNotBlank()) confirmedProxyNow = polled
                polled
            } else {
                _state.value.proxyNow
            }
            update {
                it.copy(
                    loading = false,
                    rootGranted = true,
                    moduleReady = true,
                    rootChecked = true,
                    suAvailable = true,
                    status = status,
                    mode = mode,
                    sharedMode = status.sharedMode.ifBlank { "local" },
                    proxyNow = resolvedProxyNow,
                    groupNow = if (polledGroupNow.isNotEmpty()) polledGroupNow else it.groupNow,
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
            // Cold start / re-grant: prefetch subscriptions and nodes once, in
            // parallel, in the background. The screens already render from the
            // local snapshot; this refreshes them from live data. Also covers
            // coming back from "unauthorized" to "granted" (e.g. the user
            // enabled MioBPF in KernelSU / APatch and returned to the app), so
            // the screens are never left empty after the first successful probe.
            prefetchOnce()
        } catch (e: Exception) {
            update { it.copy(loading = false) }
            if (!silent) notify(e.message ?: tr(R.string.err_refresh_failed))
        }
    }

    // ---- service actions ----

    fun toggleService() {
        if (_state.value.busy || _state.value.transition) return
        if (!readyOrHint()) return
        val running = _state.value.status.running
        viewModelScope.launch {
            update { it.copy(busy = true, transition = true) }
            try {
                if (running) {
                    repo.stop()
                } else {
                    flushPendingSelection()
                    repo.start()
                }
                update { it.copy(busy = false, transition = false) }
                requestTileRefresh()
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false, transition = false) }
                notify(e.message ?: tr(R.string.err_operation_failed))
                runCatching { doRefresh(true) }
            }
        }
    }

    fun setMode(mode: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setMode(mode)
                update { it.copy(busy = false) }
                notify(tr(R.string.notify_mode_switched, mode))
                lastModeAt = 0
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_mode_switch_failed))
            }
        }
    }

    fun setSharedMode(mode: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setSharedMode(mode)
                update { it.copy(busy = false) }
                val label = when (mode) {
                    "shared" -> tr(R.string.proxy_scope_shared)
                    "both" -> tr(R.string.proxy_scope_both)
                    else -> tr(R.string.proxy_scope_local)
                }
                notify(tr(R.string.notify_scope_switched, label))
                doRefresh(true)
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_scope_switch_failed))
            }
        }
    }

  fun setAutostart(enabled: Boolean) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.setAutostart(enabled)
                update { it.copy(busy = false, status = it.status.copy(autostart = enabled)) }
                notify(if (enabled) tr(R.string.notify_boot_on) else tr(R.string.notify_boot_off))
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_boot_set_failed))
            }
        }
    }

  fun setDnsIpv6(enabled: Boolean) {
    if (_state.value.busy) return
    if (!readyOrHint()) return
    viewModelScope.launch {
      update { it.copy(busy = true) }
      try {
        repo.setDnsIpv6(enabled)
        update { it.copy(busy = false, status = it.status.copy(dnsIpv6 = enabled)) }
        notify(if (enabled) tr(R.string.notify_dualstack_on) else tr(R.string.notify_dualstack_off))
        runCatching { doRefresh(true) }
      } catch (e: Exception) {
        update { it.copy(busy = false) }
        notify(e.message ?: tr(R.string.err_dualstack_set_failed))
      }
    }
  }

    // ---- nodes ----

    fun loadNodes(onDone: (() -> Unit)? = null) {
        if (!ready()) {
            onDone?.invoke()
            return
        }
        val seq = ++nodesRequestSeq
        viewModelScope.launch {
            try {
                val nodes = repo.nodes()
                // Only the newest request may apply its result. This prevents an
                // older response from overwriting a refresh queued by save/delete.
                if (seq != nodesRequestSeq) return@launch
                val s = _state.value
                val running = s.status.running && s.status.reachable
                val persisted = nodes.group("PROXY")?.defaultSelected.orEmpty()
                val resolved = when {
                    running && switchLoopJob?.isActive == true -> s.proxyNow
                    running -> s.proxyNow.ifBlank { persisted }
                    else -> persisted.ifBlank { s.proxyNow }
                }
                if (!running) confirmedProxyNow = resolved
                val groupDefaults = (BUSINESS_GROUPS +
                    _state.value.customGroups.filter { it.enabled }.map { it.name })
                    .distinct().mapNotNull { g ->
                    nodes.group(g)?.defaultSelected?.takeIf { it.isNotBlank() }?.let { g to it }
                }.toMap()
                update {
                    it.copy(
                        nodes = nodes,
                        proxyNow = resolved,
                        groupNow = if (running && it.groupNow.isNotEmpty()) it.groupNow else groupDefaults,
                    )
                }
                persistNodes(nodes, resolved)
                onDone?.invoke()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                // A superseded request must not notify either: the newest one owns
                // the failure message and the short-window dedupe is only a backstop.
                if (seq != nodesRequestSeq) return@launch
                val text = if (e is RootShell.ModuleCommandException && e.code == NODES_INDEX_MISSING) {
                    tr(R.string.notify_nodes_index_missing)
                } else {
                    e.message ?: tr(R.string.err_nodes_read_failed)
                }
                notify(text)
            }
        }
    }

    private fun currentProxyTarget(): String =
        _state.value.proxyNow.ifBlank { _state.value.nodes.group("PROXY")?.defaultSelected.orEmpty() }

    /**
     * Smart group to hint when PROXY is stuck on DIRECT after the first
     * subscription is imported. Returns null when no hint is warranted:
     * core stopped, no subscription with nodes, or the user already selected
     * a proxy node. Kept as a pure function so dashboard and nodes screens
     * show the same hint without duplicating the condition.
     */
    fun directProxyHintTarget(): String? {
        val st = _state.value
        if (!st.status.running) return null
        if (st.proxyNow.trim() != "DIRECT") return null
        val first = st.subs.firstOrNull { it.nodeCount > 0 } ?: return null
        return smartGroupName(first.name)
    }

    private fun markPersistedSelected(target: String) {
        update { st ->
            val groups = st.nodes.groups.map { if (it.name == "PROXY") it.copy(defaultSelected = target) else it }
            st.copy(nodes = st.nodes.copy(groups = groups))
        }
    }

    private fun ensureSwitchLoop() {
        if (switchLoopJob?.isActive == true) return
        switchLoopJob = viewModelScope.launch {
            try {
                while (true) {
                    val target = pendingSwitchTarget ?: break
                    pendingSwitchTarget = null
                    val ok = try {
                        MihomoApi.switchProxy("PROXY", target)
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        false
                    }
                    val newer = pendingSwitchTarget
                    if (ok) {
                        confirmedProxyNow = target
                        if (newer == null) {
                            update { it.copy(proxyNow = target) }
                            schedulePersistSelection(target)
                        }
                    } else if (newer == null) {
                        val rollback = confirmedProxyNow.ifBlank {
                            _state.value.nodes.group("PROXY")?.defaultSelected.orEmpty()
                        }
                        update { it.copy(proxyNow = rollback) }
                        notify(tr(R.string.notify_node_switch_rolled_back))
                    }
                }
            } finally {
                switchLoopJob = null
                if (pendingSwitchTarget != null) ensureSwitchLoop()
            }
        }
    }

    /** Optimistically select a PROXY member (Smart · sub or effective node name). */
    fun selectProxy(target: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        val wanted = target.trim()
        if (wanted.isBlank()) return
        val running = _state.value.status.running && _state.value.status.reachable
        update { it.copy(proxyNow = wanted) }
        if (running) {
            pendingSwitchTarget = wanted
            ensureSwitchLoop()
        } else {
            pendingSwitchTarget = null
            schedulePersistSelection(wanted)
        }
    }

    /** Select a member of a fixed business group or an enabled custom group. */
    fun selectBusiness(group: String, target: String) {
        val known = group in BUSINESS_GROUPS ||
            _state.value.customGroups.any { it.enabled && it.name == group }
        if (!known || _state.value.busy) return
        if (!readyOrHint()) return
        val wanted = target.trim()
        if (wanted.isBlank()) return
        val previous = _state.value.groupNow[group]
            ?: _state.value.nodes.group(group)?.defaultSelected.orEmpty()
        update { it.copy(groupNow = it.groupNow + (group to wanted)) }
        val running = _state.value.status.running && _state.value.status.reachable
        viewModelScope.launch {
            try {
                if (running && !MihomoApi.switchProxy(group, wanted)) {
                    update { it.copy(groupNow = it.groupNow + (group to previous)) }
                    notify(tr(R.string.notify_node_switch_rolled_back))
                    return@launch
                }
                repo.preselectProxy(wanted, group)
                update { st ->
                    val groups = st.nodes.groups.map {
                        if (it.name == group) it.copy(defaultSelected = wanted) else it
                    }
                    st.copy(nodes = st.nodes.copy(groups = groups))
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_selection_save_failed))
            }
        }
    }

    private fun schedulePersistSelection(target: String) {
        pendingPersistTarget = target
        selectionRevision += 1
        selectionDirty = true
        if (persistLoopJob?.isActive == true) return
        persistLoopJob = viewModelScope.launch {
            try {
                while (true) {
                    val first = pendingPersistTarget ?: break
                    val rev = selectionRevision
                    delay(PERSIST_DEBOUNCE_MS)
                    if (pendingPersistTarget != first || selectionRevision != rev) continue
                    var wrote = false
                    persistMutex.withLock {
                        if (pendingPersistTarget == first && selectionRevision == rev) {
                            pendingPersistTarget = null
                            wrote = true
                            try {
                                repo.preselectProxy(first)
                                markPersistedSelected(first)
                                if (selectionRevision == rev) selectionDirty = false
                            } catch (e: CancellationException) {
                                throw e
                            } catch (e: Exception) {
                                notify(e.message ?: tr(R.string.err_selection_save_failed))
                            }
                        }
                    }
                    if (!wrote) continue
                }
            } finally {
                persistLoopJob = null
                if (pendingPersistTarget != null) schedulePersistSelection(pendingPersistTarget!!)
            }
        }
    }

    /** Make the final optimistic target durable before start or a structural op. */
    private suspend fun flushPendingSelection() {
        if (!selectionDirty) return
        val target = pendingPersistTarget ?: currentProxyTarget()
        if (target.isBlank()) return
        pendingPersistTarget = null
        selectionRevision += 1
        val rev = selectionRevision
        persistLoopJob?.cancel()
        persistLoopJob = null
        try {
            persistMutex.withLock {
                try {
                    repo.preselectProxy(target)
                    markPersistedSelected(target)
                    if (selectionRevision == rev) selectionDirty = false
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    notify(e.message ?: tr(R.string.err_selection_save_failed))
                }
            }
        } catch (e: CancellationException) {
            throw e
        }
    }

    fun testGroup(group: String) {
        if (_state.value.testingGroup != null) return
        if (!readyOrHint()) return
        if (!_state.value.status.running || !_state.value.status.reachable) {
            notify(tr(R.string.notify_core_not_running_probe))
            return
        }
        viewModelScope.launch {
            update { it.copy(testingGroup = group) }
            try {
                val delays = repo.delayGroup(group)
                update {
                    it.copy(
                        delays = it.delays + delays,
                        testingGroup = null,
                    )
                }
                if (delays.isEmpty()) notify(tr(R.string.notify_no_latency_data))
            } catch (e: Exception) {
                update { it.copy(testingGroup = null) }
                notify(tr(R.string.err_probe_failed))
            }
        }
    }

    /** Single-node latency test, triggered by tapping the latency area of a node card. */
    fun testSingleNode(node: String) {
        val s = _state.value
        if (s.testingNode != null || s.testingGroup != null) return
        if (!readyOrHint()) return
        if (!s.status.running || !s.status.reachable) {
            notify(tr(R.string.notify_core_not_running_probe))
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
                if (d == null) notify(tr(R.string.notify_probe_timeout, node))
            } catch (e: Exception) {
                update {
                    it.copy(
                        testingNode = null,
                        delays = it.delays - node,
                        failedDelays = it.failedDelays + node,
                    )
                }
                notify(tr(R.string.err_probe_failed))
            }
        }
    }

    // ---- subscriptions ----

    fun loadSubscriptions(silent: Boolean = false) {
        if (!ready()) return
        viewModelScope.launch {
            try {
                val subs = repo.subList()
                update { it.copy(subs = subs) }
                persistSubs(subs)
            } catch (e: Exception) {
                if (!silent) notify(e.message ?: tr(R.string.err_subs_read_failed))
            }
        }
    }

    /**
     * Persist the subscription list into the cold-start snapshot (IO thread,
     * serialized with the other snapshot writers). Best effort: a failed write
     * only delays the next instant-open, it never blocks or errors the UI.
     */
    private suspend fun persistSubs(subs: List<SubInfo>) {
        withContext(Dispatchers.IO) {
            snapshotMutex.withLock {
                snapSubs = subs
                runCatching { writeSnapshotLocked() }
            }
        }
    }

    /** Persist the node index + confirmed selection; mirrors [persistSubs]. */
    private suspend fun persistNodes(nodes: NodesData, proxyNow: String) {
        withContext(Dispatchers.IO) {
            snapshotMutex.withLock {
                snapNodes = nodes
                snapProxyNow = proxyNow
                runCatching { writeSnapshotLocked() }
            }
        }
    }

    /** Keeps a deletion in the snapshot even if the follow-up reload fails. */
    private suspend fun removeSubFromSnapshot(name: String) {
        withContext(Dispatchers.IO) {
            snapshotMutex.withLock {
                snapSubs = snapSubs.filterNot { it.name == name }
                runCatching { writeSnapshotLocked() }
            }
        }
    }

    /** Caller must hold [snapshotMutex]. */
    private fun writeSnapshotLocked() {
        Graph.snapshots.save(
            ColdStartSnapshot(snapSubs, snapNodes, snapProxyNow, System.currentTimeMillis()),
        )
    }

    fun loadSubscriptionForEdit(name: String, onLoaded: (SubInfo?) -> Unit) {
        if (!ready()) {
            onLoaded(null)
            return
        }
        viewModelScope.launch {
            try {
                onLoaded(repo.subGet(name))
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_subs_read_failed))
                onLoaded(null)
            }
        }
    }

    /**
     * Save the subscription editor form.
     * - New subscription: `sub add` downloads/validates the first snapshot, so
     *   confirming the editor effectively saves and updates in one step.
     * - Existing subscription: `sub edit` only persists settings (URL, filters,
     *   headers, metadata); refreshing stays an explicit card action (`↻`).
     * onResult(savedName, completed): success returns the persisted name and
     * true so the editor can close; failure returns null/false and keeps it open.
     */
    fun saveSubscription(
        originalName: String?,
        draft: SubscriptionDraft,
        onResult: (savedName: String?, completed: Boolean) -> Unit,
    ) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        val isNew = originalName == null
        viewModelScope.launch {
            update { it.copy(busy = true) }
            var savedName: String? = originalName
            try {
                flushPendingSelection()
                val result = if (isNew) repo.subAdd(draft) else repo.subEdit(originalName, draft)
                savedName = result.optJSONObject("subscription")?.optString("name")?.takeIf { it.isNotBlank() }
                    ?: originalName?.takeIf { it.isNotBlank() }
                    ?: draft.name.trim().takeIf { it.isNotBlank() }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_subs_save_failed))
                onResult(null, false)
                return@launch
            }
            if (savedName.isNullOrBlank()) {
                update { it.copy(busy = false) }
                notify(tr(R.string.notify_subs_saved_unknown_name))
                onResult(null, false)
                return@launch
            }
            update { it.copy(busy = false) }
            notify(if (isNew) tr(R.string.notify_subs_added, savedName) else tr(R.string.notify_subs_saved, savedName))
            onResult(savedName, true)
            runCatching { doRefresh(true) }
            loadSubscriptions(true)
            loadNodes()
        }
    }

    /**
     * Refresh one subscription, or all of them concurrently.
     *
     * Fine-grained state: each card tracks its own progress via [updatingIds],
     * so only the tapped card shows a spinner and other cards stay interactive.
     * "Update all" fans out to N independent `sub update <name>` processes
     * (bounded by SEMAPHORE) so downloads overlap; the CLI's UpdateOne keeps its
     * file lock only around the short commit phase. Pending node selection is
     * flushed once at the entry point, never inside the child tasks.
     */
    fun updateSubscription(nameOrAll: String, modeOverride: String? = null) {
        if (!readyOrHint()) return
        val s = _state.value
        if (nameOrAll == "all") {
            if (s.updatingAll) return
            val names = s.subs.map { it.name }
            if (names.isEmpty()) return
            viewModelScope.launch {
                update { it.copy(updatingAll = true, updatingIds = names.toSet()) }
                runCatching { flushPendingSelection() }
                val semaphore = Semaphore(SUB_UPDATE_CONCURRENCY)
                val okCount = java.util.concurrent.atomic.AtomicInteger(0)
                val failCount = java.util.concurrent.atomic.AtomicInteger(0)
                val failReasons = java.util.Collections.synchronizedList(mutableListOf<String>())
                // One child coroutine per subscription; each refreshes its own
                // card as soon as it finishes (first done, first spinner off).
                val jobs = names.map { name ->
                    async(Dispatchers.IO) {
                        semaphore.withPermit {
                            try {
                                repo.subUpdate(name, modeOverride)
                                okCount.incrementAndGet()
                            } catch (e: Exception) {
                                failCount.incrementAndGet()
                                failReasons += "$name: ${e.message ?: "失败"}"
                            } finally {
                                // Per-card refresh + clear this card's spinner.
                                loadSubscriptions(true)
                                update { it.copy(updatingIds = it.updatingIds - name) }
                            }
                        }
                    }
                }
                jobs.awaitAll()
                update { it.copy(updatingAll = false, updatingIds = emptySet()) }
                loadSubscriptions(true)
                runCatching { doRefresh(true) }
                loadNodes()
                val summary = if (failCount.get() == 0) {
                    tr(R.string.notify_subs_updated_count, okCount.get(), names.size)
                } else {
                    tr(R.string.notify_subs_updated_count_partial, okCount.get(), names.size, failCount.get())
                }
                notify(summary)
                if (failReasons.isNotEmpty()) {
                    notify(failReasons.joinToString("\n"))
                }
            }
            return
        }

        // Single subscription.
        if (nameOrAll in s.updatingIds) return
        viewModelScope.launch {
            update { it.copy(updatingIds = it.updatingIds + nameOrAll) }
            runCatching { flushPendingSelection() }
            var error: String? = null
            try {
                repo.subUpdate(nameOrAll, modeOverride)
            } catch (e: Exception) {
                error = e.message ?: tr(R.string.err_subs_update_failed)
            }
            // Refresh this card's data (node count / traffic / time / lastError)
            // and clear its spinner; errors surface in the card's red lastError.
            loadSubscriptions(true)
            // Also pull the node index so the persisted snapshot's node part
            // stays in sync with the just-updated subscription (cold start then
            // opens with the refreshed node list, not the pre-update one).
            loadNodes()
            update { it.copy(updatingIds = it.updatingIds - nameOrAll) }
            if (error == null) {
                notify(tr(R.string.notify_subs_updated_named, nameOrAll))
            } else {
                notify(tr(R.string.notify_subs_update_failed_named, nameOrAll, error))
            }
            runCatching { doRefresh(true) }
        }
    }

    fun deleteSubscription(name: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                flushPendingSelection()
                repo.subRemove(name)
                removeSubFromSnapshot(name)
                update { it.copy(busy = false) }
                notify(tr(R.string.notify_subs_deleted, name))
                runCatching { doRefresh(true) }
                loadSubscriptions(true)
                loadNodes()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_subs_delete_failed))
            }
        }
    }

    /**
     * Copy the full subscription URL to the clipboard. Does not take the global
     * busy lock; `sub list` masks the URL, so the full value is read via `sub get`.
     * The clip is marked sensitive so Android 13+ hides it from clipboard preview.
     */
    fun copySubscriptionUrl(name: String) {
        if (!readyOrHint()) return
        viewModelScope.launch {
            try {
                val url = repo.subGet(name).url.trim()
                if (url.isBlank() || url.contains("***")) {
                    notify(tr(R.string.err_copy_failed))
                    return@launch
                }
                withContext(Dispatchers.Main) {
                    val cm = getApplication<Application>().getSystemService(ClipboardManager::class.java)
                    val clip = ClipData.newPlainText("subscription", url)
                    clip.description.extras = PersistableBundle().apply {
                        putBoolean("android.content.extra.IS_SENSITIVE", true)
                    }
                    cm?.setPrimaryClip(clip)
                }
                notify(tr(R.string.notify_subs_link_copied))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                notify(tr(R.string.err_copy_failed))
            }
        }
    }
    // ---- rules ----

    fun loadRules() {
        if (!ready()) return
        viewModelScope.launch {
            try {
                val res = repo.rulesList()
                // Task #047: surface the active region; when none is selected,
                // best-effort detect one (SIM/locale) as an informational hint.
                val detected = if (!res.region.selected) RegionDetector.detect(getApplication()) else ""
                update {
                    it.copy(
                        rules = res.files,
                        rulesAuto = res.auto,
                        rulesRegion = res.region,
                        detectedRegion = detected,
                    )
                }
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_rules_read_failed))
            }
        }
    }

    fun updateRule(name: String) {
        val cur = _state.value
        if (cur.rulesUpdatingAll || cur.rulesUpdating.isNotEmpty()) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            if (name == "all") {
                update { it.copy(rulesUpdatingAll = true) }
            } else {
                update { it.copy(rulesUpdating = it.rulesUpdating + name) }
            }
            try {
                val outcome = repo.rulesUpdate(name)
                val label = if (name == "all") tr(R.string.notify_ruleset) else tr(R.string.notify_ruleset_named, name)
                notify(if (outcome == "unchanged") tr(R.string.notify_ruleset_up_to_date, label) else tr(R.string.notify_ruleset_updated, label))
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_rules_update_failed))
            } finally {
                if (name == "all") {
                    update { it.copy(rulesUpdatingAll = false) }
                } else {
                    update { it.copy(rulesUpdating = it.rulesUpdating - name) }
                }
                loadRules()
            }
        }
    }

    fun setRulesAutoUpdate(enabled: Boolean) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.rulesSetAutoUpdate(enabled)
                update { it.copy(busy = false) }
                notify(if (enabled) tr(R.string.notify_rules_auto_on) else tr(R.string.notify_rules_auto_off))
                loadRules()
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_rules_auto_set_failed))
            }
        }
    }

    // ---- apps ----

    fun loadAppsPolicy(force: Boolean = false) {
        if (!ready()) return
        if (_state.value.appsPolicyRequiresReload && !force) return
        if (appsMutationJob?.isActive == true || appsDraft != null) return
        viewModelScope.launch {
            try {
                val policy = repo.appsPolicy()
                // A draft or an in-flight write started while we were loading.
                // Do not let a stale read overwrite it.
                if (appsMutationJob?.isActive == true || appsDraft != null) return@launch
                appsConfirmed = policy
                update {
                    it.copy(
                        appsPolicy = policy,
                        appsPolicyLoaded = true,
                        appsPolicyRequiresReload = false,
                        appsPolicyError = "",
                    )
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_apps_read_failed))
            }
        }
    }

    fun setAppPolicy(spec: String, mode: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.appsSet(spec, mode)
                update { it.copy(busy = false) }
                notify(tr(R.string.notify_apps_policy_saved, spec, mode))
                loadAppsPolicy()
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_apps_policy_save_failed))
            }
        }
    }

    fun removeAppPolicy(spec: String) {
        if (_state.value.busy) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(busy = true) }
            try {
                repo.appsRemove(spec)
                update { it.copy(busy = false) }
                notify(tr(R.string.notify_apps_policy_removed, spec))
                loadAppsPolicy()
                runCatching { doRefresh(true) }
            } catch (e: Exception) {
                update { it.copy(busy = false) }
                notify(e.message ?: tr(R.string.err_apps_policy_remove_failed))
            }
        }
    }

    // ---- custom routing rules ----

    fun loadCustomRules(showError: Boolean = false) {
        viewModelScope.launch {
            try {
                val (rules, revision) = repo.customRulesList()
                update {
                    it.copy(
                        customRules = rules,
                        customRulesRevision = revision,
                        customRulesLoaded = true,
                    )
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (showError) notify(customRuleErrorText(e))
            }
        }
    }

    /**
     * Replaces the whole rule list in one `rules custom apply` call (same
     * all-or-nothing transaction as apps apply). On failure the UI re-reads
     * the confirmed state from disk so the toggle/delete rolls back visibly.
     */
    fun saveCustomRules(next: List<CustomRule>, successMessage: String) {
        if (_state.value.customRulesSaving) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(customRulesSaving = true) }
            try {
                val (rules, revision) = repo.customRulesApply(next)
                update {
                    it.copy(
                        customRules = rules,
                        customRulesRevision = revision,
                        customRulesLoaded = true,
                        customRulesSaving = false,
                    )
                }
                notify(successMessage)
                runCatching { doRefresh(true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                update { it.copy(customRulesSaving = false) }
                notify(customRuleErrorText(e))
                runCatching {
                    val (rules, revision) = repo.customRulesList()
                    update {
                        it.copy(
                            customRules = rules,
                            customRulesRevision = revision,
                            customRulesLoaded = true,
                        )
                    }
                }
            }
        }
    }

    // ---- custom policy groups ----

    fun loadCustomGroups(showError: Boolean = false) {
        viewModelScope.launch {
            try {
                val (groups, _) = repo.customGroupsList()
                update { it.copy(customGroups = groups, customGroupsLoaded = true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (showError) notify(e.message ?: tr(R.string.err_groups_load_failed))
            }
        }
    }

    fun saveCustomGroups(next: List<CustomGroup>, successMessage: String) {
        if (_state.value.customGroupsSaving) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(customGroupsSaving = true) }
            try {
                val (groups, _) = repo.customGroupsApply(next)
                update {
                    it.copy(
                        customGroups = groups,
                        customGroupsLoaded = true,
                        customGroupsSaving = false,
                    )
                }
                notify(successMessage)
                loadNodes()
                runCatching { doRefresh(true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                update { it.copy(customGroupsSaving = false) }
                notify(e.message ?: tr(R.string.err_groups_save_failed))
                runCatching {
                    val (groups, _) = repo.customGroupsList()
                    update { it.copy(customGroups = groups, customGroupsLoaded = true) }
                }
            }
        }
    }

    /** Save groups then rules in one flow (group editor one-stop save). */
    fun saveGroupWithRules(
        groups: List<CustomGroup>,
        rules: List<CustomRule>,
        replaceActions: List<String>,
        successMessage: String,
    ) {
        if (_state.value.customGroupsSaving) return
        if (!readyOrHint()) return
        viewModelScope.launch {
            update { it.copy(customGroupsSaving = true) }
            try {
                val (savedGroups, savedRules, revision) =
                    repo.customGroupsApplyWithRules(groups, rules, replaceActions)
                update {
                    it.copy(
                        customGroups = savedGroups,
                        customGroupsLoaded = true,
                        customRules = savedRules,
                        customRulesRevision = revision,
                        customRulesLoaded = true,
                        customGroupsSaving = false,
                    )
                }
                notify(successMessage)
                loadNodes()
                runCatching { doRefresh(true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                update { it.copy(customGroupsSaving = false) }
                notify(e.message ?: tr(R.string.err_groups_save_failed))
                runCatching {
                    val (groupsNow, _) = repo.customGroupsList()
                    val (rulesNow, revisionNow) = repo.customRulesList()
                    update {
                        it.copy(
                            customGroups = groupsNow,
                            customGroupsLoaded = true,
                            customRules = rulesNow,
                            customRulesRevision = revisionNow,
                            customRulesLoaded = true,
                        )
                    }
                }
            }
        }
    }

    private fun customRuleErrorText(e: Throwable): String {
        val code = (e as? RootShell.ModuleCommandException)?.code.orEmpty()
        val msg = e.message.orEmpty()
        return when {
            code == "not_allowed" -> tr(R.string.err_rule_not_supported)
            msg.contains("3gppnetwork.org") -> tr(R.string.route_rules_err_3gpp)
            msg.contains("non-ASCII") -> tr(R.string.err_rule_non_ascii)
            code == "reload_failed" || msg.contains("hot reload") -> tr(R.string.err_rule_hot_reload_failed)
            code == "corrupt_data" -> tr(R.string.err_rule_corrupt)
            code == "validation_failed" -> tr(R.string.err_rule_invalid_format)
            msg.isNotBlank() -> msg
            else -> tr(R.string.err_rule_save_failed)
        }
    }

    private fun editAppsDraft(transform: (AppsPolicyDraft) -> AppsPolicyDraft) {
        val current = _state.value
        if (!current.appsPolicyLoaded || current.appsPolicyRequiresReload) return
        val next = transform(appsDraft ?: appsConfirmed.editableDraft())
        appsDraft = next.takeUnless { it.samePolicy(appsConfirmed) }
        update { it.copy(appsPolicyDraft = appsDraft) }
    }

    /** Mode switching only edits the draft (both lists are retained). */
    fun appsSetMode(mode: String) {
        if (mode != "off" && mode != "blacklist" && mode != "whitelist") return
        editAppsDraft { it.copy(mode = mode) }
    }

    /** Toggles an app in the list active for the draft's current mode. */
    fun appsToggle(packageName: String) {
        val mode = _state.value.appsPolicyDraft?.mode ?: _state.value.appsPolicy.mode
        if (mode != "blacklist" && mode != "whitelist") return
        editAppsDraft { it.toggleUserApp(packageName) }
    }

    fun appsRemoveUnresolved() {
        val unresolved = _state.value.appsPolicy.unresolved.toSet()
        editAppsDraft { it.removeUnresolved(unresolved) }
    }

    /**
     * Called when leaving the app-proxy screen (top bar back, system back) or
     * when the activity goes to background (ON_STOP). All edits since the last
     * flush are submitted in one `apps apply`, using the latest confirmed
     * revision. Requests while a write is in flight are coalesced, and edits
     * made during the write are kept for the next flush.
     */
    fun requestAppsPolicyFlush() {
        val state = _state.value
        if (!state.appsPolicyLoaded || state.appsPolicyRequiresReload) return
        if (appsDraft == null && appsMutationJob?.isActive != true) return
        appsRequested = appsDraft ?: appsConfirmed.editableDraft()
        if (appsMutationJob?.isActive == true) return
        update { it.copy(appsPolicySaving = true) }
        appsMutationJob = viewModelScope.launch {
            try {
                appsMutationMutex.withLock {
                    while (appsRequested != null) {
                        val requested = appsRequested!!
                        appsRequested = null
                        if (requested.samePolicy(appsConfirmed)) continue
                        val applied = repo.appsApply(requested.mode, requested.entries, appsConfirmed.revision)
                        val latest = appsDraft ?: appsConfirmed.editableDraft()
                        appsConfirmed = applied
                        appsDraft = latest.takeUnless { it.samePolicy(applied) }
                        update { it.copy(appsPolicy = applied, appsPolicyDraft = appsDraft) }
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                appsRequested = null
                update {
                    it.copy(
                        appsPolicyRequiresReload = true,
                        appsPolicyError = e.message ?: tr(R.string.err_apps_save_failed),
                    )
                }
                notify(e.message ?: tr(R.string.err_apps_save_failed))
            } finally {
                update { it.copy(appsPolicySaving = false) }
            }
        }
    }

    /** Failure leaves the draft visible but locked until the user reloads it. */
    fun appsDiscardAndReload() {
        if (appsMutationJob?.isActive == true) return
        appsDraft = null
        appsRequested = null
        update {
            it.copy(
                appsPolicyDraft = null,
                appsPolicyRequiresReload = false,
                appsPolicyError = "",
            )
        }
        loadAppsPolicy(force = true)
    }

    // ---- probe / core / logs / diagnose ----

    fun loadProbe() {
        if (!ready()) return
        viewModelScope.launch {
            try {
                val items = repo.probe()
                update { it.copy(probe = items) }
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_probe_env_failed))
            }
        }
    }

    fun loadCore() {
        if (!ready()) return
        viewModelScope.launch {
            try {
                val core = repo.coreStatus()
                update { it.copy(core = core) }
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_core_status_failed))
            }
        }
    }

    fun loadLogs(target: String, onLoaded: (Boolean) -> Unit = {}) {
        if (!ready()) return
        viewModelScope.launch {
            update { it.copy(logsTarget = target) }
            try {
                val text = repo.logs(target)
                update { it.copy(logs = text) }
                onLoaded(true)
            } catch (e: Exception) {
                notify(e.message ?: tr(R.string.err_logs_read_failed))
                onLoaded(false)
            }
        }
    }

    suspend fun generateDiagnoseFile(): File? {
        if (!ready()) {
            notify(tr(R.string.notify_need_root_module_ready))
            return null
        }
        return try {
            val res = repo.diagnose()
            val text = repo.readFile(res.bundlePath, 40)
            val out = withContext(Dispatchers.IO) {
                val dir = getApplication<Application>().cacheDir
                dir.listFiles()?.forEach { old ->
                    if (old.isFile && old.name.startsWith("MioBPF-diagnose") && old.name != "MioBPF-diagnose.json") {
                        old.delete()
                    }
                }
                File(dir, "MioBPF-diagnose.json").apply {
                    writeText(text)
                }
            }
            notify(tr(R.string.notify_diag_generated, res.bytes, res.files))
            out
        } catch (e: Exception) {
            notify(e.message ?: tr(R.string.err_diag_failed))
            null
        }
    }

    // ---- helpers ----

    private suspend fun procMetrics(pid: Int): DaemonClient.ProcMetrics? {
        // Normal path: daemon reads the proc files; zero su calls on the
        // dashboard even when the App was never granted root.
        DaemonClient.procMetrics(pid)?.let { return it }
        // Fallback only when the daemon is unavailable / incompatible.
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
        return DaemonClient.ProcMetrics(utime + stime, rss, total)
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
