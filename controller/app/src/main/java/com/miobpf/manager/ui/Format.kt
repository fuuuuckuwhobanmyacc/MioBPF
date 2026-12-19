package com.miobpf.manager.ui

import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

/** Human-readable byte size (binary units). */
fun formatBytes(bytes: Long): String {
    if (bytes <= 0) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var index = 0
    while (value >= 1024 && index < units.lastIndex) {
        value /= 1024
        index++
    }
    return if (index == 0) "$bytes B" else String.format(Locale.US, "%.2f %s", value, units[index])
}

/** Compact transfer rate. */
fun formatRate(bytesPerSecond: Long): String = "${formatBytes(bytesPerSecond)}/s"

/** Uptime like 1d 2h 3m / 2h 3m / 3m. */
fun formatUptime(seconds: Long): String {
    if (seconds <= 0) return "0s"
    val d = seconds / 86400
    val h = (seconds % 86400) / 3600
    val m = (seconds % 3600) / 60
    if (d == 0L && h == 0L && m == 0L) return "${seconds}s"
    return buildString {
        if (d > 0) append("${d}d ")
        if (h > 0) append("${h}h ")
        if (d == 0L) append("${m}m")
    }.trim()
}

/** Epoch millis -> yyyy-MM-dd HH:mm in local timezone. */
fun formatTimestamp(ts: Long): String {
    if (ts <= 0) return "—"
    val millis = if (ts < 1_000_000_000_000L) ts * 1000 else ts
    return SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault()).format(Date(millis))
}

/** RFC3339 string (from mihomoctl JSON) or epoch seconds -> yyyy-MM-dd HH:mm. */
fun formatIso(value: String): String {
    if (value.isBlank()) return "—"
    value.trim().toLongOrNull()?.let { return formatTimestamp(it) }
    val patterns = listOf(
        "yyyy-MM-dd'T'HH:mm:ss'Z'",
        "yyyy-MM-dd'T'HH:mm:ssXXX",
        "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
    )
    for (p in patterns) {
        runCatching {
            val fmt = SimpleDateFormat(p, Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }
            val d = fmt.parse(value) ?: return@runCatching
            return SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault()).format(d)
        }
    }
    return value
}

fun parseIsoMillis(value: String): Long {
    if (value.isBlank()) return 0
    value.trim().toLongOrNull()?.let { return if (it < 1_000_000_000_000L) it * 1000 else it }
    val patterns = listOf(
        "yyyy-MM-dd'T'HH:mm:ss'Z'",
        "yyyy-MM-dd'T'HH:mm:ssXXX",
        "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
    )
    for (p in patterns) {
        runCatching {
            val fmt = SimpleDateFormat(p, Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }
            fmt.parse(value)?.let { return it.time }
        }
    }
    return 0
}

/** Expire timestamp (seconds or millis) -> yyyy-MM-dd, null when unset. */
fun formatExpire(ts: Long): String? {
    if (ts <= 0) return null
    val millis = if (ts < 1_000_000_000_000L) ts * 1000 else ts
    return SimpleDateFormat("yyyy-MM-dd", Locale.getDefault()).format(Date(millis))
}

/** Days until expire (floor), or negative when already expired. */
fun daysUntil(expireSeconds: Long, nowMillis: Long = System.currentTimeMillis()): Long {
    if (expireSeconds <= 0) return 0
    val expireMillis = if (expireSeconds < 1_000_000_000_000L) expireSeconds * 1000 else expireSeconds
    val diff = expireMillis - nowMillis
    return diff / 86_400_000L
}

fun shortSha(sha: String, n: Int = 12): String = if (sha.length > n) sha.take(n) else sha

fun formatPercent(part: Long, total: Long): String {
    if (total <= 0) return "—"
    return String.format(Locale.US, "%.1f%%", part * 100.0 / total)
}

/** Logs UI only: newest line first, blank lines dropped; raw log text/files stay chronological. */
fun formatLogsNewestFirst(raw: String): String {
    if (raw.isBlank()) return ""
    return raw.lines().filter { it.isNotBlank() }.asReversed().joinToString("\n")
}

/**
 * Service logs UI only: newest block first. A multi-line JSON object (as written by
 * run_logged) stays one block with its internal order intact; every other non-blank
 * line is its own block. Raw log text/files stay chronological.
 */
fun formatServiceLogsNewestFirst(raw: String): String {
    if (raw.isBlank()) return ""
    val blocks = mutableListOf<String>()
    val json = mutableListOf<String>()
    for (line in raw.lines()) {
        if (json.isNotEmpty()) {
            if (line.isNotBlank()) json.add(line)
            if (line.trimEnd() == "}") {
                blocks.add(json.joinToString("\n"))
                json.clear()
            }
        } else if (line.isNotBlank()) {
            if (line.trimEnd() == "{") json.add(line) else blocks.add(line)
        }
    }
    if (json.isNotEmpty()) blocks.add(json.joinToString("\n"))
    return blocks.asReversed().joinToString("\n")
}
