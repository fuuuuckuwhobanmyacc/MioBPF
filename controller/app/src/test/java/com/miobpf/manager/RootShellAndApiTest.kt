package com.miobpf.manager

import com.miobpf.manager.core.MihomoApi
import com.miobpf.manager.core.RootShell
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class RootShellAndApiTest {
    private fun raw(
        exit: Int = -1,
        stdout: String = "",
        stderr: String = "",
        noSu: Boolean = false,
        timedOut: Boolean = false,
        execFailed: Boolean = false,
    ) = RootShell.RawResult(exit, stdout, stderr, noSu = noSu, timedOut = timedOut, execFailed = execFailed)

    @Test fun rawFailuresAreNotAllReportedAsNoSu() {
        assertEquals("timeout" to "命令执行超时", RootShell.classifyRawFailure(raw(timedOut = true)))
        assertEquals("no_su" to "未获取 Root 权限", RootShell.classifyRawFailure(raw(noSu = true)))
        assertEquals("exec_failed" to "命令执行失败", RootShell.classifyRawFailure(raw(execFailed = true)))
        assertNull(RootShell.classifyRawFailure(raw(exit = 1, stdout = "{\"ok\":false}")))
        // stderr, when present, is the more useful message for the same code.
        assertEquals("timeout" to "took too long", RootShell.classifyRawFailure(raw(stderr = "took too long", timedOut = true)))
    }

    @Test fun secretParsingHandlesPlainAndQuotedYamlScalars() {
        assertEquals("abc123", MihomoApi.extractSecret("external-controller: 127.0.0.1:9090\nsecret: abc123 # comment\n"))
        assertEquals("abc123", MihomoApi.extractSecret("secret: 'abc123'\n"))
        assertEquals("a b#c", MihomoApi.extractSecret("secret: \"a b#c\"\n"))
        assertEquals("x#y", MihomoApi.extractSecret("secret: 'x#y'\n"))
        assertNull(MihomoApi.extractSecret("secret: ''\n"))
        assertNull(MihomoApi.extractSecret("secret # missing value\n"))
    }
}
