package com.nelsul.cotinha

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import com.getcapacitor.BridgeActivity
import com.google.firebase.FirebaseApp

class MainActivity : BridgeActivity() {
	override fun onCreate(savedInstanceState: Bundle?) {
		// Local plugins must be registered before the bridge is created in super.onCreate.
		registerPlugin(CotinhaPlugin::class.java)
		// Recreated after Android killed the process (or reopened from recents), the activity gets back the intent that
		// first opened the task. Its link (or notification tap) was followed back then; without this the bridge would hand it
		// to the web again (appUrlOpen, getLaunchUrl) and the app would jump to that old page instead of opening normally.
		if (savedInstanceState != null || intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) {
			intent = Intent(Intent.ACTION_MAIN).setClass(this, MainActivity::class.java)
		}
		super.onCreate(savedInstanceState)
		// Without google-services.json Firebase never starts; replace the push plugin so a stray register() can't crash
		// the app. Done after super.onCreate because the plugins from capacitor.plugins.json are registered there.
		if (FirebaseApp.getApps(this).isEmpty()) bridge?.registerPlugin(PushWithoutFirebase::class.java)
		// The App plugin takes a back only while the site would handle it; otherwise Android plays its predictive
		// back-to-home animation.
		bridge?.let { PredictiveBack.install(this, it) }
		// Edge to edge with light icons: the site paints its own dark strip under the status bar.
		enableEdgeToEdge(SystemBarStyle.dark(Color.TRANSPARENT), SystemBarStyle.dark(Color.TRANSPARENT))
	}
}
