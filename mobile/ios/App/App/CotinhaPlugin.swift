import Capacitor
import Foundation
import UserNotifications
import WidgetKit

/// The site's way to what only the app can do: the widget's snapshot and the icon's badge.
/// JS name `Cotinha`, the same API as on Android (mobile/README.md); registered in BridgeViewController.
@objc(CotinhaPlugin)
public class CotinhaPlugin: CAPPlugin, CAPBridgedPlugin {
	public let identifier = "CotinhaPlugin"
	public let jsName = "Cotinha"
	public let pluginMethods: [CAPPluginMethod] = [
		CAPPluginMethod(name: "info", returnType: CAPPluginReturnPromise),
		CAPPluginMethod(name: "setWidgetData", returnType: CAPPluginReturnPromise)
	]

	@objc func info(_ call: CAPPluginCall) {
		let bundle = Bundle.main.infoDictionary ?? [:]
		call.resolve([
			"platform": "ios",
			"version": bundle["CFBundleShortVersionString"] as? String ?? "",
			"build": bundle["CFBundleVersion"] as? String ?? "",
			"push": true,
			"sandbox": Self.sandbox
		])
	}

	/// Saves the snapshot for the widget (only when it changed: the site sends it on every resume) and sets
	/// the icon's badge to the unread notifications. Without the notification permission iOS ignores the badge.
	@objc func setWidgetData(_ call: CAPPluginCall) {
		guard let object = call.getObject("data"), JSONSerialization.isValidJSONObject(object),
			let json = try? JSONSerialization.data(withJSONObject: object),
			let snapshot = try? JSONDecoder().decode(WidgetData.self, from: json)
		else { return call.reject("data is not a WidgetData") }
		UNUserNotificationCenter.current().setBadgeCount(snapshot.unread) { _ in }
		if WidgetStore.load() == snapshot { return call.resolve() }
		do {
			try WidgetStore.save(snapshot)
		} catch {
			return call.reject("could not save the widget data (no App Group?)", nil, error)
		}
		WidgetCenter.shared.reloadAllTimelines()
		call.resolve()
	}

	/// Whether this build's push tokens belong to APNs' sandbox (as in Games Night). It follows the signing,
	/// not the build configuration: anything installed from Xcode is signed for development, Release
	/// included, and gets sandbox tokens; TestFlight and the App Store get production ones. Told wrong, the
	/// server pushes to the other host and APNs answers BadDeviceToken.
	static let sandbox: Bool = {
		#if targetEnvironment(simulator)
		return true
		#else
		let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision")
		return isSandbox(provision: url.flatMap { try? Data(contentsOf: $0) })
		#endif
	}()

	/// Only development and ad-hoc builds carry `embedded.mobileprovision` (TestFlight and the App Store
	/// strip it): a signed envelope around a plist whose entitlements name the `aps-environment`.
	static func isSandbox(provision: Data?) -> Bool {
		guard let provision, let start = provision.range(of: Data("<?xml".utf8)),
			let end = provision.range(of: Data("</plist>".utf8), in: start.lowerBound..<provision.endIndex),
			let plist = try? PropertyListSerialization.propertyList(from: provision[start.lowerBound..<end.upperBound], format: nil) as? [String: Any],
			let entitlements = plist["Entitlements"] as? [String: Any]
		else { return false }
		return entitlements["aps-environment"] as? String == "development"
	}
}
