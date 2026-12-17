package com.miobpf.manager.navigation

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CloudSync
import androidx.compose.material.icons.rounded.Dashboard
import androidx.compose.material.icons.rounded.Router
import androidx.compose.material.icons.rounded.Settings
import com.miobpf.manager.R
import com.miobpf.manager.ui.component.BlurredBar
import top.yukonga.miuix.kmp.basic.NavigationBar
import top.yukonga.miuix.kmp.basic.NavigationBarItem
import top.yukonga.miuix.kmp.basic.NavigationItem
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.theme.MiuixTheme

/** 四个一级页面。 */
enum class MainTab(val labelRes: Int, val icon: ImageVector) {
    Dashboard(R.string.nav_dashboard, Icons.Rounded.Dashboard),
    Proxies(R.string.nav_proxies, Icons.Rounded.Router),
    Subscriptions(R.string.nav_subscriptions, Icons.Rounded.CloudSync),
    Settings(R.string.nav_settings, Icons.Rounded.Settings),
}

/** 主界面唯一的底部导航栏，承载四个主入口。 */
@Composable
fun MainBottomBar(
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    blurBackdrop: LayerBackdrop?,
    modifier: Modifier = Modifier,
) {
    val items = MainTab.entries.map { NavigationItem(icon = it.icon, label = stringResource(it.labelRes)) }
    MainBottomBarContent(selectedIndex, onSelect, blurBackdrop, items, modifier)
}

@Composable
private fun MainBottomBarContent(
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    blurBackdrop: LayerBackdrop?,
    items: List<NavigationItem>,
    modifier: Modifier = Modifier,
) {
    BlurredBar(backdrop = blurBackdrop) {
        NavigationBar(
            modifier = modifier.fillMaxWidth(),
            color = if (blurBackdrop != null) Color.Transparent else MiuixTheme.colorScheme.surface,
        ) {
            items.forEachIndexed { index, item ->
                NavigationBarItem(
                    modifier = Modifier.weight(1f),
                    icon = item.icon,
                    label = item.label,
                    selected = selectedIndex == index,
                    onClick = { onSelect(index) },
                )
            }
        }
    }
}
