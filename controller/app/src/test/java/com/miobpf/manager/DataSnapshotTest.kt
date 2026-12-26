package com.miobpf.manager

import com.miobpf.manager.core.ColdStartSnapshot
import com.miobpf.manager.core.GroupInfo
import com.miobpf.manager.core.NodeInfo
import com.miobpf.manager.core.NodesData
import com.miobpf.manager.core.SnapshotCodec
import com.miobpf.manager.core.SnapshotStorage
import com.miobpf.manager.core.SnapshotStore
import com.miobpf.manager.core.SubInfo
import com.miobpf.manager.core.UserInfo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Pure-JVM tests for the cold-start snapshot codec/store (no Android deps,
 * matching the offline junit-only test classpath).
 */
class DataSnapshotTest {

    private class FakeStorage : SnapshotStorage {
        var data: String? = null
        override fun read(): String? = data
        override fun write(data: String) {
            this.data = data
        }
    }

    private val sample = ColdStartSnapshot(
        subs = listOf(
            SubInfo(
                name = "甲 \"q\" \\ b\nnewline\ttab\u001Fsep",
                profileTitle = "Profile 甲",
                sourceType = "url",
                url = "https://sub.example.com/link?token=a=b&x=1#frag",
                updateMode = "proxy",
                lastUpdateMode = "direct",
                autoUpdate = true,
                updateIntervalHours = 72,
                filter = "game",
                excludeFilter = "广告|ads",
                headersFile = "/data/local/tmp/miobpf/headers/jia.json",
                nodeCount = 42,
                lastUpdated = "2026-12-26 08:00",
                addedAt = "2026-12-01 10:00",
                lastStatus = "ok",
                lastError = "",
                userInfo = UserInfo(upload = 1024, download = 2048, total = 10_000, expire = 1_893_456_000),
            ),
            SubInfo(name = "乙", nodeCount = 0, lastStatus = "error", lastError = "timeout"),
        ),
        nodes = NodesData(
            groups = listOf(
                GroupInfo(
                    name = "PROXY",
                    type = "Selector",
                    defaultSelected = "Smart · 甲",
                    hidden = false,
                    members = listOf("Smart · 甲", "DIRECT", "[甲] HK\t01"),
                ),
                GroupInfo(name = "Smart · 甲", type = "Smart", members = listOf("[甲] HK 01", "[甲] HK 02")),
            ),
            nodes = linkedMapOf(
                "[甲] HK 01" to NodeInfo(name = "[甲] HK 01", type = "ss", provider = "甲", displayName = "HK 01"),
                "[甲] HK 02" to NodeInfo(name = "[甲] HK 02", type = "ss", provider = "甲", displayName = "HK 02", excluded = true),
            ),
        ),
        proxyNow = "Smart · 甲",
        savedAt = 1_893_000_000_000,
    )

    @Test fun codecRoundTripsSubsNodesAndSpecialCharacters() {
        val text = SnapshotCodec.encode(sample)
        assertEquals(sample, SnapshotCodec.decode(text))
    }

    @Test fun codecRoundTripsMinimalSubAndEmptySnapshot() {
        val minimal = ColdStartSnapshot(subs = listOf(SubInfo(name = "甲")))
        val decodedMinimal = SnapshotCodec.decode(SnapshotCodec.encode(minimal))
        assertEquals(minimal, decodedMinimal)
        assertNull(decodedMinimal!!.subs[0].userInfo)

        val empty = ColdStartSnapshot()
        assertEquals(empty, SnapshotCodec.decode(SnapshotCodec.encode(empty)))
        assertFalse(empty.hasData)
        assertTrue(sample.hasData)
        assertTrue(ColdStartSnapshot(nodes = NodesData(groups = listOf(GroupInfo(name = "PROXY")))).hasData)
    }

    @Test fun codecIgnoresUnknownKeys() {
        val decoded = SnapshotCodec.decode("MIOBPF-SNAP 1\nt=5\np=\nS\tn=甲\tzz=1\n")
        assertEquals(ColdStartSnapshot(subs = listOf(SubInfo(name = "甲")), savedAt = 5), decoded)
    }

    @Test fun codecRejectsGarbageStaleVersionAndMalformedRecords() {
        assertNull(SnapshotCodec.decode(""))
        assertNull(SnapshotCodec.decode("garbage"))
        assertNull(SnapshotCodec.decode(SnapshotCodec.encode(sample).replaceFirst("MIOBPF-SNAP 1", "MIOBPF-SNAP 2")))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=abc"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\np=\\"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS\tn="))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS\tnokey"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nZ\tn=x"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS\tn=x\tnc=abc"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS\tn=x\tui=1/2/3"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nS\tn=x\tpt=\\"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nG\tn=g\th=2"))
        assertNull(SnapshotCodec.decode("MIOBPF-SNAP 1\nt=1\nN\tn=\tty=ss"))
    }

    @Test fun storeRoundTripsAndTreatsMissingOrCorruptAsNoSnapshot() {
        val storage = FakeStorage()
        val store = SnapshotStore(storage)
        assertNull(store.load())
        store.save(sample)
        assertEquals(sample, store.load())
        storage.data = "not-a-snapshot"
        assertNull(store.load())
    }
}