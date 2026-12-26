package com.miobpf.manager.core

/**
 * Cold-start snapshot of subscription/node data.
 *
 * The nodes and subscriptions screens used to render purely from live CLI
 * data, so a cold start showed the "no subscriptions" empty state until the
 * first `sub list` / `nodes list` round-trip finished — a visible flash.
 * This snapshot is persisted in app-private storage and seeded into UiState
 * before the first frame, so the screens open directly in the data state;
 * a background prefetch then refreshes from live data and rewrites it.
 *
 * The codec is hand-rolled (no org.json) so it stays unit-testable on the
 * plain JVM test classpath, which has no Android/JSON dependency (offline
 * gate, junit only). `SubInfo.headers` is intentionally NOT snapshotted:
 * the editor always pre-fills from a live `sub get`.
 */
data class ColdStartSnapshot(
    val subs: List<SubInfo> = emptyList(),
    val nodes: NodesData = NodesData(),
    /** Last confirmed PROXY selection; drives the instant "selected" highlight. */
    val proxyNow: String = "",
    val savedAt: Long = 0,
) {
    /** True when at least one screen has something to render. */
    val hasData: Boolean
        get() = subs.isNotEmpty() || nodes.groups.isNotEmpty() || nodes.nodes.isNotEmpty()
}

/** App-private persistence backing [SnapshotStore]; swappable for tests. */
interface SnapshotStorage {
    fun read(): String?
    fun write(data: String)
}

class SnapshotStore(private val storage: SnapshotStorage) {
    /** null when nothing was stored yet or the payload is corrupt/outdated. */
    fun load(): ColdStartSnapshot? =
        runCatching { SnapshotCodec.decode(storage.read() ?: return null) }.getOrNull()

    fun save(snapshot: ColdStartSnapshot) {
        storage.write(SnapshotCodec.encode(snapshot))
    }
}

/**
 * Line-based, fully escaped snapshot codec (version "MIOBPF-SNAP 1").
 *
 * Layout: magic line, `t=<savedAt>`, `p=<proxyNow>`, then one record per line
 * (`S`/`G`/`N` + tab-separated `key=value` pairs). Every string value is
 * escaped, so literal '\n', '\t' and '\u001F' never appear inside a field and
 * can serve as line / field / list separators. Unknown keys are ignored
 * (forward compatible); malformed records, bad numbers or a version mismatch
 * make [decode] return null so the caller falls back to "no snapshot".
 * Nodes are re-keyed by node name on decode (the CLI keys its map by name).
 */
object SnapshotCodec {
    private const val MAGIC = "MIOBPF-SNAP 1"
    private const val LIST_SEP = '\u001F'

    fun encode(snap: ColdStartSnapshot): String = buildString {
        append(MAGIC).append('\n')
        append("t=").append(snap.savedAt).append('\n')
        append("p=").append(esc(snap.proxyNow)).append('\n')
        for (sub in snap.subs) {
            append("S")
            append("\tn=").append(esc(sub.name))
            append("\tpt=").append(esc(sub.profileTitle))
            append("\tsrc=").append(esc(sub.sourceType))
            append("\turl=").append(esc(sub.url))
            append("\tum=").append(esc(sub.updateMode))
            append("\tlum=").append(esc(sub.lastUpdateMode))
            append("\tau=").append(intOf(sub.autoUpdate))
            append("\tiuh=").append(sub.updateIntervalHours)
            append("\tflt=").append(esc(sub.filter))
            append("\txflt=").append(esc(sub.excludeFilter))
            append("\thf=").append(esc(sub.headersFile))
            append("\tnc=").append(sub.nodeCount)
            append("\tlu=").append(esc(sub.lastUpdated))
            append("\tat=").append(esc(sub.addedAt))
            append("\tls=").append(esc(sub.lastStatus))
            append("\tle=").append(esc(sub.lastError))
            sub.userInfo?.let { ui ->
                append("\tui=").append(ui.upload).append('/').append(ui.download)
                    .append('/').append(ui.total).append('/').append(ui.expire)
            }
            append('\n')
        }
        for (group in snap.nodes.groups) {
            append("G")
            append("\tn=").append(esc(group.name))
            append("\tty=").append(esc(group.type))
            append("\tds=").append(esc(group.defaultSelected))
            append("\th=").append(intOf(group.hidden))
            if (group.members.isNotEmpty()) {
                append("\tmembers=").append(group.members.joinToString(LIST_SEP.toString()) { esc(it) })
            }
            append('\n')
        }
        for (node in snap.nodes.nodes.values) {
            append("N")
            append("\tn=").append(esc(node.name))
            append("\tty=").append(esc(node.type))
            append("\tpv=").append(esc(node.provider))
            append("\tdn=").append(esc(node.displayName))
            append("\tex=").append(intOf(node.excluded))
            append('\n')
        }
    }

    fun decode(text: String): ColdStartSnapshot? {
        val lines = text.split('\n')
        if (lines.firstOrNull() != MAGIC) return null
        var savedAt = 0L
        var proxyNow = ""
        val subs = mutableListOf<SubInfo>()
        val groups = mutableListOf<GroupInfo>()
        val nodes = LinkedHashMap<String, NodeInfo>()
        for (raw in lines.drop(1)) {
            if (raw.isEmpty()) continue // tolerate the trailing newline
            when {
                raw.startsWith("t=") -> savedAt = raw.substring(2).toLongOrNull() ?: return null
                raw.startsWith("p=") -> proxyNow = unesc(raw.substring(2)) ?: return null
                else -> {
                    val parts = raw.split('\t')
                    when (parts[0]) {
                        "S" -> decodeSub(parts.drop(1))?.let { subs += it } ?: return null
                        "G" -> decodeGroup(parts.drop(1))?.let { groups += it } ?: return null
                        "N" -> decodeNode(parts.drop(1))?.let { nodes[it.name] = it } ?: return null
                        else -> return null
                    }
                }
            }
        }
        return ColdStartSnapshot(subs, NodesData(groups, nodes), proxyNow, savedAt)
    }

    private fun decodeSub(fields: List<String>): SubInfo? {
        val kv = pairsOf(fields) ?: return null
        val name = strOr(kv, "n", "") ?: return null
        if (name.isBlank()) return null
        val nodeCount = intOr(kv, "nc", 0) ?: return null
        val autoUpdate = boolOr(kv, "au", false) ?: return null
        val intervalHours = intOr(kv, "iuh", 24) ?: return null
        val userInfo = kv["ui"]?.let { raw ->
            val parts = raw.split('/')
            if (parts.size != 4) return null
            val upload = parts[0].toLongOrNull() ?: return null
            val download = parts[1].toLongOrNull() ?: return null
            val total = parts[2].toLongOrNull() ?: return null
            val expire = parts[3].toLongOrNull() ?: return null
            UserInfo(upload, download, total, expire)
        }
        return SubInfo(
            name = name,
            profileTitle = strOr(kv, "pt", "") ?: return null,
            sourceType = strOr(kv, "src", "") ?: return null,
            url = strOr(kv, "url", "") ?: return null,
            updateMode = strOr(kv, "um", "auto") ?: return null,
            lastUpdateMode = strOr(kv, "lum", "") ?: return null,
            autoUpdate = autoUpdate,
            updateIntervalHours = intervalHours,
            filter = strOr(kv, "flt", "") ?: return null,
            excludeFilter = strOr(kv, "xflt", "") ?: return null,
            headersFile = strOr(kv, "hf", "") ?: return null,
            nodeCount = nodeCount,
            lastUpdated = strOr(kv, "lu", "") ?: return null,
            addedAt = strOr(kv, "at", "") ?: return null,
            lastStatus = strOr(kv, "ls", "") ?: return null,
            lastError = strOr(kv, "le", "") ?: return null,
            userInfo = userInfo,
        )
    }

    private fun decodeGroup(fields: List<String>): GroupInfo? {
        val kv = pairsOf(fields) ?: return null
        val name = strOr(kv, "n", "") ?: return null
        if (name.isBlank()) return null
        val members = kv["members"]?.split(LIST_SEP)?.map { unesc(it) ?: return null } ?: emptyList()
        return GroupInfo(
            name = name,
            type = strOr(kv, "ty", "") ?: return null,
            defaultSelected = strOr(kv, "ds", "") ?: return null,
            hidden = boolOr(kv, "h", false) ?: return null,
            members = members,
        )
    }

    private fun decodeNode(fields: List<String>): NodeInfo? {
        val kv = pairsOf(fields) ?: return null
        val name = strOr(kv, "n", "") ?: return null
        if (name.isBlank()) return null
        return NodeInfo(
            name = name,
            type = strOr(kv, "ty", "") ?: return null,
            provider = strOr(kv, "pv", "") ?: return null,
            displayName = strOr(kv, "dn", name) ?: return null,
            excluded = boolOr(kv, "ex", false) ?: return null,
        )
    }

    /** Splits `key=value` pairs (raw, still escaped); null when a pair is malformed. */
    private fun pairsOf(fields: List<String>): Map<String, String>? {
        val out = LinkedHashMap<String, String>()
        for (field in fields) {
            val eq = field.indexOf('=')
            if (eq <= 0) return null
            out[field.substring(0, eq)] = field.substring(eq + 1)
        }
        return out
    }

    /** null result = corrupt payload; `default` applies only when the key is absent. */
    private fun strOr(kv: Map<String, String>, key: String, default: String): String? =
        kv[key]?.let { unesc(it) } ?: if (key in kv) null else default

    private fun intOr(kv: Map<String, String>, key: String, default: Int): Int? =
        kv[key]?.toIntOrNull() ?: if (key in kv) null else default

    private fun boolOr(kv: Map<String, String>, key: String, default: Boolean): Boolean? =
        kv[key]?.let { raw -> when (raw) { "0" -> false; "1" -> true; else -> null } } ?: if (key in kv) null else default

    private fun intOf(value: Boolean): Int = if (value) 1 else 0

    private fun esc(s: String): String = buildString {
        for (ch in s) {
            when (ch) {
                '\\' -> append("\\\\")
                '"' -> append("\\\"")
                '\t' -> append("\\t")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                else -> if (ch < ' ') append("\\u").append(ch.code.toString(16).padStart(4, '0'))
                else append(ch)
            }
        }
    }

    /** null on a dangling/unknown escape sequence. */
    private fun unesc(s: String): String? = buildString {
        var i = 0
        while (i < s.length) {
            val ch = s[i]
            if (ch != '\\') {
                append(ch)
                i++
                continue
            }
            if (i + 1 >= s.length) return null
            when (val e = s[i + 1]) {
                '\\' -> append('\\')
                '"' -> append('"')
                't' -> append('\t')
                'n' -> append('\n')
                'r' -> append('\r')
                'u' -> {
                    if (i + 5 >= s.length) return null
                    val code = s.substring(i + 2, i + 6).toIntOrNull(16) ?: return null
                    append(code.toChar())
                    i += 6
                    continue // the \uXXXX escape is 6 chars; skip the trailing i += 2
                }
                else -> return null
            }
            i += 2
        }
    }
}