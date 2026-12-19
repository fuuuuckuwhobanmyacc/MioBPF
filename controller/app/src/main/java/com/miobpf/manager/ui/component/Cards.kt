package com.miobpf.manager.ui.component

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

/** A simple card with 12.dp outer spacing-friendly padding and column content. */
@Composable
fun AppCard(
    modifier: Modifier = Modifier,
    content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit,
) {
    Card(modifier = modifier.fillMaxWidth(), insideMargin = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
        Column(content = content)
    }
}

/** Title on the left, value on the right (NetProxy dashboard style). */
@Composable
fun InfoRow(
    title: String,
    content: String,
    modifier: Modifier = Modifier,
    contentColor: Color = colorScheme.onSurfaceVariantActions,
    onClick: (() -> Unit)? = null,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .then(
                if (onClick != null) {
                    Modifier
                        .clickableRow(onClick)
                } else Modifier
            )
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = title,
            modifier = Modifier.weight(1f),
            style = MiuixTheme.textStyles.body1,
            color = colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = content,
            modifier = Modifier.weight(1.5f),
            style = MiuixTheme.textStyles.body2,
            color = contentColor,
            textAlign = TextAlign.End,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** Rounded tip / warning card. */
@Composable
fun HintCard(
    text: String,
    modifier: Modifier = Modifier,
    error: Boolean = false,
    onClick: (() -> Unit)? = null,
) {
    Card(modifier = modifier.fillMaxWidth(), insideMargin = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
        Text(
            text = text,
            modifier = Modifier
                .then(
                    if (onClick != null) Modifier
                        .fillMaxWidth()
                        .clickableRow(onClick)
                    else Modifier
                )
                .padding(16.dp),
            style = MiuixTheme.textStyles.body2,
            color = if (error) colorScheme.error else colorScheme.onSurfaceVariantSummary,
        )
    }
}

/** Thin rounded usage bar. */
@Composable
fun UsageBar(
    fraction: Float,
    modifier: Modifier = Modifier,
    color: Color = colorScheme.primary,
    height: Dp = 6.dp,
) {
    val f = fraction.coerceIn(0f, 1f)
    val shape = RoundedCornerShape(height / 2)
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(height)
            .background(colorScheme.onSurface.copy(alpha = 0.10f), shape),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth(f)
                .height(height)
                .background(color, shape),
        )
    }
}

/** Makes a row clickable with the standard Miuix press indication. */
fun Modifier.clickableRow(onClick: () -> Unit): Modifier = this.clickable(onClick = onClick)
