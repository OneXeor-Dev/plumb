package lib.ds

import androidx.compose.material3.Typography
import androidx.compose.runtime.Composable
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

@Composable
internal fun AppTypography(): Typography {
    return Typography(
        headlineSmall = TextStyle(fontSize = 24.sp, lineHeight = 32.sp, fontWeight = FontWeight.Medium),
        bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.Normal),
    )
}

/** headlineSmall in Bold with a 30 line height. */
val Typography.headlineSmallBold: TextStyle
    get() = headlineSmall.copy(fontWeight = FontWeight.Bold, lineHeight = 30.sp)
