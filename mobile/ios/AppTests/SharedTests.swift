import Foundation
import Testing

/// The widget snapshot's Swift side: the server's JSON (GET /api/me/widget, api/apps.go) decodes as the
/// widget expects, and the amounts read as the site writes them.
struct SharedTests {
	@Test func decodesTheServersSnapshot() throws {
		let json = """
			{"updated_at":"2026-12-20T15:04:05Z","to_receive_cents":4000,"to_pay_cents":500,"to_confirm":1,
			 "people":[{"id":"7c1e…","name":"Bia","net_cents":2000},{"id":"9d2f…","name":"Caio","net_cents":-1500}],"unread":3}
			"""
		let data = try JSONDecoder().decode(WidgetData.self, from: Data(json.utf8))
		#expect(data.toReceiveCents == 4000)
		#expect(data.toPayCents == 500)
		#expect(data.netCents == 3500)
		#expect(data.toConfirm == 1)
		#expect(data.unread == 3)
		#expect(data.people.map(\.name) == ["Bia", "Caio"])
		#expect(data.people[1].netCents == -1500)
		#expect(!data.settled)
	}

	@Test func missingFieldsMeanNothing() throws {
		// The site's empty snapshot on sign-out, and a server that dropped a field: never a decode error.
		let data = try JSONDecoder().decode(WidgetData.self, from: Data(#"{"updated_at":"2026-12-20T15:04:05.123Z"}"#.utf8))
		#expect(data.settled)
		#expect(data.people.isEmpty)
		#expect(data.unread == 0)
	}

	@Test func roundTripsThroughTheStore() throws {
		// What the app saves is what the widget reads (same keys both ways).
		let saved = try JSONEncoder().encode(WidgetData.sampleForTests)
		#expect(try JSONDecoder().decode(WidgetData.self, from: saved) == .sampleForTests)
	}

	@Test func moneyAsTheSiteWritesIt() {
		// NumberFormatter puts a no-break space after "R$", as the site's Intl.NumberFormat does.
		#expect(Money.brl(123_456).replacingOccurrences(of: "\u{a0}", with: " ") == "R$ 1.234,56")
		#expect(Money.signed(3500).replacingOccurrences(of: "\u{a0}", with: " ") == "+ R$ 35,00")
		#expect(Money.signed(-50).replacingOccurrences(of: "\u{a0}", with: " ") == "− R$ 0,50")
		#expect(Money.signed(0).replacingOccurrences(of: "\u{a0}", with: " ") == "+ R$ 0,00")
	}

	@Test func quickActionsOpenTheirPages() {
		#expect(AppPages.shortcutPath("com.nelsul.cotinha.nova") == "nova")
		#expect(AppPages.shortcutPath("com.nelsul.cotinha.qr") == "qr")
		#expect(AppPages.shortcutPath("com.nelsul.cotinha.notificacoes") == "notificacoes")
		#expect(AppPages.shortcutPath("something.else") == nil)
	}
}

extension WidgetData {
	static let sampleForTests = WidgetData(
		updatedAt: "2026-12-20T15:04:05Z", toReceiveCents: 15_000, toPayCents: 3_550, toConfirm: 1,
		people: [Person(id: "a", name: "Ana", netCents: 9_000), Person(id: "l", name: "Lia", netCents: -3_550)],
		unread: 2
	)
}
