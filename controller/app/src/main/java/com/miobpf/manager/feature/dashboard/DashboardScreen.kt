package com.miobpf.manager.feature.dashboard

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.ui.component.AdaptiveTopAppBar
import com.miobpf.manager.ui.component.AppCard
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.InfoRow
import com.miobpf.manager.ui.component.StatusTag
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatIso
import com.miobpf.manager.ui.formatRate
import com.miobpf.manager.ui.formatUptime
import com.miobpf.manager.ui.parseIsoMillis
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.MiuixScrollBehavior
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.preference.ArrowPreference
import top.yukonga.miuix.kmp.preference.OverlayDropdownPreference
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic
import java.util.Locale

private val DownloadColor = Color(0xFF2196F3)
private val UploadColor = Color(0xFF4CAF50)

@Composable
fun DashboardScreen(
    state: UiState,
    viewModel: AppViewModel,
    blurBackdrop: LayerBackdrop?,
    bottomPadding: androidx.compose.ui.unit.Dp = 0.dp,
    onOpenNodes: () -> Unit = {},
    onOpenSubscriptions: () -> Unit = {},
) {
    val scrollBehavior = MiuixScrollBehavior()
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                AdaptiveTopAppBar(
                    title = stringResource(R.string.dashboard_title),
                    color = barColor,
                    scrollBehavior = scrollBehavior,
                )
            }
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .scrollEndHaptic()
                .overScrollVertical()
                .nestedScroll(scrollBehavior.nestedScrollConnection)
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding(),
                bottom = innerPadding.calculateBottomPadding() + bottomPadding + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            if (!state.rootGranted && !state.loading) {
                item {
                    HintCard(
                        text = stringResource(R.string.warn_no_root),
                        error = true,
                        modifier = Modifier.padding(top = 12.dp),
                    )
                }
            } else if (!state.moduleReady && !state.loading) {
                item {
                    HintCard(
                        text = stringResource(R.string.warn_no_module),
                        error = true,
                        modifier = Modifier.padding(top = 12.dp),
                    )
                }
            }
            if (state.status.lastError.isNotBlank()) {
                item {
                    HintCard(
                        text = state.status.lastError,
                        error = true,
                        modifier = Modifier.padding(top = 12.dp),
                    )
                }
            }

            item {
                ServiceCard(state = state, viewModel = viewModel, modifier = Modifier.padding(top = 12.dp))
            }
            item {
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    UsageCard(
                        title = stringResource(R.string.cpu_usage),
                        value = String.format(Locale.US, "%.1f%%", state.cpuPercent),
                        detail = if (state.status.running) "pid ${state.status.pid}" else "",
                        modifier = Modifier.weight(1f),
                    )
                    UsageCard(
                        title = stringResource(R.string.mem_usage),
                        value = String.format(Locale.US, "%.1f%%", state.memPercent),
                        detail = if (state.memBytes > 0) formatBytes(state.memBytes) else "",
                        modifier = Modifier.weight(1f),
                    )
                }
            }
            item {
                Spacer(Modifier.height(12.dp))
                AppCard {
                    InfoRow(
                        title = stringResource(R.string.dashboard_lan_ip),
                        content = state.lanIp.ifBlank { "—" },
                    )
                    val up = formatBytes(state.traffic?.uploadTotal ?: 0)
                    val down = formatBytes(state.traffic?.downloadTotal ?: 0)
                    InfoRow(
                        title = stringResource(R.string.dashboard_total_traffic),
                        content = stringResource(R.string.dashboard_traffic, up, down),
                    )
                }
            }
            item {
                Spacer(Modifier.height(12.dp))
                AppCard {
                    ModeDropdownRow(
                        state = state,
                        onSelect = { mode -> viewModel.setMode(mode) },
                    )
                    SharedModeDropdownRow(
                        state = state,
                        onSelect = { mode -> viewModel.setSharedMode(mode) },
                    )
                    ArrowPreference(
                        title = stringResource(R.string.dashboard_current_node),
                        summary = currentNodelabel(state),
                        enabled = state.rootGranted && state.moduleReady && !state.busy,
                        onClick = onOpenNodes,
                    )
                }
            }
            item { Spacer(Modifier.height(12.dp)) }
        }
    }
}

private val MODE_VALUES = listOf("rule", "global", "direct")
private val SHARED_MODE_VALUES = listOf("local", "shared", "both")

/** NetProxy-style outbound mode row: Miuix OverlayDropdownPreference popup with default theme colors. */
@Composable
private fun ModeDropdownRow(state: UiState, onSelect: (String) -> Unit) {
    val labels = listOf(
        stringResource(R.string.mode_rule),
        stringResource(R.string.mode_global),
        stringResource(R.string.mode_direct),
    )
    val index = MODE_VALUES.indexOf(state.mode.lowercase()).let { if (it >= 0) it else 0 }
    OverlayDropdownPreference(
        title = stringResource(R.string.dashboard_outbound_mode),
        items = labels,
        selectedIndex = index,
        enabled = state.rootGranted && state.moduleReady && !state.busy && !state.transition,
        onSelectedIndexChange = { i -> MODE_VALUES.getOrNull(i)?.let(onSelect) },
    )
}

/** NetProxy-style proxy scope row: same Miuix dropdown interaction as outbound mode. */
@Composable
private fun SharedModeDropdownRow(state: UiState, onSelect: (String) -> Unit) {
    val labels = listOf(
        stringResource(R.string.proxy_scope_local),
        stringResource(R.string.proxy_scope_shared),
        stringResource(R.string.proxy_scope_both),
    )
    val index = SHARED_MODE_VALUES.indexOf(state.sharedMode.lowercase()).let { if (it >= 0) it else 0 }
    OverlayDropdownPreference(
        title = stringResource(R.string.dashboard_proxy_scope),
        items = labels,
        selectedIndex = index,
        enabled = state.rootGranted && state.moduleReady && !state.busy && !state.transition,
        onSelectedIndexChange = { i -> SHARED_MODE_VALUES.getOrNull(i)?.let(onSelect) },
    )
}

@Composable
private fun ServiceCard(state: UiState, viewModel: AppViewModel, modifier: Modifier = Modifier) {
    val status = state.status
    val enabled = state.rootGranted && state.moduleReady && !state.transition && !state.busy
    val running = status.running
    val summary = when {
        state.transition -> stringResource(R.string.status_starting)
        running && status.reachable -> {
            val started = parseIsoMillis(status.startedAt)
            val uptime = if (started > 0) {
                formatUptime(((System.currentTimeMillis() - started) / 1000).coerceAtLeast(0))
            } else {
                ""
            }
            if (uptime.isNotBlank()) {
                "${stringResource(R.string.status_running)} · ${stringResource(R.string.dashboard_uptime)} $uptime"
            } else {
                stringResource(R.string.status_running)
            }
        }
        running -> stringResource(R.string.status_unknown)
        else -> stringResource(R.string.status_stopped)
    }
    AppCard(modifier = modifier) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = stringResource(R.string.service_status),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = if (running) stringResource(R.string.status_running) else stringResource(R.string.status_stopped),
                        style = MiuixTheme.textStyles.title3,
                        color = colorScheme.onSurface,
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = summary,
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                }
                Switch(
                    checked = running,
                    onCheckedChange = { if (enabled) viewModel.toggleService() },
                    enabled = enabled,
                )
            }
            if (running) {
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "↓ ${formatRate(state.downloadSpeed)}",
                        modifier = Modifier.weight(1f),
                        style = MiuixTheme.textStyles.body2,
                        color = DownloadColor,
                        fontWeight = FontWeight.Medium,
                    )
                    Text(
                        text = "↑ ${formatRate(state.uploadSpeed)}",
                        modifier = Modifier.weight(1f),
                        style = MiuixTheme.textStyles.body2,
                        color = UploadColor,
                        fontWeight = FontWeight.Medium,
                    )
                    if (status.ebpfInbounds > 0) {
                        StatusTag(
                            label = "eBPF",
                            backgroundColor = colorScheme.primary.copy(alpha = 0.14f),
                            contentColor = colorScheme.primary,
                        )
                    }
                }
                Spacer(Modifier.height(8.dp))
                SpeedChart(samples = state.trafficSamples, modifier = Modifier.fillMaxWidth().height(72.dp))
            }
        }
    }
}

@Composable
private fun UsageCard(title: String, value: String, detail: String, modifier: Modifier = Modifier) {
    AppCard(modifier = modifier) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(text = title, style = MiuixTheme.textStyles.body2, color = colorScheme.onSurface)
            Spacer(Modifier.height(8.dp))
            Text(text = value, style = MiuixTheme.textStyles.headline1, color = colorScheme.onSurfaceVariantSummary)
            if (detail.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(text = detail, style = MiuixTheme.textStyles.footnote2, color = colorScheme.onSurfaceVariantSummary)
            }
        }
    }
}

@Composable
private fun SpeedChart(samples: List<Pair<Long, Long>>, modifier: Modifier = Modifier) {
    val gridColor = colorScheme.onSurfaceVariantSummary.copy(alpha = 0.15f)
    Canvas(modifier = modifier) {
        for (i in 1..3) {
            val y = size.height * i / 4f
            drawLine(gridColor, Offset(0f, y), Offset(size.width, y), strokeWidth = 1.dp.toPx())
        }
        if (samples.size < 2) return@Canvas
        val max = samples.maxOf { maxOf(it.first, it.second) }.coerceAtLeast(1024L).toFloat()
        fun drawSeries(values: List<Long>, color: Color) {
            val path = Path()
            values.forEachIndexed { i, v ->
                val x = size.width * i / (values.size - 1).toFloat()
                val y = size.height * (1f - (v / max).coerceIn(0f, 1f))
                if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
            }
            drawPath(
                path = path,
                color = color,
                style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round),
            )
        }
        drawSeries(samples.map { it.second }, DownloadColor)
        drawSeries(samples.map { it.first }, UploadColor)
    }
}

@Composable
private fun currentNodelabel(state: UiState): String {
    val hint = state.nodeHint
    if (!hint.isNullOrBlank()) {
        return if (hint == "SMART") stringResource(R.string.node_smart_auto) else hint
    }
    val def = state.nodes.group("PROXY")?.defaultSelected ?: ""
    return when {
        def.isBlank() -> stringResource(R.string.node_none)
        def == "SMART" -> stringResource(R.string.node_smart_auto)
        else -> def
    }
}
