import SwiftUI
import WidgetKit

/// The site's "Roda" look (web/src/app.css): dark only, lime for what comes in, orange for what goes out,
/// and the Bricolage weights as the system's rounded heavy face.
enum CT {
	static let bg = Color(red: 0x0b / 255, green: 0x0f / 255, blue: 0x0d / 255)
	static let surface = Color(red: 0x15 / 255, green: 0x1b / 255, blue: 0x18 / 255)
	static let lime = Color(red: 0xc6 / 255, green: 0xf4 / 255, blue: 0x32 / 255)
	static let owe = Color(red: 0xfb / 255, green: 0x92 / 255, blue: 0x3c / 255)
	static let text = Color(red: 0xf1 / 255, green: 0xf5 / 255, blue: 0xf2 / 255)
	static let muted = Color(red: 0x9a / 255, green: 0xa8 / 255, blue: 0xa0 / 255)

	static func display(_ size: CGFloat) -> Font {
		.system(size: size, weight: .heavy, design: .rounded)
	}

	/// What a tap opens: cotinha://pagar/<id> becomes /pagar/<id> on the site, and cotinha:/// the start page
	/// (iOS won't open a bare "cotinha://").
	static func link(_ path: String = "") -> URL? {
		URL(string: path.isEmpty ? "cotinha:///" : "cotinha://" + path)
	}
}

/// The site's wordmark: "cotinha" and a lime dot.
struct Wordmark: View {
	var size: CGFloat = 15

	var body: some View {
		(Text("cotinha").foregroundStyle(CT.text) + Text(".").foregroundStyle(CT.lime))
			.font(CT.display(size))
			.widgetAccentable()
	}
}

/// "1 para conferir": a lime pill; an outline where the system tints the widget (a fill would hide its text).
struct Tag: View {
	@Environment(\.widgetRenderingMode) private var mode
	let text: String

	var body: some View {
		let label = Text(text)
			.font(.system(size: 11, weight: .heavy, design: .rounded))
			.padding(.horizontal, 8)
			.padding(.vertical, 3)
		if mode == .fullColor {
			label.background(CT.lime, in: Capsule()).foregroundStyle(CT.bg)
		} else {
			label.overlay(Capsule().strokeBorder(lineWidth: 1.5)).widgetAccentable()
		}
	}
}

/// "1 para conferir", "3 para conferir".
func toConfirmLabel(_ n: Int) -> String {
	"\(n) para conferir"
}
