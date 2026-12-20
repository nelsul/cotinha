package com.nelsul.cotinha

import android.Manifest
import com.capacitorjs.plugins.pushnotifications.PushNotificationsPlugin
import com.getcapacitor.JSObject
import com.getcapacitor.PluginCall
import com.getcapacitor.PluginMethod
import com.getcapacitor.annotation.CapacitorPlugin
import com.getcapacitor.annotation.Permission

/**
 * Stands in for @capacitor/push-notifications when the build has no google-services.json. The plugin's register()
 * calls FirebaseMessaging, which throws on its plugin thread and takes the whole app down. Here register() fails
 * like a refused registration instead (registrationError), and everything else (permissions, channels, delivered
 * notifications) is the real plugin. The web shouldn't register at all when info().push is false; this is the net.
 */
@CapacitorPlugin(
	name = "PushNotifications",
	permissions = [Permission(strings = [Manifest.permission.POST_NOTIFICATIONS], alias = "receive")],
)
class PushWithoutFirebase : PushNotificationsPlugin() {
	@PluginMethod
	override fun register(call: PluginCall) {
		call.resolve()
		notifyListeners("registrationError", JSObject().put("error", "Firebase is not set up in this build (no google-services.json)"), true)
	}

	@PluginMethod
	override fun unregister(call: PluginCall) = call.resolve()
}
