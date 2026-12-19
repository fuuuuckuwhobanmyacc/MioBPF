package com.miobpf.manager.feature.subscriptions

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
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
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.SingleRowTopAppBar
import com.miobpf.manager.ui.component.StatusTag
import com.miobpf.manager.ui.component.UsageBar
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatIso
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.InfiniteProgressIndicator
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.icon.MiuixIcons
import top.yukonga.miuix.kmp.icon.extended.Add
import top.yukonga.miuix.kmp.icon.extended.More
import top.yukonga.miuix.kmp.overlay.OverlayDialog
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic

private val WarningOrange = Color(0xFFE39A20)

@Composable
fun SubscriptionsScreen(
    state: UiState,
    viewModel: AppViewModel,
    blurBackdrop: LayerBackdrop?,
    bottomPadding: androidx.compose.ui.unit.Dp = 0.dp,
    onOpenSubscriptionEditor: (String?) -> Unit = {},
) {
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface
    var pendingDelete by remember { mutableStateOf<SubInfo?>(null) }
    var menuTarget by remember { mutableStateOf<SubInfo?>(null) }

    LaunchedEffect(Unit) {
        viewModel.loadSubscriptions()
    }

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                SingleRowTopAppBar(
                    title = stringResource(R.string.subs_title),
                    color = barColor,
                    actions = {
                        if (state.subs.isNotEmpty()) {
                            IconButton(
                                onClick = { viewModel.updateSubscription("all") },
                                enabled = !state.updatingAll,
                            ) {
                                if (state.updatingAll) {
                                    InfiniteProgressIndicator(
                                        modifier = Modifier.size(20.dp),
                                        color = colorScheme.primary,
                                    )
                                } else {
                                    Icon(
                                        imageVector = Icons.Rounded.Refresh,
                                        contentDescription = stringResource(R.string.subs_update_all),
                                        tint = colorScheme.onSurface,
                                    )
                                }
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
        if (state.subs.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(
                        top = innerPadding.calculateTopPadding(),
                        bottom = innerPadding.calculateBottomPadding() + bottomPadding + 72.dp,
                    ),
                contentAlignment = Alignment.Center,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        text = stringResource(R.string.subs_empty),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurfaceVariantSummary,
                        textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = stringResource(R.string.subs_empty_hint),
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary.copy(alpha = 0.7f),
                        textAlign = TextAlign.Center,
                    )
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier
                    .fillMaxSize()
                    .scrollEndHaptic()
                    .overScrollVertical()
                    .padding(horizontal = 12.dp),
                contentPadding = PaddingValues(
                    top = innerPadding.calculateTopPadding() + 8.dp,
                    bottom = innerPadding.calculateBottomPadding() + bottomPadding + 16.dp,
                ),
                overscrollEffect = null,
            ) {
                items(state.subs, key = { it.name }) { sub ->
                    SubscriptionCard(
                        sub = sub,
                        updating = sub.name in state.updatingIds,
                        onEdit = { onOpenSubscriptionEditor(sub.name) },
                        onUpdate = { viewModel.updateSubscription(sub.name) },
                        onMore = { menuTarget = sub },
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
            }
        }
    }

    val menu = menuTarget
    if (menu != null) {
        OverlayDialog(
            show = true,
            title = menu.name,
            onDismissRequest = { menuTarget = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                TextButton(
                    text = stringResource(R.string.common_edit),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        menuTarget = null
                        onOpenSubscriptionEditor(menu.name)
                    },
                )
                TextButton(
                    text = stringResource(R.string.subs_copy_url),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = {
                        menuTarget = null
                        viewModel.copySubscriptionUrl(menu.name)
                    },
                )
                TextButton(
                    text = stringResource(R.string.common_delete),
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.textButtonColors(textColor = colorScheme.error),
                    onClick = {
                        menuTarget = null
                        pendingDelete = menu
                    },
                )
                TextButton(
                    text = stringResource(R.string.common_cancel),
                    modifier = Modifier.fillMaxWidth(),
                    onClick = { menuTarget = null },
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

/** "2026-12-19 09:22" -> "12-19 09:22"; other shapes are returned as-is. */
private fun shortDateTime(value: String): String {
    val v = value.trim()
    return if (v.length >= 16 && v[4] == '-' && v[7] == '-' && v[10] == ' ') v.substring(5) else v
}

@Composable
private fun quotaLine(sub: SubInfo): String {
    val ui = sub.userInfo
    if (ui != null && ui.total > 0) {
        return stringResource(R.string.subs_quota_nodes, formatBytes(ui.used), formatBytes(ui.total), sub.nodeCount)
    }
    if (ui != null && ui.used > 0) {
        return stringResource(R.string.subs_used_nodes, formatBytes(ui.used), sub.nodeCount)
    }
    return stringResource(R.string.node_count, sub.nodeCount)
}

@Composable
private fun SubscriptionCard(
    sub: SubInfo,
    updating: Boolean,
    onEdit: () -> Unit,
    onUpdate: () -> Unit,
    onMore: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val ui = sub.userInfo
    val now = System.currentTimeMillis()
    val expireMillis = ui?.expire?.takeIf { it > 0 }?.let { if (it < 1_000_000_000_000L) it * 1000 else it }
    val expired = expireMillis != null && expireMillis <= now
    val remainingDays = if (expireMillis != null && !expired) (expireMillis - now) / 86_400_000L else 0L
    val expireUrgent = expired || (expireMillis != null && remainingDays <= 7)

    val usageFraction = if (ui != null && ui.total > 0) ui.used.toFloat() / ui.total.toFloat() else null
    val usageOver = ui != null && ui.total > 0 && ui.used >= ui.total
    val usageHigh = usageFraction != null && usageFraction >= 0.9f

    val ok = sub.lastStatus.equals("ok", ignoreCase = true)
    val failed = sub.lastStatus.equals("error", ignoreCase = true)

    Card(
        modifier = modifier
            .fillMaxWidth()
            .then(if (updating) Modifier else Modifier.clickable(onClick = onEdit)),
    ) {
        Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp)) {
            // 1) name + badge (normal state shows no badge)
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = sub.name,
                    modifier = Modifier.weight(1f),
                    style = MiuixTheme.textStyles.title4,
                    color = colorScheme.onSurface,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (!ok) {
                    Spacer(Modifier.width(8.dp))
                    StatusTag(
                        label = stringResource(if (failed) R.string.subs_status_error else R.string.subs_status_unknown),
                        backgroundColor = if (failed) {
                            colorScheme.error.copy(alpha = 0.15f)
                        } else {
                            colorScheme.onSurfaceVariantSummary.copy(alpha = 0.12f)
                        },
                        contentColor = if (failed) colorScheme.error else colorScheme.onSurfaceVariantSummary,
                    )
                }
            }

            // 2) thin progress bar (hidden when the airport provides no quota)
            if (usageFraction != null) {
                Spacer(Modifier.height(8.dp))
                UsageBar(
                    fraction = usageFraction,
                    height = 3.dp,
                    color = when {
                        usageOver -> colorScheme.error
                        usageHigh -> WarningOrange
                        else -> colorScheme.primary
                    },
                )
            }

            // 3) left summary (2 lines + optional error) and right circular actions
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = quotaLine(sub),
                        modifier = Modifier.fillMaxWidth(),
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(2.dp))
                    val expiryText: String? = when {
                        expireMillis == null -> null
                        expired -> {
                            val days = ((now - expireMillis + 86_400_000L - 1) / 86_400_000L).coerceAtLeast(1L)
                            stringResource(R.string.subs_expired_days, days.toInt())
                        }
                        remainingDays == 0L -> stringResource(R.string.subs_expire_today)
                        else -> stringResource(R.string.subs_expire_days, remainingDays.toInt())
                    }
                    val updatedText = if (sub.lastUpdated.isNotBlank()) {
                        stringResource(R.string.subs_updated_short, shortDateTime(formatIso(sub.lastUpdated)))
                    } else {
                        stringResource(R.string.subs_never_updated)
                    }
                    Text(
                        text = listOfNotNull(expiryText, updatedText).joinToString(" · "),
                        modifier = Modifier.fillMaxWidth(),
                        style = MiuixTheme.textStyles.footnote2,
                        color = when {
                            expired -> colorScheme.error
                            expireUrgent -> WarningOrange
                            else -> colorScheme.onSurfaceVariantSummary
                        },
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (sub.lastError.isNotBlank()) {
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = sub.lastError,
                            modifier = Modifier.fillMaxWidth(),
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.error,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                Spacer(Modifier.width(8.dp))
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CircleActionButton(
                        enabled = !updating,
                        onClick = onUpdate,
                    ) {
                        if (updating) {
                            InfiniteProgressIndicator(
                                modifier = Modifier.size(18.dp),
                                color = colorScheme.primary,
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Rounded.Refresh,
                                contentDescription = stringResource(R.string.subs_update),
                                tint = colorScheme.onSurfaceVariantActions,
                            )
                        }
                    }
                    CircleActionButton(
                        enabled = !updating,
                        onClick = onMore,
                    ) {
                        Icon(
                            imageVector = MiuixIcons.More,
                            contentDescription = stringResource(R.string.subs_more),
                            tint = colorScheme.onSurfaceVariantActions,
                        )
                    }
                }
            }
        }
    }
}

/** 36dp circular icon action with a persistent soft container. */
@Composable
private fun CircleActionButton(
    enabled: Boolean = true,
    onClick: () -> Unit,
    content: @Composable BoxScope.() -> Unit,
) {
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(CircleShape)
            .background(colorScheme.onSurface.copy(alpha = 0.07f))
            .clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
        content = content,
    )
}
