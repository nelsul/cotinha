import UIKit
import Capacitor
import UserNotifications

class AppDelegate: NSObject, UIApplicationDelegate {
	func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
		// Capacitor's notification delegate comes with the web view, after launch: until then this one
		// holds a push tapped while the app was closed (BridgeViewController hands it on).
		UNUserNotificationCenter.current().delegate = LaunchNotification.shared
		return true
	}

	func application(
		_ application: UIApplication,
		configurationForConnecting connectingSceneSession: UISceneSession,
		options: UIScene.ConnectionOptions
	) -> UISceneConfiguration {
		let configuration = UISceneConfiguration(name: nil, sessionRole: connectingSceneSession.role)
		configuration.delegateClass = SceneDelegate.self
		return configuration
	}

	func application(
		_ application: UIApplication,
		supportedInterfaceOrientationsFor window: UIWindow?
	) -> UIInterfaceOrientationMask {
		ApplicationDelegateProxy.shared.application(application, supportedInterfaceOrientationsFor: window)
	}

	// @capacitor/push-notifications waits for these: without them register() never gets the APNs token.
	func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
		NotificationCenter.default.post(name: .capacitorDidRegisterForRemoteNotifications, object: deviceToken)
	}

	func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
		NotificationCenter.default.post(name: .capacitorDidFailToRegisterForRemoteNotifications, object: error)
	}
}

/// A notification tapped while the app was closed. iOS hands it over as the app launches, before the web
/// view and Capacitor's own delegate exist; without this the tap would open the start page instead of
/// the push's path.
final class LaunchNotification: NSObject, UNUserNotificationCenterDelegate {
	static let shared = LaunchNotification()
	private var response: UNNotificationResponse?

	func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse, withCompletionHandler completionHandler: @escaping () -> Void) {
		self.response = response
		completionHandler()
	}

	/// The held tap, once.
	func take() -> UNNotificationResponse? {
		defer { response = nil }
		return response
	}
}
