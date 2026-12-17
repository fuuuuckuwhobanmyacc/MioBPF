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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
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
import com.miobpf.manager.ui.component.UsageBar
import com.miobpf.manager.ui.daysUntil
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatExpire
import com.miobpf.manager.ui.formatIso
import com.miobpf.manager.ui.formatPercent
import com.miobpf.manager.ui.formatRate
import com.miobpf.manager.ui.formatUptime
import com.miobpf.manager.ui.parseIsoMillis
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.MiuixScrollBehavior
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.icon.extended.Refresh
import top.yukonga.miuix.kmp.overlay.OverlayDialog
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
    var showModeDialog by remember { mutableStateOf(false) }

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                AdaptiveTopAppBar(
                    title = stringResource(R.string.dashboard_title),
                    color = barColor,
                    scrollBehavior = scrollBehavior,
                    actions = {
                        IconButton(onClick = { viewModel.refresh() }) {
                            Icon(
                                imageVector = MiuixIcons.Refresh,
                                contentDescription = stringResource(R.string.common_refresh),
                                tint = colorScheme.onSurface,
                            )
                        }
                    },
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
                CurrentSubscriptionCard(state = state, viewModel = viewModel, onOpenSubscriptions = onOpenSubscriptions)
            }
            item {
                Spacer(Modifier.height(12.dp))
                AppCard {
                    InfoRow(
                        title = stringResource(R.string.dashboard_outbound_mode),
                        content = modeLabel(state.mode) + "  ›",
                        onClick = { showModeDialog = true },
                    )
                    InfoRow(
                        title = stringResource(R.string.dashboard_current_node),
                        content = currentNodelabel(state) + "  ›",
                        onClick = onOpenNodes,
                    )
                }
            }
            item { Spacer(Modifier.height(12.dp)) }
        }
    }

    if (showModeDialog) {
        ModeDialog(
            current = state.mode,
            onDismiss = { showModeDialog = false },
            onSelect = { mode ->
                showModeDialog = false
                viewModel.setMode(mode)
            },
        )
    }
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
private fun CurrentSubscriptionCard(
    state: UiState,
    viewModel: AppViewModel,
    onOpenSubscriptions: () -> Unit,
) {
    val cur = state.currentSub
    AppCard {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = stringResource(R.string.dashboard_sub_title),
                    modifier = Modifier.weight(1f),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                if (cur != null) {
                    StatusTag(
                        label = stringResource(R.string.subs_in_use),
                        backgroundColor = colorScheme.primary.copy(alpha = 0.14f),
                        contentColor = colorScheme.primary,
                    )
                }
            }
            if (cur == null) {
                Spacer(Modifier.height(8.dp))
                Text(
                    text = if (state.currentSubLoaded) stringResource(R.string.sub_none) else stringResource(R.string.common_loading),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                if (state.currentSubLoaded) {
                    Spacer(Modifier.height(8.dp))
                    TextButton(
                        text = stringResource(R.string.subs_add),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = onOpenSubscriptions,
                    )
                }
                return@Column
            }
            Spacer(Modifier.height(6.dp))
            Text(
                text = cur.name,
                style = MiuixTheme.textStyles.title4,
                color = colorScheme.onSurface,
                fontWeight = FontWeight.SemiBold,
            )
            if (cur.profileTitle.isNotBlank() && cur.profileTitle != cur.name) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = cur.profileTitle,
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            }
            Spacer(Modifier.height(10.dp))

            val ui = cur.userInfo
            if (ui == null) {
                Text(
                    text = stringResource(R.string.sub_no_usage),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            } else {
                if (cur.total > 0) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = stringResource(R.string.sub_used_total, formatBytes(cur.used), formatBytes(cur.total)),
                            modifier = Modifier.weight(1f),
                            style = MiuixTheme.textStyles.body2,
                            color = colorScheme.onSurface,
                        )
                        Text(
                            text = formatPercent(cur.used, cur.total),
                            style = MiuixTheme.textStyles.footnote2,
                            color = if (cur.used > cur.total) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    UsageBar(
                        fraction = if (cur.total > 0) cur.used.toFloat() / cur.total.toFloat() else 0f,
                        color = if (cur.used > cur.total) colorScheme.error else colorScheme.primary,
                    )
                } else {
                    Text(
                        text = stringResource(R.string.sub_used_only, formatBytes(cur.used)),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurface,
                    )
                }
                Spacer(Modifier.height(8.dp))
                val date = formatExpire(cur.expire)
                val expired = cur.expire > 0 && daysUntil(cur.expire) < 0
                val expireText = if (date == null) {
                    stringResource(R.string.sub_no_expire)
                } else {
                    val d = daysUntil(cur.expire)
                    if (d < 0) stringResource(R.string.sub_expired, (-d).toInt(), date)
                    else stringResource(R.string.sub_expire, date, d.toInt())
                }
                Text(
                    text = expireText,
                    style = MiuixTheme.textStyles.footnote2,
                    color = if (expired) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                )
            }
            Spacer(Modifier.height(8.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = if (cur.updatedAt.isNotBlank()) stringResource(R.string.sub_updated, formatIso(cur.updatedAt)) else "",
                    modifier = Modifier.weight(1f),
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                TextButton(
                    text = stringResource(R.string.sub_update_now),
                    onClick = { viewModel.updateSubscription(cur.name) },
                )
            }
            if (cur.enabledCount > 1) {
                Text(
                    text = stringResource(R.string.sub_other_enabled, cur.enabledCount - 1),
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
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
private fun ModeDialog(current: String, onDismiss: () -> Unit, onSelect: (String) -> Unit) {
    val options = listOf("rule" to R.string.mode_rule, "global" to R.string.mode_global, "direct" to R.string.mode_direct)
    OverlayDialog(
        show = true,
        title = stringResource(R.string.dashboard_outbound_mode),
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            options.forEach { (value, labelRes) ->
                TextButton(
                    text = stringResource(labelRes) + if (value == current) "  ✓" else "",
                    modifier = Modifier.fillMaxWidth(),
                    colors = if (value == current) ButtonDefaults.textButtonColorsPrimary() else ButtonDefaults.textButtonColors(),
                    onClick = { onSelect(value) },
                )
            }
            Spacer(Modifier.height(4.dp))
            TextButton(
                text = stringResource(R.string.common_cancel),
                modifier = Modifier.fillMaxWidth(),
                onClick = onDismiss,
            )
        }
    }
}

@Composable
private fun modeLabel(mode: String): String = when (mode.lowercase()) {
    "rule" -> stringResource(R.string.mode_rule)
    "global" -> stringResource(R.string.mode_global)
    "direct" -> stringResource(R.string.mode_direct)
    else -> mode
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
