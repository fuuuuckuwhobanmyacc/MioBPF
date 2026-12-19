package com.miobpf.manager

import com.miobpf.manager.ui.daysUntil
import com.miobpf.manager.ui.formatBytes
import com.miobpf.manager.ui.formatExpire
import com.miobpf.manager.ui.formatIso
import com.miobpf.manager.ui.formatLogsNewestFirst
import com.miobpf.manager.ui.formatPercent
import com.miobpf.manager.ui.formatServiceLogsNewestFirst
import com.miobpf.manager.ui.formatUptime
import com.miobpf.manager.ui.shortSha
import org.junit.Assert.assertEquals
import org.junit.Test

class FormatTest {
    @Test fun bytes() {
        assertEquals("0 B", formatBytes(0))
        assertEquals("1.00 KB", formatBytes(1024))
        assertEquals("20.49 GB", formatBytes(22_000_000_000L))
    }

    @Test fun uptime() {
        assertEquals("0s", formatUptime(0))
        assertEquals("3m", formatUptime(180))
        assertEquals("2h 3m", formatUptime(2 * 3600 + 3 * 60))
        assertEquals("1d 2h", formatUptime(86400 + 2 * 3600))
    }

    @Test fun daysUntilFloors() {
        val now = 1_800_000_000_000L
        val in27Days = (now + 27L * 86_400_000L + 3600_000L) / 1000
        assertEquals(27L, daysUntil(in27Days, now))
        assertEquals(-1L, daysUntil((now - 86_400_000L) / 1000, now))
        assertEquals(0L, daysUntil(0, now))
    }

    @Test fun percentAndSha() {
        assertEquals("44.0%", formatPercent(22, 50))
        assertEquals("—", formatPercent(1, 0))
        assertEquals("d4057220d977", shortSha("d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19"))
    }

    @Test fun isoAndExpire() {
        assertEquals("—", formatIso(""))
        assertEquals("2026-12-18 04:38", formatIso("2026-12-17T20:38:13Z").take(16))
        val e = formatExpire(1799910981)
        assertEquals(true, e != null && e.startsWith("2027-01-14"))
    }

    @Test fun logDisplayNewestFirst() {
        assertEquals("", formatLogsNewestFirst(""))
        assertEquals("", formatLogsNewestFirst(" \n\t\n"))
        assertEquals("only line", formatLogsNewestFirst("only line\n"))
        assertEquals("new\nold", formatLogsNewestFirst("old\nnew\n"))
        assertEquals("new\nold", formatLogsNewestFirst("old\n\n \nnew\r\n"))
        assertEquals("3\n2\n1", formatLogsNewestFirst("1\r\n2\r3\n"))
    }

    @Test fun serviceLogDisplayKeepsJsonBlocksIntact() {
        assertEquals("", formatServiceLogsNewestFirst(""))
        assertEquals("", formatServiceLogsNewestFirst(" \n\t\n"))
        val raw = "{\n  \"ok\": true,\n  \"nested\": {\n    \"a\": 1\n  }\n}\n" +
            "2026-12-19 12:31:25 boot\n" +
            "\n" +
            "{\n  \"running\": true,\n  \"pid\": 7\n}\n" +
            "2026-12-19 12:32:00 stop\n" +
            "dns-guard: disabled\n"
        val expected = "dns-guard: disabled\n" +
            "2026-12-19 12:32:00 stop\n" +
            "{\n  \"running\": true,\n  \"pid\": 7\n}\n" +
            "2026-12-19 12:31:25 boot\n" +
            "{\n  \"ok\": true,\n  \"nested\": {\n    \"a\": 1\n  }\n}"
        assertEquals(expected, formatServiceLogsNewestFirst(raw))
        assertEquals("2026-12-19 12:31:25 boot\n{\n  \"state\": \"disabled\"\n}",
            formatServiceLogsNewestFirst("{\n  \"state\": \"disabled\"\n}\n2026-12-19 12:31:25 boot\n"))
        assertEquals("{\n  \"truncated\": true",
            formatServiceLogsNewestFirst("{\n  \"truncated\": true\n"))
    }
}
