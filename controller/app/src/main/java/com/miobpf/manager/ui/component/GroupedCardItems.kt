package com.miobpf.manager.ui.component

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import top.yukonga.miuix.kmp.basic.SmallTitle
import top.yukonga.miuix.kmp.squircle.squircleSurface
import top.yukonga.miuix.kmp.theme.LocalContentColor
import top.yukonga.miuix.kmp.theme.MiuixTheme

/** 一张分组卡片内的单个条目。 */
class CardItem(
    val key: String,
    val content: @Composable ColumnScope.() -> Unit,
)

@Composable
private fun CardSegment(
    isFirst: Boolean,
    isLast: Boolean,
    modifier: Modifier = Modifier,
    color: Color = MiuixTheme.colorScheme.surfaceContainer,
    contentColor: Color = MiuixTheme.colorScheme.onSurfaceContainer,
    cornerRadius: Dp = 16.dp,
    outerTopPadding: Dp = 0.dp,
    outerBottomPadding: Dp = 0.dp,
    insidePadding: PaddingValues = PaddingValues(0.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    val topCornerRadius = if (isFirst) cornerRadius else 0.dp
    val bottomCornerRadius = if (isLast) cornerRadius else 0.dp
    val background = if (topCornerRadius == 0.dp && bottomCornerRadius == 0.dp) {
        Modifier.background(color)
    } else {
        Modifier.squircleSurface(
            color,
            topCornerRadius,
            topCornerRadius,
            bottomCornerRadius,
            bottomCornerRadius,
        )
    }

    CompositionLocalProvider(LocalContentColor provides contentColor) {
        Column(
            modifier = modifier
                .fillMaxWidth()
                .padding(top = outerTopPadding, bottom = outerBottomPadding)
                .then(background)
                .padding(insidePadding),
            content = content,
        )
    }
}

/** 圆角分组卡片：同一分组的条目共用一张卡片，首尾分别打圆角。 */
fun LazyListScope.groupedCardItems(
    keyPrefix: String,
    items: List<CardItem>,
    outerTopPadding: Dp = 0.dp,
    outerBottomPadding: Dp = 0.dp,
    insidePadding: PaddingValues = PaddingValues(0.dp),
) {
    if (items.isEmpty()) return
    val lastIndex = items.lastIndex

    items.forEachIndexed { index, cardItem ->
        item(key = "$keyPrefix:${cardItem.key}") {
            CardSegment(
                isFirst = index == 0,
                isLast = index == lastIndex,
                outerTopPadding = if (index == 0) outerTopPadding else 0.dp,
                outerBottomPadding = if (index == lastIndex) outerBottomPadding else 0.dp,
                insidePadding = insidePadding,
                content = cardItem.content,
            )
        }
    }
}

/** 带小标题的分组卡片段落。 */
fun LazyListScope.groupedCardSection(
    keyPrefix: String,
    title: String,
    items: List<CardItem>,
    titleTopPadding: Dp = 20.dp,
    outerBottomPadding: Dp = 0.dp,
) {
    item(key = "$keyPrefix:title") {
        SmallTitle(
            text = title,
            insideMargin = PaddingValues(
                start = 14.dp,
                top = titleTopPadding,
                end = 14.dp,
                bottom = 8.dp,
            ),
        )
    }
    groupedCardItems(
        keyPrefix = keyPrefix,
        items = items,
        outerBottomPadding = outerBottomPadding,
    )
}
