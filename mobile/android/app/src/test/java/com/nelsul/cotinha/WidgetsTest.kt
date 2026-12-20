package com.nelsul.cotinha

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class WidgetsTest {
	// NumberFormat puts a no-break space after "R$", as the site's Intl.NumberFormat does.
	private fun plain(s: String) = s.replace('\u00a0', ' ')

	@Test
	fun parsesTheServersSnapshot() {
		val d = WidgetData.parse(
			JSONObject(
				"""{"updated_at":"2026-12-20T15:04:05Z","to_receive_cents":4000,"to_pay_cents":500,"to_confirm":1,
				"people":[{"id":"b1","name":"Bia","net_cents":2000},{"id":"c1","name":"Caio","net_cents":-1500}],"unread":3}""",
			),
		)
		assertEquals(3500L, d.netCents)
		assertEquals(1, d.toConfirm)
		assertEquals(3, d.unread)
		assertEquals(listOf("Bia", "Caio"), d.people.map { it.name })
		assertEquals(-1500L, d.people[1].netCents)
	}

	@Test
	fun missingFieldsMeanNothing() {
		val d = WidgetData.parse(JSONObject("""{"updated_at":"x","people":null}"""))
		assertEquals(0L, d.netCents)
		assertEquals(0, d.people.size)
	}

	@Test
	fun moneyAsTheSiteWritesIt() {
		assertEquals("R$ 1.234,56", plain(Widgets.money(123456)))
		assertEquals("+ R$ 35,00", plain(Widgets.signed(3500)))
		assertEquals("− R$ 0,50", plain(Widgets.signed(-50)))
		assertEquals("Ana te deve R$ 90,00", plain(Widgets.personLine(WidgetPerson("a", "Ana", 9000))))
		assertEquals("Você deve R$ 35,50 a Lia", plain(Widgets.personLine(WidgetPerson("l", "Lia", -3550))))
		assertEquals("2 para conferir", Widgets.toConfirmLabel(2))
	}

	@Test
	fun deepLinks() {
		assertEquals("cotinha://pagar/u1", Widgets.deepLink("/pagar/u1"))
		assertEquals("cotinha://", Widgets.deepLink("/"))
	}
}
