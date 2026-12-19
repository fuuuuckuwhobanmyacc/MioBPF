package com.miobpf.manager

import com.miobpf.manager.core.AppPolicyEntry
import com.miobpf.manager.core.AppsPolicy
import com.miobpf.manager.core.AppsPolicyDraft
import com.miobpf.manager.core.editableDraft
import com.miobpf.manager.core.removeUnresolved
import com.miobpf.manager.core.toggleUserApp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AppsPolicyDraftTest {
    private val confirmed = AppsPolicy(
        mode = "blacklist",
        revision = "rev1",
        entries = listOf(
            AppPolicyEntry(line = 4, userId = 0, packageName = "test.one", mode = "bypass", resolved = true),
            AppPolicyEntry(line = 5, userId = 0, packageName = "test.two", mode = "proxy", resolved = true),
        ),
    )

    @Test fun togglePreservesTheOtherListAndItsMetadata() {
        val draft = confirmed.editableDraft().toggleUserApp("test.two")
        assertEquals("blacklist", draft.mode)
        assertEquals(setOf("0:test.one|bypass", "0:test.two|proxy", "0:test.two|bypass"), draft.signatureForTest())
        assertFalse(draft.samePolicy(confirmed))
    }

    @Test fun togglingTwiceReturnsToConfirmed() {
        val draft = confirmed.editableDraft()
            .toggleUserApp("test.one")
            .toggleUserApp("test.one")
        assertTrue(draft.samePolicy(confirmed))
    }

    @Test fun switchingModeAndOffKeepsBothLists() {
        val draft = confirmed.editableDraft()
        val whitelist = draft.copy(mode = "whitelist")
        val off = draft.copy(mode = "off")
        assertEquals(2, whitelist.entries.size)
        assertEquals(2, off.entries.size)
        assertFalse(whitelist.samePolicy(confirmed))
        assertEquals(setOf("0:test.one|bypass", "0:test.two|proxy"), off.signatureForTest())
    }

    @Test fun removeUnresolvedRemovesBothListsForThatKey() {
        val withBoth = AppsPolicyDraft(
            mode = "off",
            entries = listOf(
                AppPolicyEntry(userId = 10, packageName = "gone.pkg", mode = "proxy"),
                AppPolicyEntry(userId = 10, packageName = "gone.pkg", mode = "bypass"),
                AppPolicyEntry(userId = 0, packageName = "stay.pkg", mode = "proxy"),
            ),
        )
        val result = withBoth.removeUnresolved(setOf("10:gone.pkg"))
        assertEquals(listOf("0:stay.pkg|proxy"), result.signatureForTest().toList())
    }

    @Test fun samePolicyComparesSetsNotOrderOrMetadata() {
        val reordered = confirmed.copy(
            entries = listOf(
                AppPolicyEntry(line = 99, userId = 0, packageName = "test.two", mode = "proxy"),
                AppPolicyEntry(line = 1, userId = 0, packageName = "test.one", mode = "bypass"),
            ),
        )
        assertTrue(confirmed.editableDraft().samePolicy(reordered))
        assertFalse(confirmed.editableDraft().copy(mode = "off").samePolicy(confirmed))
    }

    private fun AppsPolicyDraft.signatureForTest(): Set<String> =
        entries.map { "${it.userId}:${it.packageName}|${it.mode}" }.toSet()
}
