import AppIntents
import UIKit

struct ShortenURLIntent: AppIntent {
    static let title: LocalizedStringResource = "Shorten URL"
    static let description: IntentDescription = "Create a short link with spola"

    @Parameter(title: "URL to shorten")
    var url: URL?

    static var parameterSummary: some ParameterSummary {
        Summary("Shorten \(\.$url)")
    }

    func perform() async throws -> some IntentResult & ReturnsValue<String> & ProvidesDialog {
        let target: URL
        if let url {
            target = url
        } else if let clipboardURL = UIPasteboard.general.url {
            target = clipboardURL
        } else if let clipboardString = UIPasteboard.general.string,
                  let parsed = URL(string: clipboardString),
                  parsed.scheme == "http" || parsed.scheme == "https" {
            target = parsed
        } else {
            throw ShortenError.noURL
        }

        let slug = try await createLink(target: target.absoluteString)
        let shortURL = "https://ohto.nl/\(slug)"
        UIPasteboard.general.string = shortURL

        return .result(
            value: shortURL,
            dialog: "Shortened to \(shortURL) — copied to clipboard"
        )
    }

    private func createLink(target: String) async throws -> String {
        let endpoint = intentEndpoint()
        guard let apiURL = URL(string: "\(endpoint)/api/v1/links") else {
            throw ShortenError.invalidEndpoint
        }

        var request = URLRequest(url: apiURL)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("1", forHTTPHeaderField: "X-Spola")
        if let cookie = intentSessionCookie() {
            request.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        request.httpBody = try JSONEncoder().encode(["target": target])

        let (data, response) = try await URLSession.shared.data(for: request)
        let http = response as! HTTPURLResponse

        guard http.statusCode == 201 else {
            if http.statusCode == 401 || http.statusCode == 403 {
                throw ShortenError.unauthorized
            }
            struct ErrorBody: Decodable { let error: String? }
            let body = try? JSONDecoder().decode(ErrorBody.self, from: data)
            throw ShortenError.serverError(body?.error ?? "HTTP \(http.statusCode)")
        }

        struct LinkResponse: Decodable { let slug: String }
        return try JSONDecoder().decode(LinkResponse.self, from: data).slug
    }

    enum ShortenError: Error, CustomLocalizedStringResourceConvertible {
        case noURL
        case unauthorized
        case invalidEndpoint
        case serverError(String)

        var localizedStringResource: LocalizedStringResource {
            switch self {
            case .noURL:
                "No URL found. Copy a URL first or provide one."
            case .unauthorized:
                "Sign in to spola first."
            case .invalidEndpoint:
                "Could not connect to spola server."
            case .serverError(let msg):
                "Server error: \(msg)"
            }
        }
    }
}

struct SpolaShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(
            intent: ShortenURLIntent(),
            phrases: [
                "Shorten this link with \(.applicationName)",
                "Create short link with \(.applicationName)",
                "Shorten URL with \(.applicationName)",
            ],
            shortTitle: "Shorten URL",
            systemImageName: "link.badge.plus"
        )
    }
}

private func intentEndpoint() -> String {
    UserDefaults(suiteName: "group.casa.alpina.spola")?.string(forKey: "cachedEndpoint")
        ?? "https://spola.alpina.casa"
}

private func intentSessionCookie() -> String? {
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
