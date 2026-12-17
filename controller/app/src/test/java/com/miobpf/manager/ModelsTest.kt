package com.miobpf.manager

import com.miobpf.manager.core.ServiceStatus
import com.miobpf.manager.core.UserInfo
import com.miobpf.manager.core.RootShell
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ModelsTest {
    @Test fun tileConfirmedOnlyOnStableStates() {
        assertEquals(true, ServiceStatus(running = true, reachable = true, pid = 10).tileConfirmed)
        assertNull(ServiceStatus(running = true, reachable = false, pid = 10).tileConfirmed)
        assertEquals(false, ServiceStatus(running = false, reachable = false, pid = 0).tileConfirmed)
        assertNull(ServiceStatus(running = false, reachable = false, pid = 42).tileConfirmed)
    }

    @Test fun userInfoUsed() {
        assertEquals(300L, UserInfo(upload = 100, download = 200, total = 1000, expire = 1).used)
    }

    @Test fun shellQuoteEscapesSingleQuotes() {
        assertEquals("'abc'", RootShell.quote("abc"))
        assertEquals("'a'\\''b'", RootShell.quote("a'b"))
        assertEquals("'节点 01'", RootShell.quote("节点 01"))
    }
}
