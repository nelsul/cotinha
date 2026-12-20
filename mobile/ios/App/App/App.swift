import SwiftUI
import Capacitor

@main
struct CapacitorApp: App {
	@UIApplicationDelegateAdaptor(AppDelegate.self) var appDelegate

	var body: some Scene {
		WindowGroup {
			CapacitorView()
				.ignoresSafeArea()
				// cotinha:// links (the widget, quick actions) and universal links reach the site as the App
				// plugin's appUrlOpen.
				.onOpenURL { url in
					SceneDelegateProxy.shared.handle(openURL: url)
				}
				.onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
					SceneDelegateProxy.shared.handle(userActivity: activity)
				}
		}
	}
}
