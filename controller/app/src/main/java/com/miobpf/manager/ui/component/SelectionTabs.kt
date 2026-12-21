package com.miobpf.manager.ui.component

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

/**
 * 轻量圆角筛选 Tab，供节点页订阅切换（可横向滚动）与日志页（等分两段）共用。
 * 选中样式与节点页一致：主色柔和底 + SemiBold 主色文字；未选中浅灰底 + 灰字。
 *
 * @param wrap 自动换行（FlowRow），适合弹窗内选项较多、无法横向滚动的场景。
 * @param emphasized 强化选中态对比（弹窗内使用），不影响默认调用方。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SelectionTabs(
    labels: List<String>,
    selectedIndex: Int,
    onSelected: (Int) -> Unit,
    modifier: Modifier = Modifier,
    equalWidth: Boolean = false,
    wrap: Boolean = false,
    emphasized: Boolean = false,
) {
    val selectedBg = colorScheme.primary.copy(alpha = if (emphasized) 0.28f else 0.16f)
    val unselectedBg = colorScheme.onSurface.copy(alpha = if (emphasized) 0.08f else 0.06f)
    val unselectedColor = if (emphasized) {
        colorScheme.onSurface.copy(alpha = 0.78f)
    } else {
        colorScheme.onSurfaceVariantSummary
    }

    if (wrap) {
        FlowRow(
            modifier = modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            labels.forEachIndexed { index, label ->
                val selected = index == selectedIndex
                Text(
                    text = label,
                    modifier = Modifier
                        .clip(RoundedCornerShape(10.dp))
                        .background(if (selected) selectedBg else unselectedBg)
                        .clickable { onSelected(index) }
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    style = MiuixTheme.textStyles.body2.copy(
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                    ),
                    color = if (selected) colorScheme.primary else unselectedColor,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        return
    }

    val rowModifier = if (equalWidth) {
        Modifier.fillMaxWidth()
    } else {
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())
    }
    Row(
        modifier = modifier.then(rowModifier),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        labels.forEachIndexed { index, label ->
            val selected = index == selectedIndex
            Text(
                text = label,
                modifier = Modifier
                    .then(if (equalWidth) Modifier.weight(1f) else Modifier)
                    .clip(RoundedCornerShape(10.dp))
                    .background(if (selected) selectedBg else unselectedBg)
                    .clickable { onSelected(index) }
                    .padding(horizontal = 14.dp, vertical = 8.dp),
                style = MiuixTheme.textStyles.body2.copy(
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                ),
                color = if (selected) colorScheme.primary else unselectedColor,
                textAlign = if (equalWidth) TextAlign.Center else TextAlign.Start,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
