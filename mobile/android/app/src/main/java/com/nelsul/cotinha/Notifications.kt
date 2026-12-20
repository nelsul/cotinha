package com.nelsul.cotinha

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context

/** The notification channels, by the ids the server's FCM pushes name (android.notification.channel_id, api/pushes.go). */
object Notifications {
	/** A payment to confirm, yours confirmed or refused, a compensation. Also FCM's default, for pushes that name no channel. */
	const val PAYMENTS = "pagamentos"

	/** A cotinha with you, one deleted. */
	const val COTINHAS = "cotinhas"

	/** Friend requests and acceptances. */
	const val FRIENDS = "amigos"

	fun createChannels(ctx: Context) {
		ctx.getSystemService(NotificationManager::class.java).createNotificationChannels(
			listOf(
				NotificationChannel(PAYMENTS, "Pagamentos", NotificationManager.IMPORTANCE_HIGH).apply {
					description = "Pagamentos para conferir, os seus confirmados ou recusados e as compensações"
				},
				NotificationChannel(COTINHAS, "Cotinhas", NotificationManager.IMPORTANCE_DEFAULT).apply {
					description = "Quando dividem uma conta com você ou apagam uma cotinha"
				},
				NotificationChannel(FRIENDS, "Amigos", NotificationManager.IMPORTANCE_DEFAULT).apply {
					description = "Pedidos de amizade e pedidos aceitos"
				},
			),
		)
	}
}
