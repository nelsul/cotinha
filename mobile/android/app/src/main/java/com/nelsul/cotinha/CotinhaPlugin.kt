package com.nelsul.cotinha

import com.getcapacitor.JSObject
import com.getcapacitor.Plugin
import com.getcapacitor.PluginCall
import com.getcapacitor.PluginMethod
import com.getcapacitor.annotation.CapacitorPlugin
import com.google.firebase.FirebaseApp

/**
 * The app's own plugin, `Cotinha` in JS, with the same API as the iOS one: app info and the widget's snapshot. The web
 * calls it only when Capacitor.isNativePlatform().
 */
@CapacitorPlugin(name = "Cotinha")
class CotinhaPlugin : Plugin() {
	@PluginMethod
	fun info(call: PluginCall) {
		val p = context.packageManager.getPackageInfo(context.packageName, 0)
		call.resolve(
			JSObject()
				.put("platform", "android")
				.put("version", p.versionName ?: "")
				.put("build", p.longVersionCode.toString())
				// Firebase starts only when google-services.json was in the build; without it the web must not register for push.
				.put("push", FirebaseApp.getApps(context).isNotEmpty())
				.put("sandbox", false),
		)
	}

	/** Saves the snapshot and redraws the widget. The launcher's badge is its own (a dot for each notification shown). */
	@PluginMethod
	fun setWidgetData(call: PluginCall) {
		val data = call.getObject("data") ?: return call.reject("data is required")
		Widgets.save(context, data)
		call.resolve()
	}
}
