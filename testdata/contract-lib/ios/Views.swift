import SwiftUI

public struct CheckboxWithTextView<Label: View>: View {
    let label: () -> Label

    public init(@ViewBuilder label: @escaping () -> Label) {
        self.label = label
    }

    public var body: some View {
        HStack { label() }
    }
}
