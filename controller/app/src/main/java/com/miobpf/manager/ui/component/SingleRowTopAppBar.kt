package com.miobpf.manager.ui.component

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

/**
 * 主 Tab 页（仪表盘 / 节点 / 订阅 / 设置）统一顶栏：
 * 单行大标题 + 同行右侧操作图标，四页同高同字号，切换 Tab 时标题基线不跳动。
 *
 * 注意 modifier 顺序：statusBarsPadding() 在 height() 之前，总高度 = 状态栏 + 64dp，
 * 这样 Scaffold 才能把含状态栏的实测高度正确写进 innerPadding。
 * 二级页面继续使用 AdaptiveTopAppBar（返回键 + 折叠小标题）。
 */
@Composable
fun SingleRowTopAppBar(
    title: String,
    modifier: Modifier = Modifier,
    color: Color = colorScheme.surface,
    actions: @Composable RowScope.() -> Unit = {},
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .background(color)
            .statusBarsPadding()
            .height(64.dp)
            .padding(start = 16.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = title,
            modifier = Modifier.weight(1f),
            style = MiuixTheme.textStyles.title1,
            color = colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        actions()
    }
}
