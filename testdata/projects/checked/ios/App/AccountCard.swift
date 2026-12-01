import SwiftUI

struct AccountCard: View {
    var body: some View {
        VStack(spacing: Spacing.sm) {
            Text("Account")
                .font(.titleSmall)
                .foregroundColor(Color.ink)
            // seeded: the type differs from Android
            Text("edit_title").font(.titleSmall)
        }
        // seeded: literal padding where Spacing.md exists
        .padding(16)
        .background(Color.surfaceRaised)
        .cornerRadius(Radius.card)
    }
}
