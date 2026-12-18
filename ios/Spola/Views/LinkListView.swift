import SwiftUI
import CoreSpotlight

struct LinkListView: View {
    @Environment(SpolaClient.self) private var client
    @State private var links: [Link] = []
    @State private var searchText = ""
    @State private var selectedLink: Link?
    @State private var copiedSlug: String?
    @State private var linkBaseURL = ""

    private var filtered: [Link] {
        guard !searchText.isEmpty else { return links }
        let q = searchText.lowercased()
        return links.filter { $0.slug.lowercased().contains(q) || $0.target.lowercased().contains(q) }
    }

    var body: some View {
        NavigationStack {
            Group {
                if links.isEmpty {
                    ContentUnavailableView {
                        Label("No Links", systemImage: "link.badge.plus")
                    } description: {
                        Text("Create your first link to get started.")
                    }
                } else {
                    List {
                        ForEach(filtered) { link in
                            NavigationLink(value: link) {
                                LinkRow(link: link, linkBaseURL: linkBaseURL)
                            }
                            .swipeActions(edge: .trailing, allowsFullSwipe: true) {
                                Button(role: .destructive) {
                                    Task { await deleteLink(link) }
                                } label: {
                                    Label("Delete", systemImage: "trash")
                                }
                            }
                            .contextMenu {
                                Button { copyShortURL(link) } label: {
                                    Label("Copy URL", systemImage: "doc.on.doc")
                                }
                                Button { copyMarkdown(link) } label: {
                                    Label("Copy Markdown", systemImage: "text.badge.checkmark")
                                }
                                ShareLink(item: URL(string: shortURL(link))!) {
                                    Label("Share", systemImage: "square.and.arrow.up")
                                }
                                Button { selectedLink = link } label: {
                                    Label("QR Code", systemImage: "qrcode")
                                }
                                Divider()
                                Button(role: .destructive) {
                                    Task { await deleteLink(link) }
                                } label: {
                                    Label("Delete", systemImage: "trash")
                                }
                            }
                            .onTapGesture {
                                copyShortURL(link)
                            }
                        }
                    }
                    .searchable(text: $searchText, prompt: "Filter links")
                }
            }
            .navigationTitle("Links")
            .refreshable { await load() }
            .navigationDestination(for: Link.self) { link in
                LinkDetailView(link: link, linkBaseURL: linkBaseURL)
            }
            .sheet(item: $selectedLink) { link in
                NavigationStack {
                    QRCodeView(urlString: shortURL(link))
                        .padding(40)
                        .navigationTitle(link.slug)
                        .navigationBarTitleDisplayMode(.inline)
                        .toolbar {
                            ToolbarItem(placement: .cancellationAction) {
                                Button("Done") { selectedLink = nil }
                            }
                        }
                }
                .presentationDetents([.medium])
            }
            .overlay(alignment: .bottom) {
                if let slug = copiedSlug {
                    Text("Copied \(slug)")
                        .font(.subheadline.weight(.medium))
                        .padding(.horizontal, 16)
                        .padding(.vertical, 10)
                        .background(.ultraThinMaterial, in: Capsule())
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                        .padding(.bottom, 8)
                        .onAppear {
                            Task {
                                try? await Task.sleep(for: .seconds(1.5))
                                withAnimation { copiedSlug = nil }
                            }
                        }
                }
            }
            .task { await load() }
        }
    }

    private func shortURL(_ link: Link) -> String {
        let base = linkBaseURL.isEmpty ? "https://ohto.nl" : linkBaseURL
        return "\(base)/\(link.slug)"
    }

    private func copyShortURL(_ link: Link) {
        UIPasteboard.general.string = shortURL(link)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation { copiedSlug = link.slug }
    }

    private func copyMarkdown(_ link: Link) {
        let url = shortURL(link)
        UIPasteboard.general.string = "[\(link.slug)](\(url))"
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation { copiedSlug = link.slug }
    }

    private func load() async {
        do {
            links = try await client.fetchLinks()
            let meta = try await client.fetchMeta()
            linkBaseURL = meta.linkUrl
            indexForSpotlight()
        } catch {}
    }

    private func deleteLink(_ link: Link) async {
        do {
            try await client.deleteLink(slug: link.slug)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            await load()
            deindexFromSpotlight(link)
        } catch {}
    }

    private func indexForSpotlight() {
        let items = links.map { link in
            let attrs = CSSearchableItemAttributeSet(contentType: .url)
            attrs.title = link.slug
            attrs.contentDescription = link.target
            attrs.url = URL(string: shortURL(link))
            return CSSearchableItem(
                uniqueIdentifier: "link.\(link.slug)",
                domainIdentifier: "casa.alpina.spola.links",
                attributeSet: attrs
            )
        }
        CSSearchableIndex.default().indexSearchableItems(items)
    }

    private func deindexFromSpotlight(_ link: Link) {
        CSSearchableIndex.default().deleteSearchableItems(withIdentifiers: ["link.\(link.slug)"])
    }
}
