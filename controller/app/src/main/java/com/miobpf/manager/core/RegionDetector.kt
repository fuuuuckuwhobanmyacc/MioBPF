package com.miobpf.manager.core

import android.content.Context
import android.telephony.TelephonyManager
import java.util.Locale

/**
 * Best-effort direct-connect region detection (task #047) from the SIM country
 * and the device locale. Used only as an informational hint on the rules screen
 * when no region has been selected; it never changes behavior on its own (the
 * region is set at install time or via `mihomoctl rules region set`).
 *
 * Timezone is intentionally not used: IANA timezone ids carry a city, not a
 * country, so they cannot be mapped to a region code without a lookup table.
 * SIM/locale ISO country codes are returned as-is (lowercase 2-letter), which
 * the CLI accepts for any country, not just the presets.
 */
object RegionDetector {
    fun detect(context: Context): String {
        val fromSim = runCatching {
            val tm = context.getSystemService(Context.TELEPHONY_SERVICE) as? TelephonyManager
            iso2(tm?.simCountryIso).ifEmpty { iso2(tm?.networkCountryIso) }
        }.getOrDefault("")
        if (fromSim.isNotEmpty()) return fromSim
        return iso2(Locale.getDefault().country)
    }

    private fun iso2(raw: String?): String {
        val s = raw?.trim()?.lowercase() ?: ""
        return if (s.length == 2 && s.all { it in 'a'..'z' }) s else ""
    }
}