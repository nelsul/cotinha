package com.nelsul.cotinha

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.view.View
import android.widget.RemoteViews
import org.json.JSONObject
import java.text.NumberFormat
import java.util.Locale
import kotlin.math.abs

/** One of the biggest balances: positive, they owe me; negative, I owe them. */
data class WidgetPerson(val id: String, val name: String, val netCents: Long)

/** The widget snapshot the server builds (GET /api/me/widget) and the web hands over with setWidgetData. */
data class WidgetData(
	val toReceiveCents: Long,
	val toPayCents: Long,
	val toConfirm: Int,
	val people: List<WidgetPerson>,
	val unread: Int,
) {
	val netCents: Long get() = toReceiveCents - toPayCents

	companion object {
		fun parse(o: JSONObject): WidgetData {
			val list = o.optJSONArray("people")
			val people = (0 until (list?.length() ?: 0)).mapNotNull { i ->
				list?.optJSONObject(i)?.let { WidgetPerson(it.str("id"), it.str("name"), it.optLong("net_cents")) }
			}
			return WidgetData(o.optLong("to_receive_cents"), o.optLong("to_pay_cents"), o.optInt("to_confirm"), people, o.optInt("unread"))
		}
	}
}

/** optString turns a JSON null into "null"; this keeps it empty. */
internal fun JSONObject.str(key: String): String = if (isNull(key)) "" else optString(key)

/**
 * Where the widget reads from: the last snapshot the web saved, in private SharedPreferences. Saving redraws every
 * placed widget.
 */
object Widgets {
	private fun prefs(ctx: Context) = ctx.getSharedPreferences("widget", Context.MODE_PRIVATE)

	fun save(ctx: Context, data: JSONObject) {
		prefs(ctx).edit().putString("data", data.toString()).apply()
		refresh(ctx)
	}

	fun load(ctx: Context): WidgetData? =
		prefs(ctx).getString("data", null)?.let { runCatching { WidgetData.parse(JSONObject(it)) }.getOrNull() }

	fun refresh(ctx: Context) {
		val m = AppWidgetManager.getInstance(ctx) ?: return
		val ids = m.getAppWidgetIds(ComponentName(ctx, BalanceWidget::class.java))
		if (ids.isNotEmpty()) BalanceWidget.draw(ctx, m, ids)
	}

	private val brl = NumberFormat.getCurrencyInstance(Locale.forLanguageTag("pt-BR"))

	/** Money as the site writes it: "R$ 1.234,56" (with the same no-break space after "R$"). */
	fun money(cents: Long): String = brl.format(cents / 100.0)

	/** The balance with its sign, as the site's "Saldo geral": "+ R$ 120,00", "− R$ 35,50". */
	fun signed(cents: Long): String = (if (cents >= 0) "+ " else "− ") + money(abs(cents))

	/** "1 para conferir". */
	fun toConfirmLabel(n: Int): String = "$n para conferir"

	/** "Ana te deve R$ 90,00", "Você deve R$ 35,50 a Lia". */
	fun personLine(p: WidgetPerson): String =
		if (p.netCents > 0) "${p.name} te deve ${money(p.netCents)}" else "Você deve ${money(-p.netCents)} a ${p.name}"

	/** "/pagar/<id>" → cotinha://pagar/<id>; "/" → cotinha:// (the web maps it back to the path). */
	fun deepLink(path: String): String = "cotinha://" + path.trimStart('/')

	/** Opens the app at a site path, through the same deep link the web hears as appUrlOpen. */
	fun open(ctx: Context, path: String, requestCode: Int): PendingIntent =
		PendingIntent.getActivity(
			ctx, requestCode,
			Intent(Intent.ACTION_VIEW, Uri.parse(deepLink(path)), ctx, MainActivity::class.java),
			PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
		)
}

/**
 * "Saldo": the overall balance, what comes in and goes out, payments to confirm, and the biggest balance by person.
 * A tap opens the home page, where the payments to confirm and every balance are.
 */
class BalanceWidget : AppWidgetProvider() {
	override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) = draw(context, manager, ids)

	companion object {
		fun draw(ctx: Context, manager: AppWidgetManager, ids: IntArray) {
			manager.updateAppWidget(ids, views(ctx, Widgets.load(ctx)))
		}

		fun views(ctx: Context, d: WidgetData?): RemoteViews {
			val v = RemoteViews(ctx.packageName, R.layout.widget_balance)
			v.setOnClickPendingIntent(R.id.root, Widgets.open(ctx, "/", 1))
			if (d == null) {
				v.setTextViewText(R.id.label, "Saldo")
				v.setTextViewText(R.id.amount, "")
				v.setViewVisibility(R.id.amount, View.GONE)
				v.setTextViewText(R.id.note, "Abra o Cotinha para ver o seu saldo aqui.")
				v.setViewVisibility(R.id.chip, View.GONE)
				v.setViewVisibility(R.id.person, View.GONE)
				return v
			}
			v.setTextViewText(R.id.label, "Saldo geral")
			v.setViewVisibility(R.id.amount, View.VISIBLE)
			v.setTextViewText(R.id.amount, Widgets.signed(d.netCents))
			v.setTextColor(R.id.amount, ctx.getColor(if (d.netCents < 0) R.color.ct_owe else R.color.ct_lime))
			v.setTextViewText(R.id.note, "A receber ${Widgets.money(d.toReceiveCents)} · A pagar ${Widgets.money(d.toPayCents)}")
			if (d.toConfirm > 0) {
				v.setTextViewText(R.id.chip, Widgets.toConfirmLabel(d.toConfirm))
				v.setViewVisibility(R.id.chip, View.VISIBLE)
			} else {
				v.setViewVisibility(R.id.chip, View.GONE)
			}
			val top = d.people.firstOrNull()
			if (top != null) {
				v.setTextViewText(R.id.person, Widgets.personLine(top))
				v.setViewVisibility(R.id.person, View.VISIBLE)
			} else {
				v.setViewVisibility(R.id.person, View.GONE)
			}
			return v
		}
	}
}
