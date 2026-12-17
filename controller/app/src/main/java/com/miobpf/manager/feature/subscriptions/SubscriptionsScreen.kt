package com.miobpf.manager.feature.subscriptions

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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.ui.component.AdaptiveTopAppBar
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.StatusTag
import com.miobpf.manager.ui.component.UsageBar
import com.miobpf.manager.ui.daysUntil
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatExpire
import com.miobpf.manager.ui.formatIso
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.MiuixScrollBehavior
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.basic.TextField
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.icon.extended.Add
import top.yukonga.miuix.kmp.icon.extended.Delete
import top.yukonga.miuix.kmp.overlay.OverlayDialog
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic

@Composable
fun SubscriptionsScreen(
    state: UiState,
    viewModel: AppViewModel,
    blurBackdrop: LayerBackdrop?,
    bottomPadding: androidx.compose.ui.unit.Dp = 0.dp,
) {
    val scrollBehavior = MiuixScrollBehavior()
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface
    var showAdd by remember { mutableStateOf(false) }
    var pendingDelete by remember { mutableStateOf<SubInfo?>(null) }

    LaunchedEffect(Unit) {
        viewModel.loadSubscriptions()
    }

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                AdaptiveTopAppBar(
                    title = stringResource(R.string.subs_title),
                    color = barColor,
                    scrollBehavior = scrollBehavior,
                    actions = {
                        IconButton(onClick = { showAdd = true }) {
                            Icon(
                                imageVector = MiuixIcons.Add,
                                contentDescription = stringResource(R.string.subs_add),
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
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + bottomPadding + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            if (state.subs.isEmpty()) {
                item {
                    HintCard(text = stringResource(R.string.subs_empty), modifier = Modifier.padding(top = 4.dp))
                }
            }
            if (state.subs.size > 1) {
                item {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        TextButton(
                            text = stringResource(R.string.subs_update_all),
                            enabled = !state.busy,
                            onClick = { viewModel.updateSubscription("all") },
                        )
                    }
                }
            }
            items(state.subs, key = { it.name }) { sub ->
                SubscriptionCard(
                    sub = sub,
                    busy = state.busy,
                    onUpdate = { viewModel.updateSubscription(sub.name) },
                    onToggle = { viewModel.setSubscriptionEnabled(sub.name, !sub.enabled) },
                    onDelete = { pendingDelete = sub },
                    modifier = Modifier.padding(top = 8.dp),
                )
            }
        }
    }

    if (showAdd) {
        AddSubscriptionDialog(
            busy = state.busy,
            onDismiss = { showAdd = false },
            onConfirm = { name, url, ua, interval ->
                viewModel.addSubscription(name, url, interval, ua) { showAdd = false }
            },
        )
    }

    val target = pendingDelete
    if (target != null) {
        OverlayDialog(
            show = true,
            title = stringResource(R.string.subs_delete_title),
            onDismissRequest = { pendingDelete = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = stringResource(R.string.subs_delete_message, target.name),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurface,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.common_cancel),
                        modifier = Modifier.weight(1f),
                        onClick = { pendingDelete = null },
                    )
                    TextButton(
                        text = stringResource(R.string.common_delete),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColorsPrimary(),
                        onClick = {
                            pendingDelete = null
                            viewModel.deleteSubscription(target.name)
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun SubscriptionCard(
    sub: SubInfo,
    busy: Boolean,
    onUpdate: () -> Unit,
    onToggle: () -> Unit,
    onDelete: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Card(modifier = modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = sub.name,
                        style = MiuixTheme.textStyles.title4,
                        color = colorScheme.onSurface,
                        fontWeight = FontWeight.SemiBold,
                    )
                    if (sub.profileTitle.isNotBlank() && sub.profileTitle != sub.name) {
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = sub.profileTitle,
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.onSurfaceVariantSummary,
                        )
                    }
                }
                StatusTag(
                    label = if (sub.enabled) stringResource(R.string.subs_in_use) else stringResource(R.string.subs_disabled),
                    backgroundColor = if (sub.enabled) colorScheme.primary.copy(alpha = 0.14f)
                    else colorScheme.onSurfaceVariantSummary.copy(alpha = 0.12f),
                    contentColor = if (sub.enabled) colorScheme.primary else colorScheme.onSurfaceVariantSummary,
                )
            }
            Spacer(Modifier.height(8.dp))
            val ui = sub.userInfo
            if (ui == null) {
                Text(
                    text = stringResource(R.string.subs_no_userinfo),
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            } else {
                val used = ui.used
                if (ui.total > 0) {
                    Text(
                        text = stringResource(R.string.sub_used_total, formatBytes(used), formatBytes(ui.total)),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurface,
                    )
                    Spacer(Modifier.height(6.dp))
                    UsageBar(
                        fraction = if (ui.total > 0) used.toFloat() / ui.total.toFloat() else 0f,
                        color = if (used > ui.total) colorScheme.error else colorScheme.primary,
                    )
                } else {
                    Text(
                        text = stringResource(R.string.sub_used_only, formatBytes(used)),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurface,
                    )
                }
                Spacer(Modifier.height(6.dp))
                val date = formatExpire(ui.expire)
                if (date != null) {
                    val d = daysUntil(ui.expire)
                    Text(
                        text = if (d < 0) stringResource(R.string.sub_expired, (-d).toInt(), date)
                        else stringResource(R.string.sub_expire, date, d.toInt()),
                        style = MiuixTheme.textStyles.footnote2,
                        color = if (d < 0) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                    )
                }
            }
            if (sub.updatedAt.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "${stringResource(R.string.subs_updated_at)} ${formatIso(sub.updatedAt)} · ${stringResource(R.string.node_count, sub.nodeCount)}",
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            }
            if (sub.lastError.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "${stringResource(R.string.subs_last_error)}: ${sub.lastError}",
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.error,
                )
            }
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(
                    text = stringResource(R.string.subs_update),
                    modifier = Modifier.weight(1f),
                    enabled = !busy,
                    onClick = onUpdate,
                )
                TextButton(
                    text = stringResource(if (sub.enabled) R.string.subs_disable else R.string.subs_enable),
                    modifier = Modifier.weight(1f),
                    enabled = !busy,
                    onClick = onToggle,
                )
                TextButton(
                    text = stringResource(R.string.common_delete),
                    modifier = Modifier.weight(1f),
                    enabled = !busy,
                    onClick = onDelete,
                )
            }
        }
    }
}

@Composable
private fun AddSubscriptionDialog(
    busy: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (name: String, url: String, ua: String, interval: Int) -> Unit,
) {
    var url by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    var ua by remember { mutableStateOf("") }
    var interval by remember { mutableStateOf("") }

    OverlayDialog(
        show = true,
        title = stringResource(R.string.subs_add),
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            TextField(
                value = url,
                onValueChange = { url = it },
                label = stringResource(R.string.subs_url),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            TextField(
                value = name,
                onValueChange = { name = it },
                label = stringResource(R.string.subs_name),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Text(
                text = stringResource(R.string.subs_name_hint),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            TextField(
                value = ua,
                onValueChange = { ua = it },
                label = stringResource(R.string.subs_ua),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            TextField(
                value = interval,
                onValueChange = { interval = it.filter { c -> c.isDigit() } },
                label = stringResource(R.string.subs_interval),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(
                    text = stringResource(R.string.common_cancel),
                    modifier = Modifier.weight(1f),
                    onClick = onDismiss,
                )
                TextButton(
                    text = stringResource(R.string.common_confirm),
                    modifier = Modifier.weight(1f),
                    colors = ButtonDefaults.textButtonColorsPrimary(),
                    enabled = !busy && url.isNotBlank(),
                    onClick = {
                        if (url.isNotBlank() && !busy) {
                            onConfirm(name.trim(), url.trim(), ua.trim(), interval.toIntOrNull() ?: 0)
                        }
                    },
                )
            }
        }
    }
}
