package com.miobpf.manager.feature.settings

import org.junit.Assert.assertEquals
import org.junit.Test

class CoreRowWarningsTest {
    @Test
    fun healthyRunningCoreHasNoWarning() {
        assertEquals(
            emptyList<CoreRowWarning>(),
            coreRowWarnings(running = true, reachable = true, coreLoaded = true, matchesPin = true),
        )
    }

    @Test
    fun stoppedCoreDoesNotWarnApiUnreachable() {
        assertEquals(
            emptyList<CoreRowWarning>(),
            coreRowWarnings(running = false, reachable = false, coreLoaded = true, matchesPin = true),
        )
    }

    @Test
    fun runningUnreachableCoreWarnsApi() {
        assertEquals(
            listOf(CoreRowWarning.ApiUnreachable),
            coreRowWarnings(running = true, reachable = false, coreLoaded = true, matchesPin = true),
        )
    }

    @Test
    fun pinMismatchWarnsEvenWhenStopped() {
        assertEquals(
            listOf(CoreRowWarning.PinMismatch),
            coreRowWarnings(running = false, reachable = false, coreLoaded = true, matchesPin = false),
        )
    }

    @Test
    fun unloadedCoreDoesNotReportPinMismatch() {
        assertEquals(
            emptyList<CoreRowWarning>(),
            coreRowWarnings(running = false, reachable = false, coreLoaded = false, matchesPin = false),
        )
    }

    @Test
    fun bothAbnormalStatesAreReportedTogether() {
        assertEquals(
            listOf(CoreRowWarning.PinMismatch, CoreRowWarning.ApiUnreachable),
            coreRowWarnings(running = true, reachable = false, coreLoaded = true, matchesPin = false),
        )
    }
}
