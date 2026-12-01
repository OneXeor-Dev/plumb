import SwiftUI

struct AppToolbar: View {
    var body: some View {
        HStack {
            BackAction()
            CloseAction()
            SearchAction()
            PrimaryButton(title: "Save")
        }
    }
}

struct BackAction: View {
    var body: some View { Image("ArrowBack") }
}

struct CloseAction: View {
    // seeded: another image than the matched one
    var body: some View { Image("ArrowBack") }
}

struct SearchAction: View {
    var body: some View { Image(systemName: "magnifyingglass") }
}
