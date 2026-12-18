import SwiftUI
import PhotosUI
import UniformTypeIdentifiers

struct FilesView: View {
    @Environment(SpolaClient.self) private var client
    @State private var files: [SpolaFile] = []
    @State private var linkBaseURL = ""
    @State private var selectedPhoto: PhotosPickerItem?
    @State private var showFilePicker = false
    @State private var uploadProgress: Double?
    @State private var uploadFileName: String?
    @State private var copiedSlug: String?

    var body: some View {
        NavigationStack {
            Group {
                if files.isEmpty && uploadProgress == nil {
                    ContentUnavailableView {
                        Label("No Files", systemImage: "doc.badge.plus")
                    } description: {
                        Text("Upload a file to share it with a short link.")
                    }
                } else {
                    List {
                        if let progress = uploadProgress {
                            Section("Uploading") {
                                VStack(alignment: .leading, spacing: 8) {
                                    Text(uploadFileName ?? "File")
                                        .font(.subheadline.weight(.medium))
                                    ProgressView(value: progress)
                                        .tint(Color.accentColor)
                                    Text("\(Int(progress * 100))%")
                                        .font(.caption.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                }
                                .padding(.vertical, 4)
                            }
                        }

                        Section {
                            ForEach(files) { file in
                                fileRow(file)
                                    .swipeActions(edge: .trailing) {
                                        Button(role: .destructive) {
                                            Task { await deleteFile(file) }
                                        } label: {
                                            Label("Delete", systemImage: "trash")
                                        }

                                        if !file.revoked {
                                            Button {
                                                Task { await revokeFile(file) }
                                            } label: {
                                                Label("Revoke", systemImage: "nosign")
                                            }
                                            .tint(.orange)
                                        }
                                    }
                                    .onTapGesture { copyFileURL(file) }
                            }
                        }
                    }
                }
            }
            .navigationTitle("Files")
            .toolbar {
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        PhotosPicker(selection: $selectedPhoto, matching: .any(of: [.images, .videos])) {
                            Label("Photo Library", systemImage: "photo")
                        }
                        Button {
                            showFilePicker = true
                        } label: {
                            Label("Browse Files", systemImage: "folder")
                        }
                    } label: {
                        Image(systemName: "plus")
                    }
                }
            }
            .refreshable { await load() }
            .onChange(of: selectedPhoto) { _, item in
                guard let item else { return }
                Task { await uploadPhotoItem(item) }
                selectedPhoto = nil
            }
            .fileImporter(isPresented: $showFilePicker, allowedContentTypes: [.item], allowsMultipleSelection: false) { result in
                guard case .success(let urls) = result, let url = urls.first else { return }
                Task { await uploadFileAt(url) }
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

    @ViewBuilder
    private func fileRow(_ file: SpolaFile) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(file.name)
                    .font(.subheadline.weight(.medium))
                    .lineLimit(1)

                HStack(spacing: 8) {
                    Text(formatSize(file.size))
                        .font(.caption)
                        .foregroundStyle(.secondary)

                    Text("/\(file.slug)")
                        .font(.caption.monospaced())
                        .foregroundStyle(Color.accentColor)
                }
            }

            Spacer()

            if file.revoked {
                Text("Revoked")
                    .font(.caption2.weight(.medium))
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(.red.opacity(0.15))
                    .foregroundStyle(.red)
                    .clipShape(Capsule())
            } else {
                HStack(spacing: 4) {
                    Circle()
                        .fill(.green)
                        .frame(width: 6, height: 6)
                    Text("Live")
                        .font(.caption2.weight(.medium))
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(.green.opacity(0.15))
                .foregroundStyle(.green)
                .clipShape(Capsule())
            }
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        do {
            files = try await client.fetchFiles()
            let meta = try await client.fetchMeta()
            linkBaseURL = meta.linkUrl
        } catch {}
    }

    private func copyFileURL(_ file: SpolaFile) {
        guard !file.revoked else { return }
        let base = linkBaseURL.isEmpty ? "https://ohto.nl" : linkBaseURL
        UIPasteboard.general.string = "\(base)/\(file.slug)"
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation { copiedSlug = file.slug }
    }

    private func revokeFile(_ file: SpolaFile) async {
        do {
            try await client.revokeFile(id: file.id)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            await load()
        } catch {}
    }

    private func deleteFile(_ file: SpolaFile) async {
        do {
            try await client.deleteFile(id: file.id)
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            await load()
        } catch {}
    }

    private func uploadPhotoItem(_ item: PhotosPickerItem) async {
        guard let data = try? await item.loadTransferable(type: Data.self) else { return }
        let contentType = item.supportedContentTypes.first
        let ext = contentType?.preferredFilenameExtension ?? "dat"
        let mime = contentType?.preferredMIMEType ?? "application/octet-stream"
        let name = "photo.\(ext)"
        await performUpload(name: name, data: data, contentType: mime)
    }

    private func uploadFileAt(_ url: URL) async {
        guard url.startAccessingSecurityScopedResource() else { return }
        defer { url.stopAccessingSecurityScopedResource() }
        guard let data = try? Data(contentsOf: url) else { return }
        let mime = UTType(filenameExtension: url.pathExtension)?.preferredMIMEType ?? "application/octet-stream"
        await performUpload(name: url.lastPathComponent, data: data, contentType: mime)
    }

    private func performUpload(name: String, data: Data, contentType: String) async {
        uploadFileName = name
        uploadProgress = 0

        do {
            let ticket = try await client.createUpload(name: name, size: Int64(data.count), contentType: contentType)

            try await uploadData(data, to: ticket.putUrl, contentType: contentType) { progress in
                Task { @MainActor in
                    uploadProgress = progress
                }
            }

            try await client.completeUpload(id: ticket.upload.id)
            UINotificationFeedbackGenerator().notificationOccurred(.success)

            let base = linkBaseURL.isEmpty ? "https://ohto.nl" : linkBaseURL
            UIPasteboard.general.string = "\(base)/\(ticket.slug)"

            await load()
        } catch {}

        withAnimation {
            uploadProgress = nil
            uploadFileName = nil
        }
    }

    private func uploadData(_ data: Data, to urlString: String, contentType: String, onProgress: @escaping @Sendable (Double) -> Void) async throws {
        guard let url = URL(string: urlString) else { throw URLError(.badURL) }
        var request = URLRequest(url: url)
        request.httpMethod = "PUT"
        request.setValue(contentType, forHTTPHeaderField: "Content-Type")

        let delegate = UploadProgressDelegate(onProgress: onProgress)
        let session = URLSession(configuration: .default, delegate: delegate, delegateQueue: nil)
        let (_, response) = try await session.upload(for: request, from: data)

        guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
            throw URLError(.badServerResponse)
        }
    }

    private func formatSize(_ bytes: Int64) -> String {
        let formatter = ByteCountFormatter()
        formatter.countStyle = .file
        return formatter.string(fromByteCount: bytes)
    }
}

final class UploadProgressDelegate: NSObject, URLSessionTaskDelegate, Sendable {
    let onProgress: @Sendable (Double) -> Void

    init(onProgress: @escaping @Sendable (Double) -> Void) {
        self.onProgress = onProgress
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didSendBodyData bytesSent: Int64, totalBytesSent: Int64, totalBytesExpectedToSend: Int64) {
        guard totalBytesExpectedToSend > 0 else { return }
        onProgress(Double(totalBytesSent) / Double(totalBytesExpectedToSend))
    }
}
