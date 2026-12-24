package com.miobpf.manager

import com.miobpf.manager.core.RootShell
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream

/**
 * Unit tests for the su stream output cap (RootShell.drainStream). The cap keeps a
 * chatty child from growing the stdout/stderr buffers without bound and marks the
 * result as truncated. Pure JVM: no Android APIs involved.
 */
class RootShellOutputCapTest {

    private fun asciiStream(chars: Int): ByteArrayInputStream {
        val data = ByteArray(chars) { 'a'.code.toByte() }
        return ByteArrayInputStream(data)
    }

    @Test fun shortOutputPassesThroughUnmarked() {
        val sink = StringBuffer()
        RootShell.drainStream(ByteArrayInputStream("hello".toByteArray()), sink)
        assertEquals("hello", sink.toString())
        assertFalse(sink.toString().contains(RootShell.TRUNCATION_MARKER))
    }

    @Test fun outputExactlyAtCapIsNotTruncated() {
        val sink = StringBuffer()
        RootShell.drainStream(asciiStream(RootShell.MAX_OUTPUT_CHARS.toInt()), sink)
        assertEquals(RootShell.MAX_OUTPUT_CHARS.toInt(), sink.length)
        assertFalse(sink.toString().contains(RootShell.TRUNCATION_MARKER))
    }

    @Test fun outputOverCapIsTruncatedAndMarked() {
        val sink = StringBuffer()
        // Cap + a whole extra chunk: the cap fills mid-stream, remainder dropped.
        RootShell.drainStream(asciiStream(RootShell.MAX_OUTPUT_CHARS.toInt() + 4096), sink)
        assertEquals(RootShell.MAX_OUTPUT_CHARS + RootShell.TRUNCATION_MARKER.length, sink.length.toLong())
        assertTrue(sink.toString().endsWith(RootShell.TRUNCATION_MARKER))
    }

    @Test fun outputOverCapBySmallAmountIsTruncatedAndMarked() {
        val sink = StringBuffer()
        // Cap + 100 chars: exercises the partial-chunk fill path (take < n).
        RootShell.drainStream(asciiStream(RootShell.MAX_OUTPUT_CHARS.toInt() + 100), sink)
        assertEquals(RootShell.MAX_OUTPUT_CHARS + RootShell.TRUNCATION_MARKER.length, sink.length.toLong())
        assertTrue(sink.toString().endsWith(RootShell.TRUNCATION_MARKER))
    }
}