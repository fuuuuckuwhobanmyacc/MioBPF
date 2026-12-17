package com.miobpf.manager.feature.settings

import android.content.Intent
import android.content.pm.PackageManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.AppPolicyEntry
import com.miobpf.manager.ui.component.AdaptiveTopAppBar
import com.miobpf.manager.ui.component.AppCard
import com.miobpf.manager.ui.component.BackIconButton
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.InfoRow
import com.miobpf.manager.ui.component.StatusTag
import com.miobpf.manager.ui.component.rememberBlurBackdrop
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.shortSha
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.MiuixScrollBehavior
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.basic.TextField
import top.yukonga.miuix.kmp.blur.LayerBackdrop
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
    actions: @Composable () -> Unit = {},
    content: @Composable (PaddingValues) -> Unit,
) {
    val scrollBehavior = MiuixScrollBehavior()
    val backdrop = rememberBlurBackdrop()
    val barColor = if (backdrop != null) Color.Transparent else colorScheme.surface
    Scaffold(
        topBar = {
            BlurredBar(backdrop) {
                AdaptiveTopAppBar(
                    title = title,
                    color = barColor,
                    scrollBehavior = scrollBehavior,
                    navigationIcon = { BackIconButton(onClick = onBack) },
                    actions = { actions() },
                )
            }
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
    DetailScaffold(
        title = stringResource(R.string.rules_title),
        onBack = onBack,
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
            if (state.rules.isEmpty()) {
                item { HintCard(text = stringResource(R.string.rules_empty)) }
            }
            if (state.rules.size > 1) {
                item {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        TextButton(
                            text = stringResource(R.string.subs_update_all),
                            enabled = !state.busy,
                            onClick = { viewModel.updateRule("all") },
                        )
                    }
                }
            }
            items(state.rules, key = { it.name }) { rule ->
                AppCard(modifier = Modifier.padding(top = 8.dp)) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = rule.name,
                                modifier = Modifier.weight(1f),
                                style = MiuixTheme.textStyles.title4,
                                color = colorScheme.onSurface,
                                fontWeight = FontWeight.SemiBold,
                            )
                            StatusTag(
                                label = stringResource(if (rule.valid) R.string.rules_valid else R.string.rules_invalid),
                                backgroundColor = if (rule.valid) Color(0xFF32A852).copy(alpha = 0.15f) else colorScheme.error.copy(alpha = 0.15f),
                                contentColor = if (rule.valid) Color(0xFF32A852) else colorScheme.error,
                            )
                        }
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = "${formatBytes(rule.size)} · ${shortSha(rule.sha256)}",
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.onSurfaceVariantSummary,
                        )
                        Spacer(Modifier.height(8.dp))
                        TextButton(
                            text = stringResource(R.string.rules_update),
                            enabled = !state.busy,
                            onClick = { viewModel.updateRule(rule.name) },
                        )
                    }
                }
            }
        }
    }
}

// ---------------- Probe ----------------

@Composable
fun ProbeScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    DetailScaffold(
        title = stringResource(R.string.probe_title),
        onBack = onBack,
    ) { innerPadding ->
        LaunchedEffect(Unit) { viewModel.loadProbe() }
        LazyColumn(
            modifier = Modifier.fillMaxSize().scrollEndHaptic().overScrollVertical().padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            items(state.probe, key = { it.key }) { item ->
                val color = when (item.status) {
                    "ok" -> Color(0xFF32A852)
                    "warn" -> Color(0xFFE39A20)
                    "fail" -> colorScheme.error
                    else -> colorScheme.onSurfaceVariantSummary
                }
                AppCard(modifier = Modifier.padding(top = 8.dp)) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = item.label,
                                modifier = Modifier.weight(1f),
                                style = MiuixTheme.textStyles.body1,
                                color = colorScheme.onSurface,
                            )
                            StatusTag(
                                label = item.status.uppercase(),
                                backgroundColor = color.copy(alpha = 0.15f),
                                contentColor = color,
                            )
                        }
                        if (item.value.isNotBlank()) {
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = item.value,
                                style = MiuixTheme.textStyles.body2,
                                color = colorScheme.onSurfaceVariantActions,
                            )
                        }
                        if (item.detail.isNotBlank()) {
                            Spacer(Modifier.height(2.dp))
                            Text(
                                text = item.detail,
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                            )
                        }
                    }
                }
            }
            item {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                    horizontalArrangement = Arrangement.Center,
                ) {
                    TextButton(
                        text = stringResource(R.string.probe_refresh),
                        onClick = { viewModel.loadProbe() },
                    )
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
                        content = state.core.version.ifBlank { "—" },
                    )
                    InfoRow(
                        title = stringResource(R.string.core_sha),
                        content = state.core.shortSha.ifBlank { "—" },
                    )
                    InfoRow(
                        title = "固定版本",
                        content = state.core.pinnedVersion.ifBlank { "—" } + if (state.core.matchesPin) " ✓" else "",
                    )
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
    DetailScaffold(
        title = stringResource(R.string.logs_title),
        onBack = onBack,
    ) { innerPadding ->
        LaunchedEffect(Unit) { viewModel.loadLogs(state.logsTarget.ifBlank { "core" }) }
        LazyColumn(
            modifier = Modifier.fillMaxSize().scrollEndHaptic().overScrollVertical().padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    TextButton(
                        text = stringResource(R.string.logs_core),
                        modifier = Modifier.weight(1f),
                        colors = if (state.logsTarget == "core") ButtonDefaults.textButtonColorsPrimary() else ButtonDefaults.textButtonColors(),
                        onClick = { viewModel.loadLogs("core") },
                    )
                    TextButton(
                        text = stringResource(R.string.logs_service),
                        modifier = Modifier.weight(1f),
                        colors = if (state.logsTarget == "service") ButtonDefaults.textButtonColorsPrimary() else ButtonDefaults.textButtonColors(),
                        onClick = { viewModel.loadLogs("service") },
                    )
                    TextButton(
                        text = stringResource(R.string.common_refresh),
                        onClick = { viewModel.loadLogs(state.logsTarget) },
                    )
                }
            }
            item {
                Card(modifier = Modifier.fillMaxWidth().padding(top = 8.dp)) {
                    Text(
                        text = state.logs.ifBlank { stringResource(R.string.logs_empty) },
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
