import SwiftUI
import UIKit
import UniformTypeIdentifiers

@Observable
final class ShareState {
    var status: Status = .loading

    enum Status {
        case loading
        case success(String)
        case needsAuth
        case error(String)
    }
}

struct ShareView: View {
    let state: ShareState
    let onRetry: () -> Void
    let onDismiss: () -> Void
    let onOpenApp: () -> Void

    var body: some View {
        VStack(spacing: 16) {
            switch state.status {
            case .loading:
                ProgressView()
                Text("Shortening…")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)

            case .success(let shortURL):
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 44))
                    .foregroundStyle(.green)
                Text(shortURL)
                    .font(.system(.body, design: .monospaced))
                    .foregroundStyle(.primary)
                Text("Copied to clipboard")
                    .font(.caption)
                    .foregroundStyle(.secondary)

            case .needsAuth:
                Image(systemName: "lock.fill")
                    .font(.system(size: 36))
                    .foregroundStyle(.orange)
                Text("Sign in to spola first")
                    .font(.subheadline)
                Button("Open spola", action: onOpenApp)
                    .buttonStyle(.borderedProminent)
                Button("Cancel", action: onDismiss)
                    .foregroundStyle(.secondary)

            case .error(let message):
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 36))
                    .foregroundStyle(.red)
                Text(message)
                    .font(.subheadline)
                    .multilineTextAlignment(.center)
                HStack(spacing: 12) {
                    Button("Retry", action: onRetry)
                        .buttonStyle(.borderedProminent)
                    Button("Cancel", action: onDismiss)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

@objc(ShareViewController)
class ShareViewController: UIViewController {
    private let state = ShareState()
    private var targetURL: URL?

    override func viewDidLoad() {
        super.viewDidLoad()
        let hostingView = UIHostingController(rootView: ShareView(
            state: state,
            onRetry: { [weak self] in self?.shortenURL() },
            onDismiss: { [weak self] in self?.dismiss() },
            onOpenApp: { [weak self] in
                self?.openMainApp()
                self?.dismiss()
            }
        ))
        addChild(hostingView)
        view.addSubview(hostingView.view)
        hostingView.view.translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            hostingView.view.topAnchor.constraint(equalTo: view.topAnchor),
            hostingView.view.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            hostingView.view.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            hostingView.view.trailingAnchor.constraint(equalTo: view.trailingAnchor),
        ])
        hostingView.didMove(toParent: self)
        extractURL()
    }

    private func extractURL() {
        guard let items = extensionContext?.inputItems as? [NSExtensionItem] else {
            state.status = .error("No items received")
            return
        }
        for item in items {
            for provider in item.attachments ?? [] {
                if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier) {
                    provider.loadItem(forTypeIdentifier: UTType.url.identifier) { [weak self] data, _ in
                        let url: URL? = data as? URL ?? (data as? String).flatMap(URL.init(string:))
                        DispatchQueue.main.async {
                            if let url {
                                self?.targetURL = url
                                self?.shortenURL()
                            } else {
                                self?.state.status = .error("Could not read URL")
                            }
                        }
                    }
                    return
                }
            }
        }
        state.status = .error("No URL found")
    }

    private func shortenURL() {
        guard let targetURL else { return }
        state.status = .loading

        Task {
            do {
                let slug = try await createLink(target: targetURL.absoluteString)
                let shortURL = "https://ohto.nl/\(slug)"
                UIPasteboard.general.string = shortURL
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                state.status = .success(shortURL)
                try? await Task.sleep(for: .seconds(1.2))
                dismiss()
            } catch ShareError.unauthorized {
                state.status = .needsAuth
            } catch {
                state.status = .error(error.localizedDescription)
            }
        }
    }

    private func dismiss() {
        extensionContext?.completeRequest(returningItems: nil)
    }

    private func openMainApp() {
        guard let url = URL(string: "spola://") else { return }
        var responder: UIResponder? = self
        while let r = responder {
            if let app = r as? UIApplication {
                app.open(url)
                return
            }
            responder = r.next
        }
    }

    private enum ShareError: Error {
        case unauthorized
        case serverError(String)
    }

    private func createLink(target: String) async throws -> String {
        let endpoint = extensionEndpoint()
        let url = URL(string: "\(endpoint)/api/v1/links")!
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("1", forHTTPHeaderField: "X-Spola")
        if let cookie = loadSessionCookie() {
            request.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        request.httpBody = try JSONEncoder().encode(["target": target])

        let (data, response) = try await URLSession.shared.data(for: request)
        let http = response as! HTTPURLResponse

        if http.statusCode == 401 || http.statusCode == 403 {
            throw ShareError.unauthorized
        }
        guard http.statusCode == 201 else {
            let body = try? JSONDecoder().decode([String: String].self, from: data)
            throw ShareError.serverError(body?["error"] ?? "HTTP \(http.statusCode)")
        }

        struct LinkResponse: Decodable { let slug: String }
        return try JSONDecoder().decode(LinkResponse.self, from: data).slug
    }

    private func extensionEndpoint() -> String {
        let defaults = UserDefaults(suiteName: "group.casa.alpina.spola")
        return defaults?.string(forKey: "cachedEndpoint") ?? "https://spola.alpina.casa"
    }

    private func loadSessionCookie() -> String? {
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
}
