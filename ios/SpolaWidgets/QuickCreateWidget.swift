import WidgetKit
import SwiftUI

struct QuickCreateEntry: TimelineEntry {
    let date: Date
}

struct QuickCreateProvider: TimelineProvider {
    func placeholder(in context: Context) -> QuickCreateEntry {
        QuickCreateEntry(date: .now)
    }

    func getSnapshot(in context: Context, completion: @escaping (QuickCreateEntry) -> Void) {
        completion(QuickCreateEntry(date: .now))
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<QuickCreateEntry>) -> Void) {
        let entry = QuickCreateEntry(date: .now)
        completion(Timeline(entries: [entry], policy: .never))
    }
}

struct QuickCreateWidgetView: View {
    var body: some View {
        Link(destination: URL(string: "spola://create")!) {
            VStack(spacing: 10) {
                Image(systemName: "link.badge.plus")
                    .font(.system(size: 32))
                    .foregroundStyle(Color(hex: 0x3B82F6))
                Text("Tap to shorten")
                    .font(.caption.bold())
                    .foregroundStyle(.primary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .containerBackground(.fill.tertiary, for: .widget)
    }
}

struct QuickCreateWidget: Widget {
    let kind = "QuickCreateWidget"

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: kind, provider: QuickCreateProvider()) { _ in
            QuickCreateWidgetView()
        }
        .configurationDisplayName("Quick Shorten")
        .description("One tap to shorten a URL from your clipboard.")
        .supportedFamilies([.systemSmall])
    }
}
