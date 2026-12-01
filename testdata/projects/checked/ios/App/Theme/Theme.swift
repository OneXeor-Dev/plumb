import SwiftUI

extension Font {
    static let titleSmall = Font.system(size: 16, weight: .semibold)
}

extension Color {
    static let ink = Color(red: 0.102, green: 0.102, blue: 0.102)
    static let surfaceRaised = Color(red: 0.957, green: 0.965, blue: 0.973)
}

enum Spacing {
    static let sm: CGFloat = 8
    static let md: CGFloat = 12
}

enum Radius {
    static let card: CGFloat = 10
}
