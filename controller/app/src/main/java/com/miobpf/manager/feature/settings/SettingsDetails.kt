package com.miobpf.manager.feature.settings

import android.content.Intent
import android.content.pm.PackageManager
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.AppPolicyEntry
import com.miobpf.manager.core.ProbeItem
import com.miobpf.manager.ui.component.AppCard
import com.miobpf.manager.ui.component.CircleActionButton
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.InfoRow
import com.miobpf.manager.ui.component.SecondaryTopBar
import com.miobpf.manager.ui.component.SelectionTabs
import com.miobpf.manager.ui.component.StatusTag
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatIso
import com.miobpf.manager.ui.formatLogsNewestFirst
import com.miobpf.manager.ui.formatServiceLogsNewestFirst
import com.miobpf.manager.ui.shortSha
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.InfiniteProgressIndicator
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.SmallTitle
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.basic.TextField
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.overlay.OverlayDialog
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic

private data class InstalledApp(val pkg: String, val label: String)

@Composable
private fun DetailScaffold(
    title: String,
    onBack: () -> Unit,
    barColor: Color = colorScheme.surface.copy(alpha = 0.92f),
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable (PaddingValues) -> Unit,
) {
    Scaffold(
        topBar = {
            SecondaryTopBar(
                title = title,
                onBack = onBack,
                color = barColor,
                actions = actions,
            )
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding -> content(innerPadding) }
}

// ---------------- Apps ----------------

@Composable
fun AppsScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    val context = LocalContext.current
    var allApps by remember { mutableStateOf<List<InstalledApp>>(emptyList()) }
    var showPicker by remember { mutableStateOf(false) }
    var picked by remember { mutableStateOf<InstalledApp?>(null) }
    var query by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        viewModel.loadAppsPolicy()
        if (allApps.isEmpty()) {
            allApps = loadInstalledApps(context)
        }
    }

    DetailScaffold(
        title = stringResource(R.string.apps_title),
        onBack = onBack,
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .scrollEndHaptic()
                .overScrollVertical()
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            item {
                HintCard(
                    text = when (state.appsPolicy.mode) {
                        "whitelist" -> stringResource(R.string.apps_mode_whitelist)
                        "blacklist" -> stringResource(R.string.apps_mode_blacklist)
                        else -> stringResource(R.string.apps_mode_unknown)
                    },
                )
            }
            if (state.appsPolicy.unresolved.isNotEmpty()) {
                item {
                    HintCard(
                        text = stringResource(R.string.apps_unresolved) + ": " + state.appsPolicy.unresolved.joinToString(", "),
                        error = true,
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
            }
            if (state.appsPolicy.entries.isEmpty()) {
                item {
                    HintCard(
                        text = stringResource(R.string.apps_empty),
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
            }
            items(state.appsPolicy.entries, key = { it.key + ":" + it.line }) { entry ->
                val label = allApps.firstOrNull { it.pkg == entry.packageName }?.label
                AppPolicyCard(
                    entry = entry,
                    label = label,
                    busy = state.busy,
                    onRemove = { viewModel.removeAppPolicy("${entry.userId}:${entry.packageName}") },
                    modifier = Modifier.padding(top = 8.dp),
                )
            }
            item {
                TextButton(
                    text = stringResource(R.string.apps_add),
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                    colors = ButtonDefaults.textButtonColorsPrimary(),
                    enabled = !state.busy,
                    onClick = { showPicker = true },
                )
            }
        }
    }

    if (showPicker) {
        val filtered = if (query.isBlank()) allApps else allApps.filter {
            it.label.contains(query, true) || it.pkg.contains(query, true)
        }
        OverlayDialog(
            show = true,
            title = stringResource(R.string.apps_picked_title),
            onDismissRequest = { showPicker = false },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                TextField(
                    value = query,
                    onValueChange = { query = it },
                    label = stringResource(R.string.apps_picked_search),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (filtered.isEmpty()) {
                    Text(
                        text = if (allApps.isEmpty()) stringResource(R.string.common_loading) else stringResource(R.string.common_none),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                } else {
                    LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 380.dp)) {
                        items(filtered, key = { it.pkg }) { app ->
                            TextButton(
                                text = app.label,
                                modifier = Modifier.fillMaxWidth(),
                                onClick = {
                                    picked = app
                                    showPicker = false
                                },
                            )
                        }
                    }
                }
                TextButton(
                    text = stringResource(R.string.common_cancel),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = { showPicker = false },
                )
            }
        }
    }

    val target = picked
    if (target != null) {
        OverlayDialog(
            show = true,
            title = target.label,
            onDismissRequest = { picked = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = target.pkg,
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.apps_policy_proxy),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = {
                            picked = null
                            viewModel.setAppPolicy("0:${target.pkg}", "proxy")
                        },
                    )
                    TextButton(
                        text = stringResource(R.string.apps_policy_bypass),
                        modifier = Modifier.weight(1f),
                        onClick = {
                            picked = null
                            viewModel.setAppPolicy("0:${target.pkg}", "bypass")
                        },
                    )
                }
                TextButton(
                    text = stringResource(R.string.common_cancel),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = { picked = null },
                )
            }
        }
    }
}

@Composable
private fun AppPolicyCard(
    entry: AppPolicyEntry,
    label: String?,
    busy: Boolean,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = label ?: entry.packageName,
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    fontWeight = FontWeight.Medium,
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    text = entry.packageName + " · uid " + entry.uids.joinToString(",") + (if (entry.resolved) "" else " · 未解析"),
                    style = MiuixTheme.textStyles.footnote2,
                    color = if (entry.resolved) colorScheme.onSurfaceVariantSummary else colorScheme.error,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            StatusTag(
                label = stringResource(if (entry.isProxy) R.string.apps_policy_proxy else R.string.apps_policy_bypass),
                backgroundColor = if (entry.isProxy) colorScheme.primary.copy(alpha = 0.14f)
                else colorScheme.onSurfaceVariantSummary.copy(alpha = 0.12f),
                contentColor = if (entry.isProxy) colorScheme.primary else colorScheme.onSurfaceVariantSummary,
            )
            Spacer(Modifier.height(0.dp))
            TextButton(
                text = stringResource(R.string.common_delete),
                enabled = !busy,
                onClick = onRemove,
            )
        }
    }
}

private suspend fun loadInstalledApps(context: android.content.Context): List<InstalledApp> =
    withContext(Dispatchers.IO) {
        runCatching {
            val pm = context.packageManager
            val intent = Intent(Intent.ACTION_MAIN, null).addCategory(Intent.CATEGORY_LAUNCHER)
            pm.queryIntentActivities(intent, 0).map { ri ->
                InstalledApp(ri.activityInfo.packageName, ri.loadLabel(pm).toString())
            }.distinctBy { it.pkg }.sortedBy { it.label.lowercase() }
        }.getOrDefault(emptyList())
    }

// ---------------- Rules ----------------

@Composable
fun RulesScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    val anyUpdating = state.rulesUpdatingAll || state.rulesUpdating.isNotEmpty()
    DetailScaffold(
        title = stringResource(R.string.rules_title),
        onBack = onBack,
        actions = {
            IconButton(
                onClick = { viewModel.updateRule("all") },
                enabled = !anyUpdating,
            ) {
                if (state.rulesUpdatingAll) {
                    InfiniteProgressIndicator(
                        modifier = Modifier.size(20.dp),
                        color = colorScheme.primary,
                    )
                } else {
                    Icon(
                        imageVector = Icons.Rounded.Refresh,
                        contentDescription = stringResource(R.string.subs_update_all),
                        tint = if (anyUpdating) {
                            colorScheme.onSurfaceVariantSummary.copy(alpha = 0.38f)
                        } else {
                            colorScheme.onSurface
                        },
                    )
                }
            }
        },
    ) { innerPadding ->
        LaunchedEffect(Unit) { viewModel.loadRules() }
        LazyColumn(
            modifier = Modifier.fillMaxSize().scrollEndHaptic().overScrollVertical().padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            item {
                AppCard(modifier = Modifier.padding(top = 4.dp)) {
                    Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = stringResource(R.string.rules_auto_title),
                                    style = MiuixTheme.textStyles.body1,
                                    color = colorScheme.onSurface,
                                )
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    text = stringResource(R.string.rules_auto_summary),
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            Switch(
                                checked = state.rulesAuto.enabled,
                                onCheckedChange = { enabled -> if (!state.busy) viewModel.setRulesAutoUpdate(enabled) },
                                enabled = !state.busy,
                            )
                        }
                        if (state.rulesAuto.lastUpdated.isNotBlank()) {
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = stringResource(R.string.rules_auto_last, formatIso(state.rulesAuto.lastUpdated)),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                            )
                        }
                        if (state.rulesAuto.enabled && state.rulesAuto.nextAttempt.isNotBlank()) {
                            Spacer(Modifier.height(2.dp))
                            Text(
                                text = stringResource(R.string.rules_auto_next, formatIso(state.rulesAuto.nextAttempt)),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                            )
                        }
                        if (state.rulesAuto.lastError.isNotBlank()) {
                            Spacer(Modifier.height(2.dp))
                            Text(
                                text = stringResource(R.string.rules_auto_error, state.rulesAuto.lastError),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.error,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
            if (state.rules.isEmpty()) {
                item {
                    HintCard(
                        text = stringResource(R.string.rules_empty),
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
            }
            items(state.rules, key = { it.name }) { rule ->
                val updating = rule.name in state.rulesUpdating
                val busy = state.rulesUpdatingAll || state.rulesUpdating.isNotEmpty()
                Card(modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    text = rule.name,
                                    modifier = Modifier.weight(1f, fill = false),
                                    style = MiuixTheme.textStyles.title4,
                                    color = colorScheme.onSurface,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (!rule.valid) {
                                    Spacer(Modifier.width(8.dp))
                                    StatusTag(
                                        label = stringResource(
                                            if (rule.missing) R.string.rules_missing else R.string.rules_failed,
                                        ),
                                        backgroundColor = colorScheme.error.copy(alpha = 0.15f),
                                        contentColor = colorScheme.error,
                                    )
                                }
                            }
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = if (rule.missing) {
                                    stringResource(R.string.rules_missing_desc)
                                } else {
                                    "${formatBytes(rule.size)} · ${shortSha(rule.sha256)}"
                                },
                                style = MiuixTheme.textStyles.footnote2,
                                color = if (rule.missing) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Spacer(Modifier.width(8.dp))
                        CircleActionButton(
                            enabled = !busy,
                            onClick = { viewModel.updateRule(rule.name) },
                        ) {
                            if (updating) {
                                InfiniteProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    color = colorScheme.primary,
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Rounded.Refresh,
                                    contentDescription = stringResource(R.string.rules_update),
                                    tint = colorScheme.onSurfaceVariantActions,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

// ---------------- Probe ----------------

private val KernelProbeKeys = setOf("kernel", "cgroup2", "bpffs", "tc", "selinux")

@Composable
private fun ProbeRow(item: ProbeItem) {
    val (tag, color) = when (item.status.lowercase()) {
        "ok" -> "OK" to Color(0xFF32A852)
        "warn" -> "WARN" to Color(0xFFE39A20)
        "fail" -> "FAIL" to colorScheme.error
        else -> "N/A" to colorScheme.onSurfaceVariantSummary
    }
    val subtitle = listOf(item.value.trim(), item.detail.trim())
        .filter { it.isNotEmpty() }
        .joinToString(" · ")
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = item.label,
                style = MiuixTheme.textStyles.body2,
                color = colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Spacer(Modifier.height(1.dp))
                Text(
                    text = subtitle,
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        Spacer(Modifier.width(10.dp))
        StatusTag(
            label = tag,
            backgroundColor = color.copy(alpha = 0.15f),
            contentColor = color,
        )
    }
}

@Composable
fun ProbeScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    DetailScaffold(
        title = stringResource(R.string.probe_title),
        onBack = onBack,
        actions = {
            IconButton(onClick = { viewModel.loadProbe() }) {
                Icon(
                    imageVector = Icons.Rounded.Refresh,
                    contentDescription = stringResource(R.string.probe_refresh),
                    tint = colorScheme.onSurface,
                )
            }
        },
    ) { innerPadding ->
        LaunchedEffect(Unit) { viewModel.loadProbe() }
        val groups = listOf(
            stringResource(R.string.probe_group_kernel) to state.probe.filter { it.key in KernelProbeKeys },
            stringResource(R.string.probe_group_system) to state.probe.filter { it.key !in KernelProbeKeys },
        )
        LazyColumn(
            modifier = Modifier.fillMaxSize().scrollEndHaptic().overScrollVertical().padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 4.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            if (state.probe.isEmpty()) {
                item { HintCard(text = stringResource(R.string.common_loading), modifier = Modifier.padding(top = 4.dp)) }
            }
            groups.forEach { (groupTitle, rows) ->
                if (rows.isNotEmpty()) {
                    item(key = "probe-title-$groupTitle") {
                        SmallTitle(
                            text = groupTitle,
                            insideMargin = PaddingValues(start = 14.dp, top = 10.dp, end = 14.dp, bottom = 6.dp),
                        )
                    }
                    item(key = "probe-card-$groupTitle") {
                        AppCard {
                            Column {
                                rows.forEachIndexed { index, item ->
                                    if (index > 0) {
                                        Box(
                                            modifier = Modifier
                                                .padding(horizontal = 16.dp)
                                                .fillMaxWidth()
                                                .height(0.5.dp)
                                                .background(colorScheme.onSurface.copy(alpha = 0.08f)),
                                        )
                                    }
                                    ProbeRow(item)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

// ---------------- Core ----------------

@Composable
fun CoreScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    var showUpdate by remember { mutableStateOf(false) }
    var showRollback by remember { mutableStateOf(false) }
    var url by remember { mutableStateOf("") }
    var sha by remember { mutableStateOf("") }
    val coreVersion = remember(state.core.version) {
        state.core.version.trim().replace(Regex("^Mihomo\\s+(?:Meta\\s+)?"), "").ifBlank { "—" }
    }

    DetailScaffold(
        title = stringResource(R.string.core_title),
        onBack = onBack,
    ) { innerPadding ->
        LaunchedEffect(Unit) { viewModel.loadCore() }
        LazyColumn(
            modifier = Modifier.fillMaxSize().scrollEndHaptic().overScrollVertical().padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            item {
                AppCard {
                    InfoRow(
                        title = stringResource(R.string.core_state),
                        content = if (state.core.running) stringResource(R.string.core_running) else stringResource(R.string.core_stopped),
                    )
                    InfoRow(
                        title = stringResource(R.string.core_version),
                        content = coreVersion,
                    )
                    InfoRow(
                        title = stringResource(R.string.core_sha),
                        content = state.core.shortSha.ifBlank { "—" },
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = stringResource(R.string.core_pinned),
                            modifier = Modifier.weight(1f),
                            style = MiuixTheme.textStyles.body1,
                            color = colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Row(
                            modifier = Modifier.weight(1.5f),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.End,
                        ) {
                            Text(
                                text = state.core.pinnedVersion.ifBlank { "—" },
                                modifier = Modifier.weight(1f),
                                style = MiuixTheme.textStyles.body2,
                                color = colorScheme.onSurfaceVariantActions,
                                textAlign = TextAlign.End,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (state.core.matchesPin) {
                                Spacer(Modifier.width(4.dp))
                                Icon(
                                    imageVector = Icons.Rounded.Check,
                                    contentDescription = null,
                                    modifier = Modifier.size(16.dp),
                                    tint = Color(0xFF32A852),
                                )
                            }
                        }
                    }
                    InfoRow(
                        title = stringResource(R.string.core_backup),
                        content = if (state.core.backupPresent) "bin/mihomo.bak" else "—",
                    )
                }
            }
            item {
                TextButton(
                    text = stringResource(R.string.core_update_url),
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                    colors = ButtonDefaults.textButtonColorsPrimary(),
                    enabled = !state.busy,
                    onClick = { showUpdate = true },
                )
            }
            item {
                TextButton(
                    text = stringResource(R.string.core_rollback),
                    modifier = Modifier.fillMaxWidth(),
                    enabled = !state.busy && state.core.backupPresent,
                    onClick = { showRollback = true },
                )
            }
        }
    }

    if (showUpdate) {
        OverlayDialog(
            show = true,
            title = stringResource(R.string.core_update_url),
            onDismissRequest = { showUpdate = false },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                TextField(
                    value = url,
                    onValueChange = { url = it },
                    label = "URL / 本地路径",
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                TextField(
                    value = sha,
                    onValueChange = { sha = it },
                    label = "SHA-256（可选）",
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Text(
                    text = stringResource(R.string.core_update_confirm),
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.common_cancel),
                        modifier = Modifier.weight(1f),
                        onClick = { showUpdate = false },
                    )
                    TextButton(
                        text = stringResource(R.string.common_confirm),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        enabled = !state.busy && url.isNotBlank(),
                        onClick = {
                            showUpdate = false
                            viewModel.updateCore(url.trim(), sha.trim())
                        },
                    )
                }
            }
        }
    }

    if (showRollback) {
        OverlayDialog(
            show = true,
            title = stringResource(R.string.core_rollback),
            onDismissRequest = { showRollback = false },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = stringResource(R.string.core_rollback_confirm),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurface,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.common_cancel),
                        modifier = Modifier.weight(1f),
                        onClick = { showRollback = false },
                    )
                    TextButton(
                        text = stringResource(R.string.common_confirm),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = {
                            showRollback = false
                            viewModel.rollbackCore()
                        },
                    )
                }
            }
        }
    }
}

// ---------------- Logs ----------------

@Composable
fun LogsScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    val targets = listOf("core", "service")
    val selectedTarget = state.logsTarget.ifBlank { "core" }
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val displayLogs = remember(state.logs, selectedTarget) {
        if (selectedTarget == "service") formatServiceLogsNewestFirst(state.logs)
        else formatLogsNewestFirst(state.logs)
    }
    fun reload(target: String) {
        viewModel.loadLogs(target) { ok ->
            if (ok) scope.launch { listState.scrollToItem(0) }
        }
    }
    DetailScaffold(
        title = stringResource(R.string.logs_title),
        onBack = onBack,
        barColor = colorScheme.surface,
        actions = {
            IconButton(onClick = { reload(selectedTarget) }) {
                Icon(
                    imageVector = Icons.Rounded.Refresh,
                    contentDescription = stringResource(R.string.common_refresh),
                    tint = colorScheme.onSurface,
                )
            }
        },
    ) { innerPadding ->
        LaunchedEffect(Unit) { reload(selectedTarget) }
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(top = innerPadding.calculateTopPadding()),
        ) {
            SelectionTabs(
                labels = listOf(
                    stringResource(R.string.logs_core),
                    stringResource(R.string.logs_service),
                ),
                selectedIndex = targets.indexOf(selectedTarget).coerceAtLeast(0),
                onSelected = { index -> targets.getOrNull(index)?.let { reload(it) } },
                modifier = Modifier
                    .fillMaxWidth()
                    .background(colorScheme.surface)
                    .padding(start = 12.dp, end = 12.dp, top = 8.dp),
                equalWidth = true,
            )
            LazyColumn(
                state = listState,
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .scrollEndHaptic()
                    .overScrollVertical()
                    .padding(horizontal = 12.dp),
                contentPadding = PaddingValues(
                    top = 8.dp,
                    bottom = innerPadding.calculateBottomPadding() + 16.dp,
                ),
                overscrollEffect = null,
            ) {
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Text(
                            text = displayLogs.ifBlank { stringResource(R.string.logs_empty) },
                            modifier = Modifier.padding(12.dp),
                            style = MiuixTheme.textStyles.body2.copy(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 11.sp,
                                lineHeight = 15.sp,
                            ),
                            color = colorScheme.onSurfaceVariantActions,
                        )
                    }
                }
            }
        }
    }
}
