package com.miobpf.manager.core

/**
 * In-memory app-policy draft. Both lists live in [entries] at all times:
 * blacklist mode edits bypass rows, whitelist mode edits proxy rows, and
 * switching/closing the mode never discards the other list.
 */
data class AppsPolicyDraft(
    val mode: String = "off",
    val entries: List<AppPolicyEntry> = emptyList(),
) {
    private fun signature(): Set<String> = entries
        .asSequence()
        .filterNot { it.protected }
        .map { "${it.userId}:${it.packageName}|${it.mode}" }
        .toSet()

    fun samePolicy(policy: AppsPolicy): Boolean =
        mode == policy.mode && signature() == policy.editableDraft().signature()

}

fun AppsPolicy.editableDraft(): AppsPolicyDraft =
    AppsPolicyDraft(mode, entries.filterNot { it.protected })

/** Toggles only the list active in [AppsPolicyDraft.mode]. */
fun AppsPolicyDraft.toggleUserApp(packageName: String, userId: Int = 0): AppsPolicyDraft {
    val target = when (mode) {
        "blacklist" -> "bypass"
        "whitelist" -> "proxy"
        else -> return this
    }
    val exists = entries.any {
        it.userId == userId && it.packageName == packageName && it.mode == target
    }
    val remaining = entries.filterNot {
        it.userId == userId && it.packageName == packageName && it.mode == target
    }
    return copy(
        entries = if (exists) remaining else remaining +
            AppPolicyEntry(userId = userId, packageName = packageName, mode = target),
    )
}

fun AppsPolicyDraft.removeUnresolved(unresolved: Set<String>): AppsPolicyDraft =
    copy(entries = entries.filterNot { "${it.userId}:${it.packageName}" in unresolved })
