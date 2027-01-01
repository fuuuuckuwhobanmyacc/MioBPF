package com.miobpf.manager.feature.settings

import androidx.annotation.StringRes
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.layout.systemBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.BUSINESS_GROUPS
import com.miobpf.manager.core.CustomRule
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.SecondaryTopBar
import com.miobpf.manager.ui.component.SelectionTabs
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Card
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
import top.yukonga.miuix.kmp.basic.Scaffold
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.basic.TextButton
import top.yukonga.miuix.kmp.basic.TextField
import top.yukonga.miuix.kmp.overlay.OverlayDialog
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme
import top.yukonga.miuix.kmp.utils.overScrollVertical
import top.yukonga.miuix.kmp.utils.scrollEndHaptic
import java.util.UUID

private val RULE_ACTIONS = listOf("PROXY", "DIRECT", "REJECT")
private val RULE_TYPES = listOf("DOMAIN-SUFFIX", "DOMAIN", "DOMAIN-KEYWORD", "IP-CIDR", "DST-PORT")
private val WarningAmber = Color(0xFFE0A030)

@Composable
fun RouteRulesScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    var showEditor by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<CustomRule?>(null) }
    var pendingDelete by remember { mutableStateOf<CustomRule?>(null) }

    val savedText = stringResource(R.string.route_rules_saved)
    val toggleOnText = stringResource(R.string.route_rules_toggle_on)
    val toggleOffText = stringResource(R.string.route_rules_toggle_off)
    val deletedText = stringResource(R.string.route_rules_deleted)

    LaunchedEffect(Unit) {
        viewModel.loadCustomRules(showError = true)
        viewModel.loadCustomGroups()
    }
    val groupActions = BUSINESS_GROUPS +
        state.customGroups.filter { it.enabled }.map { it.name }

    val rules = state.customRules
    val saving = state.customRulesSaving

    Scaffold(
        topBar = {
            SecondaryTopBar(
                title = stringResource(R.string.route_rules_title),
                onBack = onBack,
                actions = {
                    IconButton(onClick = {
                        if (!saving) {
                            editing = null
                            showEditor = true
                        }
                    }) {
                        Icon(
                            imageVector = Icons.Rounded.Add,
                            contentDescription = stringResource(R.string.route_rules_add),
                            tint = colorScheme.onSurface,
                        )
                    }
                },
            )
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .scrollEndHaptic()
                .overScrollVertical()
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            overscrollEffect = null,
        ) {
            if (rules.isNotEmpty()) {
                item {
                    Text(
                        text = stringResource(R.string.route_rules_count, rules.count { it.enabled }),
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary,
                        modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp),
                    )
                }
            }
            when {
                !state.customRulesLoaded -> item {
                    HintCard(
                        text = stringResource(R.string.common_loading),
                        modifier = Modifier.padding(top = 12.dp),
                    )
                }
                rules.isEmpty() -> item {
                    HintCard(
                        text = stringResource(R.string.route_rules_empty_title) + "\n" +
                            stringResource(R.string.route_rules_empty_hint),
                        modifier = Modifier.padding(top = 12.dp),
                    )
                }
                else -> items(rules, key = { it.id }) { rule ->
                    RuleCard(
                        rule = rule,
                        editable = !saving,
                        onToggle = { on ->
                            viewModel.saveCustomRules(
                                rules.map { if (it.id == rule.id) it.copy(enabled = on) else it },
                                if (on) toggleOnText else toggleOffText,
                            )
                        },
                        onClick = {
                            if (!saving) {
                                editing = rule
                                showEditor = true
                            }
                        },
                    )
                }
            }
        }
    }

    if (showEditor) {
        RuleEditorDialog(
            initial = editing,
            existing = rules,
            groupActions = groupActions,
            saving = saving,
            onDismiss = {
                showEditor = false
                editing = null
            },
            onDelete = editing?.let { target ->
                {
                    pendingDelete = target
                    showEditor = false
                    editing = null
                }
            },
            onSave = { next, message ->
                showEditor = false
                editing = null
                viewModel.saveCustomRules(next, message)
            },
        )
    }

    pendingDelete?.let { target ->
        OverlayDialog(
            show = true,
            title = stringResource(R.string.route_rules_delete_title),
            onDismissRequest = { pendingDelete = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = stringResource(
                        R.string.route_rules_delete_confirm_fmt,
                        actionLabelOf(target.action),
                        typeLabelOf(target.type),
                        target.value,
                    ),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurface,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TextButton(
                        text = stringResource(R.string.common_cancel),
                        modifier = Modifier.weight(1f),
                        onClick = { pendingDelete = null },
                    )
                    TextButton(
                        text = stringResource(R.string.common_delete),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.textButtonColors(textColor = colorScheme.error),
                        enabled = !saving,
                        onClick = {
                            pendingDelete = null
                            viewModel.saveCustomRules(
                                rules.filterNot { it.id == target.id },
                                deletedText,
                            )
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun actionLabelOf(action: String): String = when (action) {
    "DIRECT" -> stringResource(R.string.route_rules_action_direct)
    "REJECT" -> stringResource(R.string.route_rules_action_reject)
    "PROXY" -> stringResource(R.string.route_rules_action_proxy)
    else -> action
}

@Composable
private fun typeLabelOf(type: String): String = when (type) {
    "DOMAIN-SUFFIX" -> stringResource(R.string.route_rules_type_suffix)
    "DOMAIN" -> stringResource(R.string.route_rules_type_domain)
    "DOMAIN-KEYWORD" -> stringResource(R.string.route_rules_type_keyword)
    "IP-CIDR", "IP-CIDR6" -> stringResource(R.string.route_rules_type_ip)
    else -> stringResource(R.string.route_rules_type_port)
}

@Composable
private fun RuleCard(
    rule: CustomRule,
    editable: Boolean,
    onToggle: (Boolean) -> Unit,
    onClick: () -> Unit,
) {
    val actionLabel = actionLabelOf(rule.action)
    val typeLabel = typeLabelOf(rule.type)
    val accent = when (rule.action) {
        "DIRECT" -> Color(0xFF2E9E5B)
        "REJECT" -> colorScheme.error
        else -> colorScheme.primary
    }
    Card(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 10.dp)
            .then(if (editable) Modifier.clickable(onClick = onClick) else Modifier),
        insideMargin = PaddingValues(14.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = actionLabel,
                        style = MiuixTheme.textStyles.footnote2,
                        color = accent,
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(accent.copy(alpha = 0.20f))
                            .padding(horizontal = 6.dp, vertical = 2.dp),
                    )
                    Text(
                        text = typeLabel,
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                }
                Spacer(Modifier.height(4.dp))
                Text(
                    text = rule.value,
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (rule.note.isNotBlank()) {
                    Text(
                        text = rule.note,
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.onSurfaceVariantSummary,
                    )
                }
            }
            Switch(
                checked = rule.enabled,
                onCheckedChange = onToggle,
                enabled = editable,
            )
        }
    }
}

@Composable
private fun RuleEditorDialog(
    initial: CustomRule?,
    existing: List<CustomRule>,
    groupActions: List<String>,
    saving: Boolean,
    onDismiss: () -> Unit,
    onDelete: (() -> Unit)?,
    onSave: (List<CustomRule>, String) -> Unit,
) {
    val resources = LocalResources.current
    val isEdit = initial != null
    val allActions = RULE_ACTIONS + groupActions
    var actionIndex by remember(initial?.id) {
        mutableStateOf(allActions.indexOf(initial?.action ?: "PROXY").coerceAtLeast(0))
    }
    var typeIndex by remember(initial?.id) {
        val mapped = when (initial?.type) {
            "IP-CIDR6" -> "IP-CIDR"
            null -> "DOMAIN-SUFFIX"
            else -> initial.type
        }
        mutableStateOf(RULE_TYPES.indexOf(mapped).coerceAtLeast(0))
    }
    var text by remember(initial?.id) { mutableStateOf(initial?.value ?: "") }
    var error by remember(initial?.id) { mutableStateOf<String?>(null) }

    val action = allActions[actionIndex.coerceIn(0, allActions.lastIndex)]
    val type = RULE_TYPES[typeIndex]
    val actionLabels = listOf(
        stringResource(R.string.route_rules_action_proxy),
        stringResource(R.string.route_rules_action_direct),
        stringResource(R.string.route_rules_action_reject),
    ) + groupActions
    val typeLabels = listOf(
        stringResource(R.string.route_rules_type_suffix),
        stringResource(R.string.route_rules_type_domain),
        stringResource(R.string.route_rules_type_keyword),
        stringResource(R.string.route_rules_type_ip),
        stringResource(R.string.route_rules_type_port),
    )
    val typeHint = when (type) {
        "DOMAIN-SUFFIX" -> stringResource(R.string.route_rules_hint_suffix)
        "DOMAIN" -> stringResource(R.string.route_rules_hint_domain)
        "DOMAIN-KEYWORD" -> stringResource(R.string.route_rules_hint_keyword)
        "IP-CIDR" -> stringResource(R.string.route_rules_hint_ip)
        else -> stringResource(R.string.route_rules_hint_port)
    }

    fun buildRules(): List<CustomRule>? {
        val rawLines = if (isEdit) listOf(text) else text.split('\n')
        val values = rawLines.map { normalizeRuleValue(type, it) }.filter { it.isNotEmpty() }
        if (values.isEmpty()) {
            error = resources.getString(R.string.route_rules_err_empty)
            return null
        }
        val seen = HashSet<String>()
        val candidates = ArrayList<CustomRule>()
        for (v in values) {
            val errRes = validateRuleValue(type, v)
            if (errRes != null) {
                error = resources.getString(errRes)
                return null
            }
            val finalType = if (type == "IP-CIDR" && v.contains(":")) "IP-CIDR6" else type
            val sig = "$finalType|$v"
            if (!seen.add(sig)) continue
            if (isEdit) {
                candidates.add(initial!!.copy(action = action, type = finalType, value = v))
            } else {
                val dup = existing.any { it.type == finalType && it.value == v }
                if (dup) {
                    error = resources.getString(R.string.route_rules_err_duplicate)
                    return null
                }
                candidates.add(
                    CustomRule(
                        id = newRuleId(),
                        enabled = true,
                        action = action,
                        type = finalType,
                        value = v,
                    )
                )
            }
        }
        if (candidates.isEmpty()) {
            error = resources.getString(R.string.route_rules_err_empty)
            return null
        }
        return if (isEdit) {
            existing.map { if (it.id == initial!!.id) candidates[0] else it }
        } else {
            existing + candidates
        }
    }

    OverlayDialog(
        show = true,
        title = stringResource(if (isEdit) R.string.route_rules_edit else R.string.route_rules_add),
        onDismissRequest = onDismiss,
    ) {
        Column(
            modifier = Modifier.verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                text = stringResource(R.string.route_rules_action_label),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            SelectionTabs(
                labels = actionLabels,
                selectedIndex = actionIndex,
                onSelected = {
                    actionIndex = it
                    error = null
                },
                wrap = true,
                emphasized = true,
            )
            Text(
                text = stringResource(R.string.route_rules_type_label),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            SelectionTabs(
                labels = typeLabels,
                selectedIndex = typeIndex,
                onSelected = {
                    typeIndex = it
                    error = null
                },
                wrap = true,
                emphasized = true,
            )
            TextField(
                value = text,
                onValueChange = {
                    text = it
                    error = null
                },
                label = stringResource(
                    if (isEdit) R.string.route_rules_value_label else R.string.route_rules_values_label
                ),
                singleLine = isEdit,
                minLines = if (isEdit) 1 else 3,
                maxLines = if (isEdit) 1 else 6,
                modifier = Modifier.fillMaxWidth(),
            )
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = typeHint,
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
                if (action == "PROXY") {
                    Text(
                        text = "• " + stringResource(R.string.route_rules_proxy_cn_hint),
                        style = MiuixTheme.textStyles.footnote2,
                        color = WarningAmber,
                    )
                }
            }
            error?.let {
                Text(
                    text = it,
                    style = MiuixTheme.textStyles.footnote2,
                    color = colorScheme.error,
                )
            }
            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (isEdit && onDelete != null) {
                    TextButton(
                        text = stringResource(R.string.common_delete),
                        colors = ButtonDefaults.textButtonColors(textColor = colorScheme.error),
                        enabled = !saving,
                        onClick = onDelete,
                    )
                }
                TextButton(
                    text = stringResource(R.string.common_cancel),
                    modifier = Modifier.weight(1f),
                    onClick = onDismiss,
                )
                TextButton(
                    text = stringResource(R.string.common_save),
                    modifier = Modifier.weight(1f),
                    colors = ButtonDefaults.textButtonColorsPrimary(
                        disabledTextColor = colorScheme.onSurface.copy(alpha = 0.4f),
                    ),
                    enabled = !saving && text.isNotBlank(),
                    onClick = {
                        val next = buildRules() ?: return@TextButton
                        onSave(next, resources.getString(R.string.route_rules_saved))
                    },
                )
            }
        }
    }
}

private fun newRuleId(): String =
    "r_" + UUID.randomUUID().toString().replace("-", "").take(12)

internal fun normalizeRuleValue(type: String, raw: String): String {
    var s = raw.trim().lowercase()
    if (s.isEmpty()) return ""
    when (type) {
        "DOMAIN-SUFFIX", "DOMAIN" -> {
            if (s.startsWith("http://") || s.startsWith("https://")) {
                s = s.substringAfter("://")
            }
            s = s.substringBefore("/").substringBefore("?").substringBefore("#")
            if (s.count { it == ':' } == 1) {
                val port = s.substringAfter(":")
                if (port.isNotEmpty() && port.all { it.isDigit() }) s = s.substringBefore(":")
            }
            s = s.removePrefix("+.").removePrefix("*.").trimEnd('.')
        }
        "DST-PORT" -> s = s.replace(" ", "")
        else -> {}
    }
    return s
}

@StringRes
internal fun validateRuleValue(type: String, v: String): Int? {
    if (v.isBlank()) return R.string.route_rules_err_empty
    if (v.any { it.code > 127 }) {
        return if (type == "DOMAIN-KEYWORD") {
            R.string.route_rules_err_keyword_chars
        } else {
            R.string.route_rules_err_domain_ascii
        }
    }
    when (type) {
        "DOMAIN-SUFFIX", "DOMAIN" -> {
            if (v == "3gppnetwork.org" || v.endsWith(".3gppnetwork.org")) return R.string.route_rules_err_3gpp
            if (v.length > 253) return R.string.route_rules_err_domain_format
            val labels = v.split(".")
            if (labels.any { it.isEmpty() || it.length > 63 || it.startsWith("-") || it.endsWith("-") }) {
                return R.string.route_rules_err_domain_format
            }
            if (v.any { c -> !((c in 'a'..'z') || (c in '0'..'9') || c == '-' || c == '_' || c == '.') }) {
                return R.string.route_rules_err_domain_format
            }
        }
        "DOMAIN-KEYWORD" -> {
            if (v.length < 2) return R.string.route_rules_err_keyword_short
            if (v.any { it.isWhitespace() || it == ',' || it == '"' || it == '\'' || it == '*' || it == '#' || it == '\\' }) {
                return R.string.route_rules_err_keyword_chars
            }
        }
        "IP-CIDR" -> if (!isValidIpOrCidr(v)) return R.string.route_rules_err_ip_format
        "DST-PORT" -> if (!isValidPort(v)) return R.string.route_rules_err_port_format
    }
    return null
}

private fun isValidIpOrCidr(v: String): Boolean {
    val parts = v.split("/")
    if (parts.size > 2) return false
    val addr = parts[0]
    if (parts.size == 2) {
        val prefix = parts[1].toIntOrNull() ?: return false
        val max = if (addr.contains(":")) 128 else 32
        if (prefix !in 0..max) return false
    }
    if (addr.contains(":")) {
        if (!Regex("^[0-9a-f:]+$").matches(addr)) return false
        return addr.count { it == ':' } >= 2
    }
    val segs = addr.split(".")
    if (segs.size != 4) return false
    return segs.all { s ->
        s.isNotEmpty() && s.length <= 3 && s.all { it.isDigit() } && (s.toIntOrNull() ?: 256) in 0..255
    }
}

private fun isValidPort(v: String): Boolean {
    val parts = v.split("-")
    if (parts.size > 2) return false
    val nums = parts.map { it.toIntOrNull() ?: return false }
    if (nums.any { it !in 1..65535 }) return false
    if (nums.size == 2 && nums[0] > nums[1]) return false
    return true
}
