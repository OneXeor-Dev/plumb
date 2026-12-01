package app.theme

object Spacing {
    val sm = 8.dp
    val md = 12.dp
}

object Shapes {
    val card = RoundedCornerShape(10.dp)
}

val SurfaceRaised = Color(0xFFF4F6F8)

val AppTypography = Typography(
    titleSmall = TextStyle(fontSize = 16.sp, lineHeight = 24.sp, fontWeight = FontWeight.SemiBold),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.W400),
    labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight(500)),
)
