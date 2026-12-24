package com.miobpf.manager.core

import android.util.Log
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.util.concurrent.TimeUnit

/**
 * Root shell executor. Every management action calls
 * `su -c /data/adb/modules/mihomo-ebpf/bin/mihomoctl <args>`; stdout is a single
 * JSON object with top-level `ok`.
 */
object RootShell {
    const val MODULE_DIR = "/data/adb/modules/mihomo-ebpf"
    const val DATA_DIR = "/data/adb/mihomo-ebpf"
    private const val TAG = "MioBpfRoot"

    val binaryPath: String get() = "$MODULE_DIR/bin/mihomoctl"

    data class RawResult(
        val exit: Int,
        val stdout: String,
        val stderr: String,
        /** True when no su binary could be launched at all (device has no root environment). */
        val noSu: Boolean = false,
        /** True when the command did not exit before timeoutSec and was killed. */
        val timedOut: Boolean = false,
        /** True when su could not be started/executed for a reason other than a timeout. */
        val execFailed: Boolean = false,
    )

    /**
     * Layered root probe:
     *  - root: `su -c id -u` returned 0
     *  - module: mihomoctl CLI is executable
     *  - suAvailable: a su binary could be started (false = device has no su at all)
     */
    data class RootProbe(
        val root: Boolean,
        val module: Boolean,
        val suAvailable: Boolean,
    )

    data class CmdResult(
        val ok: Boolean,
        val json: JSONObject?,
        val code: String,
        val message: String,
    ) {
        fun requireOk(): JSONObject {
            if (!ok) throw ModuleCommandException(code.ifBlank { "cmd_failed" }, message.ifBlank { "操作失败" })
            return json ?: JSONObject()
        }
    }

    class ModuleCommandException(val code: String, message: String) : Exception(message)

    /**
     * Upper bound for the retained output of a single su stream (stdout/stderr).
     * 8MiB counted in decoded chars; mihomoctl's JSON output is ASCII, so 1 char
     * is 1 byte and the cap is 8MiB of actual output. Output past the cap is
     * dropped and marked with [TRUNCATION_MARKER] so callers can tell the result
     * is incomplete instead of buffering an unbounded (possibly chatty) child.
     */
    internal const val MAX_OUTPUT_CHARS = 8L * 1024 * 1024

    /** Appended to a stream buffer when its output exceeds [MAX_OUTPUT_CHARS]. */
    internal const val TRUNCATION_MARKER = "\n[mioBpf: output truncated at 8MiB]"

    private val suCandidates = listOf(
        "/system/bin/su",
        "/system/xbin/su",
        "/sbin/su",
        "/debug_ramdisk/su",
        "/data/adb/ksu/bin/su",
        "/data/adb/ap/bin/su",
        "su",
    )

    /**
     * Trusted su path, cached only after a probe confirmed uid=0 through it.
     * Never written just because a process started (a launcher that starts but
     * is not authorized must not be pinned); cleared on any su failure so the
     * next attempt re-probes the candidate list.
     */
    @Volatile
    private var suPath: String? = null

    /** Path of the most recently started su process; trusted only via [commitSuPath]. */
    @Volatile
    private var startedSuPath: String? = null

    fun quote(s: String): String = "'" + s.replace("'", "'\\''") + "'"

    @Throws(IOException::class)
    private fun startSu(command: String): Process {
        val ordered = (listOfNotNull(suPath) + suCandidates).distinct()
        var last: Throwable? = null
        for (path in ordered) {
            if (path != "su" && !File(path).exists()) continue
            try {
                val proc = ProcessBuilder(path, "-c", command).start()
                // Record but do not trust: the cache is committed only once a
                // probe confirms uid=0 (see [probe]).
                startedSuPath = path
                return proc
            } catch (t: Throwable) {
                // A stale cached path that fails to start is dropped so the
                // loop (and later attempts) fall back to the full candidate list.
                suPath = null
                last = t
            }
        }
        throw IOException(last?.message ?: "su 不可用", last)
    }

    /** Trusts the last started su path; call only after uid=0 was confirmed through it. */
    private fun commitSuPath() {
        val path = startedSuPath
        if (path != null) suPath = path
    }

    /** Drops the trusted cache after a failed verification or unusable su. */
    private fun clearSuPath() {
        suPath = null
    }

    private fun closeQuietly(process: Process) {
        runCatching { process.inputStream.close() }
        runCatching { process.errorStream.close() }
        runCatching { process.outputStream.close() }
    }

    private fun joinQuietly(thread: Thread, millis: Long) {
        runCatching { thread.join(millis) }
    }

    /**
     * Drains [input] into [sink] up to [MAX_OUTPUT_CHARS] characters. Once the cap
     * is reached the stream is closed and [TRUNCATION_MARKER] is appended, so a
     * chatty child can never grow the buffers without bound. Pure JVM (no Android
     * APIs) so unit tests can cover the cap behavior.
     */
    internal fun drainStream(input: InputStream, sink: StringBuffer) {
        input.bufferedReader(Charsets.UTF_8).use { reader ->
            val chunk = CharArray(4096)
            var kept = 0L
            while (true) {
                val n = reader.read(chunk)
                if (n < 0) break
                val room = MAX_OUTPUT_CHARS - kept
                if (room <= 0) {
                    sink.append(TRUNCATION_MARKER)
                    return
                }
                val take = if (n.toLong() > room) room.toInt() else n
                sink.append(chunk, 0, take)
                kept += take
                if (take < n) {
                    // Cap filled mid-chunk: the remainder is dropped.
                    sink.append(TRUNCATION_MARKER)
                    return
                }
            }
        }
    }

    /** Copies a stream into a thread-safe buffer without blocking the caller, capped at [MAX_OUTPUT_CHARS]. */
    private fun pump(name: String, input: InputStream, sink: StringBuffer): Thread =
        Thread({
            runCatching { drainStream(input, sink) }
        }, name).apply { isDaemon = true }

    /**
     * Runs su with a real wall-clock timeout. stdout/stderr are drained
     * concurrently and stdin is written on its own thread, so neither a
     * chatty child nor a large stdin can deadlock the pipes; waitFor() is the
     * only place that decides the command timed out.
     */
    suspend fun raw(command: String, timeoutSec: Long = 30, stdin: String? = null): RawResult = withContext(Dispatchers.IO) {
        val process = try {
            startSu(command)
        } catch (t: Throwable) {
            Log.w(TAG, "su 不可用", t)
            // KernelSU / APatch deny exec of an unauthorized app with EACCES
            // (error=13 Permission denied) while the su binary does exist. Only
            // treat "no such file / cannot find su" as a missing root environment.
            val denied = generateSequence<Throwable>(t) { it.cause }.any {
                val m = it.message.orEmpty()
                m.contains("error=13") || m.contains("Permission denied", ignoreCase = true)
            }
            return@withContext RawResult(
                -1,
                "",
                "未获得 Root 授权：请在 KernelSU / APatch / Magisk 中允许 MioBPF 使用 Root",
                noSu = !denied,
                execFailed = true,
            )
        }

        val outBuffer = StringBuffer()
        val errBuffer = StringBuffer()
        val outThread = pump("miobpf-stdout", process.inputStream, outBuffer)
        val errThread = pump("miobpf-stderr", process.errorStream, errBuffer)
        val inThread = if (stdin != null) {
            Thread({
                runCatching {
                    process.outputStream.use { it.write(stdin.toByteArray(Charsets.UTF_8)) }
                }
            }, "miobpf-stdin").apply { isDaemon = true }
        } else {
            // No payload: signal EOF to the child instead of leaving a pipe open
            // that a stdin-reading command could wait on forever.
            runCatching { process.outputStream.close() }
            null
        }

        try {
            outThread.start()
            errThread.start()
            inThread?.start()

            val finished = process.waitFor(timeoutSec, TimeUnit.SECONDS)
            if (!finished) {
                process.destroy()
                if (!process.waitFor(500, TimeUnit.MILLISECONDS)) {
                    process.destroyForcibly()
                    runCatching { process.waitFor(500, TimeUnit.MILLISECONDS) }
                }
                closeQuietly(process)
                joinQuietly(outThread, 500)
                joinQuietly(errThread, 500)
                inThread?.let { joinQuietly(it, 100) }
                val stderr = errBuffer.toString().trimEnd()
                return@withContext RawResult(
                    -1,
                    outBuffer.toString(),
                    if (stderr.isBlank()) "命令执行超时" else "$stderr\n命令执行超时",
                    timedOut = true,
                )
            }

            // The process has exited, but a descendant may still hold the pipe
            // open. Drain the readers for a bounded time, then close the streams
            // so an inherited descriptor cannot hang the caller forever.
            joinQuietly(outThread, 2000)
            joinQuietly(errThread, 2000)
            inThread?.let { joinQuietly(it, 200) }
            if (outThread.isAlive || errThread.isAlive) {
                closeQuietly(process)
                joinQuietly(outThread, 500)
                joinQuietly(errThread, 500)
            }
            RawResult(process.exitValue(), outBuffer.toString(), errBuffer.toString())
        } catch (t: Throwable) {
            Log.w(TAG, "su 执行失败", t)
            runCatching { process.destroy() }
            if (!runCatching { process.waitFor(300, TimeUnit.MILLISECONDS) }.getOrDefault(false)) {
                runCatching { process.destroyForcibly() }
            }
            closeQuietly(process)
            joinQuietly(outThread, 300)
            joinQuietly(errThread, 300)
            inThread?.let { joinQuietly(it, 100) }
            val detail = errBuffer.toString().ifBlank { t.message.orEmpty() }.ifBlank { "命令执行失败" }
            RawResult(-1, outBuffer.toString(), detail, execFailed = true)
        } finally {
            closeQuietly(process)
        }
    }

    private fun parseJson(text: String): JSONObject? {
        val start = text.indexOf('{')
        val end = text.lastIndexOf('}')
        if (start < 0 || end < start) return null
        return runCatching { JSONObject(text.substring(start, end + 1)) }.getOrNull()
    }

    /**
     * Maps a non-JSON raw failure to the (code, fallback message) pair exposed
     * by [CmdResult]. Kept free of Android APIs so JVM tests can cover it.
     */
    internal fun classifyRawFailure(res: RawResult): Pair<String, String>? = when {
        res.timedOut -> "timeout" to res.stderr.ifBlank { "命令执行超时" }
        res.noSu -> "no_su" to res.stderr.ifBlank { "未获取 Root 权限" }
        res.execFailed -> "exec_failed" to res.stderr.ifBlank { "命令执行失败" }
        else -> null
    }

    suspend fun runCli(vararg args: String, timeoutSec: Long = 30, stdin: String? = null): CmdResult {
        val cmd = buildString {
            append(quote(binaryPath))
            args.forEach { append(' ').append(quote(it)) }
        }
        val res = raw(cmd, timeoutSec, stdin)
        val obj = parseJson(res.stdout)
        classifyRawFailure(res)?.let { (code, fallback) ->
            return CmdResult(false, obj, code, res.stderr.ifBlank { fallback })
        }
        if (obj == null) {
            val detail = res.stderr.ifBlank { res.stdout }.trim().take(300)
            return CmdResult(false, null, "bad_output", detail.ifBlank { "无法解析 mihomoctl 输出" })
        }
        if (!obj.optBoolean("ok", false)) {
            val err = obj.optJSONObject("error")
            return CmdResult(
                ok = false,
                json = obj,
                code = err?.optString("code", "")?.ifBlank { "cmd_failed" } ?: "cmd_failed",
                message = err?.optString("message", "")?.ifBlank { "操作失败" } ?: "操作失败",
            )
        }
        return CmdResult(true, obj, "", "")
    }

    /**
     * Layered probe with configurable timeout. Manual retry passes a larger timeout
     * (e.g. 60s) so a Magisk grant dialog has time for the user to tap Allow.
     *
     * This is the only place uid=0 is confirmed, so it is also the only place the
     * su path cache is committed: a successful root check pins the path used for
     * `id -u`, a failed check drops the cache so later attempts re-probe candidates.
     */
    suspend fun probe(timeoutSec: Long = 20): RootProbe {
        val id = raw("id -u", timeoutSec)
        val root = id.exit == 0 && id.stdout.trim() == "0"
        if (root) {
            commitSuPath()
        } else {
            clearSuPath()
        }
        if (!root) return RootProbe(root = false, module = false, suAvailable = !id.noSu)
        val bin = raw("test -x ${quote(binaryPath)} && echo yes", 15)
        return RootProbe(root = true, module = bin.stdout.trim() == "yes", suAvailable = true)
    }
}
