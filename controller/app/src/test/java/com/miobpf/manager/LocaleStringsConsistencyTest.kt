package com.miobpf.manager

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/**
 * task049: values (zh), values-en and values-ru must stay key-for-key aligned,
 * with identical format placeholders, so no locale can silently drift.
 */
class LocaleStringsConsistencyTest {

    private fun resFile(localeDir: String): File {
        val direct = File("src/main/res/$localeDir/strings.xml")
        if (direct.exists()) return direct
        var dir: File? = File(System.getProperty("user.dir"))
        while (dir != null) {
            val candidate = File(dir, "controller/app/src/main/res/$localeDir/strings.xml")
            if (candidate.exists()) return candidate
            dir = dir.parentFile
        }
        throw AssertionError("strings.xml not found for $localeDir")
    }

    private fun loadStrings(localeDir: String): Map<String, String> {
        val doc = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(resFile(localeDir))
        val nodes = doc.getElementsByTagName("string")
        val result = LinkedHashMap<String, String>()
        for (i in 0 until nodes.length) {
            val node = nodes.item(i)
            val name = node.attributes.getNamedItem("name")?.nodeValue
                ?: throw AssertionError("string without name in $localeDir")
            result[name] = node.textContent
        }
        return result
    }

    private fun placeholders(value: String): List<String> =
        Regex("%\\d+\\$[a-z]|%[a-z]").findAll(value).map { it.value }.sorted().toList()

    @Test fun ruKeysMatchZhAndEn() {
        val zh = loadStrings("values")
        val en = loadStrings("values-en")
        val ru = loadStrings("values-ru")
        assertEquals("ru key set differs from zh", zh.keys, ru.keys)
        assertEquals("ru key set differs from en", en.keys, ru.keys)
    }

    @Test fun ruPlaceholdersMatchEn() {
        val en = loadStrings("values-en")
        val ru = loadStrings("values-ru")
        for (key in en.keys) {
            assertEquals(
                "placeholders differ for $key",
                placeholders(en.getValue(key)),
                placeholders(ru.getValue(key)),
            )
        }
    }

    @Test fun ruValuesAreNonEmpty() {
        for ((key, value) in loadStrings("values-ru")) {
            assertTrue("$key is empty", value.isNotBlank())
        }
    }
}