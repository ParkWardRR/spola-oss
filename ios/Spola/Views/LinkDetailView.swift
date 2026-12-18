import SwiftUI

struct LinkDetailView: View {
    @Environment(SpolaClient.self) private var client
    @Environment(\.dismiss) private var dismiss
    let link: Link
    let linkBaseURL: String

    @State private var checks: [HealthCheck] = []
    @State private var loadingChecks = false
    @State private var showDeleteAlert = false
    @State private var copiedFormat: String?
    init(link: Link, linkBaseURL: String) {
        self.link = link
        self.linkBaseURL = linkBaseURL
    }

    private var shortURL: String {
        let base = linkBaseURL.isEmpty ? "https://ohto.nl" : linkBaseURL
        return "\(base)/\(link.slug)"
    }

    var body: some View {
        List {
            Section("Link") {
                LabeledContent("Slug") {
                    Text("/\(link.slug)")
                        .font(.system(.body, design: .monospaced))
                        .foregroundStyle(Color.accentColor)
                }

                LabeledContent("Target") {
                    Text(link.target)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }

                LabeledContent("Redirect") {
                    Text(link.status == 301 ? "301 Permanent" : "302 Temporary")
                }
            }

            Section("Stats") {
                LabeledContent("Hits", value: "\(link.hits)")
                if let date = ISO8601DateFormatter().date(from: link.createdAt) {
                    LabeledContent("Created") { Text(date, style: .date) }
                }
                if let date = ISO8601DateFormatter().date(from: link.updatedAt) {
                    LabeledContent("Updated") { Text(date, style: .relative) }
                }
            }

            Section("QR Code") {
                QRCodeView(urlString: shortURL)
                    .frame(maxWidth: .infinity)
                    .frame(height: 200)
                    .listRowInsets(EdgeInsets(top: 16, leading: 16, bottom: 16, trailing: 16))
            }

            Section("Copy") {
                copyButton("Short URL", value: shortURL, format: "url")
                copyButton("Markdown", value: "[\(link.slug)](\(shortURL))", format: "markdown")
                copyButton("HTML", value: "<a href=\"\(shortURL)\">\(link.slug)</a>", format: "html")
                copyButton("Target URL", value: link.target, format: "target")
            }

            Section("Health Checks") {
                if loadingChecks {
                    HStack {
                        ProgressView()
                        Text("Running checks…")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                } else if checks.isEmpty {
                    Button("Run Health Checks") {
                        Task { await runChecks() }
                    }
                } else {
                    ForEach(checks) { check in
                        HealthCheckRow(check: check)
                    }
                    Button("Re-run") {
                        Task { await runChecks() }
                    }
                    .font(.subheadline)
                }
            }

            Section {
                Button("Delete Link", role: .destructive) {
                    showDeleteAlert = true
                }
            }
        }
        .navigationTitle(link.slug)
        .navigationBarTitleDisplayMode(.inline)
        .alert("Delete Link", isPresented: $showDeleteAlert) {
            Button("Cancel", role: .cancel) {}
            Button("Delete", role: .destructive) {
                Task { await deleteLink() }
            }
        } message: {
            Text("This will permanently delete /\(link.slug). This cannot be undone.")
        }
        .overlay(alignment: .bottom) {
            if let format = copiedFormat {
                Text("Copied \(format)")
                    .font(.subheadline.weight(.medium))
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(.ultraThinMaterial, in: Capsule())
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .padding(.bottom, 8)
                    .onAppear {
                        Task {
                            try? await Task.sleep(for: .seconds(1.5))
                            withAnimation { copiedFormat = nil }
                        }
                    }
            }
        }
    }

    private func copyButton(_ label: String, value: String, format: String) -> some View {
        Button {
            UIPasteboard.general.string = value
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation { copiedFormat = format }
        } label: {
            HStack {
                Text(label)
                Spacer()
                Text(value)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .frame(maxWidth: 180, alignment: .trailing)
            }
        }
    }

    private func runChecks() async {
        loadingChecks = true
        do {
            checks = try await client.verifyLink(slug: link.slug)
        } catch {}
        loadingChecks = false
    }

    private func deleteLink() async {
        do {
            try await client.deleteLink(slug: link.slug)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            dismiss()
        } catch {}
    }
}
