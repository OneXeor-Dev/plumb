package app.ui

@Composable
fun AppToolbar() {
    Row {
        BackAction()
        CloseAction()
        SearchAction()
        PrimaryButton("Save") {}
    }
}

@Composable
fun BackAction() {
    Icon(painterResource(R.drawable.arrow_back), contentDescription = null)
}

@Composable
fun CloseAction() {
    // seeded: another drawable than the planned one
    Icon(painterResource(R.drawable.ic_star), contentDescription = null)
}

@Composable
fun SearchAction() {
    // seeded: another platform icon than the planned one
    Icon(Icons.Filled.Home, contentDescription = null)
}
