package app.theme

val Ink = Color(0xFF1A1A1A)
val SurfaceRaised = Color(0xFFF4F6F8)
val Overlay = Color(0x80000000)
val Computed = Color(red = 0.1f, green = 0.2f, blue = 0.3f)
val enabled = true

val LightColors = lightColorScheme(
    primary = Ink,
    surface = SurfaceRaised,
)
val DarkColors = darkColorScheme(
    primary = Color(0xFFFFFFFF),
)
