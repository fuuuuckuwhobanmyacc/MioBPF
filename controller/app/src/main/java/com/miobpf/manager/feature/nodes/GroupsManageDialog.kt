package com.miobpf.manager.feature.nodes

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.miobpf.manager.AppViewModel
import com.miobpf.manager.R
import com.miobpf.manager.UiState
import com.miobpf.manager.core.BUSINESS_GROUPS
import com.miobpf.manager.core.CustomGroup
import com.miobpf.manager.core.MEMBER_ALL_NODES
import com.miobpf.manager.core.nodeDisplayName
import com.miobpf.manager.core.smartGroupName
import top.yukonga.miuix.kmp.basic.ButtonDefaults
import top.yukonga.miuix.kmp.basic.Icon
import top.yukonga.miuix.kmp.basic.IconButton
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
 * by the user; nothing is preset.
 */
@Composable
fun GroupsManageDialog(state: UiState, viewModel: AppViewModel, onDismiss: () -> Unit) {
    var editing by remember { mutableStateOf<CustomGroup?>(null) }
    var showEditor by remember { mutableStateOf(false) }
    var pendingDelete by remember { mutableStateOf<CustomGroup?>(null) }
    val groups = state.customGroups
    val saving = state.customGroupsSaving
    val savedText = stringResource(R.string.groups_saved)
    val deletedText = stringResource(R.string.groups_deleted)

    OverlayDialog(
        show = true,
        title = stringResource(R.string.groups_manage_title),
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                text = stringResource(R.string.groups_manage_hint),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = stringResource(R.string.groups_custom_title),
                    style = MiuixTheme.textStyles.body1,
                    color = colorScheme.onSurface,
                    modifier = Modifier.weight(1f),
                )
                IconButton(onClick = {
                    if (!saving) {
                        editing = null
                        showEditor = true
                    }
                }) {
                    Icon(
                        imageVector = Icons.Rounded.Add,
                        contentDescription = stringResource(R.string.groups_add),
                        tint = colorScheme.onSurface,
                    )
                }
            }
            if (groups.isEmpty()) {
                Text(
                    text = stringResource(R.string.groups_empty),
                    style = MiuixTheme.textStyles.body2,
                    color = colorScheme.onSurfaceVariantSummary,
                )
            } else {
                LazyColumn(modifier = Modifier.heightIn(max = 360.dp)) {
                    items(groups, key = { it.id }) { group ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !saving) {
                                    editing = group
                                    showEditor = true
                                }
                                .padding(vertical = 8.dp),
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
                                        stringResource(R.string.groups_member_count, group.members.size)
                                    },
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                )
                            }
                            Switch(
                                checked = group.enabled,
                                enabled = !saving,
                                onCheckedChange = { on ->
                                    viewModel.saveCustomGroups(
                                        groups.map { if (it.id == group.id) it.copy(enabled = on) else it },
                                        savedText,
                                    )
                                },
                            )
                        }
                    }
                }
            }
            TextButton(
                text = stringResource(R.string.common_close),
                modifier = Modifier.fillMaxWidth(),
                onClick = onDismiss,
            )
        }
    }

    if (showEditor) {
        GroupEditorDialog(
            state = state,
            initial = editing,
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
            onSave = { group ->
                showEditor = false
                editing = null
                val next = if (groups.any { it.id == group.id }) {
                    groups.map { if (it.id == group.id) group else it }
                } else {
                    groups + group
                }
                viewModel.saveCustomGroups(next, savedText)
            },
        )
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

private data class MemberOption(val key: String, val label: String, val section: String)

@Composable
private fun GroupEditorDialog(
    state: UiState,
    initial: CustomGroup?,
    saving: Boolean,
    onDismiss: () -> Unit,
    onDelete: (() -> Unit)?,
    onSave: (CustomGroup) -> Unit,
) {
    val resources = LocalResources.current
    val isEdit = initial != null
    var name by remember(initial?.id) { mutableStateOf(initial?.name ?: "") }
    var selected by remember(initial?.id) {
        mutableStateOf(initial?.members?.toSet() ?: setOf("PROXY"))
    }
    var search by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }

    val allLabel = stringResource(R.string.groups_member_all)
    val options: List<MemberOption> = remember(state.subs, state.nodes) {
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
    val visible = if (search.isBlank()) options else options.filter {
        it.label.contains(search, ignoreCase = true) || it.key.contains(search, ignoreCase = true)
    }
    val allSelected = MEMBER_ALL_NODES in selected

    fun toggle(key: String, on: Boolean) {
        error = null
        selected = when {
            key == MEMBER_ALL_NODES && on -> setOf(MEMBER_ALL_NODES) +
                selected.filter { it == "PROXY" || it in BUSINESS_GROUPS ||
                    it.startsWith("Smart · ") }.toSet()
            on -> selected + key
            else -> selected - key
        }
    }

    OverlayDialog(
        show = true,
        title = stringResource(if (isEdit) R.string.groups_edit else R.string.groups_add),
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            TextField(
                value = name,
                onValueChange = {
                    name = it
                    error = null
                },
                label = stringResource(R.string.groups_name_label),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Text(
                text = stringResource(R.string.groups_members_label),
                style = MiuixTheme.textStyles.footnote2,
                color = colorScheme.onSurfaceVariantSummary,
            )
            TextField(
                value = search,
                onValueChange = { search = it },
                label = stringResource(R.string.groups_member_search),
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            LazyColumn(modifier = Modifier.heightIn(max = 320.dp)) {
                var lastSection: String? = null
                items(visible, key = { it.key }) { option ->
                    Column {
                        if (option.section.isNotBlank() && option.section != lastSection) {
                            lastSection = option.section
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(top = 10.dp, bottom = 2.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = option.section,
                                    style = MiuixTheme.textStyles.footnote2,
                                    color = colorScheme.onSurfaceVariantSummary,
                                    modifier = Modifier.weight(1f),
                                )
                                TextButton(
                                    text = stringResource(R.string.groups_select_sub),
                                    enabled = !allSelected,
                                    onClick = {
                                        val subKeys = options
                                            .filter { it.section == option.section }
                                            .map { it.key }
                                        selected = selected + subKeys
                                        error = null
                                    },
                                )
                            }
                        }
                        val isNode = option.key != MEMBER_ALL_NODES && option.key != "PROXY" &&
                            option.key !in BUSINESS_GROUPS && !option.key.startsWith("Smart · ")
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !(allSelected && isNode)) {
                                    toggle(option.key, option.key !in selected)
                                }
                                .padding(vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = option.label,
                                style = MiuixTheme.textStyles.body2,
                                color = if (allSelected && isNode) {
                                    colorScheme.onSurfaceVariantSummary
                                } else {
                                    colorScheme.onSurface
                                },
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f),
                            )
                            Switch(
                                checked = option.key in selected || (allSelected && isNode),
                                enabled = !(allSelected && isNode),
                                onCheckedChange = { toggle(option.key, it) },
                            )
                        }
                    }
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
                    enabled = !saving && name.isNotBlank(),
                    onClick = {
                        val trimmed = name.trim()
                        val members = selected.toList()
                        when {
                            trimmed.isBlank() ->
                                error = resources.getString(R.string.groups_err_name_empty)
                            members.isEmpty() ->
                                error = resources.getString(R.string.groups_err_members_empty)
                            state.customGroups.any {
                                it.name == trimmed && it.id != initial?.id
                            } -> error = resources.getString(R.string.groups_err_name_dup)
                            else -> onSave(
                                CustomGroup(
                                    id = initial?.id ?: newGroupId(),
                                    name = trimmed,
                                    enabled = initial?.enabled ?: true,
                                    members = members,
                                )
                            )
                        }
                    },
                )
            }
            Spacer(Modifier.height(2.dp))
        }
    }
}

private fun newGroupId(): String =
    "g_" + UUID.randomUUID().toString().replace("-", "").take(12)
