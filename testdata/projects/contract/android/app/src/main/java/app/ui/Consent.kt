package app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.ui.unit.dp
import lib.ds.CheckboxWithText
import lib.ds.Spacing

/** Icon sizes of the app; a length whose name says nothing about spacing. */
object AppIconSize {
    val sm = 20.dp
    val md = 24.dp
}

@Composable
fun Consent() {
    Column(verticalArrangement = Arrangement.spacedBy(Spacing.lg)) {
        CheckboxWithText(text = "Select all")
    }
}
