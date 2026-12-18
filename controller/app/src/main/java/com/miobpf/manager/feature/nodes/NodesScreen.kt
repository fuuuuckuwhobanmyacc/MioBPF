package com.miobpf.manager.feature.nodes

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.NodeInfo
import com.miobpf.manager.core.activeSubscriptionFor
import com.miobpf.manager.core.nodeDisplayName
import com.miobpf.manager.core.smartGroupName
import com.miobpf.manager.ui.component.AdaptiveTopAppBar
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import top.yukonga.miuix.kmp.basic.MiuixScrollBehavior
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.TabRow
import top.yukonga.miuix.kmp.basic.TabRowDefaults
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.blur.LayerBackdrop
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

private data class NodeCardModel(
    val title: String,
    val protocol: String,
    val summary: String,
    val key: String,
    val selectable: Boolean,
    val isSpecial: Boolean = false,
    val isSmart: Boolean = false,
)

@Composable
fun NodesScreen(
    state: UiState,
    viewModel: AppViewModel,
    blurBackdrop: LayerBackdrop?,
    bottomPadding: androidx.compose.ui.unit.Dp = 0.dp,
) {
    val scrollBehavior = MiuixScrollBehavior()
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface

    LaunchedEffect(Unit) {
        viewModel.loadSubscriptions(true)
        viewModel.loadNodes()
    }

    val subNames = state.subs.map { it.name }
    val activeSub = activeSubscriptionFor(state.proxyNow, state.nodes, state.subs)
    // The visible tab is user-browsing state, not derived solely from the
    // current PROXY selection. DIRECT is not owned by any subscription, so
    // deriving it from activeSub would reset the page to the first tab.
    var viewedSub by rememberSaveable { mutableStateOf<String?>(null) }
    LaunchedEffect(subNames, activeSub) {
        if (viewedSub == null || viewedSub !in subNames) {
            viewedSub = activeSub ?: subNames.firstOrNull()
        } else if (activeSub != null && activeSub != viewedSub) {
            viewedSub = activeSub
        }
    }
    val displaySub = viewedSub?.takeIf { it in subNames } ?: activeSub ?: subNames.firstOrNull()
    val effectiveProxyNow = state.proxyNow.ifBlank {
        state.nodes.group("PROXY")?.defaultSelected.orEmpty()
    }
    val currentSmart = displaySub?.let { smartGroupName(it) }
    val displayedNodes: List<NodeInfo> = displaySub?.let { state.nodes.providerNodes(it) } ?: emptyList()

    // Only the actively selected subscription's Smart group may run an automatic
    // latency test. Unselected per-subscription Smart groups stay lazy.
    LaunchedEffect(state.status.reachable, displaySub, activeSub) {
        if (!state.status.reachable || displaySub == null || activeSub != displaySub) return@LaunchedEffect
        if (state.testingGroup != null || state.testingNode != null) return@LaunchedEffect
        val names = state.nodes.providerNodes(displaySub).map { it.name }
        if (names.isNotEmpty() && names.none { it in state.delays }) {
            viewModel.testGroup(smartGroupName(displaySub))
        }
    }

    val cardModels: List<NodeCardModel> = buildList {
        if (displaySub != null && currentSmart != null) {
            add(
                NodeCardModel(
                    title = currentSmart,
                    protocol = "smart",
                    summary = stringResource(R.string.node_smart_auto),
                    key = currentSmart,
                    selectable = true,
                    isSpecial = true,
                    isSmart = true,
                )
            )
            add(
                NodeCardModel(
                    title = "DIRECT",
                    protocol = "direct",
                    summary = stringResource(R.string.node_direct),
                    key = "DIRECT",
                    selectable = true,
                    isSpecial = true,
                )
            )
            displayedNodes.forEach { node ->
                add(
                    NodeCardModel(
                        title = nodeDisplayName(node),
                        protocol = node.type.ifBlank { "node" },
                        summary = "",
                        key = node.name,
                        selectable = true,
                    )
                )
            }
        }
    }

    Scaffold(
        topBar = {
            BlurredBar(blurBackdrop) {
                AdaptiveTopAppBar(
                    title = stringResource(R.string.nodes_title),
                    color = barColor,
                    scrollBehavior = scrollBehavior,
                    actions = {
                        TextButton(
                            text = if (state.testingGroup != null) {
                                stringResource(R.string.nodes_delay_testing)
                            } else {
                                stringResource(R.string.nodes_test_all)
                            },
                            enabled = state.testingGroup == null && currentSmart != null && state.status.reachable,
                            onClick = { currentSmart?.let { viewModel.testGroup(it) } },
                        )
                    },
                )
            }
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(top = innerPadding.calculateTopPadding()),
        ) {
            if (subNames.isNotEmpty()) {
                val selectedIndex = subNames.indexOf(displaySub).coerceAtLeast(0)
                TabRow(
                    tabs = subNames,
                    selectedTabIndex = selectedIndex,
                    onTabSelected = { idx ->
                        val chosen = subNames.getOrNull(idx) ?: return@TabRow
                        viewedSub = chosen
                        if (activeSub != chosen) viewModel.selectProxy(smartGroupName(chosen))
                    },
                    height = 40.dp,
                    colors = TabRowDefaults.tabRowColors(backgroundColor = Color.Transparent),
                    modifier = Modifier.padding(horizontal = 12.dp),
                )
            }
            Spacer(Modifier.height(8.dp))
            if (subNames.isEmpty()) {
                HintCard(
                    text = stringResource(R.string.nodes_no_subs),
                    modifier = Modifier.padding(horizontal = 12.dp),
                )
            } else if (cardModels.isEmpty()) {
                HintCard(
                    text = stringResource(R.string.nodes_empty),
                    modifier = Modifier.padding(horizontal = 12.dp),
                )
            } else {
                LazyVerticalGrid(
                    columns = GridCells.Fixed(2),
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(
                        start = 12.dp,
                        end = 12.dp,
                        top = 2.dp,
                        bottom = innerPadding.calculateBottomPadding() + bottomPadding + 16.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(cardModels, key = { it.key }) { card ->
                        val selected = effectiveProxyNow.isNotBlank() && card.key == effectiveProxyNow
                        val groupTesting = state.testingGroup != null
                        val singleTesting = state.testingNode == card.key
                        val latency = if (card.isSpecial) {
                            null
                        } else when {
                            singleTesting -> "testing..."
                            state.failedDelays.contains(card.key) -> "timeout"
                            state.delays[card.key] != null -> state.delays[card.key].toString()
                            groupTesting -> "testing..."
                            else -> "idle"
                        }
                        NodeCard(
                            title = card.title,
                            summary = if (card.isSpecial) {
                                if (groupTesting) "…" else card.summary
                            } else "",
                            protocol = card.protocol,
                            latency = latency,
                            selected = selected,
                            enabled = card.selectable && !state.busy,
                            itemSize = 2,
                            onLatencyClick = if (card.isSpecial) null else ({ viewModel.testSingleNode(card.key) }),
                            onClick = {
                                if (card.selectable) viewModel.selectProxy(card.key)
                            },
                        )
                    }
                }
            }
        }
    }
}
