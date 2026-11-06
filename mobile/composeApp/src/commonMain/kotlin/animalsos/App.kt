package animalsos

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import animalsos.resources.Res
import animalsos.resources.app_name
import animalsos.resources.foundation_message
import animalsos.resources.foundation_title
import org.jetbrains.compose.resources.stringResource

@Composable
fun App() {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Color(0xFFF8F9F3))
            .safeDrawingPadding()
            .padding(24.dp)
            .testTag("foundation_screen"),
        verticalArrangement = Arrangement.spacedBy(20.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        BasicText(
            text = stringResource(Res.string.app_name),
            style = TextStyle(
                color = Color(0xFF1D5D6F),
                fontSize = 32.sp,
                fontWeight = FontWeight.Bold,
                textAlign = TextAlign.Center,
            ),
        )
        BasicText(
            text = stringResource(Res.string.foundation_title),
            style = TextStyle(color = Color(0xFF37474F), fontSize = 22.sp, textAlign = TextAlign.Center),
        )
        BasicText(
            text = stringResource(Res.string.foundation_message),
            style = TextStyle(color = Color(0xFF37474F), fontSize = 16.sp, textAlign = TextAlign.Center),
        )
    }
}
