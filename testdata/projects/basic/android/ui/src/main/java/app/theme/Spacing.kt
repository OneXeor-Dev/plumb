package app.theme

object Spacing {
    val sm = 8.dp
    val md = 12.dp
    val screenEdge = md
    val label = "not 4.dp"
}

object Shapes {
    val card = RoundedCornerShape(10.dp)
    val chip = 4.dp
}

@Composable
fun Card() {
    val local = 99.dp
    Box(Modifier.padding(16.dp))
}
