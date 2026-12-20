package com.nelsul.cotinha

import android.app.Application
import androidx.appcompat.app.AppCompatDelegate

class CotinhaApp : Application() {
	override fun onCreate() {
		super.onCreate()
		// The site is dark only. Night mode keeps the theme dark and makes Capacitor's SystemBars pick light icons.
		AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_YES)
		Notifications.createChannels(this)
	}
}
