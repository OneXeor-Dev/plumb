import SwiftUI

struct ConsentView: View {
    var body: some View {
        VStack(spacing: Space.lg) {
            CheckboxWithTextView { Text("Select all") }
        }
    }
}
