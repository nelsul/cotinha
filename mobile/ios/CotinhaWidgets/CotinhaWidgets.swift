import SwiftUI
import WidgetKit

@main
struct CotinhaWidgets: WidgetBundle {
	var body: some Widget {
		BalanceWidget()
	}
}

struct SnapshotEntry: TimelineEntry {
	let date: Date
	let data: WidgetData?
}

/// The widget shows the last snapshot the app saved: the app reloads the timeline whenever it changes, so
/// there is nothing to schedule.
struct SnapshotProvider: TimelineProvider {
	func placeholder(in context: Context) -> SnapshotEntry {
		SnapshotEntry(date: Date(), data: .sample)
	}

	func getSnapshot(in context: Context, completion: @escaping (SnapshotEntry) -> Void) {
		// The widget gallery shows the sample until the app has saved something.
		completion(SnapshotEntry(date: Date(), data: WidgetStore.load() ?? (context.isPreview ? .sample : nil)))
	}

	func getTimeline(in context: Context, completion: @escaping (Timeline<SnapshotEntry>) -> Void) {
		completion(Timeline(entries: [SnapshotEntry(date: Date(), data: WidgetStore.load())], policy: .never))
	}
}

extension WidgetData {
	/// What the gallery shows before the app has saved anything.
	static var sample: WidgetData {
		WidgetData(
			updatedAt: "", toReceiveCents: 15_000, toPayCents: 3_550, toConfirm: 1,
			people: [
				Person(id: "", name: "Ana", netCents: 9_000),
				Person(id: "", name: "Davi", netCents: 6_000),
				Person(id: "", name: "Lia", netCents: -3_550)
			],
			unread: 2
		)
	}
}
