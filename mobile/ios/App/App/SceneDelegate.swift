import UIKit

/// SwiftUI owns the window, and a scene delegate that implemented scene(_:openURLContexts:) would take URL
/// delivery away from App.swift's .onOpenURL, so this one only handles the home screen quick actions
/// (Info.plist UIApplicationShortcutItems): each opens its page through AppPages, which waits for the web
/// view on a launch the action caused.
class SceneDelegate: UIResponder, UIWindowSceneDelegate {
	func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
		if let item = connectionOptions.shortcutItem, let path = AppPages.shortcutPath(item.type) {
			AppPages.open(path)
		}
	}

	func windowScene(_ windowScene: UIWindowScene, performActionFor shortcutItem: UIApplicationShortcutItem, completionHandler: @escaping (Bool) -> Void) {
		guard let path = AppPages.shortcutPath(shortcutItem.type) else { return completionHandler(false) }
		AppPages.open(path)
		completionHandler(true)
	}
}
