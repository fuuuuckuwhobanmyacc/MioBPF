package com.miobpf.manager.feature.root

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.overlay.OverlayDialog
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

/**
 * One-time / on-demand guide shown when the app has no Root permission.
 * Explains the KernelSU / APatch vs Magisk difference and offers an explicit
 * re-check (longer timeout so a Magisk grant dialog can be answered).
 * While checking, dismissing is ignored so a stray tap outside cannot close it.
 */
@Composable
fun RootPermissionDialog(
    state: UiState,
    onRetry: () -> Unit,
    onLater: () -> Unit,
) {
    OverlayDialog(
        show = true,
        title = stringResource(R.string.root_dialog_title),
        onDismissRequest = { if (!state.rootChecking) onLater() },
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                text = stringResource(
                    if (state.suAvailable) R.string.root_dialog_body else R.string.root_dialog_body_nosu
                ),
                style = MiuixTheme.textStyles.body2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            TextButton(
                text = stringResource(
                    if (state.rootChecking) R.string.root_checking else R.string.root_dialog_retry
                ),
                modifier = Modifier.fillMaxWidth(),
                enabled = !state.rootChecking,
                colors = ButtonDefaults.textButtonColorsPrimary(),
                onClick = onRetry,
            )
            TextButton(
                text = stringResource(R.string.root_dialog_later),
                modifier = Modifier.fillMaxWidth(),
                enabled = !state.rootChecking,
                onClick = onLater,
            )
        }
    }
}
