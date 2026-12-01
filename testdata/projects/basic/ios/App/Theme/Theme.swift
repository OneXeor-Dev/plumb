import SwiftUI

extension Font {
    static let titleSmall = Font.system(size: 16, weight: .semibold)
    static let display = Font.custom("Display", size: 32)
    // static let ghost = Font.system(size: 99)
}

extension Color {
    static let ink = Color(red: 0.102, green: 0.102, blue: 0.102)
    static let surfaceRaised = Color("Surface")
    static let brand = Color(hex: 0x3366CC)
}

enum Spacing {
    static let sm: CGFloat = 8
    static let md: CGFloat = 12
    static let edge = md
}

enum Radius {
    static let card = 10
}

struct CardView: View {
    let padding: CGFloat = 99
    var body: some View {
        Text("x").padding(16)
    }
}
