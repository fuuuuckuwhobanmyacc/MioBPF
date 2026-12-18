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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Refresh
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
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.icon.extended.Add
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
    onOpenSubscriptionEditor: (String?) -> Unit = {},
) {
    val scrollBehavior = MiuixScrollBehavior()
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface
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
                        if (state.subs.isNotEmpty()) {
                            IconButton(
                                onClick = { viewModel.updateSubscription("all") },
                                enabled = !state.busy,
                            ) {
                                Icon(
                                    imageVector = Icons.Rounded.Refresh,
                                    contentDescription = stringResource(R.string.subs_update_all),
                                    tint = if (state.busy) colorScheme.onSurfaceVariantSummary else colorScheme.onSurface,
                                )
                            }
                        }
                        IconButton(onClick = { onOpenSubscriptionEditor(null) }) {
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
            items(state.subs, key = { it.name }) { sub ->
                SubscriptionCard(
                    sub = sub,
                    busy = state.busy,
                    onEdit = { onOpenSubscriptionEditor(sub.name) },
                    onUpdate = { viewModel.updateSubscription(sub.name) },
                    onDelete = { pendingDelete = sub },
                    modifier = Modifier.padding(top = 8.dp),
                )
            }
        }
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
private fun modeLabel(mode: String): String = stringResource(
    when (mode) {
        "direct" -> R.string.subs_mode_direct
        "proxy" -> R.string.subs_mode_proxy
        else -> R.string.subs_mode_auto
    }
)

@Composable
private fun SubscriptionCard(
    sub: SubInfo,
    busy: Boolean,
    onEdit: () -> Unit,
    onUpdate: () -> Unit,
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
                val ok = sub.lastStatus.equals("ok", ignoreCase = true)
                val failed = sub.lastStatus.equals("error", ignoreCase = true)
                StatusTag(
                    label = stringResource(
                        when {
                            ok -> R.string.subs_status_ok
                            failed -> R.string.subs_status_error
                            else -> R.string.subs_status_unknown
                        }
                    ),
                    backgroundColor = when {
                        ok -> Color(0xFF32A852).copy(alpha = 0.15f)
                        failed -> colorScheme.error.copy(alpha = 0.15f)
                        else -> colorScheme.onSurfaceVariantSummary.copy(alpha = 0.12f)
                    },
                    contentColor = when {
                        ok -> Color(0xFF32A852)
                        failed -> colorScheme.error
                        else -> colorScheme.onSurfaceVariantSummary
                    },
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
            Spacer(Modifier.height(6.dp))
            Text(
                text = "${stringResource(R.string.subs_update_mode)}: ${modeLabel(sub.updateMode)} · " +
                    if (sub.autoUpdate) stringResource(R.string.subs_auto_update_on, sub.updateIntervalHours)
                    else stringResource(R.string.subs_auto_update_off),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            if (sub.lastUpdateMode.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = stringResource(R.string.subs_last_update_mode, modeLabel(sub.lastUpdateMode)),
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            }
            if (sub.lastUpdated.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${stringResource(R.string.subs_updated_at)} ${formatIso(sub.lastUpdated)} · ${stringResource(R.string.node_count, sub.nodeCount)}",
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
                    text = stringResource(R.string.common_edit),
                    modifier = Modifier.weight(1f),
                    enabled = !busy,
                    onClick = onEdit,
                )
                TextButton(
                    text = stringResource(R.string.subs_update),
                    modifier = Modifier.weight(1f),
                    enabled = !busy,
                    onClick = onUpdate,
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
