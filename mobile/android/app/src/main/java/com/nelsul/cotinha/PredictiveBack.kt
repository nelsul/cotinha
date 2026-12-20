package com.nelsul.cotinha

import android.content.Context
import android.util.Log
import android.webkit.WebView
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import com.capacitorjs.plugins.app.AppPlugin
import com.getcapacitor.Bridge
import com.getcapacitor.JSObject
import com.getcapacitor.PluginCall
import org.json.JSONObject

/**
 * Back with targetSdk 36+, where Android previews the back gesture. The App plugin's back callback hands each back to
 * the site (app-shell.ts: close a sheet, else history.back() unless on the home page, else minimize the app). While that
 * callback is on, Android can't preview leaving the app, because the app might keep the back. So it is on only while
 * the site would stay: an open sheet, or WebView history to go back to away from the home page, the same rule and the
 * same canGoBack the site gets. The rest of the time Android takes the back itself and plays its predictive
 * back-to-home animation.
 *
 * res/raw/predictive_back.js runs at the start of every page and reports the page's side (an open sheet, the home page,
 * each new history entry) as `ctBack` messages; the history side is WebView.canGoBack(), read here. Without the WebView
 * features this needs, the App plugin keeps every back, as before.
 */
object PredictiveBack {
	fun install(ctx: Context, bridge: Bridge) {
		if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) return
		if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) return
		val app = bridge.getPlugin("App")?.instance as? AppPlugin ?: return
		val web = bridge.webView
		val watch = Watch(web, app)
		val script = ctx.resources.openRawResource(R.raw.predictive_back).bufferedReader().use { it.readText() }
		// The origins Capacitor's own bridge runs on: the site, and the app's local pages (the offline page).
		WebViewCompat.addWebMessageListener(web, "ctBack", bridge.allowedOriginRules) { _, message, _, mainFrame, _ ->
			if (mainFrame) watch.page(message.data)
		}
		WebViewCompat.addDocumentStartJavaScript(web, script, bridge.allowedOriginRules)
	}

	/** Keeps the App plugin's back handler on exactly while the site would handle a back. UI thread only. */
	private class Watch(private val web: WebView, private val app: AppPlugin) {
		private var sheet = false
		private var root = false
		private var on: Boolean? = null
		private val again = Runnable { apply() }

		fun page(json: String?) {
			val o = json?.let { runCatching { JSONObject(it) }.getOrNull() } ?: return
			sheet = o.optBoolean("sheet")
			root = o.optBoolean("root")
			apply()
			// WebView can learn of a new history entry a moment after the page reports it: look once more shortly.
			web.removeCallbacks(again)
			web.postDelayed(again, 300)
		}

		private fun apply() {
			val handled = sheet || (web.canGoBack() && !root)
			if (handled == on) return
			on = handled
			Log.d("Cotinha", "back handled by the site: $handled (sheet=$sheet root=$root canGoBack=${web.canGoBack()})")
			// The App plugin's own switch, called here rather than from the web: that way it runs on the main thread,
			// which its OnBackPressedCallback requires.
			app.toggleBackButtonHandler(Toggle(handled))
		}
	}

	/** The argument for toggleBackButtonHandler, made on the native side: nothing waits for its result. */
	private class Toggle(enabled: Boolean) :
		PluginCall(null, "App", PluginCall.CALLBACK_ID_DANGLING, "toggleBackButtonHandler", JSObject().put("enabled", enabled)) {
		override fun resolve() = Unit
		override fun resolve(data: JSObject?) = Unit
		override fun reject(msg: String?, code: String?, ex: Exception?, data: JSObject?) = Unit
	}
}
