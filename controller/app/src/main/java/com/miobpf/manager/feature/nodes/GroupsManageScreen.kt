package com.miobpf.manager.feature.nodes

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.BUSINESS_GROUPS
import com.miobpf.manager.core.CustomGroup
import com.miobpf.manager.core.CustomRule
import com.miobpf.manager.core.MEMBER_ALL_NODES
import com.miobpf.manager.core.nodeDisplayName
import com.miobpf.manager.core.smartGroupName
import com.miobpf.manager.ui.component.AppCard
import com.miobpf.manager.ui.component.HintCard
import com.miobpf.manager.ui.component.SecondaryTopBar
import top.yukonga.miuix.kmp.basic.ButtonDefaults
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
import java.util.UUID

/**
 * Custom policy group management (NetProxy-style: groups are exit selectors,
 * routing is done by custom rules pointing at the group). Members are picked
 * by the user; nothing is preset. Full-screen manage / edit / member-picker.
 */
private enum class GroupsPage { Manage, Edit, PickMembers }

private data class MemberOption(val key: String, val label: String, val section: String)

@Composable
fun GroupsManageScreen(state: UiState, viewModel: AppViewModel, onBack: () -> Unit) {
    var page by remember { mutableStateOf(GroupsPage.Manage) }
    var editing by remember { mutableStateOf<CustomGroup?>(null) }
    var pendingDelete by remember { mutableStateOf<CustomGroup?>(null) }
    // Editor draft, hoisted so the member picker preserves the selection.
    var draftName by remember { mutableStateOf("") }
    var draftEnabled by remember { mutableStateOf(true) }
    var draftMembers by remember { mutableStateOf<Set<String>>(setOf("PROXY")) }
    var draftError by remember { mutableStateOf<String?>(null) }
    var draftRules by remember { mutableStateOf<List<CustomRule>>(emptyList()) }
    var draftRuleInput by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        viewModel.loadCustomGroups()
        viewModel.loadCustomRules()
    }
    val groups = state.customGroups
    val saving = state.customGroupsSaving
    val savedText = stringResource(R.string.groups_saved)
    val deletedText = stringResource(R.string.groups_deleted)
    val resources = LocalResources.current

    val allLabel = stringResource(R.string.groups_member_all)
    val options: List<MemberOption> = remember(state.subs, state.nodes, allLabel) {
        buildList {
            add(MemberOption(MEMBER_ALL_NODES, allLabel, ""))
            add(MemberOption("PROXY", "PROXY", ""))
            BUSINESS_GROUPS.forEach { add(MemberOption(it, it, "")) }
            state.subs.forEach { sub ->
                add(MemberOption(smartGroupName(sub.name), smartGroupName(sub.name), sub.name))
                state.nodes.providerNodes(sub.name).forEach { node ->
                    add(MemberOption(node.name, nodeDisplayName(node), sub.name))
                }
            }
        }
    }
    val labelByKey = remember(options) { options.associate { it.key to it.label } }

    fun openEditor(group: CustomGroup?) {
        editing = group
        draftName = group?.name ?: ""
        draftEnabled = group?.enabled ?: true
        draftMembers = group?.members?.toSet() ?: setOf("PROXY")
        draftRules = if (group == null) emptyList()
            else state.customRules.filter { it.action == group.name }
        draftRuleInput = ""
        draftError = null
        page = GroupsPage.Edit
    }

    fun toggleMember(key: String, on: Boolean) {
        draftError = null
        draftMembers = when {
            key == MEMBER_ALL_NODES && on -> setOf(MEMBER_ALL_NODES) +
                draftMembers.filter {
                    it == "PROXY" || it in BUSINESS_GROUPS || it.startsWith("Smart · ")
                }.toSet()
            on -> draftMembers + key
            else -> draftMembers - key
        }
    }

    BackHandler {
        when (page) {
            GroupsPage.PickMembers -> page = GroupsPage.Edit
            GroupsPage.Edit -> page = GroupsPage.Manage
            GroupsPage.Manage -> onBack()
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(colorScheme.surface),
    ) {
        when (page) {
            GroupsPage.Manage -> ManagePage(
                state = state,
                saving = saving,
                onBack = onBack,
                onAdd = { if (!saving) openEditor(null) },
                onEdit = { if (!saving) openEditor(it) },
                onToggleEnabled = { group, on ->
                    viewModel.saveCustomGroups(
                        groups.map { if (it.id == group.id) it.copy(enabled = on) else it },
                        savedText,
                    )
                },
            )

            GroupsPage.Edit -> EditPage(
                isEdit = editing != null,
                name = draftName,
                enabled = draftEnabled,
                members = draftMembers,
                labelByKey = labelByKey,
                rules = draftRules,
                ruleInput = draftRuleInput,
                onRuleInputChange = { draftRuleInput = it },
                onAddRule = {
                    val v = draftRuleInput.trim().lowercase()
                        .removePrefix("https://").removePrefix("http://")
                        .substringBefore("/").removePrefix("*.")
                    if (v.isNotBlank() && draftRules.none { it.value == v }) {
                        draftRules = draftRules + CustomRule(
                            id = newGroupId(), enabled = true,
                            action = draftName.trim(), type = "DOMAIN-SUFFIX", value = v,
                        )
                    }
                    draftRuleInput = ""
                },
                onToggleRule = { rule, on ->
                    draftRules = draftRules.map {
                        if (it.id == rule.id) it.copy(enabled = on) else it
                    }
                },
                onRemoveRule = { rule -> draftRules = draftRules.filterNot { it.id == rule.id } },
                error = draftError,
                saving = saving,
                onBack = { page = GroupsPage.Manage },
                onNameChange = {
                    draftName = it
                    draftError = null
                },
                onEnabledChange = { draftEnabled = it },
                onRemoveMember = { toggleMember(it, false) },
                onAddMembers = { page = GroupsPage.PickMembers },
                onDelete = editing?.let { target -> { pendingDelete = target } },
                onSave = {
                    val trimmed = draftName.trim()
                    val members = draftMembers.toList()
                    when {
                        trimmed.isBlank() ->
                            draftError = resources.getString(R.string.groups_err_name_empty)
                        members.isEmpty() ->
                            draftError = resources.getString(R.string.groups_err_members_empty)
                        groups.any { it.name == trimmed && it.id != editing?.id } ->
                            draftError = resources.getString(R.string.groups_err_name_dup)
                        else -> {
                            val group = CustomGroup(
                                id = editing?.id ?: newGroupId(),
                                name = trimmed,
                                enabled = draftEnabled,
                                members = members,
                            )
                            val next = if (groups.any { it.id == group.id }) {
                                groups.map { if (it.id == group.id) group else it }
                            } else {
                                groups + group
                            }
                            val mine = draftRules.map { it.copy(action = trimmed) }
                            val replace = listOfNotNull(editing?.name, trimmed).distinct()
                            page = GroupsPage.Manage
                            viewModel.saveGroupWithRules(next, mine, replace, savedText)
                        }
                    }
                },
            )

            GroupsPage.PickMembers -> PickMembersPage(
                options = options,
                selected = draftMembers,
                onBack = { page = GroupsPage.Edit },
                onToggle = ::toggleMember,
                onSelectSection = { section ->
                    draftMembers = draftMembers +
                        options.filter { it.section == section }.map { it.key }
                    draftError = null
                },
            )
        }
    }

    pendingDelete?.let { target ->
        OverlayDialog(
            show = true,
            title = stringResource(R.string.groups_delete_title),
            onDismissRequest = { pendingDelete = null },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    text = stringResource(R.string.groups_delete_confirm_fmt, target.name),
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
                            page = GroupsPage.Manage
                            viewModel.saveCustomGroups(
                                groups.filterNot { it.id == target.id },
                                deletedText,
                            )
                        },
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ManagePage(
    state: UiState,
    saving: Boolean,
    onBack: () -> Unit,
    onAdd: () -> Unit,
    onEdit: (CustomGroup) -> Unit,
    onToggleEnabled: (CustomGroup, Boolean) -> Unit,
) {
    val groups = state.customGroups
    Scaffold(
        topBar = {
            SecondaryTopBar(
                title = stringResource(R.string.groups_manage_title),
                onBack = onBack,
            ) {
                IconButton(onClick = onAdd) {
                    Icon(
                        imageVector = Icons.Rounded.Add,
                        contentDescription = stringResource(R.string.groups_add),
                        tint = colorScheme.onSurface,
                    )
                }
            }
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                HintCard(text = stringResource(R.string.groups_manage_hint))
            }
            item {
                AppCard {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.groups_business_title),
                            style = MiuixTheme.textStyles.body1,
                            color = colorScheme.onSurface,
                        )
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            BUSINESS_GROUPS.forEach { name ->
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(50))
                                        .background(colorScheme.surfaceContainer)
                                        .padding(horizontal = 12.dp, vertical = 6.dp),
                                ) {
                                    Text(
                                        text = name,
                                        style = MiuixTheme.textStyles.body2,
                                        color = colorScheme.onSurfaceVariantSummary,
                                    )
                                }
                            }
                        }
                    }
                }
            }
            item {
                Text(
                    text = stringResource(R.string.groups_custom_title),
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    modifier = Modifier.padding(horizontal = 4.dp),
                )
            }
            if (groups.isEmpty()) {
                item {
                    HintCard(text = stringResource(R.string.groups_empty))
                }
            } else {
                items(groups, key = { it.id }) { group ->
                    val refCount = state.customRules.count { it.action == group.name }
                    AppCard {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !saving) { onEdit(group) }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = group.name,
                                    style = MiuixTheme.textStyles.body1,
                                    color = colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = if (MEMBER_ALL_NODES in group.members) {
                                        stringResource(R.string.groups_member_all)
                                    } else {
                                        stringResource(
                                            R.string.groups_member_count,
                                            group.members.size,
                                        )
                                    },
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                                if (refCount > 0) {
                                    Text(
                                        text = stringResource(
                                            R.string.groups_referenced_fmt,
                                            refCount,
                                        ),
                                        style = MiuixTheme.textStyles.footnote2,
                                        color = colorScheme.onSurfaceVariantSummary,
                                    )
                                }
                            }
                            Switch(
                                checked = group.enabled,
                                enabled = !saving,
                                onCheckedChange = { onToggleEnabled(group, it) },
                            )
                            Icon(
                                imageVector = Icons.Rounded.ChevronRight,
                                contentDescription = null,
                                tint = colorScheme.onSurfaceVariantSummary,
                            )
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun EditPage(
    isEdit: Boolean,
    name: String,
    enabled: Boolean,
    members: Set<String>,
    labelByKey: Map<String, String>,
    rules: List<CustomRule>,
    ruleInput: String,
    onRuleInputChange: (String) -> Unit,
    onAddRule: () -> Unit,
    onToggleRule: (CustomRule, Boolean) -> Unit,
    onRemoveRule: (CustomRule) -> Unit,
    error: String?,
    saving: Boolean,
    onBack: () -> Unit,
    onNameChange: (String) -> Unit,
    onEnabledChange: (Boolean) -> Unit,
    onRemoveMember: (String) -> Unit,
    onAddMembers: () -> Unit,
    onDelete: (() -> Unit)?,
    onSave: () -> Unit,
) {
    Scaffold(
        topBar = {
            SecondaryTopBar(
                title = stringResource(if (isEdit) R.string.groups_edit else R.string.groups_add),
                onBack = onBack,
            )
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(
                    top = innerPadding.calculateTopPadding() + 8.dp,
                    bottom = innerPadding.calculateBottomPadding() + 16.dp,
                    start = 12.dp,
                    end = 12.dp,
                ),
        ) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                AppCard {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        TextField(
                            value = name,
                            onValueChange = onNameChange,
                            label = stringResource(R.string.groups_name_label),
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = stringResource(R.string.groups_enabled_label),
                                    style = MiuixTheme.textStyles.body1,
                                    color = colorScheme.onSurface,
                                )
                                Text(
                                    text = stringResource(R.string.groups_enabled_hint),
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            Switch(checked = enabled, onCheckedChange = onEnabledChange)
                        }
                    }
                }
                AppCard {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = stringResource(R.string.groups_members_label),
                                style = MiuixTheme.textStyles.body1,
                                color = colorScheme.onSurface,
                            )
                            Text(
                                text = stringResource(R.string.groups_member_count, members.size),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                                modifier = Modifier
                                    .weight(1f)
                                    .padding(start = 8.dp),
                            )
                            Row(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(50))
                                    .clickable(onClick = onAddMembers)
                                    .padding(horizontal = 8.dp, vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(
                                    imageVector = Icons.Rounded.Add,
                                    contentDescription = null,
                                    tint = colorScheme.primary,
                                )
                                Text(
                                    text = stringResource(R.string.groups_add_member),
                                    style = MiuixTheme.textStyles.body2,
                                    color = colorScheme.primary,
                                )
                            }
                        }
                        if (members.isEmpty()) {
                            Text(
                                text = stringResource(R.string.groups_err_members_empty),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                            )
                        } else {
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                members.forEach { key ->
                                    Row(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(50))
                                            .background(colorScheme.primary.copy(alpha = 0.12f))
                                            .clickable { onRemoveMember(key) }
                                            .padding(start = 12.dp, end = 8.dp, top = 6.dp, bottom = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Text(
                                            text = labelByKey[key] ?: key,
                                            style = MiuixTheme.textStyles.body2,
                                            color = colorScheme.primary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Icon(
                                            imageVector = Icons.Rounded.Close,
                                            contentDescription = stringResource(R.string.common_delete),
                                            tint = colorScheme.primary,
                                            modifier = Modifier.padding(start = 4.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                AppCard {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = stringResource(R.string.groups_rules_title),
                                style = MiuixTheme.textStyles.body1,
                                color = colorScheme.onSurface,
                            )
                            Text(
                                text = stringResource(R.string.groups_rules_hint),
                                style = MiuixTheme.textStyles.footnote2,
                                color = colorScheme.onSurfaceVariantSummary,
                                modifier = Modifier.padding(start = 8.dp),
                            )
                        }
                        rules.forEach { rule ->
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = rule.value,
                                        style = MiuixTheme.textStyles.body2,
                                        color = colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = rule.type,
                                        style = MiuixTheme.textStyles.footnote2,
                                        color = colorScheme.onSurfaceVariantSummary,
                                    )
                                }
                                Switch(
                                    checked = rule.enabled,
                                    onCheckedChange = { onToggleRule(rule, it) },
                                )
                                IconButton(onClick = { onRemoveRule(rule) }) {
                                    Icon(
                                        imageVector = Icons.Rounded.Close,
                                        contentDescription = stringResource(R.string.common_delete),
                                        tint = colorScheme.onSurfaceVariantSummary,
                                    )
                                }
                            }
                        }
                        TextField(
                            value = ruleInput,
                            onValueChange = onRuleInputChange,
                            label = stringResource(R.string.groups_rule_input_hint),
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            TextButton(
                                text = stringResource(R.string.groups_rule_add),
                                enabled = ruleInput.isNotBlank(),
                                onClick = onAddRule,
                            )
                        }
                    }
                }
                HintCard(text = stringResource(R.string.groups_manage_hint))
                error?.let {
                    Text(
                        text = it,
                        style = MiuixTheme.textStyles.footnote2,
                        color = colorScheme.error,
                    )
                }
            }
            if (isEdit && onDelete != null) {
                Spacer(Modifier.height(12.dp))
                AppCard {
                    Text(
                        text = stringResource(R.string.groups_delete_title),
                        style = MiuixTheme.textStyles.body1,
                        color = colorScheme.error,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !saving, onClick = onDelete)
                            .padding(vertical = 14.dp),
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                }
            }
            Spacer(Modifier.height(16.dp))
            TextButton(
                text = stringResource(R.string.common_save),
                modifier = Modifier.fillMaxWidth(),
                colors = ButtonDefaults.textButtonColorsPrimary(
                    disabledTextColor = colorScheme.onSurface.copy(alpha = 0.4f),
                ),
                enabled = !saving && name.isNotBlank(),
                onClick = onSave,
            )
        }
    }
}

@Composable
private fun PickMembersPage(
    options: List<MemberOption>,
    selected: Set<String>,
    onBack: () -> Unit,
    onToggle: (String, Boolean) -> Unit,
    onSelectSection: (String) -> Unit,
) {
    var search by remember { mutableStateOf("") }
    val allSelected = MEMBER_ALL_NODES in selected
    val visible = if (search.isBlank()) options else options.filter {
        it.label.contains(search, ignoreCase = true) || it.key.contains(search, ignoreCase = true)
    }
    val allOption = visible.firstOrNull { it.key == MEMBER_ALL_NODES }
    val groupOptions = visible.filter {
        it.key == "PROXY" || it.key in BUSINESS_GROUPS || it.key.startsWith("Smart · ")
    }
    val nodeSections = visible
        .filter { it.section.isNotBlank() && !it.key.startsWith("Smart · ") }
        .groupBy { it.section }

    Scaffold(
        topBar = {
            SecondaryTopBar(
                title = stringResource(R.string.groups_pick_members),
                onBack = onBack,
            )
        },
        contentWindowInsets = WindowInsets.systemBars.only(WindowInsetsSides.Horizontal),
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = 12.dp),
            contentPadding = PaddingValues(
                top = innerPadding.calculateTopPadding() + 8.dp,
                bottom = innerPadding.calculateBottomPadding() + 16.dp,
            ),
        ) {
            item {
                TextField(
                    value = search,
                    onValueChange = { search = it },
                    label = stringResource(R.string.groups_member_search),
                    singleLine = true,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 8.dp),
                )
            }
            allOption?.let { option ->
                item(key = option.key) {
                    MemberRow(
                        option = option,
                        checked = option.key in selected,
                        enabled = true,
                        onToggle = onToggle,
                    )
                }
            }
            if (groupOptions.isNotEmpty()) {
                item(key = "section-groups") {
                    SectionHeader(text = stringResource(R.string.groups_business_title))
                }
                items(groupOptions, key = { it.key }) { option ->
                    MemberRow(
                        option = option,
                        checked = option.key in selected,
                        enabled = true,
                        onToggle = onToggle,
                    )
                }
            }
            nodeSections.forEach { (section, sectionOptions) ->
                item(key = "section-$section") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 12.dp, bottom = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = section,
                            style = MiuixTheme.textStyles.footnote2,
                            color = colorScheme.onSurfaceVariantSummary,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            text = stringResource(R.string.groups_select_sub),
                            enabled = !allSelected,
                            onClick = { onSelectSection(section) },
                        )
                    }
                }
                items(sectionOptions, key = { it.key }) { option ->
                    MemberRow(
                        option = option,
                        checked = option.key in selected || allSelected,
                        enabled = !allSelected,
                        onToggle = onToggle,
                    )
                }
            }
        }
    }
}

@Composable
private fun SectionHeader(text: String) {
    Text(
        text = text,
        style = MiuixTheme.textStyles.footnote2,
        color = colorScheme.onSurfaceVariantSummary,
        modifier = Modifier.padding(top = 12.dp, bottom = 2.dp),
    )
}

@Composable
private fun MemberRow(
    option: MemberOption,
    checked: Boolean,
    enabled: Boolean,
    onToggle: (String, Boolean) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled) { onToggle(option.key, !checked) }
            .padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = option.label,
            style = MiuixTheme.textStyles.body2,
            color = if (enabled) colorScheme.onSurface else colorScheme.onSurfaceVariantSummary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Switch(
            checked = checked,
            enabled = enabled,
            onCheckedChange = { onToggle(option.key, it) },
        )
    }
}

private fun newGroupId(): String =
    "g_" + UUID.randomUUID().toString().replace("-", "").take(12)
