package com.miobpf.manager

import android.os.Build
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import com.miobpf.manager.feature.dashboard.DashboardScreen
import com.miobpf.manager.feature.nodes.GroupsManageScreen
import com.miobpf.manager.feature.nodes.NodesScreen
import com.miobpf.manager.feature.root.RootPermissionDialog
import com.miobpf.manager.feature.settings.AppsScreen
import com.miobpf.manager.feature.settings.LogsScreen
import com.miobpf.manager.feature.settings.ProbeScreen
import com.miobpf.manager.feature.settings.RulesScreen
import com.miobpf.manager.feature.settings.RouteRulesScreen
import com.miobpf.manager.feature.settings.SettingsScreen
import com.miobpf.manager.feature.subscriptions.SubscriptionsScreen
import com.miobpf.manager.feature.subscriptions.SubscriptionEditorScreen
import com.miobpf.manager.navigation.MainBottomBar
import com.miobpf.manager.navigation.MainTab
import com.miobpf.manager.ui.component.rememberBlurBackdrop
import com.miobpf.manager.ui.theme.MioBpfTheme
import com.miobpf.manager.ui.theme.THEME_SYSTEM
import kotlinx.coroutines.launch
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.SnackbarHost
import top.yukonga.miuix.kmp.basic.SnackbarHostState

/** Secondary pages pushed above the four-tab pager. */
sealed interface Route {
    data object Main : Route
    data object Apps : Route
    data object Rules : Route
    data object RouteRules : Route
    data object Probe : Route
    data object Logs : Route
    data object Groups : Route
    data class SubscriptionEdit(val name: String) : Route
}

class MainActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        setTheme(R.style.Theme_MioBpf)
        super.onCreate(savedInstanceState)

        WindowCompat.setDecorFitsSystemWindows(window, false)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            window.attributes = window.attributes.apply {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isNavigationBarContrastEnforced = false
        }

        setContent {
            var themeMode by remember {
                mutableStateOf(Graph.prefs.getString("theme_mode", THEME_SYSTEM) ?: THEME_SYSTEM)
            }
            MioBpfTheme(darkMode = themeMode) {
                val darkNow = when (themeMode) {
                    "dark" -> true
                    "light" -> false
                    else -> androidx.compose.foundation.isSystemInDarkTheme()
                }
                val composeView = LocalView.current
                SideEffect {
                    WindowCompat.getInsetsController(window, composeView).apply {
                        isAppearanceLightStatusBars = !darkNow
                        isAppearanceLightNavigationBars = !darkNow
                    }
                }
                val viewModel: AppViewModel = viewModel()
                val state by viewModel.state.collectAsStateWithLifecycle()
                val snackbarHostState = remember { SnackbarHostState() }

                LaunchedEffect(state.noticeId) {
                    state.notice?.let {
                        snackbarHostState.showSnackbar(message = it)
                        viewModel.consumeNotice()
                    }
                }

                val lifecycleOwner = LocalLifecycleOwner.current
                DisposableEffect(lifecycleOwner) {
                    val observer = LifecycleEventObserver { _, event ->
                        when (event) {
                            Lifecycle.Event.ON_RESUME -> {
                                viewModel.startPolling()
                                viewModel.refresh()
                            }
                            Lifecycle.Event.ON_PAUSE -> viewModel.stopPolling()
                            else -> {}
                        }
                    }
                    lifecycleOwner.lifecycle.addObserver(observer)
                    onDispose {
                        lifecycleOwner.lifecycle.removeObserver(observer)
                        viewModel.stopPolling()
                    }
                }

                var stack by remember { mutableStateOf(listOf<Route>(Route.Main)) }
                var mainTab by rememberSaveable { mutableStateOf(0) }
                var bottomBarHeight by remember { mutableStateOf(0.dp) }
                val push: (Route) -> Unit = { route -> stack = stack + route }
                val pop: () -> Unit = { if (stack.size > 1) stack = stack.dropLast(1) }
                BackHandler(enabled = stack.size > 1) { pop() }

                Scaffold(
                    snackbarHost = {
                        SnackbarHost(
                            state = snackbarHostState,
                            modifier = Modifier
                                .padding(horizontal = 12.dp)
                                .padding(bottom = if (stack.last() == Route.Main) bottomBarHeight else 0.dp, top = 8.dp),
                        )
                    },
                    contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
                ) { innerPadding ->
                    Box(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
                        when (stack.last()) {
                            Route.Main -> MainPager(
                                state = state,
                                viewModel = viewModel,
                                initialTab = mainTab,
                                onTabChanged = { mainTab = it },
                                themeMode = themeMode,
                                onThemeChange = { themeMode = it },
                                onOpenApps = { push(Route.Apps) },
                                onOpenRules = { push(Route.Rules) },
                                onOpenRouteRules = { push(Route.RouteRules) },
                                onOpenProbe = { push(Route.Probe) },
                                onOpenLogs = { push(Route.Logs) },
                                onOpenGroups = { push(Route.Groups) },
                                onOpenSubscriptionEditor = { name -> push(Route.SubscriptionEdit(name.orEmpty())) },
                                onBottomBarHeight = { bottomBarHeight = it },
                            )
                            Route.Apps -> AppsScreen(state = state, viewModel = viewModel, onBack = pop)
                            Route.Rules -> RulesScreen(state = state, viewModel = viewModel, onBack = pop)
                            Route.RouteRules -> RouteRulesScreen(state = state, viewModel = viewModel, onBack = pop)
                            Route.Probe -> ProbeScreen(state = state, viewModel = viewModel, onBack = pop)
                            Route.Logs -> LogsScreen(state = state, viewModel = viewModel, onBack = pop)
                            Route.Groups -> GroupsManageScreen(state = state, viewModel = viewModel, onBack = pop)
                            is Route.SubscriptionEdit -> {
                                val editName = (stack.last() as Route.SubscriptionEdit).name
                                SubscriptionEditorScreen(
                                    editName = editName,
                                    state = state,
                                    viewModel = viewModel,
                                    onBack = pop,
                                )
                            }
                        }
                        // Root permission guide: shown once the first probe reports no root,
                        // across every tab / secondary page, until granted or "暂不".
                        // Must live inside this Box (OverlayDialog is Popup-based and needs
                        // a layout parent to anchor to).
                        if (state.rootChecked && !state.rootGranted && !state.rootPromptDismissed) {
                            RootPermissionDialog(
                                state = state,
                                onRetry = { viewModel.requestRoot() },
                                onLater = { viewModel.dismissRootPrompt() },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun MainPager(
    state: UiState,
    viewModel: AppViewModel,
    initialTab: Int,
    onTabChanged: (Int) -> Unit,
    themeMode: String,
    onThemeChange: (String) -> Unit,
    onOpenApps: () -> Unit,
    onOpenRules: () -> Unit,
    onOpenRouteRules: () -> Unit,
    onOpenProbe: () -> Unit,
    onOpenLogs: () -> Unit,
    onOpenGroups: () -> Unit,
    onOpenSubscriptionEditor: (String?) -> Unit,
    onBottomBarHeight: (androidx.compose.ui.unit.Dp) -> Unit = {},
) {
    val pagerState = rememberPagerState(
        initialPage = initialTab.coerceIn(0, MainTab.entries.lastIndex),
        pageCount = { MainTab.entries.size },
    )
    val backdrop = rememberBlurBackdrop()
    val scope = rememberCoroutineScope()
    val ready = state.rootGranted && state.moduleReady
    LaunchedEffect(pagerState.currentPage) {
        onTabChanged(pagerState.currentPage)
    }
    // Load only the settled tab. currentPage can pass through intermediate
    // pages during animateScrollToPage/swipe, and each screen used to launch
    // its own load too; both produced duplicate nodes/subscription requests.
    // `ready` is a key so a cold start that restores the subscription tab
    // retries once the initial root/module probe completes.
    LaunchedEffect(pagerState.settledPage, ready) {
        when (MainTab.entries[pagerState.settledPage]) {
            MainTab.Dashboard -> viewModel.refresh(true)
            MainTab.Proxies -> {
                if (!ready) return@LaunchedEffect
                viewModel.loadSubscriptions(true)
                viewModel.loadNodes()
            }
            MainTab.Subscriptions -> {
                if (!ready) return@LaunchedEffect
                viewModel.loadSubscriptions()
            }
            MainTab.Settings -> {}
        }
    }

    Scaffold(
        bottomBar = {
            MainBottomBar(
                selectedIndex = pagerState.currentPage,
                onSelect = { index ->
                    scope.launch { pagerState.animateScrollToPage(index) }
                },
                blurBackdrop = backdrop,
            )
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        LaunchedEffect(innerPadding) {
            onBottomBarHeight(innerPadding.calculateBottomPadding())
        }
        HorizontalPager(
            state = pagerState,
            modifier = Modifier.fillMaxSize().padding(bottom = innerPadding.calculateBottomPadding()),
        ) { page ->
            when (MainTab.entries[page]) {
                MainTab.Dashboard -> DashboardScreen(
                    state = state,
                    viewModel = viewModel,
                    blurBackdrop = backdrop,
                    onOpenNodes = { scope.launch { pagerState.animateScrollToPage(1) } },
                    onOpenSubscriptions = { scope.launch { pagerState.animateScrollToPage(2) } },
                )
                MainTab.Proxies -> NodesScreen(
                    state = state,
                    viewModel = viewModel,
                    blurBackdrop = backdrop,
                    onOpenGroups = onOpenGroups,
                )
                MainTab.Subscriptions -> SubscriptionsScreen(
                    state = state,
                    viewModel = viewModel,
                    blurBackdrop = backdrop,
                    onOpenSubscriptionEditor = onOpenSubscriptionEditor,
                )
                MainTab.Settings -> SettingsScreen(
                    state = state,
                    viewModel = viewModel,
                    blurBackdrop = backdrop,
                    themeMode = themeMode,
                    onThemeChange = onThemeChange,
                    onOpenApps = onOpenApps,
                    onOpenRules = onOpenRules,
                    onOpenRouteRules = onOpenRouteRules,
                    onOpenProbe = onOpenProbe,
                    onOpenLogs = onOpenLogs,
                )
            }
        }
    }
}
