package com.miobpf.manager

import com.miobpf.manager.core.RuleFileInfo
import com.miobpf.manager.core.filterRulesByRegion
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Task #047 fix: the rules screen shows only the active region's rule-sets.
 * [filterRulesByRegion] keeps the files whose name is in the effective region's
 * provider list (cn default when none selected); an empty list keeps everything.
 */
class RegionFilterTest {

    private fun f(name: String) = RuleFileInfo(name = name)

    @Test
    fun emptyProvidersKeepsAllFiles() {
        val files = listOf(f("cn_ip"), f("ru_whitelist_ip"))
        assertEquals(files, filterRulesByRegion(files, emptyList()))
    }

    @Test
    fun selectedRegionHidesOtherRegionFiles() {
        val files = listOf(f("cn_ip"), f("cn_domain"), f("ru_whitelist_ip"), f("ru_whitelist_domain"))
        val shown = filterRulesByRegion(files, listOf("ru_whitelist_ip", "ru_whitelist_domain"))
        assertEquals(listOf("ru_whitelist_ip", "ru_whitelist_domain"), shown.map { it.name })
    }

    @Test
    fun cnDefaultShowsOnlyCnFiles() {
        val files = listOf(f("cn_ip"), f("cn_domain"), f("ru_whitelist_ip"))
        val shown = filterRulesByRegion(files, listOf("cn_ip", "cn_domain"))
        assertEquals(listOf("cn_ip", "cn_domain"), shown.map { it.name })
    }
}