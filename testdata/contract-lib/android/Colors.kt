package lib.ds

import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color

internal fun appColorScheme() = LightColors

private val LightColors =
    lightColorScheme(
        primary = Color(0xFF55710F),
        onSurface = Color(0xFF0F0F0F),
        onSurfaceVariant = Color(0xFF343A3B),
        surfaceContainerLow = Color(0xFFF4F5F6),
    )

internal fun brandColorScheme() =
    appColorScheme().copy(
        primary = Color(0xFF8C5ECE),
    )
