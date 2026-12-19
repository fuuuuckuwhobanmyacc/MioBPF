package com.miobpf.manager.core

import android.net.LocalSocket
import android.net.LocalSocketAddress
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.IOException
import java.net.SocketTimeoutException
import java.util.concurrent.atomic.AtomicLong

/**
 * Client for the root mihomoctl daemon (abstract UDS @miobpf_ctl).
 * One request per connection: 4-byte big-endian length + JSON body.
 * Calls return null / Unavailable when the daemon cannot be used, so callers
 * can fall back to RootShell; protocol mismatch never throws to the UI.
 */
object DaemonClient {
    private const val SOCKET_NAME = "miobpf_ctl"
    private const val PROTOCOL_VERSION = 1
    private const val MAX_FRAME_BYTES = 8 shl 20
    private const val HANDSHAKE_TIMEOUT_MS = 1500
    private const val HANDSHAKE_TTL_MS = 30_000L
    private const val FAILURE_TTL_MS = 2_000L
    private const val EXTRA_TIMEOUT_MS = 3_000

    @Volatile
    private var handshakeOk = false

    @Volatile
    private var handshakeCheckedAt = 0L

    @Volatile
    private var lastFailureAt = 0L

    private val nextId = AtomicLong(0)

    sealed class ApiReply {
        data class Ok(val status: Int, val body: String) : ApiReply()
        data class Error(val code: String, val message: String) : ApiReply()
        object Unavailable : ApiReply()
    }

    data class ProcMetrics(val ticks: Long, val rssKb: Long, val totalKb: Long)

    private class UnavailableException(message: String) : IOException(message)

    private fun invalidateProtocol() {
        handshakeOk = false
        handshakeCheckedAt = 0L
        lastFailureAt = System.currentTimeMillis()
    }

    private fun openSocket(timeoutMs: Int): LocalSocket {
        val socket = LocalSocket()
        try {
            socket.connect(LocalSocketAddress(SOCKET_NAME, LocalSocketAddress.Namespace.ABSTRACT))
            socket.soTimeout = timeoutMs
            return socket
        } catch (t: Throwable) {
            runCatching { socket.close() }
            throw UnavailableException(t.message ?: "daemon connect failed")
        }
    }

    private fun exchange(request: JSONObject, timeoutMs: Int): JSONObject {
        val socket = openSocket(timeoutMs)
        try {
            val body = request.toString().toByteArray(Charsets.UTF_8)
            if (body.isEmpty() || body.size > MAX_FRAME_BYTES) throw IOException("invalid request length ${body.size}")
            val out = DataOutputStream(socket.outputStream)
            out.writeInt(body.size)
            out.write(body)
            out.flush()
            val input = DataInputStream(socket.inputStream)
            val length = input.readInt()
            if (length <= 0 || length > MAX_FRAME_BYTES) throw IOException("invalid response frame length $length")
            val buf = ByteArray(length)
            input.readFully(buf)
            return JSONObject(String(buf, Charsets.UTF_8))
        } finally {
            runCatching { socket.close() }
        }
    }

    private fun nextRequest(method: String, params: JSONObject?): JSONObject {
        val req = JSONObject()
            .put("v", PROTOCOL_VERSION)
            .put("id", "app-${nextId.incrementAndGet()}")
            .put("method", method)
        if (params != null) req.put("params", params)
        return req
    }

    /** Verifies meta.version/protocol once (cached briefly) before any RPC. */
    private fun ensureProtocol(): Boolean {
        val now = System.currentTimeMillis()
        if (handshakeOk && now - handshakeCheckedAt < HANDSHAKE_TTL_MS) return true
        if (now - lastFailureAt < FAILURE_TTL_MS) return false
        return try {
            val resp = exchange(nextRequest("meta.version", null), HANDSHAKE_TIMEOUT_MS)
            val result = resp.optJSONObject("result")
            val ok = resp.optInt("v", 0) == PROTOCOL_VERSION &&
                resp.optBoolean("ok", false) &&
                result?.optInt("protocol", -1) == PROTOCOL_VERSION
            handshakeOk = ok
            handshakeCheckedAt = now
            if (!ok) lastFailureAt = now
            ok
        } catch (_: Throwable) {
            handshakeOk = false
            lastFailureAt = System.currentTimeMillis()
            false
        }
    }

    suspend fun isAvailable(): Boolean = withContext(Dispatchers.IO) { ensureProtocol() }

    /**
     * Executes a CLI argv through the daemon. Returns null when the daemon is
     * unavailable or cannot handle the command (caller falls back to RootShell).
     * A read timeout becomes a timeout CmdResult and is NOT retried via su.
     */
    suspend fun exec(argv: Array<out String>, stdin: String?, timeoutMs: Long): RootShell.CmdResult? = withContext(Dispatchers.IO) {
        if (!ensureProtocol()) return@withContext null
        val params = JSONObject().put("argv", JSONArray(argv.toList()))
        if (stdin != null) params.put("stdin", stdin)
        val resp = try {
            exchange(nextRequest("exec", params), timeoutMs.coerceAtLeast(1000L).toInt())
        } catch (_: SocketTimeoutException) {
            return@withContext RootShell.CmdResult(false, null, "timeout", "命令执行超时")
        } catch (_: UnavailableException) {
            invalidateProtocol()
            return@withContext null
        } catch (t: Throwable) {
            invalidateProtocol()
            return@withContext RootShell.CmdResult(false, null, "daemon_error", t.message ?: "daemon connection failed")
        }
        if (resp.optInt("v", 0) != PROTOCOL_VERSION) {
            invalidateProtocol()
            return@withContext null
        }
        if (!resp.optBoolean("ok", false)) {
            val err = resp.optJSONObject("error")
            val code = err?.optString("code", "").orEmpty().ifBlank { "daemon_error" }
            val message = err?.optString("message", "").orEmpty().ifBlank { "daemon request failed" }
            if (code == "unsupported_method" || code == "not_allowed" || code == "unsupported_version") {
                return@withContext null
            }
            // partialFailure keeps its machine-readable payload (updated/failed/...).
            val payload = resp.optJSONObject("result")
            if (payload != null) return@withContext RootShell.CmdResult(false, payload, code, message)
            val envelope = JSONObject().put("ok", false).put("error", err ?: JSONObject().put("code", code).put("message", message))
            return@withContext RootShell.CmdResult(false, envelope, code, message)
        }
        val result = resp.optJSONObject("result")
            ?: return@withContext RootShell.CmdResult(false, null, "daemon_error", "daemon returned no result")
        RootShell.CmdResult(result.optBoolean("ok", true), result, "", "")
    }

    suspend fun apiRequest(method: String, path: String, body: String?, timeoutMs: Int): ApiReply = withContext(Dispatchers.IO) {
        if (!ensureProtocol()) return@withContext ApiReply.Unavailable
        val params = JSONObject().put("method", method).put("path", path).put("timeout_ms", timeoutMs)
        if (body != null) params.put("body", body)
        val resp = try {
            exchange(nextRequest("api.request", params), timeoutMs + EXTRA_TIMEOUT_MS)
        } catch (_: SocketTimeoutException) {
            return@withContext ApiReply.Error("timeout", "请求超时")
        } catch (_: UnavailableException) {
            invalidateProtocol()
            return@withContext ApiReply.Unavailable
        } catch (t: Throwable) {
            invalidateProtocol()
            return@withContext ApiReply.Error("daemon_error", t.message ?: "daemon connection failed")
        }
        if (resp.optInt("v", 0) != PROTOCOL_VERSION) {
            invalidateProtocol()
            return@withContext ApiReply.Unavailable
        }
        if (!resp.optBoolean("ok", false)) {
            val err = resp.optJSONObject("error")
            val code = err?.optString("code", "").orEmpty().ifBlank { "daemon_error" }
            val message = err?.optString("message", "").orEmpty().ifBlank { "daemon request failed" }
            if (code == "unsupported_method" || code == "not_allowed" || code == "unsupported_version") {
                return@withContext ApiReply.Unavailable
            }
            return@withContext ApiReply.Error(code, message)
        }
        val result = resp.optJSONObject("result") ?: return@withContext ApiReply.Error("daemon_error", "daemon returned no result")
        ApiReply.Ok(result.optInt("status", 0), result.optString("body", ""))
    }

    suspend fun logsTail(target: String, lines: Int, timeoutMs: Int = 8000): String? = withContext(Dispatchers.IO) {
        if (!ensureProtocol()) return@withContext null
        val params = JSONObject().put("target", target).put("lines", lines)
        val resp = try {
            exchange(nextRequest("logs.tail", params), timeoutMs)
        } catch (_: Throwable) {
            return@withContext null
        }
        if (resp.optInt("v", 0) != PROTOCOL_VERSION || !resp.optBoolean("ok", false)) return@withContext null
        resp.optJSONObject("result")?.optString("text", "") ?: return@withContext null
    }

    suspend fun fileRead(path: String, timeoutMs: Int = 15000): String? = withContext(Dispatchers.IO) {
        if (!ensureProtocol()) return@withContext null
        val params = JSONObject().put("path", path)
        val resp = try {
            exchange(nextRequest("file.read", params), timeoutMs)
        } catch (_: Throwable) {
            return@withContext null
        }
        if (resp.optInt("v", 0) != PROTOCOL_VERSION || !resp.optBoolean("ok", false)) return@withContext null
        resp.optJSONObject("result")?.optString("text", "") ?: return@withContext null
    }

    /**
     * Root-free dashboard metrics: the daemon reads /proc/<pid>/stat,
     * /proc/<pid>/status and /proc/meminfo for the running core pid and
     * returns the three values the UI needs. Returns null when unavailable.
     */
    suspend fun procMetrics(pid: Int, timeoutMs: Int = 3000): ProcMetrics? = withContext(Dispatchers.IO) {
        if (!ensureProtocol()) return@withContext null
        val params = JSONObject().put("pid", pid)
        val resp = try {
            exchange(nextRequest("metrics.proc", params), timeoutMs)
        } catch (_: Throwable) {
            return@withContext null
        }
        if (resp.optInt("v", 0) != PROTOCOL_VERSION || !resp.optBoolean("ok", false)) return@withContext null
        val result = resp.optJSONObject("result") ?: return@withContext null
        ProcMetrics(
            ticks = result.optLong("ticks", 0),
            rssKb = result.optLong("rss_kb", 0),
            totalKb = result.optLong("total_kb", 0),
        )
    }
}
