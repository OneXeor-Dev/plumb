package app.theme

// val commented = TextStyle(fontSize = 99.sp)
val AppTypography = Typography(
    titleSmall = TextStyle(fontSize = 16.sp, lineHeight = 24.sp, fontWeight = FontWeight.SemiBold),
    bodyMedium = TextStyle(fontFamily = Body, fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight.W400),
    labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, fontWeight = FontWeight(500)),
)

val Caption = TextStyle(fontSize = 12.sp, lineHeight = 16.sp)
val Scaled = TextStyle(fontSize = base * 2)
