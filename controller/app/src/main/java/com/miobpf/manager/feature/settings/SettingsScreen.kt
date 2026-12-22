package com.miobpf.manager.feature.settings

import android.content.Context
import android.content.Intent
import android.net.Uri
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.BuildConfig
import com.miobpf.manager.Graph
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.CardItem
import com.miobpf.manager.ui.component.InfoRow
import com.miobpf.manager.ui.component.SingleRowTopAppBar
import com.miobpf.manager.ui.component.groupedCardSection
import com.miobpf.manager.ui.formatIso
import com.miobpf.manager.ui.shortSha
import com.miobpf.manager.ui.theme.THEME_DARK
import com.miobpf.manager.ui.theme.THEME_LIGHT
import com.miobpf.manager.ui.theme.THEME_SYSTEM
import kotlinx.coroutines.launch
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.preference.ArrowPreference
import top.yukonga.miuix.kmp.preference.OverlayDropdownPreference
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic

private val SHARED_MODE_VALUES = listOf("local", "shared", "both")
private val THEME_VALUES = listOf(THEME_SYSTEM, THEME_LIGHT, THEME_DARK)
private val CoreWarningAmber = Color(0xFFE39A20)
private val CoreErrorRed = Color(0xFFF05252)

internal enum class CoreRowWarning { PinMismatch, ApiUnreachable }

internal fun coreRowWarnings(
    running: Boolean,
    reachable: Boolean,
    coreLoaded: Boolean,
    matchesPin: Boolean,
): List<CoreRowWarning> = buildList {
    if (coreLoaded && !matchesPin) add(CoreRowWarning.PinMismatch)
    if (running && !reachable) add(CoreRowWarning.ApiUnreachable)
}

@Composable
fun SettingsScreen(
    state: UiState,
    viewModel: AppViewModel,
    blurBackdrop: LayerBackdrop?,
    bottomPadding: androidx.compose.ui.unit.Dp = 0.dp,
    themeMode: String,
    onThemeChange: (String) -> Unit,
    onOpenApps: () -> Unit,
    onOpenRules: () -> Unit,
    onOpenRouteRules: () -> Unit,
    onOpenProbe: () -> Unit,
    onOpenLogs: () -> Unit,
) {
    val barColor = if (blurBackdrop != null) colorScheme.surface.copy(alpha = 0.92f) else colorScheme.surface
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val secProxy = stringResource(R.string.settings_section_proxy)
    val secCore = stringResource(R.string.settings_section_core)
    val secGeneral = stringResource(R.string.settings_section_general)
    val secAbout = stringResource(R.string.settings_section_about)

    LaunchedEffect(state.rootGranted, state.moduleReady) {
        if (state.rootGranted && state.moduleReady) viewModel.loadCore()
    }

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                SingleRowTopAppBar(
                    title = stringResource(R.string.settings_title),
                    color = barColor,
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
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding(),
                bottom = innerPadding.calculateBottomPadding() + bottomPadding + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            groupedCardSection(
                keyPrefix = "settings_proxy",
                title = secProxy,
                items = listOf(
                    CardItem("proxy_scope") {
                        OverlayDropdownPreference(
                            title = stringResource(R.string.settings_proxy_scope),
                            items = listOf(
                                stringResource(R.string.proxy_scope_local),
                                stringResource(R.string.proxy_scope_shared),
                                stringResource(R.string.proxy_scope_both),
                            ),
                            selectedIndex = SHARED_MODE_VALUES.indexOf(state.sharedMode.lowercase()).let { if (it >= 0) it else 0 },
                            enabled = state.rootGranted && state.moduleReady && !state.busy && !state.transition,
                            onSelectedIndexChange = { index ->
                                SHARED_MODE_VALUES.getOrNull(index)?.let { viewModel.setSharedMode(it) }
                            },
                        )
                    },
                    CardItem("apps") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_apps),
                            summary = stringResource(R.string.settings_apps_summary),
                            onClick = { onOpenApps() },
                        )
                    },
                    CardItem("rules") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_rules),
                            summary = stringResource(R.string.settings_rules_summary),
                            onClick = { onOpenRules() },
                        )
                    },
                    CardItem("route_rules") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_route_rules),
                            summary = if (state.customRules.isNotEmpty()) {
                                stringResource(R.string.route_rules_count, state.customRules.count { it.enabled }) +
                                    " · " + stringResource(R.string.settings_route_rules_summary)
                            } else {
                                stringResource(R.string.settings_route_rules_summary)
                            },
                            onClick = { onOpenRouteRules() },
                        )
                    },
                ),
            )

            groupedCardSection(
                keyPrefix = "settings_core",
                title = secCore,
                items = listOf(
                    CardItem("core_version") { CoreSummaryRow(state) },
                    CardItem("autostart") {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = stringResource(R.string.settings_autostart),
                                    style = MiuixTheme.textStyles.body1,
                                )
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    text = stringResource(R.string.settings_autostart_summary),
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            Switch(
                                checked = state.status.autostart,
                                onCheckedChange = { enabled -> if (!state.busy) viewModel.setAutostart(enabled) },
                                enabled = state.rootGranted && state.moduleReady && !state.busy,
                            )
                        }
                    },
                    CardItem("dns_ipv6") {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = stringResource(R.string.settings_dns_ipv6),
                                    style = MiuixTheme.textStyles.body1,
                                )
                                Spacer(Modifier.height(2.dp))
                                Text(
                                    text = stringResource(R.string.settings_dns_ipv6_summary),
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            Switch(
                                checked = state.status.dnsIpv6,
                                onCheckedChange = { enabled -> if (!state.busy) viewModel.setDnsIpv6(enabled) },
                                enabled = state.rootGranted && state.moduleReady && !state.busy,
                            )
                        }
                    },
                ),
            )

            groupedCardSection(
                keyPrefix = "settings_general",
                title = secGeneral,
                items = listOf(
                    CardItem("theme") {
                        OverlayDropdownPreference(
                            title = stringResource(R.string.settings_theme),
                            items = listOf(
                                stringResource(R.string.theme_system),
                                stringResource(R.string.theme_light),
                                stringResource(R.string.theme_dark),
                            ),
                            selectedIndex = THEME_VALUES.indexOf(themeMode).coerceAtLeast(0),
                            onSelectedIndexChange = { index ->
                                THEME_VALUES.getOrNull(index)?.let { value ->
                                    Graph.prefs.edit().putString("theme_mode", value).apply()
                                    onThemeChange(value)
                                }
                            },
                        )
                    },
                    CardItem("probe") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_probe),
                            summary = stringResource(R.string.settings_probe_summary),
                            onClick = { onOpenProbe() },
                        )
                    },
                    CardItem("logs") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_logs),
                            summary = stringResource(R.string.settings_logs_summary),
                            onClick = { onOpenLogs() },
                        )
                    },
                    CardItem("diagnose") {
                        ArrowPreference(
                            title = stringResource(R.string.settings_diagnose),
                            summary = stringResource(R.string.settings_diagnose_summary),
                            onClick = {
                                scope.launch {
                                    val f = viewModel.generateDiagnoseFile()
                                    if (f != null) shareDiagnose(context, f)
                                }
                            },
                        )
                    },
                ),
            )

            groupedCardSection(
                keyPrefix = "settings_about",
                title = secAbout,
                items = listOf(
                    CardItem("about") {
                        Column(modifier = Modifier.padding(16.dp)) {
                            Text(
                                text = stringResource(R.string.app_name),
                                style = MiuixTheme.textStyles.title4,
                                color = colorScheme.onSurface,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = stringResource(R.string.about_desc),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                            )
                        }
                    },
                    CardItem("about_versions") {
                        Column {
                            InfoRow(
                                title = stringResource(R.string.app_version),
                                content = versionLabel(BuildConfig.VERSION_NAME),
                            )
                            InfoRow(
                                title = stringResource(R.string.module_version),
                                content = versionLabel(state.moduleVersion),
                            )
                        }
                    },
                    CardItem("about_github") {
                        ArrowPreference(
                            title = stringResource(R.string.about_github),
                            summary = stringResource(R.string.about_github_summary),
                            onClick = {
                                runCatching {
                                    val intent = Intent(
                                        Intent.ACTION_VIEW,
                                        Uri.parse("https://github.com/fuuuuckuwhobanmyacc/MioBPF"),
                                    )
                                    context.startActivity(intent)
                                }
                            },
                        )
                    },
                ),
            )
        }
    }
}

@Composable
private fun CoreSummaryRow(state: UiState) {
    val version = state.core.version.trim()
        .removePrefix("Mihomo Meta ")
        .removePrefix("Mihomo ")
        .substringBefore(' ')
        .ifBlank { state.status.controllerVersion.trim() }
        .ifBlank { state.core.pinnedVersion.trim() }
        .ifBlank { "—" }
    val running = state.status.running
    val stateLabel = stringResource(if (running) R.string.core_running else R.string.core_stopped)
    val coreLoaded = state.core.pinnedVersion.isNotBlank()
    val warnings = coreRowWarnings(running, state.status.reachable, coreLoaded, state.core.matchesPin)
    val pinMismatch = CoreRowWarning.PinMismatch in warnings
    val apiUnreachable = CoreRowWarning.ApiUnreachable in warnings
    val warning = when {
        pinMismatch && apiUnreachable -> stringResource(R.string.core_pin_mismatch) + " · " + stringResource(R.string.core_api_unreachable)
        pinMismatch -> stringResource(R.string.core_pin_mismatch)
        apiUnreachable -> stringResource(R.string.core_api_unreachable)
        else -> null
    }
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = stringResource(R.string.core_version),
                style = MiuixTheme.textStyles.body1,
            )
            if (warning != null) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = warning,
                    style = MiuixTheme.textStyles.footnote2,
                    color = if (pinMismatch) CoreErrorRed else CoreWarningAmber,
                )
            }
        }
        Text(
            text = "$version · $stateLabel",
            modifier = Modifier.padding(start = 8.dp),
            style = MiuixTheme.textStyles.body2,
            color = colorScheme.onSurfaceVariantActions,
            maxLines = 1,
        )
    }
}

private fun versionLabel(raw: String): String {
    val value = raw.trim()
    return when {
        value.isBlank() -> "—"
        value.startsWith("v", ignoreCase = true) -> value
        else -> "v$value"
    }
}

private fun shareDiagnose(context: Context, file: java.io.File) {
    runCatching {
        val uri = FileProvider.getUriForFile(context, context.packageName + ".fileprovider", file)
        val intent = Intent(Intent.ACTION_SEND).apply {
            type = "application/json"
            putExtra(Intent.EXTRA_STREAM, uri)
            putExtra(Intent.EXTRA_SUBJECT, "MioBPF diagnose bundle")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(Intent.createChooser(intent, context.getString(R.string.settings_diagnose)))
    }
}
