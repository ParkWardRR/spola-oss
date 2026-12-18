import Foundation

struct Meta: Codable, Sendable {
    let version: String
    let linkUrl: String
}

struct HealthCheck: Codable, Identifiable, Sendable {
    var id: String { name }
    let name: String
    let status: String
    let detail: String
    let elapsed: Int
}

struct UploadTicket: Codable, Sendable {
    let id: String
    let name: String
    let size: Int64
    let contentType: String
    let storagePath: String
    let createdAt: String
    let slug: String
}

struct CreateUploadResponse: Codable, Sendable {
    let upload: UploadTicket
    let putUrl: String
    let slug: String
}

struct CompleteUploadResponse: Codable, Sendable {
    let file: SpolaFile
    let upload: UploadTicket
}

enum SpolaError: Error, LocalizedError, Sendable {
    case unauthorized
    case serverError(String)
    case networkError(Error)

    var errorDescription: String? {
        switch self {
        case .unauthorized: "Sign in to continue"
        case .serverError(let msg): msg
        case .networkError(let err): err.localizedDescription
        }
    }
}

private struct ErrorBody: Codable {
    let error: String?
}

@Observable
final class SpolaClient: @unchecked Sendable {
    private static let tailnetURL = "http://cairn.fable-minnow.ts.net:8091"
    private static let publicURL = "https://spola.alpina.casa"
    private nonisolated(unsafe) static let defaults = UserDefaults(suiteName: "group.casa.alpina.spola")!
    private static let cookieKey = "session_cookie"
    private static let endpointKey = "resolved_endpoint"

    private(set) var baseURL: String
    private let session: URLSession

    init() {
        baseURL = Self.defaults.string(forKey: Self.endpointKey) ?? Self.publicURL
        let config = URLSessionConfiguration.default
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        session = URLSession(configuration: config)
    }

    func resolveEndpoint() async {
        let probe = URLRequest(url: URL(string: Self.tailnetURL + "/healthz")!,
                               timeoutInterval: 1)
        do {
            let (_, resp) = try await session.data(for: probe)
            if let http = resp as? HTTPURLResponse, http.statusCode == 200 {
                baseURL = Self.tailnetURL
                Self.defaults.set(baseURL, forKey: Self.endpointKey)
                return
            }
        } catch {}
        baseURL = Self.publicURL
        Self.defaults.set(baseURL, forKey: Self.endpointKey)
    }

    var sessionCookie: String? {
        get {
            guard let data = Keychain.load(key: Self.cookieKey) else { return nil }
            return String(data: data, encoding: .utf8)
        }
        set {
            if let v = newValue, let data = v.data(using: .utf8) {
                Keychain.save(key: Self.cookieKey, data: data)
            } else {
                Keychain.delete(key: Self.cookieKey)
            }
        }
    }

    // MARK: - Auth

    func fetchAuth() async throws -> AuthState {
        try await get("/api/v1/auth/me")
    }

    // MARK: - Links

    func fetchLinks() async throws -> [Link] {
        try await get("/api/v1/links")
    }

    func createLink(target: String, slug: String? = nil, status: Int = 302) async throws -> Link {
        var body: [String: Any] = ["target": target, "status": status]
        if let s = slug, !s.isEmpty { body["slug"] = s }
        return try await post("/api/v1/links", body: body)
    }

    func deleteLink(slug: String) async throws {
        let _: [String: String] = try await request("DELETE", path: "/api/v1/links/\(slug.urlEncoded)")
        return
    }

    func fetchMeta() async throws -> Meta {
        try await get("/api/v1/meta")
    }

    func verifyLink(slug: String) async throws -> [HealthCheck] {
        try await get("/api/v1/links/\(slug.urlEncoded)/verify")
    }

    // MARK: - Files

    func fetchFiles() async throws -> [SpolaFile] {
        try await get("/api/v1/files")
    }

    func createUpload(name: String, size: Int64, contentType: String) async throws -> CreateUploadResponse {
        try await post("/api/v1/uploads", body: [
            "name": name,
            "size": size,
            "contentType": contentType,
        ] as [String: Any])
    }

    func completeUpload(id: String) async throws -> CompleteUploadResponse {
        try await post("/api/v1/uploads/\(id.urlEncoded)/complete")
    }

    func revokeFile(id: String) async throws {
        let _: [String: String] = try await post("/api/v1/files/\(id.urlEncoded)/revoke")
    }

    func deleteFile(id: String) async throws {
        let _: [String: String] = try await request("DELETE", path: "/api/v1/files/\(id.urlEncoded)")
    }

    // MARK: - S3 upload

    func uploadToS3(putUrl: String, fileURL: URL, contentType: String,
                    progress: (@Sendable (Double) -> Void)? = nil) async throws {
        var req = URLRequest(url: URL(string: putUrl)!)
        req.httpMethod = "PUT"
        req.setValue(contentType, forHTTPHeaderField: "Content-Type")
        let (_, resp) = try await session.upload(for: req, fromFile: fileURL)
        guard let http = resp as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
            throw SpolaError.serverError("S3 upload failed")
        }
    }

    // MARK: - Internal

    private func get<T: Decodable>(_ path: String) async throws -> T {
        try await request("GET", path: path)
    }

    private func post<T: Decodable>(_ path: String, body: [String: Any]? = nil) async throws -> T {
        try await request("POST", path: path, body: body)
    }

    private func request<T: Decodable>(_ method: String, path: String,
                                        body: [String: Any]? = nil) async throws -> T {
        guard let url = URL(string: baseURL + path) else {
            throw SpolaError.serverError("Bad URL")
        }
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if method != "GET" {
            req.setValue("1", forHTTPHeaderField: "X-Spola")
        }
        if let cookie = sessionCookie {
            req.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try JSONSerialization.data(withJSONObject: body)
        }

        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            throw SpolaError.networkError(error)
        }

        guard let http = response as? HTTPURLResponse else {
            throw SpolaError.serverError("Not HTTP")
        }

        extractCookie(from: http)

        if http.statusCode == 401 || http.statusCode == 403 {
            throw SpolaError.unauthorized
        }
        guard (200..<300).contains(http.statusCode) else {
            let msg = (try? JSONDecoder().decode(ErrorBody.self, from: data))?.error
                ?? "HTTP \(http.statusCode)"
            throw SpolaError.serverError(msg)
        }
        return try JSONDecoder().decode(T.self, from: data)
    }

    private func extractCookie(from response: HTTPURLResponse) {
        guard let headers = response.allHeaderFields as? [String: String],
              let url = response.url else { return }
        let cookies = HTTPCookie.cookies(withResponseHeaderFields: headers, for: url)
        if let session = cookies.first(where: { $0.name == "spola_session" }) {
            self.sessionCookie = session.value
        }
    }
}

private extension String {
    var urlEncoded: String {
        addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? self
    }
}
