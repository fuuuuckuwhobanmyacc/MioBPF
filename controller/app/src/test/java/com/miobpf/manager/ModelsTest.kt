package com.miobpf.manager

import com.miobpf.manager.core.ServiceStatus
import com.miobpf.manager.core.UserInfo
import com.miobpf.manager.core.RootShell
import com.miobpf.manager.core.NodeInfo
import com.miobpf.manager.core.NodesData
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.core.activeSubscriptionFor
import com.miobpf.manager.core.nodeDisplayName
import com.miobpf.manager.core.smartGroupName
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

    @Test fun smartGroupAndPrefixedNodeResolveSubscription() {
        val subs = listOf(SubInfo(name = "甲"), SubInfo(name = "乙"))
        val nodes = NodesData(
            nodes = mapOf(
                "[乙] HK 01" to NodeInfo(name = "[乙] HK 01", provider = "乙", displayName = "HK 01", type = "ss"),
                "[乙] 剩余流量" to NodeInfo(name = "[乙] 剩余流量", provider = "乙", displayName = "剩余流量", excluded = true),
            )
        )
        assertEquals("乙", activeSubscriptionFor(smartGroupName("乙"), nodes, subs))
        assertEquals("乙", activeSubscriptionFor("[乙] HK 01", nodes, subs))
        assertNull(activeSubscriptionFor("DIRECT", nodes, subs))
        assertNull(activeSubscriptionFor("Smart · 不存在", nodes, subs))
        assertEquals("HK 01", nodeDisplayName(nodes.nodes["[乙] HK 01"]!!))
        assertEquals(listOf("HK 01"), nodes.providerNodes("乙").map { nodeDisplayName(it) })
    }
}
