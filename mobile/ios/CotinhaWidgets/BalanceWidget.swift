import SwiftUI
import WidgetKit

/// "Saldo": the overall balance, what comes in and goes out, payments to confirm and, on the medium
/// widget, the biggest balances by person. Amounts and names are privacy sensitive: on a locked phone
/// iOS shows them redacted.
struct BalanceWidget: Widget {
	var body: some WidgetConfiguration {
		StaticConfiguration(kind: "saldo", provider: SnapshotProvider()) { entry in
			BalanceWidgetView(entry: entry)
		}
		.configurationDisplayName("Saldo")
		.description("Quanto você tem a receber e a pagar, e os pagamentos para conferir.")
		.supportedFamilies([.systemSmall, .systemMedium, .accessoryRectangular, .accessoryInline])
	}
}

struct BalanceWidgetView: View {
	@Environment(\.widgetFamily) private var family
	let entry: SnapshotEntry

	var body: some View {
		switch family {
		case .systemMedium: medium
		case .accessoryRectangular: rectangular
		case .accessoryInline: inline
		default: small
		}
	}

	// MARK: Home screen

	private var small: some View {
		VStack(alignment: .leading, spacing: 0) {
			Wordmark()
			Spacer(minLength: 4)
			balance
		}
		.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
		.widgetURL(CT.link())
		.containerBackground(CT.bg, for: .widget)
	}

	private var medium: some View {
		HStack(alignment: .top, spacing: 16) {
			VStack(alignment: .leading, spacing: 0) {
				Wordmark()
				Spacer(minLength: 4)
				balance
			}
			.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
			people
				.frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
		}
		.widgetURL(CT.link())
		.containerBackground(CT.bg, for: .widget)
	}

	@ViewBuilder
	private var balance: some View {
		if let data = entry.data {
			Text("Saldo geral").font(.system(size: 12, weight: .semibold)).foregroundStyle(CT.muted)
			Text(Money.signed(data.netCents))
				.font(CT.display(22))
				.foregroundStyle(data.netCents < 0 ? CT.owe : CT.lime)
				.minimumScaleFactor(0.5)
				.lineLimit(1)
				.privacySensitive()
				.widgetAccentable()
			if data.toConfirm > 0 {
				Tag(text: toConfirmLabel(data.toConfirm)).padding(.top, 6)
			} else {
				VStack(alignment: .leading, spacing: 0) {
					row("A receber", data.toReceiveCents)
					row("A pagar", data.toPayCents)
				}
				.padding(.top, 4)
			}
		} else {
			Text("Abra o Cotinha para ver o seu saldo aqui.")
				.font(.system(size: 13, weight: .semibold))
				.foregroundStyle(CT.text)
		}
	}

	private func row(_ label: String, _ cents: Int64) -> some View {
		HStack(spacing: 4) {
			Text(label).foregroundStyle(CT.muted)
			Spacer(minLength: 0)
			Text(Money.brl(cents)).foregroundStyle(CT.text).privacySensitive()
		}
		.font(.system(size: 11, weight: .semibold))
		.lineLimit(1)
		.minimumScaleFactor(0.7)
	}

	@ViewBuilder
	private var people: some View {
		if let data = entry.data, !data.people.isEmpty {
			VStack(alignment: .leading, spacing: 6) {
				Text("Com quem").font(.system(size: 12, weight: .semibold)).foregroundStyle(CT.muted)
				ForEach(Array(data.people.prefix(3).enumerated()), id: \.offset) { _, p in
					Link(destination: CT.link(p.id.isEmpty ? "" : "pagar/\(p.id)") ?? URL(fileURLWithPath: "/")) {
						VStack(alignment: .leading, spacing: 0) {
							Text(p.name)
								.font(.system(size: 13, weight: .bold))
								.foregroundStyle(CT.text)
								.lineLimit(1)
							Text(p.netCents > 0 ? "te deve \(Money.brl(p.netCents))" : "você deve \(Money.brl(-p.netCents))")
								.font(.system(size: 11, weight: .semibold))
								.foregroundStyle(p.netCents > 0 ? CT.lime : CT.owe)
								.lineLimit(1)
								.minimumScaleFactor(0.7)
						}
						.privacySensitive()
					}
				}
			}
		} else if entry.data != nil {
			VStack(alignment: .leading, spacing: 4) {
				Text("Tudo acertado").font(.system(size: 14, weight: .bold)).foregroundStyle(CT.text)
				Text("Ninguém te deve e você não deve a ninguém.").font(.system(size: 12, weight: .medium)).foregroundStyle(CT.muted)
			}
		}
	}

	// MARK: Lock screen

	private var rectangular: some View {
		VStack(alignment: .leading, spacing: 0) {
			Text("Cotinha").font(.system(size: 13, weight: .semibold)).widgetAccentable()
			if let data = entry.data {
				Text(Money.signed(data.netCents)).font(.headline).lineLimit(1).privacySensitive()
				if data.toConfirm > 0 {
					Text(toConfirmLabel(data.toConfirm)).font(.system(size: 14, weight: .medium))
				} else {
					Text("Saldo geral").font(.system(size: 14, weight: .medium))
				}
			} else {
				Text("Abra o app").font(.system(size: 15, weight: .medium))
			}
		}
		.frame(maxWidth: .infinity, alignment: .leading)
		.widgetURL(CT.link())
		.containerBackground(.clear, for: .widget)
	}

	private var inline: some View {
		Group {
			if let data = entry.data, data.toConfirm > 0 {
				Text(toConfirmLabel(data.toConfirm))
			} else if let data = entry.data {
				Text("Saldo \(Money.signed(data.netCents))").privacySensitive()
			} else {
				Text("Cotinha")
			}
		}
		.widgetURL(CT.link())
		.containerBackground(.clear, for: .widget)
	}
}

#Preview(as: .systemSmall) {
	BalanceWidget()
} timeline: {
	SnapshotEntry(date: .now, data: .sample)
}

#Preview(as: .systemMedium) {
	BalanceWidget()
} timeline: {
	SnapshotEntry(date: .now, data: .sample)
}
