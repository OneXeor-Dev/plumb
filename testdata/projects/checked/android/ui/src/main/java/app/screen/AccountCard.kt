package app.screen

@Composable
fun AccountCard(onEdit: () -> Unit = {}) {
    Column(
        modifier = Modifier
            .clip(Shapes.card)
            .background(SurfaceRaised)
            .padding(Spacing.md),
        // seeded: literal gap where Spacing.sm exists
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        // seeded: wrong text style
        Text("Account", style = AppTypography.bodyMedium)
        Text(
            stringResource(R.string.edit),
            style = MaterialTheme.typography.labelLarge,
            color = colorResource(R.color.brand_primary),
        )
    }
}
