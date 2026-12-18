import WidgetKit
import SwiftUI

struct LinkEntry: TimelineEntry {
    let date: Date
    let links: [WidgetLink]

    struct WidgetLink: Codable, Identifiable {
        var id: String { slug }
        let slug: String
        let target: String
        let hits: Int
    }
}

struct RecentLinksProvider: TimelineProvider {
    func placeholder(in context: Context) -> LinkEntry {
        LinkEntry(date: .now, links: [
            .init(slug: "example", target: "https://example.com", hits: 42),
            .init(slug: "docs", target: "https://docs.example.com/guide", hits: 17),
            .init(slug: "repo", target: "https://github.com/example/repo", hits: 8),
        ])
    }

    func getSnapshot(in context: Context, completion: @escaping (LinkEntry) -> Void) {
        completion(LinkEntry(date: .now, links: cachedLinks()))
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<LinkEntry>) -> Void) {
        nonisolated(unsafe) let completion = completion
        Task {
            let links = await fetchLinks()
            let entry = LinkEntry(date: .now, links: links)
            let next = Calendar.current.date(byAdding: .minute, value: 15, to: .now)!
            completion(Timeline(entries: [entry], policy: .after(next)))
        }
    }

    private func fetchLinks() async -> [LinkEntry.WidgetLink] {
        let endpoint = widgetEndpoint()
        guard let url = URL(string: "\(endpoint)/api/v1/links") else { return cachedLinks() }

        var request = URLRequest(url: url)
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let cookie = widgetSessionCookie() {
            request.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }

        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard (response as? HTTPURLResponse)?.statusCode == 200 else { return cachedLinks() }

            struct APILink: Decodable {
                let slug: String
                let target: String
                let hits: Int
            }
            let apiLinks = try JSONDecoder().decode([APILink].self, from: data)
            let widgetLinks = apiLinks.prefix(5).map {
                LinkEntry.WidgetLink(slug: $0.slug, target: $0.target, hits: $0.hits)
            }

            if let encoded = try? JSONEncoder().encode(widgetLinks) {
                UserDefaults(suiteName: "group.casa.alpina.spola")?.set(encoded, forKey: "cachedWidgetLinks")
            }
            return widgetLinks
        } catch {
            return cachedLinks()
        }
    }

    private func cachedLinks() -> [LinkEntry.WidgetLink] {
        guard let data = UserDefaults(suiteName: "group.casa.alpina.spola")?.data(forKey: "cachedWidgetLinks"),
              let links = try? JSONDecoder().decode([LinkEntry.WidgetLink].self, from: data) else {
            return []
        }
        return links
    }
}

struct RecentLinksSmallView: View {
    let entry: LinkEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Image(systemName: "link")
                    .foregroundStyle(Color(hex: 0x3B82F6))
                Text("spola")
                    .font(.caption.bold())
            }
            if entry.links.isEmpty {
                Text("No links yet")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .frame(maxHeight: .infinity)
            } else {
                ForEach(entry.links.prefix(3)) { link in
                    Link(destination: URL(string: "spola://copy/\(link.slug)")!) {
                        Text("/\(link.slug)")
                            .font(.system(.caption, design: .monospaced))
                            .foregroundStyle(Color(hex: 0x3B82F6))
                            .lineLimit(1)
                    }
                }
            }
            Spacer(minLength: 0)
        }
        .containerBackground(.fill.tertiary, for: .widget)
    }
}

struct RecentLinksMediumView: View {
    let entry: LinkEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Image(systemName: "link")
                    .foregroundStyle(Color(hex: 0x3B82F6))
                Text("Recent links")
                    .font(.caption.bold())
                Spacer()
            }
            .padding(.bottom, 2)

            if entry.links.isEmpty {
                Text("No links yet")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ForEach(entry.links.prefix(5)) { link in
                    Link(destination: URL(string: "spola://copy/\(link.slug)")!) {
                        HStack {
                            Text("/\(link.slug)")
                                .font(.system(.caption, design: .monospaced))
                                .foregroundStyle(Color(hex: 0x3B82F6))
                                .lineLimit(1)
                            Spacer()
                            Text(truncateTarget(link.target))
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                            Text("\(link.hits)")
                                .font(.caption2.monospacedDigit())
                                .foregroundStyle(.tertiary)
                        }
                    }
                }
            }
            Spacer(minLength: 0)
        }
        .containerBackground(.fill.tertiary, for: .widget)
    }

    private func truncateTarget(_ target: String) -> String {
        guard let host = URL(string: target)?.host() else {
            return String(target.prefix(30))
        }
        return host
    }
}

struct RecentLinksWidget: Widget {
    let kind = "RecentLinksWidget"

    var body: some WidgetConfiguration {
        StaticConfiguration(kind: kind, provider: RecentLinksProvider()) { entry in
            switch entry.links.isEmpty {
            case true:
                RecentLinksSmallView(entry: entry)
            case false:
                RecentLinksSmallView(entry: entry)
            }
        }
        .configurationDisplayName("Recent Links")
        .description("Your most recent short links.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}

extension Color {
    init(hex: UInt, opacity: Double = 1.0) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: opacity
        )
    }
}

private func widgetEndpoint() -> String {
    UserDefaults(suiteName: "group.casa.alpina.spola")?.string(forKey: "cachedEndpoint")
        ?? "https://spola.alpina.casa"
}

private func widgetSessionCookie() -> String? {
    let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: "casa.alpina.spola",
        kSecAttrAccount as String: "sessionCookie",
        kSecAttrAccessGroup as String: "group.casa.alpina.spola",
        kSecReturnData as String: true,
        kSecMatchLimit as String: kSecMatchLimitOne,
    ]
    var result: AnyObject?
    guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
          let data = result as? Data else { return nil }
    return String(data: data, encoding: .utf8)
}
