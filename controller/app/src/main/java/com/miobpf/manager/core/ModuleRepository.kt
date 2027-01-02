package com.miobpf.manager.core

import android.content.Context
import com.miobpf.manager.R
import org.json.JSONArray
import org.json.JSONObject

/** Typed wrapper over mihomoctl + mihomo API used by the controller UI. */
class ModuleRepository(private val app: Context) {

    suspend fun probeRoot(timeoutSec: Long = 20): RootShell.RootProbe {
        // A reachable daemon is sufficient for all privileged operations; the
        // root/su probe is only needed for the fallback path.
        if (DaemonClient.isAvailable()) {
            return RootShell.RootProbe(root = true, module = true, suAvailable = true)
        }
        return RootShell.probe(timeoutSec)
    }

    private fun cliErr(e: RootShell.CmdResult): Nothing =
        throw RootShell.ModuleCommandException(e.code.ifBlank { "cmd_failed" }, e.message.ifBlank { app.getString(R.string.err_operation_failed) })

    /** Daemon first; RootShell only when the daemon is unreachable/unsupported. */
    private suspend fun cli(vararg args: String, timeoutSec: Long = 30, stdin: String? = null): RootShell.CmdResult {
        DaemonClient.exec(args, stdin, timeoutSec * 1000L + 3000L)?.let { return it }
        return RootShell.runCli(*args, timeoutSec = timeoutSec, stdin = stdin)
    }

    // ---- service ----

    suspend fun status(): ServiceStatus {
        val j = cli("status").requireOk()
        val eff = j.optJSONObject("effective") ?: JSONObject()
        val cfg = j.optJSONObject("configured") ?: JSONObject()
        val es = eff.optJSONObject("effective_state") ?: JSONObject()
        val ebpf = eff.optJSONObject("ebpf")
        val shared = j.optJSONObject("shared") ?: JSONObject()
        val autostart = cfg.optJSONObject("autostart")?.optBoolean("enabled", false) ?: false
        val dnsIpv6 = cfg.optJSONObject("dns_ipv6")?.optBoolean("enabled", false) ?: false
        return ServiceStatus(
            running = eff.optBoolean("running", false),
            reachable = eff.optBoolean("reachable", false),
            pid = eff.optInt("pid", 0),
            controllerVersion = eff.optString("controller_version", ""),
            controller = cfg.optString("controller", ""),
            ebpfMode = cfg.optString("ebpf_mode", cfg.optString("mode", "")),
            ebpfInbounds = ebpf?.optJSONArray("inbounds")?.length() ?: 0,
            startedAt = es.optString("started_at", ""),
            lastError = es.optString("last_error", ""),
            stoppedByUser = es.optBoolean("stopped_by_user", false),
            sharedEnabled = shared.optBoolean("enabled", false),
            sharedState = shared.optString("state", ""),
            sharedMode = shared.optString("data_paths", if (shared.optBoolean("enabled", false)) "shared" else "local"),
            autostart = autostart,
            dnsIpv6 = dnsIpv6,
        )
    }

    suspend fun start() {
        val r = cli("start", "--timeout", "30", timeoutSec = 50)
        if (!r.ok) cliErr(r)
    }

    suspend fun stop() {
        val r = cli("stop", timeoutSec = 25)
        if (!r.ok) cliErr(r)
    }

    suspend fun restart() {
        val r = cli("restart", "--timeout", "30", timeoutSec = 70)
        if (!r.ok) cliErr(r)
    }

    suspend fun reload() {
        val r = cli("reload", timeoutSec = 50)
        if (!r.ok) cliErr(r)
    }

    suspend fun mode(): String {
        val j = cli("mode").requireOk()
        return j.optString("mode", "rule")
    }

    suspend fun setMode(mode: String) {
        val r = cli("mode", mode, timeoutSec = 60)
        if (!r.ok) cliErr(r)
    }

    suspend fun sharedMode(): String {
        val j = cli("shared", "mode").requireOk()
        return j.optString("data_paths", "local")
    }

    suspend fun setSharedMode(mode: String) {
        val r = cli("shared", "mode", mode, timeoutSec = 90)
        if (!r.ok) cliErr(r)
    }

    suspend fun setAutostart(enabled: Boolean) {
        val r = cli("autostart", if (enabled) "on" else "off", timeoutSec = 30)
        if (!r.ok) cliErr(r)
    }

    suspend fun setDnsIpv6(enabled: Boolean) {
        val r = cli("dns", "ipv6", if (enabled) "on" else "off", timeoutSec = 60)
        if (!r.ok) cliErr(r)
    }

    // ---- nodes ----

    suspend fun nodes(): NodesData {
        val j = cli("nodes", "list").requireOk()
        val groups = mutableListOf<GroupInfo>()
        val ga = j.optJSONArray("groups")
        if (ga != null) {
            for (i in 0 until ga.length()) {
                val g = ga.optJSONObject(i) ?: continue
                groups.add(
                    GroupInfo(
                        name = g.optString("name"),
                        type = g.optString("type"),
                        defaultSelected = g.optString("default_selected", ""),
                        hidden = g.optBoolean("hidden", false),
                        members = strList(g.optJSONArray("members")),
                    )
                )
            }
        }
        val nodes = mutableMapOf<String, NodeInfo>()
        val na = j.optJSONObject("nodes")
        if (na != null) {
            val keys = na.keys()
            while (keys.hasNext()) {
                val k = keys.next()
                val n = na.optJSONObject(k)
                nodes[k] = NodeInfo(
                    name = n?.optString("name") ?: k,
                    type = n?.optString("type", "") ?: "",
                    provider = n?.optString("provider", "") ?: "",
                    displayName = n?.optString("display_name", "") ?: "",
                    excluded = n?.optBoolean("excluded", false) ?: false,
                )
            }
        }
        return NodesData(groups, nodes)
    }

    /** Lightweight stopped-core persistence: yaml.v3 patch only, never builds. */
    suspend fun preselectProxy(node: String, group: String = "PROXY") {
        val r = cli("nodes", "preselect", group, node)
        if (!r.ok) cliErr(r)
    }

    suspend fun delayGroup(group: String, timeoutMs: Int = 5000): Map<String, Long> {
        val r = cli("delay", "group", group, "--timeout", timeoutMs.toString(), timeoutSec = 70)
        if (!r.ok) cliErr(r)
        val delays = r.json!!.optJSONObject("delays") ?: JSONObject()
        val out = linkedMapOf<String, Long>()
        val keys = delays.keys()
        while (keys.hasNext()) {
            val k = keys.next()
            val v = delays.opt(k)
            when (v) {
                is Number -> out[k] = v.toLong()
                is JSONObject -> {
                    val d = v.optLong("delay", 0)
                    if (d > 0) out[k] = d
                }
            }
        }
        return out
    }

    suspend fun delayProxy(node: String, timeoutMs: Int = 5000): Long? {
        val r = cli("delay", "proxy", node, "--timeout", timeoutMs.toString(), timeoutSec = 20)
        if (!r.ok) return null
        val j = r.json!!
        if (j.has("delay_ms")) return j.optLong("delay_ms").takeIf { it > 0 }
        val raw = j.optJSONObject("raw")
        val d = raw?.optLong("delay", 0) ?: 0
        return d.takeIf { it > 0 }
    }

    // ---- subscriptions ----

    private fun parseUserInfo(o: JSONObject?): UserInfo? {
        if (o == null) return null
        return UserInfo(
            upload = o.optLong("upload", 0),
            download = o.optLong("download", 0),
            total = o.optLong("total", 0),
            expire = o.optLong("expire", 0),
        )
    }

    private fun parseSub(o: JSONObject): SubInfo = SubInfo(
        name = o.optString("name"),
        profileTitle = o.optString("profile_title", ""),
        sourceType = o.optString("source_type", o.optString("kind", "")),
        url = o.optString("url", o.optString("source", "")),
        updateMode = o.optString("update_mode", "auto").ifBlank { "auto" },
        lastUpdateMode = o.optString("last_update_mode", ""),
        autoUpdate = o.optBoolean("auto_update", false),
        updateIntervalHours = o.optInt("update_interval_hours", o.optInt("interval_hours", 24)).let { if (it in 1..720) it else 24 },
        filter = o.optString("filter", ""),
        excludeFilter = o.optString("exclude_filter", ""),
        headersFile = o.optString("headers_file", ""),
        nodeCount = o.optInt("node_count", 0),
        lastUpdated = o.optString("last_updated", o.optString("updated_at", "")),
        addedAt = o.optString("added_at", ""),
        lastStatus = o.optString("last_status", ""),
        lastError = o.optString("last_error", ""),
        headers = o.optJSONObject("headers")?.let { h ->
            buildMap {
                val keys = h.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    put(k, h.optString(k, ""))
                }
            }
        } ?: emptyMap(),
        userInfo = parseUserInfo(o.optJSONObject("userinfo")),
    )

    suspend fun subList(): List<SubInfo> {
        val j = cli("sub", "list").requireOk()
        val arr = j.optJSONArray("subscriptions") ?: return emptyList()
        val out = mutableListOf<SubInfo>()
        for (i in 0 until arr.length()) {
            arr.optJSONObject(i)?.let { out.add(parseSub(it)) }
        }
        return out
    }

    private fun appendSubFields(args: MutableList<String>, draft: SubscriptionDraft) {
        args.add("--update-mode"); args.add(draft.updateMode)
        args.add("--auto-update=${draft.autoUpdate}")
        args.add("--update-interval-hours"); args.add(draft.updateIntervalHours.toString())
        args.add("--filter=${draft.filter}")
        args.add("--exclude-filter=${draft.excludeFilter}")
    }

    suspend fun subGet(name: String): SubInfo {
        val r = cli("sub", "get", name).requireOk()
        return parseSub(r.optJSONObject("subscription") ?: JSONObject())
    }

    suspend fun subAdd(draft: SubscriptionDraft): JSONObject {
        val args = mutableListOf("sub", "add", "--url", draft.url.trim())
        if (draft.name.isNotBlank()) {
            args.add("--name"); args.add(draft.name.trim())
        }
        appendSubFields(args, draft)
        var stdin: String? = null
        if (!draft.headersText.isNullOrBlank()) {
            args.add("--headers-stdin")
            stdin = draft.headersText
        }
        val r = cli(*args.toTypedArray(), timeoutSec = 180, stdin = stdin)
        if (!r.ok) cliErr(r)
        return r.json!!
    }

    suspend fun subEdit(oldName: String, draft: SubscriptionDraft): JSONObject {
        val args = mutableListOf("sub", "edit", oldName)
        val newName = draft.name.trim()
        if (newName.isNotBlank() && newName != oldName) {
            args.add("--name"); args.add(newName)
        }
        if (draft.url.isNotBlank()) {
            args.add("--url"); args.add(draft.url.trim())
        }
        appendSubFields(args, draft)
        var stdin: String? = null
        when {
            draft.headersText == null -> {}
            draft.headersText.isBlank() -> args.add("--clear-headers")
            else -> {
                args.add("--headers-stdin")
                stdin = draft.headersText
            }
        }
        val r = cli(*args.toTypedArray(), timeoutSec = 120, stdin = stdin)
        if (!r.ok) cliErr(r)
        return r.json!!
    }

    suspend fun subUpdate(target: String, modeOverride: String? = null) {
        val args = mutableListOf("sub", "update", target)
        if (!modeOverride.isNullOrBlank()) {
            args.add("--mode"); args.add(modeOverride)
        }
        val r = cli(*args.toTypedArray(), timeoutSec = 210)
        val arr = r.json?.optJSONArray("updated") ?: r.json?.optJSONArray("results")
        if (arr != null) {
            val failed = (0 until arr.length()).mapNotNull { i ->
                val o = arr.optJSONObject(i) ?: return@mapNotNull null
                if (!o.optBoolean("ok", true)) o.optString("name", "?") + ": " + o.optString("error", app.getString(R.string.err_generic_failed)) else null
            }
            if (failed.isNotEmpty()) {
                throw RootShell.ModuleCommandException("partial_failure", failed.joinToString("\n"))
            }
        }
        if (!r.ok) cliErr(r)
    }

    suspend fun subRemove(name: String) {
        val r = cli("sub", "remove", name, timeoutSec = 60)
        if (!r.ok) cliErr(r)
    }

    suspend fun subCurrent(nodeHint: String): CurrentSubscription? {
        val args = mutableListOf("sub", "current")
        if (nodeHint.isNotBlank()) {
            args.add("--node"); args.add(nodeHint)
        }
        val j = cli(*args.toTypedArray()).requireOk()
        val cur = j.optJSONObject("current") ?: return null
        val ui = parseUserInfo(cur.optJSONObject("userinfo"))
        return CurrentSubscription(
            name = cur.optString("name"),
            profileTitle = cur.optString("profile_title", ""),
            selection = cur.optString("selection", ""),
            nodeCount = cur.optInt("node_count", 0),
            updatedAt = cur.optString("last_updated", cur.optString("updated_at", "")),
            userInfo = ui,
            used = cur.optLong("used", 0),
            total = cur.optLong("total", 0),
            remaining = if (cur.has("remaining")) cur.optLong("remaining") else null,
            expire = cur.optLong("expire", 0),
            enabledCount = j.optInt("count", 0),
            enabledNames = strList(j.optJSONArray("names")),
        )
    }

    // ---- rules ----

    suspend fun rulesList(): RulesListResult {
        val j = cli("rules", "list").requireOk()
        val files = mutableListOf<RuleFileInfo>()
        val fa = j.optJSONArray("files")
        if (fa != null) {
            for (i in 0 until fa.length()) {
                val f = fa.optJSONObject(i) ?: continue
                files.add(
                    RuleFileInfo(
                        name = f.optString("name"),
                        path = f.optString("path", ""),
                        sha256 = f.optString("sha256", ""),
                        size = f.optLong("size", 0),
                        valid = f.optBoolean("valid", false),
                        missing = f.optBoolean("missing", false),
                    )
                )
            }
        }
        val sources = mutableMapOf<String, String>()
        val sa = j.optJSONArray("sources")
        if (sa != null) {
            for (i in 0 until sa.length()) {
                val s = sa.optJSONObject(i) ?: continue
                sources[s.optString("name")] = s.optString("url", "")
            }
        } else {
            j.optJSONObject("sources")?.let { obj ->
                val keys = obj.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    val o = obj.optJSONObject(k)
                    sources[k] = o?.optString("url", "") ?: ""
                }
            }
        }
        val autoObj = j.optJSONObject("auto_update")
        val auto = RulesAutoStatus(
            enabled = autoObj?.optBoolean("enabled", true) ?: true,
            lastUpdated = autoObj?.optString("last_updated", "") ?: "",
            lastAttempt = autoObj?.optString("last_attempt", "") ?: "",
            nextAttempt = autoObj?.optString("next_attempt", "") ?: "",
            failCount = autoObj?.optInt("fail_count", 0) ?: 0,
            lastError = autoObj?.optString("last_error", "") ?: "",
        )
        // Task #047: the active direct-connect region (set at install time or via
        // CLI; the UI only displays it, never selects).
        val regionObj = j.optJSONObject("region")
        val providerNames = mutableListOf<String>()
        regionObj?.optJSONArray("providers")?.let { arr ->
            for (i in 0 until arr.length()) {
                val p = arr.optJSONObject(i) ?: continue
                val n = p.optString("name", "")
                if (n.isNotEmpty()) providerNames.add(n)
            }
        }
        val region = BypassRegion(
            code = regionObj?.optString("code", "") ?: "",
            selected = regionObj?.optBoolean("selected", false) ?: false,
            ipProvider = regionObj?.optString("ip_provider", "") ?: "",
            providerNames = providerNames,
        )
        // Task #047 fix: the rules screen shows only the ACTIVE region's rule-sets.
        // The CLI reports the effective region's provider names (cn default when
        // none selected); keep only those files so a selected region (e.g. ru)
        // hides the cn fallback files.
        return RulesListResult(filterRulesByRegion(files, providerNames), sources, auto, region)
    }

    suspend fun rulesSetAutoUpdate(enabled: Boolean) {
        val r = cli("rules", "auto-update", if (enabled) "on" else "off", timeoutSec = 30)
        if (!r.ok) cliErr(r)
    }

    /** Returns "unchanged" when every targeted rule matched its on-disk SHA-256. */
    suspend fun rulesUpdate(name: String, url: String = ""): String {
        val args = mutableListOf("rules", "update", name)
        if (url.isNotBlank()) {
            args.add("--url"); args.add(url.trim())
        }
        val r = cli(*args.toTypedArray(), timeoutSec = 120)
        if (!r.ok) cliErr(r)
        val one = r.json?.optJSONObject("result")
        if (one != null) {
            return if (one.optBoolean("unchanged", false)) "unchanged" else "updated"
        }
        val arr = r.json?.optJSONArray("updated")
        if (arr != null && arr.length() > 0) {
            var changed = false
            for (i in 0 until arr.length()) {
                val o = arr.optJSONObject(i) ?: continue
                if (o.optBoolean("ok", false) && !o.optBoolean("unchanged", false)) changed = true
            }
            return if (changed) "updated" else "unchanged"
        }
        return "updated"
    }

    // ---- apps ----

    suspend fun appsPolicy(): AppsPolicy {
        val j = cli("apps", "list").requireOk()
        return parseAppsPolicy(j, j.optString("revision", ""))
    }

    private fun parseAppsPolicy(j: JSONObject, revision: String): AppsPolicy {
        val entries = mutableListOf<AppPolicyEntry>()
        val ea = j.optJSONArray("entries")
        if (ea != null) {
            for (i in 0 until ea.length()) {
                val e = ea.optJSONObject(i) ?: continue
                entries.add(
                    AppPolicyEntry(
                        line = e.optInt("line", 0),
                        userId = e.optInt("user_id", 0),
                        packageName = e.optString("package"),
                        mode = e.optString("mode", "bypass"),
                        uids = intList(e.optJSONArray("uids")),
                        resolved = e.optBoolean("resolved", false),
                        protected = e.optBoolean("protected", false),
                    )
                )
            }
        }
        return AppsPolicy(
            mode = j.optString("mode", "off"),
            entries = entries,
            includeUid = intList(j.optJSONArray("include_uid")),
            excludeUid = intList(j.optJSONArray("exclude_uid")),
            excludeUidRange = strList(j.optJSONArray("exclude_uid_range")),
            safetyUids = intList(j.optJSONArray("safety_uids")),
            safetyPackages = strList(j.optJSONArray("safety_packages")),
            unresolved = strList(j.optJSONArray("unresolved")),
            warnings = strList(j.optJSONArray("warnings")),
            revision = revision,
        )
    }

    suspend fun appsApply(mode: String, entries: List<AppPolicyEntry>, expectedRevision: String): AppsPolicy {
        val arr = JSONArray()
        for (e in entries) {
            if (e.protected) continue
            arr.put(
                JSONObject()
                    .put("user_id", e.userId)
                    .put("package", e.packageName)
                    .put("mode", e.mode)
            )
        }
        val payload = JSONObject()
            .put("mode", mode)
            .put("entries", arr)
            .put("expected_revision", expectedRevision)
            .toString()
        val r = cli("apps", "apply", "--format", "json", timeoutSec = 60, stdin = payload)
        if (!r.ok) cliErr(r)
        val j = r.json ?: return appsPolicy()
        val ap = j.optJSONObject("app_policy") ?: return appsPolicy()
        return parseAppsPolicy(ap, j.optString("revision", expectedRevision))
    }

    suspend fun appsSet(spec: String, mode: String) {
        val r = cli("apps", "set", spec, mode, timeoutSec = 60)
        if (!r.ok) cliErr(r)
    }

    suspend fun appsRemove(spec: String) {
        val r = cli("apps", "remove", spec, timeoutSec = 60)
        if (!r.ok) cliErr(r)
    }

    // ---- custom routing rules ----

    suspend fun customRulesList(): Pair<List<CustomRule>, String> {
        val j = cli("rules", "custom", "list").requireOk()
        return parseCustomRules(j) to j.optString("revision", "")
    }

    suspend fun customRulesApply(rules: List<CustomRule>): Pair<List<CustomRule>, String> {
        val arr = JSONArray()
        for (r in rules) {
            arr.put(
                JSONObject()
                    .put("id", r.id)
                    .put("enabled", r.enabled)
                    .put("action", r.action)
                    .put("type", r.type)
                    .put("value", r.value)
                    .put("note", r.note)
            )
        }
        val payload = JSONObject().put("schema", 1).put("rules", arr).toString()
        val res = cli("rules", "custom", "apply", "--stdin", timeoutSec = 60, stdin = payload)
        if (!res.ok) cliErr(res)
        val j = res.json ?: return customRulesList()
        return parseCustomRules(j) to j.optString("revision", "")
    }

    private fun parseCustomRules(j: JSONObject): List<CustomRule> {
        val arr = j.optJSONArray("rules") ?: return emptyList()
        val out = ArrayList<CustomRule>(arr.length())
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            out.add(
                CustomRule(
                    id = o.optString("id"),
                    enabled = o.optBoolean("enabled", true),
                    action = o.optString("action", "PROXY"),
                    type = o.optString("type", "DOMAIN-SUFFIX"),
                    value = o.optString("value"),
                    note = o.optString("note"),
                )
            )
        }
        return out
    }

    // ---- custom policy groups ----

    suspend fun customGroupsList(): Pair<List<CustomGroup>, String> {
        val j = cli("groups", "list").requireOk()
        return parseCustomGroups(j) to j.optString("revision", "")
    }

    /** Atomic groups+rules apply for the one-stop editor. */
    suspend fun customGroupsApplyWithRules(
        groups: List<CustomGroup>,
        rules: List<CustomRule>,
        replaceActions: List<String>,
    ): Triple<List<CustomGroup>, List<CustomRule>, String> {
        val arr = JSONArray()
        for (g in groups) {
            val members = JSONArray()
            g.members.forEach { members.put(it) }
            arr.put(
                JSONObject()
                    .put("id", g.id)
                    .put("name", g.name)
                    .put("enabled", g.enabled)
                    .put("members", members)
            )
        }
        val ruleArr = JSONArray()
        for (r in rules) {
            ruleArr.put(
                JSONObject()
                    .put("id", r.id)
                    .put("enabled", r.enabled)
                    .put("action", r.action)
                    .put("type", r.type)
                    .put("value", r.value)
                    .put("note", r.note)
            )
        }
        val replaceArr = JSONArray()
        replaceActions.forEach { replaceArr.put(it) }
        val payload = JSONObject().put("schema", 1).put("groups", arr)
            .put("rules", ruleArr).put("replace_actions", replaceArr).toString()
        val res = cli("groups", "apply", "--stdin", timeoutSec = 60, stdin = payload)
        if (!res.ok) cliErr(res)
        val j = res.json ?: run {
            val (g, rev) = customGroupsList()
            val (r, _) = customRulesList()
            return Triple(g, r, rev)
        }
        return Triple(parseCustomGroups(j), parseCustomRules(j), j.optString("revision", ""))
    }

    suspend fun customGroupsApply(groups: List<CustomGroup>): Pair<List<CustomGroup>, String> {
        val arr = JSONArray()
        for (g in groups) {
            val members = JSONArray()
            g.members.forEach { members.put(it) }
            arr.put(
                JSONObject()
                    .put("id", g.id)
                    .put("name", g.name)
                    .put("enabled", g.enabled)
                    .put("members", members)
            )
        }
        val payload = JSONObject().put("schema", 1).put("groups", arr).toString()
        val res = cli("groups", "apply", "--stdin", timeoutSec = 60, stdin = payload)
        if (!res.ok) cliErr(res)
        val j = res.json ?: return customGroupsList()
        return parseCustomGroups(j) to j.optString("revision", "")
    }

    private fun parseCustomGroups(j: JSONObject): List<CustomGroup> {
        val arr = j.optJSONArray("groups") ?: return emptyList()
        val out = ArrayList<CustomGroup>(arr.length())
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            out.add(
                CustomGroup(
                    id = o.optString("id"),
                    name = o.optString("name"),
                    enabled = o.optBoolean("enabled", true),
                    members = strList(o.optJSONArray("members")),
                )
            )
        }
        return out
    }

    // ---- probe / diagnose ----

    suspend fun probe(): List<ProbeItem> {
        val j = cli("probe").requireOk()
        val r = j.optJSONObject("result") ?: JSONObject()
        val labels = linkedMapOf(
            "kernel" to app.getString(R.string.probe_label_kernel),
            "root" to "Root",
            "cgroup2" to "cgroup2",
            "bpffs" to app.getString(R.string.probe_label_bpffs),
            "tc" to app.getString(R.string.probe_label_tc),
            "selinux" to "SELinux",
            "private_dns_mode" to app.getString(R.string.probe_label_private_dns),
            "default_route" to app.getString(R.string.probe_label_default_route),
        )
        val out = mutableListOf<ProbeItem>()
        for ((k, label) in labels) {
            val o = r.optJSONObject(k)
            if (o != null) {
                out.add(
                    ProbeItem(
                        key = k,
                        label = label,
                        status = o.optString("status", "unknown"),
                        value = o.optString("value", ""),
                        detail = o.optString("detail", ""),
                    )
                )
            } else if (r.has(k)) {
                out.add(ProbeItem(key = k, label = label, status = "ok", value = r.optString(k, "")))
            }
        }
        out.add(
            ProbeItem(
                key = "architecture",
                label = app.getString(R.string.probe_label_architecture),
                status = if (r.optBoolean("supported", false)) "ok" else "warn",
                value = r.optString("architecture_support", if (r.optBoolean("supported", false)) "supported" else "unsupported"),
            )
        )
        return out
    }

    suspend fun diagnose(): DiagnosticResult {
        val j = cli("diagnose", timeoutSec = 45).requireOk()
        return DiagnosticResult(
            bundlePath = j.optString("bundle_path", ""),
            bytes = j.optLong("bytes", 0),
            files = j.optInt("files", 0),
        )
    }

    // ---- core ----

    suspend fun coreStatus(): CoreStatus {
        val j = cli("core", "status").requireOk()
        val s = j.optJSONObject("status") ?: JSONObject()
        return CoreStatus(
            path = s.optString("path", ""),
            sha256 = s.optString("sha256", ""),
            version = s.optString("version", ""),
            pinnedVersion = s.optString("pinned_version", ""),
            pinnedCommit = s.optString("pinned_commit", ""),
            pinnedSha256 = s.optString("pinned_sha256", ""),
            matchesPin = s.optBoolean("matches_pin", false),
            running = s.optBoolean("running", false),
        )
    }

    // ---- misc ----

    suspend fun moduleVersion(): String {
        val path = RootShell.MODULE_DIR + "/module.prop"
        DaemonClient.fileRead(path)?.let { text ->
            return Regex("""(?m)^version=(.+)$""").find(text)?.groupValues?.get(1)?.trim() ?: ""
        }
        val r = RootShell.raw("cat ${RootShell.quote(path)}", 15)
        return Regex("""(?m)^version=(.+)$""").find(r.stdout)?.groupValues?.get(1)?.trim() ?: ""
    }

    suspend fun logs(which: String, lines: Int = 400): String {
        val target = if (which == "service") "service" else "core"
        DaemonClient.logsTail(target, lines)?.let { return it }
        val file = if (which == "service") {
            RootShell.DATA_DIR + "/data/logs/service.log"
        } else {
            RootShell.DATA_DIR + "/data/logs/mihomo.log"
        }
        val r = RootShell.raw("tail -n $lines ${RootShell.quote(file)} 2>/dev/null", 20)
        return r.stdout
    }

    suspend fun readFile(path: String, timeoutSec: Long = 30): String {
        DaemonClient.fileRead(path, (timeoutSec * 1000L).toInt())?.let { return it }
        return RootShell.raw("cat ${RootShell.quote(path)}", timeoutSec).stdout
    }

    private fun strList(a: JSONArray?): List<String> {
        if (a == null) return emptyList()
        val out = mutableListOf<String>()
        for (i in 0 until a.length()) {
            val s = a.optString(i, "")
            if (s.isNotEmpty()) out.add(s)
        }
        return out
    }

    private fun intList(a: JSONArray?): List<Int> {
        if (a == null) return emptyList()
        val out = mutableListOf<Int>()
        for (i in 0 until a.length()) out.add(a.optInt(i, 0))
        return out
    }
}

/**
 * Task #047 fix: keep only the rule files belonging to the active direct-connect
 * region. `providerNames` is the effective region's provider list from `rules list`
 * (the cn default when no region was selected); an empty list keeps everything
 * (defensive fallback for an unexpected CLI shape).
 */
internal fun filterRulesByRegion(files: List<RuleFileInfo>, providerNames: List<String>): List<RuleFileInfo> {
    if (providerNames.isEmpty()) return files
    val keep = providerNames.toSet()
    return files.filter { it.name in keep }
}
