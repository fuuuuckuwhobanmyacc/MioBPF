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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.NodeInfo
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
    var tabIndex by remember { mutableIntStateOf(0) }
    val tabs = listOf("PROXY", "SMART")
    val selectedTab = tabs[tabIndex.coerceIn(0, tabs.lastIndex)]

    LaunchedEffect(Unit) {
        viewModel.loadNodes()
    }
    LaunchedEffect(state.status.reachable) {
        if (state.status.reachable && state.delays.isEmpty() && state.testingGroup == null) {
            viewModel.testGroup("SMART")
        }
    }

    val idx = state.nodes
    val proxyGroup = idx.group("PROXY")
    val smartGroup = idx.group("SMART")
    val nodeNames: List<String> = if (selectedTab == "SMART") {
        (smartGroup?.members ?: emptyList()).filter { it != "DIRECT" && it != "REJECT" && it != "SMART" && it != "PROXY" }
    } else {
        val fromProxy = (proxyGroup?.members ?: emptyList()).filter { it in idx.nodes || idx.nodes[it] != null }
        val providerNodes = fromProxy.filter { it != "DIRECT" && it != "REJECT" && it != "SMART" && it != "PROXY" }
        providerNodes
    }
    val runtimeNode = state.nodeHint.orEmpty()
    val groupSelected = proxyGroup?.defaultSelected.orEmpty()
    // A select group has exactly one persisted default. SMART stays highlighted
    // only when it is the persisted choice; the runtime auto-picked member is
    // never highlighted alongside it, which used to draw two bordered cards.
    val proxySelectedKey = when {
        groupSelected.isBlank() -> runtimeNode
        groupSelected == "SMART" -> "SMART"
        else -> groupSelected
    }

    val cards: List<NodeCardModel> = buildList {
        if (selectedTab == "PROXY") {
            add(
                NodeCardModel(
                    title = "SMART",
                    protocol = "smart",
                    summary = stringResource(R.string.node_smart_auto),
                    key = "SMART",
                    selectable = true,
                )
            )
            add(
                NodeCardModel(
                    title = "DIRECT",
                    protocol = "direct",
                    summary = stringResource(R.string.node_direct),
                    key = "DIRECT",
                    selectable = true,
                )
            )
        }
        nodeNames.forEach { name ->
            val info: NodeInfo? = idx.nodes[name]
            add(
                NodeCardModel(
                    title = name,
                    protocol = (info?.type ?: "").ifBlank { "node" },
                    summary = info?.provider?.takeIf { it.isNotBlank() }?.let { "订阅: $it" } ?: "",
                    key = name,
                    selectable = selectedTab == "PROXY",
                )
            )
        }
    }
    val displayedCount = if (selectedTab == "PROXY") {
        cards.count { it.key != "SMART" && it.key != "DIRECT" }
    } else cards.size
    val tabLabels = listOf(
        "PROXY ($displayedCount)",
        "SMART ($displayedCount)",
    )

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
                            enabled = state.testingGroup == null,
                            onClick = { viewModel.testGroup(selectedTab) },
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
            TabRow(
                tabs = tabLabels,
                selectedTabIndex = tabIndex.coerceIn(0, tabs.lastIndex),
                onTabSelected = { tabIndex = it },
                height = 40.dp,
                colors = TabRowDefaults.tabRowColors(backgroundColor = Color.Transparent),
                modifier = Modifier.padding(horizontal = 12.dp),
            )
            Column(modifier = Modifier.padding(horizontal = 12.dp)) {
                Spacer(Modifier.height(6.dp))
                when {
                    state.testingGroup != null -> {
                        Text(
                            text = "${stringResource(R.string.nodes_delay_testing)} ($selectedTab)",
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.primary,
                        )
                    }
                    selectedTab == "SMART" -> {
                        val now = runtimeNode.takeIf { it.isNotBlank() && it != "SMART" }
                        Text(
                            text = stringResource(R.string.nodes_smart_tip) + (now?.let { " · $it" } ?: ""),
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.onSurfaceVariantSummary,
                        )
                    }
                    else -> {}
                }
                if (selectedTab == "PROXY") {
                    Text(
                        text = stringResource(R.string.nodes_preselect) + (if (proxySelectedKey.isNotBlank()) " · $proxySelectedKey" else ""),
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                }
            }
            Spacer(Modifier.height(8.dp))
            if (cards.isEmpty()) {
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
                    items(cards, key = { it.key }) { card ->
                        val selected = if (selectedTab == "PROXY") {
                            proxySelectedKey.isNotBlank() && card.key == proxySelectedKey
                        } else {
                            runtimeNode.isNotBlank() && runtimeNode != "SMART" && card.key == runtimeNode
                        }
                        val special = card.key == "SMART" || card.key == "DIRECT"
                        val groupTesting = state.testingGroup != null
                        val singleTesting = state.testingNode == card.key
                        val latency = if (special) {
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
                            summary = if (special) {
                                if (groupTesting) "…" else card.summary
                            } else "",
                            protocol = card.protocol,
                            latency = latency,
                            selected = selected,
                            enabled = if (selectedTab == "PROXY") card.selectable && !state.busy else false,
                            itemSize = 2,
                            onLatencyClick = if (special) null else ({ viewModel.testSingleNode(card.key) }),
                            onClick = {
                                if (selectedTab == "PROXY" && card.selectable) {
                                    viewModel.selectNode("PROXY", card.key)
                                }
                            },
                        )
                    }
                }
            }
        }
    }
}
