package com.miobpf.manager.feature.settings

import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ApplicationInfo
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.core.graphics.drawable.toBitmap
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

private data class InstalledApp(
    val pkg: String,
    val label: String,
    val icon: ImageBitmap?,
    val system: Boolean,
    val installedAt: Long,
)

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
    var query by remember { mutableStateOf("") }
    var filter by remember { mutableStateOf("all") }
    var sort by remember { mutableStateOf("name") }
    var draftEntries by remember { mutableStateOf<List<AppPolicyEntry>?>(null) }
    var draftMode by remember { mutableStateOf("off") }
    var draftRevision by remember { mutableStateOf("") }
    var dirty by remember { mutableStateOf(false) }
    var pendingMode by remember { mutableStateOf<String?>(null) }
    var showDiscard by remember { mutableStateOf(false) }
    var validationMsg by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        viewModel.loadAppsPolicy()
        if (allApps.isEmpty()) allApps = loadInstalledApps(context)
    }
    LaunchedEffect(state.appsPolicy.revision, state.appsPolicy.mode) {
        if (!dirty) {
            draftEntries = state.appsPolicy.entries.filter { !it.protected }
            draftMode = state.appsPolicy.mode
            draftRevision = state.appsPolicy.revision
        }
    }

    val entries = draftEntries
    val protectedNames = state.appsPolicy.entries.filter { it.protected }.map { it.packageName }.toSet()
    val unresolvedKeys = state.appsPolicy.unresolved.toSet()

    val savePolicy: () -> Unit = {
        val list = entries
        when {
            list == null || state.busy -> Unit
            draftMode == "whitelist" && list.none { it.mode == "proxy" } -> {
                validationMsg = "白名单至少选择一个“走规则”的应用"
            }
            else -> viewModel.saveAppsPolicy(draftMode, list, draftRevision) { saved ->
                if (saved != null) {
                    dirty = false
                    draftEntries = saved.entries.filter { !it.protected }
                    draftMode = saved.mode
                    draftRevision = saved.revision
                    validationMsg = null
                }
            }
        }
    }

    val applyModeSwitch: (String) -> Unit = { nextMode ->
        val oldMode = draftMode
        val current = draftEntries ?: emptyList()
        if (nextMode != oldMode) {
            draftEntries = when {
                nextMode == "off" -> current
                oldMode == "off" -> {
                    val action = if (nextMode == "blacklist") "bypass" else "proxy"
                    current.filter { it.mode == action }
                }
                else -> emptyList()
            }
            draftMode = nextMode
            dirty = true
            validationMsg = null
        }
        pendingMode = null
    }

    val toggleApp: (InstalledApp) -> Unit = { app ->
        when (draftMode) {
            "blacklist", "whitelist" -> {
                val list = draftEntries ?: emptyList()
                val targetMode = if (draftMode == "blacklist") "bypass" else "proxy"
                val existing = list.filter { it.userId == 0 && it.packageName == app.pkg }
                val removing = existing.any { it.mode == targetMode }
                val rest = list.filterNot { it.userId == 0 && it.packageName == app.pkg }
                draftEntries = if (removing) rest else rest + AppPolicyEntry(userId = 0, packageName = app.pkg, mode = targetMode)
                dirty = true
                validationMsg = null
            }
            else -> validationMsg = "已关闭分应用，请先切换到黑名单或白名单"
        }
    }

    val removeEntry: (AppPolicyEntry) -> Unit = { e ->
        draftEntries = draftEntries?.filterNot {
            it.userId == e.userId && it.packageName == e.packageName && it.mode == e.mode
        }
        dirty = true
        validationMsg = null
    }

    val removeUnresolved: () -> Unit = {
        draftEntries = draftEntries?.filterNot { "${it.userId}:${it.packageName}" in unresolvedKeys }
        dirty = true
        validationMsg = null
    }

    val modeHint = when (draftMode) {
        "whitelist" -> stringResource(R.string.apps_mode_whitelist)
        "blacklist" -> stringResource(R.string.apps_mode_blacklist)
        "off" -> stringResource(R.string.apps_mode_off)
        else -> stringResource(R.string.apps_mode_unknown)
    }

    val filteredApps = allApps.filter { app ->
        !protectedNames.contains(app.pkg) &&
            (query.isBlank() || app.label.contains(query, true) || app.pkg.contains(query, true)) &&
            when (filter) {
                "selected" -> entries?.any {
                    it.userId == 0 && it.packageName == app.pkg &&
                        ((draftMode == "blacklist" && it.mode == "bypass") || (draftMode == "whitelist" && it.mode == "proxy"))
                } == true
                "user" -> !app.system
                "system" -> app.system
                else -> true
            }
    }.let { list ->
        when (sort) {
            "package" -> list.sortedBy { it.pkg.lowercase() }
            "recent" -> list.sortedByDescending { it.installedAt }
            "selected" -> list.sortedWith(
                compareByDescending<InstalledApp> { app ->
                    entries?.any {
                        it.userId == 0 && it.packageName == app.pkg &&
                            ((draftMode == "blacklist" && it.mode == "bypass") || (draftMode == "whitelist" && it.mode == "proxy"))
                    } == true
                }.thenBy { it.label.lowercase() }
            )
            else -> list.sortedBy { it.label.lowercase() }
        }
    }

    DetailScaffold(
        title = stringResource(R.string.apps_title),
        onBack = { if (dirty) showDiscard = true else onBack() },
        actions = {
            TextButton(
                text = stringResource(R.string.common_save),
                enabled = dirty && !state.busy && entries != null,
                colors = if (dirty) ButtonDefaults.textButtonColorsPrimary()
                else ButtonDefaults.textButtonColors(textColor = colorScheme.onSurfaceVariantSummary),
                onClick = savePolicy,
            )
        },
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
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("off" to "关闭", "blacklist" to "黑名单", "whitelist" to "白名单").forEach { (mode, label) ->
                        val selected = draftMode == mode
                        TextButton(
                            text = if (selected) "✓ $label" else label,
                            modifier = Modifier.weight(1f),
                            enabled = !state.busy,
                            colors = ButtonDefaults.textButtonColors(
                                textColor = if (selected) colorScheme.primary else colorScheme.onSurfaceVariantSummary,
                            ),
                            onClick = { if (!selected) pendingMode = mode },
                        )
                    }
                }
            }
            item {
                HintCard(text = modeHint, modifier = Modifier.padding(top = 4.dp))
            }
            validationMsg?.let { msg ->
                item { HintCard(text = msg, error = true, modifier = Modifier.padding(top = 6.dp)) }
            }
            item {
                HintCard(
                    text = "分应用仅作用于本机流量；热点 / USB 共享下游设备没有 Android UID，不受此名单影响。",
                    modifier = Modifier.padding(top = 6.dp),
                )
            }
            if (state.sharedMode == "shared") {
                item {
                    HintCard(
                        text = "当前代理范围仅共享，不包含本机，分应用规则暂不生效。",
                        error = true,
                        modifier = Modifier.padding(top = 6.dp),
                    )
                }
            }
            if (protectedNames.isNotEmpty()) {
                item {
                    HintCard(
                        text = "系统保护（固定豁免，不可编辑）：" + protectedNames.sorted().joinToString("、"),
                        modifier = Modifier.padding(top = 6.dp),
                    )
                }
            }
            if (state.appsPolicy.unresolved.isNotEmpty()) {
                item {
                    Column(modifier = Modifier.padding(top = 6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        HintCard(
                            text = stringResource(R.string.apps_unresolved) + ": " + state.appsPolicy.unresolved.joinToString(", "),
                            error = true,
                        )
                        if (entries?.any { "${it.userId}:${it.packageName}" in unresolvedKeys } == true) {
                            TextButton(
                                text = "移除失效项",
                                enabled = !state.busy,
                                colors = ButtonDefaults.textButtonColorsPrimary(),
                                onClick = removeUnresolved,
                            )
                        }
                    }
                }
            }
            if (entries != null && entries.isNotEmpty()) {
                item {
                    Text(
                        text = "已配置（${entries.size}）",
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurfaceVariantSummary,
                        modifier = Modifier.padding(top = 10.dp, bottom = 2.dp),
                    )
                }
                itemsIndexed(entries, key = { index, e -> "entry:$index:${e.userId}:${e.packageName}:${e.mode}" }) { _, entry ->
                    DraftEntryCard(
                        entry = entry,
                        label = allApps.firstOrNull { it.pkg == entry.packageName }?.label,
                        knownUnresolved = "${entry.userId}:${entry.packageName}" in unresolvedKeys,
                        busy = state.busy,
                        onRemove = { removeEntry(entry) },
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
            }
            item {
                TextField(
                    value = query,
                    onValueChange = { query = it },
                    label = stringResource(R.string.apps_picked_search),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                )
            }
            item {
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    listOf("all" to "全部", "selected" to "已选", "user" to "用户", "system" to "系统").forEach { (key, label) ->
                        TextButton(
                            text = label,
                            modifier = Modifier.weight(1f),
                            colors = ButtonDefaults.textButtonColors(
                                textColor = if (filter == key) colorScheme.primary else colorScheme.onSurfaceVariantSummary,
                            ),
                            onClick = { filter = key },
                        )
                    }
                }
            }
            item {
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    listOf("name" to "名称", "package" to "包名", "recent" to "新装", "selected" to "已选优先").forEach { (key, label) ->
                        TextButton(
                            text = label,
                            modifier = Modifier.weight(1f),
                            colors = ButtonDefaults.textButtonColors(
                                textColor = if (sort == key) colorScheme.primary else colorScheme.onSurfaceVariantSummary,
                            ),
                            onClick = { sort = key },
                        )
                    }
                }
            }
            if (filteredApps.isEmpty()) {
                item {
                    HintCard(text = if (allApps.isEmpty()) stringResource(R.string.common_loading) else "没有可显示的应用", modifier = Modifier.padding(top = 6.dp))
                }
            }
            itemsIndexed(filteredApps, key = { _, app -> "picker:${app.pkg}" }) { _, app ->
                val selected = entries?.any {
                    it.userId == 0 && it.packageName == app.pkg &&
                        ((draftMode == "blacklist" && it.mode == "bypass") || (draftMode == "whitelist" && it.mode == "proxy"))
                } == true
                InstalledAppRow(app = app, selected = selected, onClick = { if (entries != null) toggleApp(app) })
            }
        }
    }

    pendingMode?.let { nextMode ->
        val willClear = nextMode != "off" && draftMode != "off" && nextMode != draftMode && !entries.isNullOrEmpty()
        OverlayDialog(
            show = true,
            title = "切换分应用模式",
            onDismissRequest = { pendingMode = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = if (willClear) "切换到${if (nextMode == "whitelist") "白名单" else "黑名单"}会清空当前已选应用，保存后生效。"
                    else "切换模式为${when (nextMode) { "blacklist" -> "黑名单"; "whitelist" -> "白名单"; else -> "关闭" }}，保存后生效。",
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurface,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.common_confirm),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = { applyModeSwitch(nextMode) },
                    )
                    TextButton(
                        text = stringResource(R.string.common_cancel),
                        modifier = Modifier.weight(1f),
                        onClick = { pendingMode = null },
                    )
                }
            }
        }
    }

    if (showDiscard) {
        OverlayDialog(
            show = true,
            title = "放弃未保存的修改？",
            onDismissRequest = { showDiscard = false },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    text = "当前分应用草稿尚未保存。",
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurface,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = "放弃并返回",
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColors(textColor = colorScheme.error),
                        onClick = {
                            showDiscard = false
                            dirty = false
                            onBack()
                        },
                    )
                    TextButton(
                        text = "继续编辑",
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = { showDiscard = false },
                    )
                }
            }
        }
    }
}

@Composable
private fun DraftEntryCard(
    entry: AppPolicyEntry,
    label: String?,
    knownUnresolved: Boolean,
    busy: Boolean,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(modifier = modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = label ?: entry.packageName,
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    fontWeight = FontWeight.Medium,
                )
                val sub = buildString {
                    append(entry.packageName)
                    if (entry.userId != 0) append(" · 用户 ${entry.userId}")
                    if (entry.uids.isNotEmpty()) append(" · uid " + entry.uids.joinToString(","))
                    if (knownUnresolved) append(" · 未解析")
                }
                Text(
                    text = sub,
                    style = MiuixTheme.textStyles.footnote2,
                    color = if (knownUnresolved) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            StatusTag(
                label = when (entry.mode) {
                    "proxy" -> "走规则"
                    "bypass" -> "绕过"
                    else -> entry.mode
                },
                backgroundColor = if (entry.mode == "proxy") colorScheme.primary.copy(alpha = 0.14f)
                else colorScheme.onSurfaceVariantSummary.copy(alpha = 0.12f),
                contentColor = if (entry.mode == "proxy") colorScheme.primary else colorScheme.onSurfaceVariantSummary,
            )
            TextButton(
                text = stringResource(R.string.common_delete),
                enabled = !busy,
                onClick = onRemove,
            )
        }
    }
}

@Composable
private fun InstalledAppRow(app: InstalledApp, selected: Boolean, onClick: () -> Unit) {
    Card(modifier = Modifier.fillMaxWidth().padding(top = 4.dp).clickable(onClick = onClick)) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (app.icon != null) {
                Image(
                    bitmap = app.icon,
                    contentDescription = null,
                    modifier = Modifier.size(36.dp),
                )
                Spacer(Modifier.width(10.dp))
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = app.label,
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = app.pkg + if (app.system) " · 系统" else "",
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (selected) {
                Text(
                    text = "✓ 已选",
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.primary,
                )
            }
        }
    }
}

private suspend fun loadInstalledApps(context: android.content.Context): List<InstalledApp> =
    withContext(Dispatchers.IO) {
        runCatching {
            val pm = context.packageManager
            pm.getInstalledApplications(0).map { ai ->
                val icon = runCatching { ai.loadIcon(pm).toBitmap(64, 64).asImageBitmap() }.getOrNull()
                val installedAt = runCatching { pm.getPackageInfo(ai.packageName, 0).firstInstallTime }.getOrDefault(0L)
                InstalledApp(
                    pkg = ai.packageName,
                    label = ai.loadLabel(pm).toString(),
                    icon = icon,
                    system = (ai.flags and ApplicationInfo.FLAG_SYSTEM) != 0,
                    installedAt = installedAt,
                )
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
