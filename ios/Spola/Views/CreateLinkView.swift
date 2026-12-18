import SwiftUI

struct CreateLinkView: View {
    @Environment(SpolaClient.self) private var client
    @Environment(\.dismiss) private var dismiss
    @State private var target = ""
    @State private var slug = ""
    @State private var status = 302
    @State private var busy = false
    @State private var createdURL: String?
    @State private var clipboardURL: URL?
    @State private var showCopied = false
    @FocusState private var targetFocused: Bool

    var body: some View {
        NavigationStack {
            Form {
                if let clipURL = clipboardURL, target.isEmpty {
                    Section {
                        Button {
                            target = clipURL.absoluteString
                            clipboardURL = nil
                        } label: {
                            HStack {
                                Image(systemName: "doc.on.clipboard")
                                    .foregroundStyle(Color.accentColor)
                                VStack(alignment: .leading) {
                                    Text("Shorten from clipboard")
                                        .font(.subheadline.weight(.medium))
                                    Text(clipURL.host() ?? clipURL.absoluteString)
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                        .lineLimit(1)
                                }
                                Spacer()
                                Image(systemName: "arrow.right.circle.fill")
                                    .foregroundStyle(Color.accentColor)
                            }
                        }
                    }
                }

                Section {
                    TextField("https://example.com/long-page", text: $target)
                        .keyboardType(.URL)
                        .textContentType(.URL)
                        .autocorrectionDisabled()
                        .textInputAutocapitalization(.never)
                        .focused($targetFocused)

                    TextField("Custom slug (optional)", text: $slug)
                        .autocorrectionDisabled()
                        .textInputAutocapitalization(.never)
                } header: {
                    Text("Target URL")
                }

                Section {
                    Picker("Redirect", selection: $status) {
                        Text("302 Temporary").tag(302)
                        Text("301 Permanent").tag(301)
                    }
                }

                if let url = createdURL {
                    Section {
                        HStack {
                            Text(url)
                                .font(.system(.body, design: .monospaced))
                                .foregroundStyle(Color.accentColor)
                                .lineLimit(1)
                                .minimumScaleFactor(0.7)

                            Spacer()

                            if showCopied {
                                Label("Copied", systemImage: "checkmark")
                                    .font(.caption.weight(.medium))
                                    .foregroundStyle(.green)
                                    .transition(.scale.combined(with: .opacity))
                            }
                        }

                        Button("Copy Again") {
                            UIPasteboard.general.string = url
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            withAnimation { showCopied = true }
                            Task {
                                try? await Task.sleep(for: .seconds(1.5))
                                withAnimation { showCopied = false }
                            }
                        }
                    } header: {
                        Text("Created")
                    }
                }
            }
            .navigationTitle("Create Link")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Create") {
                        Task { await create() }
                    }
                    .disabled(target.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || busy)
                    .bold()
                }
            }
            .onAppear {
                targetFocused = true
                Task { await checkClipboard() }
            }
            .disabled(busy)
            .interactiveDismissDisabled(busy)
        }
    }

    private func create() async {
        let trimmed = target.trimmingCharacters(in: .whitespacesAndNewlines)
        guard URL(string: trimmed) != nil else { return }
        busy = true
        do {
            let link = try await client.createLink(
                target: trimmed,
                slug: slug.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : slug.trimmingCharacters(in: .whitespacesAndNewlines),
                status: status
            )
            let meta = try await client.fetchMeta()
            let base = meta.linkUrl.isEmpty ? "https://ohto.nl" : meta.linkUrl
            let url = "\(base)/\(link.slug)"
            createdURL = url
            UIPasteboard.general.string = url
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            withAnimation { showCopied = true }
            Task {
                try? await Task.sleep(for: .seconds(2))
                withAnimation { showCopied = false }
            }
        } catch {}
        busy = false
    }

    private func checkClipboard() async {
        let monitor = ClipboardMonitor()
        await monitor.check()
        clipboardURL = monitor.detectedURL
    }
}
