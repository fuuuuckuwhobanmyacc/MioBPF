package com.miobpf.manager.core

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

/**
 * Minimal client for the mihomo external controller on 127.0.0.1:9090.
 * The bearer secret is read from config/base.yaml via root once and cached.
 */
object MihomoApi {
    private const val BASE = "http://127.0.0.1:9090"
    private val secretRe = Regex("""(?m)^secret:\s*(?:'([^']*)'|"([^"]*)"|([^\s#]+))""")

    @Volatile
    private var secretCache: String? = null

    /** Extracts a plain, single-quoted or double-quoted YAML `secret` value. */
    internal fun extractSecret(yaml: String): String? {
        val m = secretRe.find(yaml) ?: return null
        val v = m.groupValues[1].ifEmpty { m.groupValues[2] }.ifEmpty { m.groupValues[3] }.trim()
        return v.ifEmpty { null }
    }

    suspend fun secret(force: Boolean = false): String? {
        if (!force) secretCache?.let { return it }
        val res = RootShell.raw("cat ${RootShell.quote(RootShell.DATA_DIR + "/config/base.yaml")}", 15)
        val v = extractSecret(res.stdout) ?: return null
        secretCache = v
        return v
    }

    private suspend fun request(method: String, path: String, body: String? = null, timeoutMs: Int = 5000): Pair<Int, String>? {
        when (val reply = DaemonClient.apiRequest(method, path, body, timeoutMs)) {
            is DaemonClient.ApiReply.Ok -> return reply.status to reply.body
            is DaemonClient.ApiReply.Unavailable -> Unit // fall back to direct HTTP + RootShell secret
            is DaemonClient.ApiReply.Error -> return null
        }
        return legacyRequest(method, path, body, timeoutMs)
    }

    private suspend fun legacyRequest(method: String, path: String, body: String? = null, timeoutMs: Int = 5000): Pair<Int, String>? =
        withContext(Dispatchers.IO) {
            val sec = secret() ?: return@withContext null
            val first = execute(method, path, body, timeoutMs, sec) ?: return@withContext null
            if (first.first != 401) return@withContext first
            // config/base.yaml may have been reinitialised or its secret changed:
            // re-read it once instead of failing with 401 until the app restarts.
            val fresh = secret(force = true) ?: return@withContext first
            execute(method, path, body, timeoutMs, fresh) ?: first
        }

    private fun execute(method: String, path: String, body: String?, timeoutMs: Int, sec: String): Pair<Int, String>? {
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL(BASE + path).openConnection() as HttpURLConnection).apply {
                requestMethod = method
                connectTimeout = timeoutMs
                readTimeout = timeoutMs
                setRequestProperty("Authorization", "Bearer $sec")
                if (body != null) {
                    doOutput = true
                    setRequestProperty("Content-Type", "application/json")
                    outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
                }
            }
            val code = conn.responseCode
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val text = stream?.bufferedReader()?.use { it.readText() } ?: ""
            code to text
        } catch (_: Throwable) {
            null
        } finally {
            conn?.disconnect()
        }
    }

    suspend fun getJson(path: String): JSONObject? {
        val (code, text) = request("GET", path) ?: return null
        if (code !in 200..299) return null
        return runCatching { JSONObject(text) }.getOrNull()
    }

    suspend fun proxyNow(group: String): String? {
        val obj = getJson("/proxies/" + enc(group)) ?: return null
        return obj.optString("now", "").takeIf { it.isNotBlank() }
    }

    suspend fun switchProxy(group: String, node: String): Boolean {
        val body = JSONObject().put("name", node).toString()
        val res = request("PUT", "/proxies/" + enc(group), body) ?: return false
        return res.first in 200..299
    }

    data class Traffic(
        val uploadTotal: Long,
        val downloadTotal: Long,
        val connections: Int,
        /** Proxy chains per live connection; chains[0] is the real outbound node. */
        val chains: List<List<String>> = emptyList(),
    )

    suspend fun traffic(): Traffic? {
        val obj = getJson("/connections") ?: return null
        val arr = obj.optJSONArray("connections")
        val chains = buildList {
            if (arr != null) {
                for (i in 0 until arr.length()) {
                    val c = arr.optJSONObject(i) ?: continue
                    val ch = c.optJSONArray("chains") ?: continue
                    val list = ArrayList<String>(ch.length())
                    for (j in 0 until ch.length()) {
                        val name = ch.optString(j, "")
                        if (name.isNotBlank()) list.add(name)
                    }
                    if (list.isNotEmpty()) add(list)
                }
            }
        }
        return Traffic(
            uploadTotal = obj.optLong("uploadTotal", 0),
            downloadTotal = obj.optLong("downloadTotal", 0),
            connections = arr?.length() ?: 0,
            chains = chains,
        )
    }

    private fun enc(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")
}
