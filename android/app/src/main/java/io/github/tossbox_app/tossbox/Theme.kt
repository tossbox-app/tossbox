package io.github.tossbox_app.tossbox

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

// Cores da marca (brand/fonte/gerar-icones.py, tema azul) e do app de computador.
object Brand {
    val Top = Color(0xFF45A8FF)
    val Base = Color(0xFF1A5BE8)
    val Ok = Color(0xFF2FB36B)
    val Danger = Color(0xFFE0453A)
}

private val Light = lightColorScheme(
    primary = Brand.Base,
    onPrimary = Color.White,
    primaryContainer = Color(0xFFDDEBFF),
    onPrimaryContainer = Color(0xFF0B2E7A),
    secondary = Brand.Top,
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFE3EEFF),
    onSecondaryContainer = Color(0xFF0B2E7A),
    background = Color(0xFFF5F5F7),
    onBackground = Color(0xFF1D1D1F),
    surface = Color(0xFFF5F5F7),
    onSurface = Color(0xFF1D1D1F),
    surfaceVariant = Color(0xFFE9E9EE),
    onSurfaceVariant = Color(0xFF6E6E73),
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color.White,
    surfaceContainer = Color.White,
    surfaceContainerHigh = Color(0xFFF2F4F8),
    surfaceContainerHighest = Color(0xFFE9ECF2),
    outline = Color(0xFFC7C7CC),
    outlineVariant = Color(0xFFE2E2E7),
    error = Brand.Danger,
)

private val Dark = darkColorScheme(
    primary = Color(0xFF6BB6FF),
    onPrimary = Color(0xFF00264F),
    primaryContainer = Color(0xFF173E8C),
    onPrimaryContainer = Color(0xFFDDEBFF),
    secondary = Brand.Top,
    onSecondary = Color(0xFF00264F),
    secondaryContainer = Color(0xFF213456),
    onSecondaryContainer = Color(0xFFDDEBFF),
    background = Color(0xFF1C1C1E),
    onBackground = Color(0xFFF5F5F7),
    surface = Color(0xFF1C1C1E),
    onSurface = Color(0xFFF5F5F7),
    surfaceVariant = Color(0xFF3A3A3D),
    onSurfaceVariant = Color(0xFFA1A1A8),
    surfaceContainerLowest = Color(0xFF242426),
    surfaceContainerLow = Color(0xFF2C2C2E),
    surfaceContainer = Color(0xFF2C2C2E),
    surfaceContainerHigh = Color(0xFF353539),
    surfaceContainerHighest = Color(0xFF3D3D42),
    outline = Color(0xFF5A5A60),
    outlineVariant = Color(0xFF3A3A3D),
    error = Color(0xFFFF6B5E),
)

@Composable
fun TossboxTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = if (dark) Dark else Light, content = content)
}
