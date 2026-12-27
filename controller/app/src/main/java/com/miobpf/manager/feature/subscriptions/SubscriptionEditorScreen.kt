package com.miobpf.manager.feature.subscriptions

import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.core.SubscriptionDraft
import com.miobpf.manager.ui.component.BackIconButton
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.rememberBlurBackdrop
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.InfiniteProgressIndicator
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.SmallTopAppBar
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextField
import top.yukonga.miuix.kmp.basic.TextFieldDefaults
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.icon.extended.ChevronForward
import top.yukonga.miuix.kmp.preference.OverlayDropdownPreference
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

private data class SubscriptionEditorForm(
    val name: String = "",
    val url: String = "",
    val updateIntervalHours: Int = 24,
    val updateMode: String = "auto",
    val autoUpdate: Boolean = false,
    val filter: String = "",
    val excludeFilter: String = "",
    val headersText: String = "",
)

private val intervalPresets = listOf(1, 6, 12, 24, 72, 168)
private val updateModeValues = listOf("auto", "proxy", "direct")

private fun headersText(headers: Map<String, String>): String =
    headers.toSortedMap().entries.joinToString("\n") { (name, value) -> "$name: $value" }

private fun editorFormOf(sub: SubInfo) = SubscriptionEditorForm(
    name = sub.name,
    url = sub.url,
    updateIntervalHours = sub.updateIntervalHours.coerceIn(1, 720),
    updateMode = sub.updateMode.ifBlank { "auto" },
    autoUpdate = sub.autoUpdate,
    filter = sub.filter,
    excludeFilter = sub.excludeFilter,
    headersText = headersText(sub.headers),
)

/**
 * Full-screen subscription editor.
 * The only confirmation action is the top-right ✓ (disabled while the URL is
 * empty / loading, replaced by a 20dp spinner while submitting). Adding a new
 * subscription saves and downloads the first snapshot; editing only saves.
 */
@Composable
fun SubscriptionEditorScreen(
    editName: String,
    state: UiState,
    viewModel: AppViewModel,
    onBack: () -> Unit,
) {
    val isNew = editName.isBlank()
    val backdrop = rememberBlurBackdrop()
    val barColor = if (backdrop != null) Color.Transparent else colorScheme.surface
    var currentName by remember(editName) { mutableStateOf(editName) }
    var form by remember(editName) { mutableStateOf(SubscriptionEditorForm()) }
    var loading by remember(editName) { mutableStateOf(!isNew) }
    var loadFailed by remember(editName) { mutableStateOf(false) }
    var errorText by remember(editName) { mutableStateOf<String?>(null) }
    var advancedExpanded by remember(editName) { mutableStateOf(false) }

    LaunchedEffect(editName) {
        if (editName.isBlank()) return@LaunchedEffect
        viewModel.loadSubscriptionForEdit(editName) { full ->
            if (full != null) {
                form = editorFormOf(full)
                currentName = full.name
            } else {
                loadFailed = true
            }
            loading = false
        }
    }

    val saving = state.busy
    val canSubmit = !loading && !loadFailed && !saving && form.url.isNotBlank()
    val urlRequired = stringResource(R.string.subs_form_url_required)
    val intervalError = stringResource(R.string.subs_form_interval_error)
    val modeLabels = listOf(
        stringResource(R.string.subs_mode_auto),
        stringResource(R.string.subs_mode_proxy),
        stringResource(R.string.subs_mode_direct),
    )
    val intervalOptions = remember(form.updateIntervalHours) {
        (intervalPresets + form.updateIntervalHours).distinct().sorted()
    }
    val intervalLabels = mutableListOf<String>()
    for (hours in intervalOptions) intervalLabels += stringResource(R.string.subs_interval_hours, hours)

    // Match the neutral card surface; keep the placeholder clearly lighter
    // than real input text so an empty field never reads as pre-filled.
    val fieldColors = TextFieldDefaults.textFieldColors(
        backgroundColor = colorScheme.surfaceContainer,
        labelColor = colorScheme.onSurfaceVariantSummary.copy(alpha = 0.55f),
        borderColor = colorScheme.primary,
    )

    fun submit() {
        if (!canSubmit) return
        if (form.url.isBlank()) {
            errorText = urlRequired
            return
        }
        if (form.autoUpdate && form.updateIntervalHours !in 1..720) {
            errorText = intervalError
            return
        }
        errorText = null
        val draft = SubscriptionDraft(
            name = form.name.trim(),
            url = form.url.trim(),
            updateMode = form.updateMode,
            autoUpdate = form.autoUpdate,
            updateIntervalHours = form.updateIntervalHours,
            filter = form.filter,
            excludeFilter = form.excludeFilter,
            headersText = form.headersText,
        )
        val original = currentName.takeIf { it.isNotBlank() }
        viewModel.saveSubscription(original, draft) { savedName, completed ->
            if (savedName != null) currentName = savedName
            if (completed && savedName != null) onBack()
        }
    }

    Scaffold(
        topBar = {
            BlurredBar(backdrop) {
                SmallTopAppBar(
                    title = stringResource(if (isNew) R.string.subs_add else R.string.subs_edit_title),
                    color = barColor,
                    navigationIcon = { BackIconButton(onClick = onBack) },
                    actions = {
                        IconButton(onClick = { submit() }, enabled = canSubmit) {
                            if (saving) {
                                InfiniteProgressIndicator(
                                    modifier = Modifier.size(20.dp),
                                    color = colorScheme.primary,
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Rounded.Check,
                                    contentDescription = stringResource(
                                        if (isNew) R.string.subs_add else R.string.common_save,
                                    ),
                                    tint = if (canSubmit) {
                                        colorScheme.onSurface
                                    } else {
                                        colorScheme.onSurfaceVariantSummary.copy(alpha = 0.38f)
                                    },
                                )
                            }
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
                .navigationBarsPadding()
                .imePadding(),
            contentPadding = PaddingValues(
                start = 12.dp,
                end = 12.dp,
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (loading) {
                item {
                    Box(modifier = Modifier.fillMaxWidth().padding(top = 48.dp), contentAlignment = Alignment.Center) {
                        Text(text = stringResource(R.string.common_loading), color = colorScheme.onSurfaceVariantSummary)
                    }
                }
            } else if (loadFailed) {
                item { HintCard(text = stringResource(R.string.subs_load_failed)) }
            } else {
                item {
                    Text(
                        text = stringResource(R.string.subs_section_basic),
                        modifier = Modifier.padding(start = 4.dp, top = 2.dp),
                        style = MiuixTheme.textStyles.title4,
                        color = colorScheme.onSurface,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
                item {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        TextField(
                            value = form.name,
                            onValueChange = { form = form.copy(name = it) },
                            label = stringResource(R.string.subs_name),
                            singleLine = true,
                            colors = fieldColors,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        if (isNew) {
                            Text(
                                text = stringResource(R.string.subs_name_hint),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                                modifier = Modifier.padding(horizontal = 4.dp),
                            )
                        }
                        TextField(
                            value = form.url,
                            onValueChange = { form = form.copy(url = it); errorText = null },
                            label = stringResource(R.string.subs_url),
                            singleLine = false,
                            minLines = 2,
                            maxLines = 4,
                            colors = fieldColors,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp, vertical = 10.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = stringResource(R.string.subs_form_auto_update),
                                    style = MiuixTheme.textStyles.body1,
                                    color = colorScheme.onSurface,
                                    modifier = Modifier.weight(1f),
                                )
                                Switch(
                                    checked = form.autoUpdate,
                                    onCheckedChange = {
                                        form = form.copy(autoUpdate = it)
                                        errorText = null
                                    },
                                    enabled = !saving,
                                )
                            }
                            if (form.autoUpdate) {
                                OverlayDropdownPreference(
                                    title = stringResource(R.string.subs_interval_short),
                                    items = intervalLabels,
                                    selectedIndex = intervalOptions.indexOf(form.updateIntervalHours).coerceAtLeast(0),
                                    enabled = !saving,
                                    onSelectedIndexChange = { index ->
                                        intervalOptions.getOrNull(index)?.let { hours ->
                                            form = form.copy(updateIntervalHours = hours)
                                            errorText = null
                                        }
                                    },
                                )
                            }
                            OverlayDropdownPreference(
                                title = stringResource(R.string.subs_update_mode),
                                items = modeLabels,
                                selectedIndex = updateModeValues.indexOf(form.updateMode).coerceAtLeast(0),
                                enabled = !saving,
                                onSelectedIndexChange = { index ->
                                    updateModeValues.getOrNull(index)?.let { mode ->
                                        form = form.copy(updateMode = mode)
                                    }
                                },
                            )
                        }
                    }
                }
                item {
                    Card(modifier = Modifier.fillMaxWidth()) {
                        Column {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { advancedExpanded = !advancedExpanded }
                                    .padding(horizontal = 16.dp, vertical = 14.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = stringResource(R.string.subs_section_advanced),
                                    modifier = Modifier.weight(1f),
                                    style = MiuixTheme.textStyles.body1,
                                    color = colorScheme.onSurface,
                                )
                                Icon(
                                    imageVector = MiuixIcons.ChevronForward,
                                    contentDescription = null,
                                    modifier = Modifier.graphicsLayer {
                                        rotationZ = if (advancedExpanded) -90f else 90f
                                    },
                                    tint = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            if (advancedExpanded) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(start = 12.dp, end = 12.dp, bottom = 12.dp),
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    TextField(
                                        value = form.filter,
                                        onValueChange = { form = form.copy(filter = it) },
                                        label = stringResource(R.string.subs_form_filter),
                                        singleLine = true,
                                        colors = fieldColors,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                    TextField(
                                        value = form.excludeFilter,
                                        onValueChange = { form = form.copy(excludeFilter = it) },
                                        label = stringResource(R.string.subs_form_exclude),
                                        singleLine = true,
                                        colors = fieldColors,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                    TextField(
                                        value = form.headersText,
                                        onValueChange = { form = form.copy(headersText = it) },
                                        label = stringResource(R.string.subs_form_headers),
                                        singleLine = false,
                                        minLines = 2,
                                        maxLines = 6,
                                        colors = fieldColors,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                }
                            }
                        }
                    }
                }
                errorText?.let { msg ->
                    item {
                        Text(
                            text = msg,
                            modifier = Modifier.padding(horizontal = 4.dp),
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.error,
                        )
                    }
                }
            }
        }
    }
}
