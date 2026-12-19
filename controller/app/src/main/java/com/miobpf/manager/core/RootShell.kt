package com.miobpf.manager.core

import android.util.Log
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.io.IOException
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

    private val suCandidates = listOf(
        "/system/bin/su",
        "/system/xbin/su",
        "/sbin/su",
        "/debug_ramdisk/su",
        "/data/adb/ksu/bin/su",
        "/data/adb/ap/bin/su",
        "su",
    )

    @Volatile
    private var suPath: String? = null

    fun quote(s: String): String = "'" + s.replace("'", "'\\''") + "'"

    @Throws(IOException::class)
    private fun startSu(command: String): Process {
        val ordered = (listOfNotNull(suPath) + suCandidates).distinct()
        var last: Throwable? = null
        for (path in ordered) {
            if (path != "su" && !File(path).exists()) continue
            try {
                val proc = ProcessBuilder(path, "-c", command).start()
                suPath = path
                return proc
            } catch (t: Throwable) {
                last = t
            }
        }
        throw IOException(last?.message ?: "su 不可用", last)
    }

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
            )
        }
        try {
            if (stdin != null) {
                runCatching { process.outputStream.use { it.write(stdin.toByteArray(Charsets.UTF_8)) } }
            }
            val errBuffer = StringBuilder()
            val errThread = Thread {
                runCatching {
                    process.errorStream.bufferedReader().forEachLine { errBuffer.appendLine(it) }
                }
            }
            errThread.start()
            val stdout = process.inputStream.bufferedReader().readText()
            val finished = process.waitFor(timeoutSec, TimeUnit.SECONDS)
            if (!finished) {
                process.destroy()
                errThread.join(300)
                return@withContext RawResult(-1, stdout, "命令执行超时")
            }
            errThread.join(500)
            RawResult(process.exitValue(), stdout, errBuffer.toString())
        } catch (t: Throwable) {
            Log.w(TAG, "su 执行失败", t)
            RawResult(-1, "", "未获得 Root 授权：请在 KernelSU / APatch / Magisk 中允许 MioBPF 使用 Root")
        }
    }

    private fun parseJson(text: String): JSONObject? {
        val start = text.indexOf('{')
        val end = text.lastIndexOf('}')
        if (start < 0 || end < start) return null
        return runCatching { JSONObject(text.substring(start, end + 1)) }.getOrNull()
    }

    suspend fun runCli(vararg args: String, timeoutSec: Long = 30, stdin: String? = null): CmdResult {
        val cmd = buildString {
            append(quote(binaryPath))
            args.forEach { append(' ').append(quote(it)) }
        }
        val res = raw(cmd, timeoutSec, stdin)
        val obj = parseJson(res.stdout)
        if (obj == null) {
            if (res.exit == -1) {
                return CmdResult(false, null, "no_su", res.stderr.ifBlank { "未获取 Root 权限" })
            }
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
     */
    suspend fun probe(timeoutSec: Long = 20): RootProbe {
        val id = raw("id -u", timeoutSec)
        val root = id.exit == 0 && id.stdout.trim() == "0"
        if (!root) return RootProbe(root = false, module = false, suAvailable = !id.noSu)
        val bin = raw("test -x ${quote(binaryPath)} && echo yes", 15)
        return RootProbe(root = true, module = bin.stdout.trim() == "yes", suAvailable = true)
    }
}
