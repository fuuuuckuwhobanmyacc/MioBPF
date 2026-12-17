package com.miobpf.manager.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import top.yukonga.miuix.kmp.squircle.LocalSquircleEnabled
import top.yukonga.miuix.kmp.theme.ColorSchemeMode
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.ThemeColorSpec
import top.yukonga.miuix.kmp.theme.ThemePaletteStyle
import top.yukonga.miuix.kmp.theme.ThemeController as MiuixThemeController

/** Whether texture blur is allowed (falls back to solid surfaces when false). */
val LocalEnableBlur = staticCompositionLocalOf { true }

const val THEME_SYSTEM = "system"
const val THEME_LIGHT = "light"
const val THEME_DARK = "dark"

/** Miuix OS4 Glass style root: cyan key color, Monet dynamic colors, optional dark override. */
@Composable
fun MioBpfTheme(darkMode: String = THEME_SYSTEM, content: @Composable () -> Unit) {
    val dark = when (darkMode) {
        THEME_DARK -> true
        THEME_LIGHT -> false
        else -> isSystemInDarkTheme()
    }
    val controller = MiuixThemeController(
        if (dark) ColorSchemeMode.MonetDark else ColorSchemeMode.MonetLight,
        keyColor = Color(0xFF00BCD4),
        isDark = dark,
        paletteStyle = ThemePaletteStyle.TonalSpot,
        colorSpec = ThemeColorSpec.Spec2025,
    )
    MiuixTheme(controller = controller) {
        CompositionLocalProvider(
            LocalSquircleEnabled provides true,
            LocalEnableBlur provides true,
            content = content,
        )
    }
}
