package com.miobpf.manager.core

data class ServiceStatus(
    val running: Boolean = false,
    val reachable: Boolean = false,
    val pid: Int = 0,
    val controllerVersion: String = "",
    val controller: String = "",
    val ebpfMode: String = "",
    val ebpfInbounds: Int = 0,
    val startedAt: String = "",
    val lastError: String = "",
    val stoppedByUser: Boolean = false,
    val sharedEnabled: Boolean = false,
    val sharedState: String = "",
  val sharedMode: String = "local",
  val autostart: Boolean = false,
  val dnsIpv6: Boolean = false,
  ) {
    /** Whether the tile has a confirmed state (otherwise unavailable). */
    val tileConfirmed: Boolean?
        get() = when {
            running && reachable -> true
            !running && pid == 0 -> false
            else -> null
        }
}

data class UserInfo(
    val upload: Long = 0,
    val download: Long = 0,
    val total: Long = 0,
    val expire: Long = 0,
) {
    val used: Long get() = (upload + download).coerceAtLeast(0)
}

data class SubInfo(
    val name: String,
    val profileTitle: String = "",
    val sourceType: String = "",
    val url: String = "",
    val updateMode: String = "auto",
    val lastUpdateMode: String = "",
    val autoUpdate: Boolean = false,
    val updateIntervalHours: Int = 24,
    val filter: String = "",
    val excludeFilter: String = "",
    val headersFile: String = "",
    val nodeCount: Int = 0,
    val lastUpdated: String = "",
    val addedAt: String = "",
    val lastStatus: String = "",
    val lastError: String = "",
    val headers: Map<String, String> = emptyMap(),
    val userInfo: UserInfo? = null,
)

data class CurrentSubscription(
    val name: String,
    val profileTitle: String = "",
    val selection: String = "",
    val nodeCount: Int = 0,
    val updatedAt: String = "",
    val userInfo: UserInfo? = null,
    val used: Long = 0,
    val total: Long = 0,
    val remaining: Long? = null,
    val expire: Long = 0,
    val enabledCount: Int = 0,
    val enabledNames: List<String> = emptyList(),
)

data class NodeInfo(
    val name: String,
    val type: String = "",
    val provider: String = "",
    val displayName: String = name,
    val excluded: Boolean = false,
)

data class GroupInfo(
    val name: String,
    val type: String = "",
    val defaultSelected: String = "",
    val hidden: Boolean = false,
    val members: List<String> = emptyList(),
)

data class NodesData(
    val groups: List<GroupInfo> = emptyList(),
    val nodes: Map<String, NodeInfo> = emptyMap(),
) {
    fun group(name: String): GroupInfo? = groups.firstOrNull { it.name == name }
    fun providerNodes(provider: String): List<NodeInfo> =
        nodes.values.filter { it.provider == provider && !it.excluded }
                .sortedBy { it.name }
}

const val SMART_GROUP_PREFIX = "Smart · "

fun smartGroupName(subName: String): String = SMART_GROUP_PREFIX + subName

/** Subscription that owns a live PROXY selection (Smart group or concrete node). */
fun activeSubscriptionFor(
    proxyNow: String,
    nodes: NodesData,
    subs: List<SubInfo>,
): String? {
    val target = proxyNow.trim()
    if (target.isEmpty()) return null
    if (target.startsWith(SMART_GROUP_PREFIX)) {
        val name = target.removePrefix(SMART_GROUP_PREFIX)
        return name.takeIf { n -> subs.any { it.name == n } }
    }
    val provider = nodes.nodes[target]?.provider.orEmpty()
    return provider.takeIf { it.isNotBlank() && subs.any { s -> s.name == it } }
}

fun nodeDisplayName(node: NodeInfo): String =
    node.displayName.ifBlank {
        if (node.provider.isNotBlank() && node.name.startsWith("[${node.provider}] ")) {
            node.name.removePrefix("[${node.provider}] ")
        } else node.name
    }

/** Strip a leading "[provider] " prefix from a raw proxy name. */
fun stripProviderPrefix(name: String): String =
    name.replace(Regex("^\\[[^\\]]+] "), "")

/**
 * Distinct outbound node display names actively used by one Smart group.
 *
 * A connection belongs to a Smart group only when its chains contain the
 * exact group name (manual per-node selections have no Smart chain, so their
 * traffic is never attributed here). chains[0] is the real outbound node.
 */
fun activeSmartNodes(
    traffic: MihomoApi.Traffic?,
    smartGroup: String,
    nodes: NodesData,
): List<String> {
    val chains = traffic?.chains ?: return emptyList()
    return chains.asSequence()
        .filter { smartGroup in it }
        .mapNotNull { it.firstOrNull() }
        .filter { raw ->
            raw.isNotBlank() &&
                raw != "DIRECT" &&
                raw != "REJECT" &&
                raw != "REJECT-DROP" &&
                raw != "PASS" &&
                raw != "COMPATIBLE" &&
                !raw.startsWith(SMART_GROUP_PREFIX)
        }
        .map { raw ->
            nodes.nodes[raw]?.let { nodeDisplayName(it) } ?: stripProviderPrefix(raw)
        }
        .distinct()
        .toList()
}

data class SubscriptionDraft(
    val name: String = "",
    val url: String = "",
    val updateMode: String = "auto",
    val autoUpdate: Boolean = false,
    val updateIntervalHours: Int = 24,
    val filter: String = "",
    val excludeFilter: String = "",
    /** null = leave existing headers untouched; "" = clear; other = replace. */
    val headersText: String? = null,
)

data class RuleFileInfo(
    val name: String,
    val path: String = "",
    val sha256: String = "",
    val size: Long = 0,
    val valid: Boolean = false,
    val url: String = "",
    val missing: Boolean = false,
)

data class RulesAutoStatus(
    val enabled: Boolean = true,
    val lastUpdated: String = "",
    val lastAttempt: String = "",
    val nextAttempt: String = "",
    val failCount: Int = 0,
    val lastError: String = "",
)

/**
 * The active direct-connect bypass region (task #047). `selected` is false when
 * no region was ever chosen (the static cn default stays in effect); the region
 * is set at install time or via `mihomoctl rules region set`, never in the UI.
 */
data class BypassRegion(
    val code: String = "",
    val selected: Boolean = false,
    val ipProvider: String = "",
    val providerNames: List<String> = emptyList(),
)

/** Result of `rules list`: rule files, configured sources, auto-update status and the active region. */
data class RulesListResult(
    val files: List<RuleFileInfo> = emptyList(),
    val sources: Map<String, String> = emptyMap(),
    val auto: RulesAutoStatus = RulesAutoStatus(),
    val region: BypassRegion = BypassRegion(),
)

data class AppPolicyEntry(
    val line: Int = 0,
    val userId: Int = 0,
    val packageName: String,
    val mode: String, // proxy | bypass
    val uids: List<Int> = emptyList(),
    val resolved: Boolean = false,
    val protected: Boolean = false,
) {
    val key: String get() = "$userId:$packageName"
    val isProxy: Boolean get() = mode == "proxy"
}

data class AppsPolicy(
    val mode: String = "off",
    val entries: List<AppPolicyEntry> = emptyList(),
    val includeUid: List<Int> = emptyList(),
    val excludeUid: List<Int> = emptyList(),
    val excludeUidRange: List<String> = emptyList(),
    val safetyUids: List<Int> = emptyList(),
    val safetyPackages: List<String> = emptyList(),
    val unresolved: List<String> = emptyList(),
    val warnings: List<String> = emptyList(),
    val revision: String = "",
)

/** One controller-managed custom routing rule (config/custom-rules.json). */
data class CustomRule(
    val id: String = "",
    val enabled: Boolean = true,
    val action: String = "PROXY",
    val type: String = "DOMAIN-SUFFIX",
    val value: String = "",
    val note: String = "",
)

data class CoreStatus(
    val path: String = "",
    val sha256: String = "",
    val version: String = "",
    val pinnedVersion: String = "",
    val pinnedCommit: String = "",
    val pinnedSha256: String = "",
    val matchesPin: Boolean = false,
    val running: Boolean = false,
)

data class ProbeItem(
    val key: String,
    val label: String,
    val status: String,
    val value: String,
    val detail: String = "",
)

data class DiagnosticResult(
    val bundlePath: String,
    val bytes: Long,
    val files: Int,
)

data class DelayOutcome(
    val delays: Map<String, Long> = emptyMap(),
    val errors: List<String> = emptyList(),
)
