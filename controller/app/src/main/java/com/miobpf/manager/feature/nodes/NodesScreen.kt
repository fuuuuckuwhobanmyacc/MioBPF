package com.miobpf.manager.feature.nodes

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.BUSINESS_GROUPS
import com.miobpf.manager.core.NodeInfo
import com.miobpf.manager.core.activeGroupExit
import com.miobpf.manager.core.activeSmartNodes
import com.miobpf.manager.core.activeSubscriptionFor
import com.miobpf.manager.core.nodeDisplayName
import com.miobpf.manager.core.smartGroupName
import com.miobpf.manager.ui.component.BlurredBar
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.SelectionTabs
import com.miobpf.manager.ui.component.SingleRowTopAppBar
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.InfiniteProgressIndicator
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Text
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
    val barColor = if (blurBackdrop != null) Color.Transparent else colorScheme.surface

    val subNames = state.subs.map { it.name }
    val activeSub = activeSubscriptionFor(state.proxyNow, state.nodes, state.subs)
    // The visible tab is user-browsing state, not derived solely from the
    // current PROXY selection. DIRECT is not owned by any subscription, so
    // deriving it from activeSub would reset the page to the first tab.
    var viewedSub by rememberSaveable { mutableStateOf<String?>(null) }
    // Null = the default PROXY group; otherwise a fixed business group tab.
    var viewedGroup by rememberSaveable { mutableStateOf<String?>(null) }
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

    // Active outbound nodes used by this subscription's Smart group, derived
    // from /connections chains filtered by the exact "Smart · <sub>" group name.
    val activeSmart = activeSmartNodes(state.traffic, currentSmart.orEmpty(), state.nodes)
    val smartSummary = when {
        activeSmart.isEmpty() -> stringResource(R.string.node_smart_idle)
        activeSmart.size == 1 -> activeSmart[0]
        else -> stringResource(R.string.node_smart_more, activeSmart[0], activeSmart.size - 1)
    }

    val cardModels: List<NodeCardModel> = buildList {
        if (displaySub != null && currentSmart != null && viewedGroup != null) {
            // Business group: follow-default (PROXY) first, then this
            // subscription's Smart group and nodes. No DIRECT member.
            add(
                NodeCardModel(
                    title = "PROXY",
                    protocol = "select",
                    summary = stringResource(R.string.node_follow_default),
                    key = "PROXY",
                    selectable = true,
                    isSpecial = true,
                )
            )
            add(
                NodeCardModel(
                    title = currentSmart,
                    protocol = "smart",
                    summary = smartSummary,
                    key = currentSmart,
                    selectable = true,
                    isSpecial = true,
                    isSmart = true,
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
        } else if (displaySub != null && currentSmart != null) {
            add(
                NodeCardModel(
                    title = currentSmart,
                    protocol = "smart",
                    summary = smartSummary,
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
                SingleRowTopAppBar(
                    title = stringResource(R.string.nodes_title),
                    color = barColor,
                    actions = {
                        val testing = state.testingGroup != null
                        val canTest = !testing && currentSmart != null && state.status.reachable
                        IconButton(
                            onClick = { currentSmart?.let { viewModel.testGroup(it) } },
                            enabled = canTest,
                        ) {
                            if (testing) {
                                InfiniteProgressIndicator(
                                    modifier = Modifier.size(20.dp),
                                    color = colorScheme.primary,
                                )
                            } else {
                                Icon(
                                    painter = painterResource(R.drawable.ic_speed),
                                    contentDescription = stringResource(R.string.nodes_test_all),
                                    tint = if (canTest) colorScheme.onSurface else colorScheme.onSurfaceVariantSummary,
                                )
                            }
                        }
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
                SelectionTabs(
                    labels = subNames,
                    selectedIndex = selectedIndex,
                    onSelected = { idx ->
                        val chosen = subNames.getOrNull(idx)
                        if (chosen != null) {
                            viewedSub = chosen
                            if (viewedGroup == null && activeSub != chosen) {
                                viewModel.selectProxy(smartGroupName(chosen))
                            }
                        }
                    },
                    modifier = Modifier.padding(start = 12.dp, end = 12.dp, top = 8.dp),
                )
            }
            val groupLabels = listOf(stringResource(R.string.group_default)) + BUSINESS_GROUPS
            SelectionTabs(
                labels = groupLabels,
                selectedIndex = viewedGroup?.let { BUSINESS_GROUPS.indexOf(it) + 1 } ?: 0,
                onSelected = { idx ->
                    viewedGroup = if (idx == 0) null else BUSINESS_GROUPS.getOrNull(idx - 1)
                },
                modifier = Modifier.padding(start = 12.dp, end = 12.dp, top = 8.dp),
            )
            // Actual-exit confirmation for the viewed business group, from
            // live /connections chains: selected != routed until seen here.
            viewedGroup?.let { g ->
                val exit = activeGroupExit(
                    state.traffic, g, state.nodes,
                    groupSelected = state.groupNow[g]
                        ?: state.nodes.group(g)?.defaultSelected.orEmpty(),
                    proxyNow = effectiveProxyNow,
                )
                Row(
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(
                        Modifier.size(8.dp).clip(RoundedCornerShape(4.dp))
                            .background(if (exit.currentConnections > 0) colorScheme.primary else colorScheme.onSurfaceVariant)
                    )
                    Spacer(Modifier.size(8.dp))
                    Text(
                        text = when {
                            exit.currentConnections > 0 -> {
                                val base = stringResource(
                                    R.string.group_actual_exit,
                                    exit.currentNode, exit.currentConnections,
                                )
                                if (exit.drainingConnections > 0) base + stringResource(
                                    R.string.group_exit_draining, exit.drainingConnections,
                                ) else base
                            }
                            exit.drainingConnections > 0 -> stringResource(
                                R.string.group_exit_only_draining,
                                exit.drainingNode, exit.drainingConnections,
                            )
                            else -> stringResource(R.string.group_no_connections)
                        },
                        style = MiuixTheme.textStyles.body2,
                        color = colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            Spacer(Modifier.height(8.dp))
            val directHint = viewModel.directProxyHintTarget()
            if (directHint != null) {
                HintCard(
                    text = stringResource(R.string.hint_proxy_direct, directHint),
                    onClick = { viewModel.selectProxy(directHint) },
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
                )
            }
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
                        val groupSelected = viewedGroup?.let { g ->
                            state.groupNow[g] ?: state.nodes.group(g)?.defaultSelected.orEmpty()
                        } ?: effectiveProxyNow
                        val selected = groupSelected.isNotBlank() && card.key == groupSelected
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
                                if (card.selectable) {
                                    val g = viewedGroup
                                    if (g == null) viewModel.selectProxy(card.key)
                                    else viewModel.selectBusiness(g, card.key)
                                }
                            },
                        )
                    }
                }
            }
        }
    }
}

