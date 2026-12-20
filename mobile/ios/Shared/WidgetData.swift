import Foundation

/// What the balance widget shows: the same JSON on iOS and Android, built by the server (GET
/// /api/me/widget). The site hands it to Cotinha.setWidgetData, the app saves it in the App Group, and
/// the widget reads it from there. Widgets never use the network or the session.
struct WidgetData: Codable, Equatable {
	/// One of the biggest balances: positive, they owe me; negative, I owe them.
	struct Person: Codable, Equatable {
		var id: String
		/// The first name.
		var name: String
		var netCents: Int64

		enum CodingKeys: String, CodingKey {
			case id, name
			case netCents = "net_cents"
		}
	}

	var updatedAt: String
	var toReceiveCents: Int64
	var toPayCents: Int64
	/// Payments waiting for me to confirm.
	var toConfirm: Int
	var people: [Person]
	/// Unread notifications: the icon's badge.
	var unread: Int

	enum CodingKeys: String, CodingKey {
		case updatedAt = "updated_at"
		case toReceiveCents = "to_receive_cents"
		case toPayCents = "to_pay_cents"
		case toConfirm = "to_confirm"
		case people, unread
	}

	/// What I'm owed minus what I owe.
	var netCents: Int64 { toReceiveCents - toPayCents }

	/// Nothing owed either way and nothing to confirm.
	var settled: Bool { toReceiveCents == 0 && toPayCents == 0 && toConfirm == 0 }
}

// Lenient where a missing field has an obvious meaning, so a server that adds or drops one doesn't blank
// the widget. Kept in an extension so the memberwise initializer stays.
extension WidgetData {
	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		updatedAt = try c.decodeIfPresent(String.self, forKey: .updatedAt) ?? ""
		toReceiveCents = try c.decodeIfPresent(Int64.self, forKey: .toReceiveCents) ?? 0
		toPayCents = try c.decodeIfPresent(Int64.self, forKey: .toPayCents) ?? 0
		toConfirm = try c.decodeIfPresent(Int.self, forKey: .toConfirm) ?? 0
		people = try c.decodeIfPresent([Person].self, forKey: .people) ?? []
		unread = try c.decodeIfPresent(Int.self, forKey: .unread) ?? 0
	}
}

/// Money as the site writes it: "R$ 1.234,56".
enum Money {
	private static let formatter: NumberFormatter = {
		let f = NumberFormatter()
		f.locale = Locale(identifier: "pt_BR")
		f.numberStyle = .currency
		f.currencyCode = "BRL"
		return f
	}()

	static func brl(_ cents: Int64) -> String {
		formatter.string(from: NSNumber(value: Double(cents) / 100)) ?? "R$ 0,00"
	}

	/// The balance with its sign, as the site's "Saldo geral": "+ R$ 120,00", "− R$ 35,50".
	static func signed(_ cents: Int64) -> String {
		(cents >= 0 ? "+ " : "− ") + brl(abs(cents))
	}
}

/// The snapshot's file in the App Group the app and the widget share. Without that capability (a build
/// signed without it) there is no folder: saving fails and the widget shows its empty state.
enum WidgetStore {
	static let group = "group.com.nelsul.cotinha"

	static var url: URL? {
		FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)?.appendingPathComponent("widget.json")
	}

	static func load() -> WidgetData? {
		guard let url, let data = try? Data(contentsOf: url) else { return nil }
		return try? JSONDecoder().decode(WidgetData.self, from: data)
	}

	static func save(_ snapshot: WidgetData) throws {
		guard let url else { throw CocoaError(.fileNoSuchFile) }
		try JSONEncoder().encode(snapshot).write(to: url, options: .atomic)
	}
}
