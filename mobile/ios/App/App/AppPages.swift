import Foundation

/// Pages the app opens by itself (a quick action). The app hands them to the site once its web view exists
/// (deliver), as an opened cotinha:// link, like the widget's taps; until then, as on a launch the action
/// caused, the page waits.
@MainActor
enum AppPages {
	private static var deliver: ((URL) -> Void)?
	private static var pending: URL?

	/// A page of the site, like "nova"; "" is the start page.
	static func open(_ path: String) {
		guard let url = URL(string: "cotinha:///" + path) else { return }
		if let deliver {
			deliver(url)
		} else {
			pending = url
		}
	}

	/// The web view is up: pages go to it from now on, starting with any that waited.
	static func ready(_ deliver: @escaping (URL) -> Void) {
		self.deliver = deliver
		if let url = pending {
			pending = nil
			deliver(url)
		}
	}

	/// The page of a quick action (Info.plist UIApplicationShortcutItems), by its type.
	nonisolated static func shortcutPath(_ type: String) -> String? {
		switch type {
		case "com.nelsul.cotinha.nova": return "nova"
		case "com.nelsul.cotinha.qr": return "qr"
		case "com.nelsul.cotinha.notificacoes": return "notificacoes"
		default: return nil
		}
	}
}
