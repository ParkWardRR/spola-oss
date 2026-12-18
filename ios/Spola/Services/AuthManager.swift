import AuthenticationServices
import Foundation

@Observable
final class AuthManager: NSObject, @unchecked Sendable {
    private let client: SpolaClient
    private let rpID = "spola.alpina.casa"

    var authState: AuthState?
    var isSigningIn = false
    var error: String?

    private var continuation: CheckedContinuation<ASAuthorizationCredential, Error>?

    init(client: SpolaClient) {
        self.client = client
    }

    func refresh() async {
        do {
            authState = try await client.fetchAuth()
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    @MainActor
    func signIn() async {
        isSigningIn = true
        error = nil
        defer { isSigningIn = false }

        do {
            let beginData = try await beginLogin()

            guard let options = beginData["options"] as? [String: Any],
                  let publicKey = options["publicKey"] as? [String: Any],
                  let challengeB64 = publicKey["challenge"] as? String,
                  let challengeData = Data(base64URLEncoded: challengeB64),
                  let ceremony = beginData["ceremony"] as? String else {
                throw SpolaError.serverError("Bad login response")
            }

            var allowedCredentials: [ASAuthorizationPlatformPublicKeyCredentialDescriptor] = []
            if let creds = publicKey["allowCredentials"] as? [[String: Any]] {
                for cred in creds {
                    if let idB64 = cred["id"] as? String,
                       let idData = Data(base64URLEncoded: idB64) {
                        allowedCredentials.append(
                            ASAuthorizationPlatformPublicKeyCredentialDescriptor(
                                credentialID: idData))
                    }
                }
            }

            let provider = ASAuthorizationPlatformPublicKeyCredentialProvider(relyingPartyIdentifier: rpID)
            let request = provider.createCredentialAssertionRequest(challenge: challengeData)
            if !allowedCredentials.isEmpty {
                request.allowedCredentials = allowedCredentials
            }

            let credential = try await performAuthorization(request: request)
            guard let assertion = credential as? ASAuthorizationPlatformPublicKeyCredentialAssertion else {
                throw SpolaError.serverError("Unexpected credential type")
            }

            try await finishLogin(ceremony: ceremony, assertion: assertion)
            await refresh()
        } catch let err as ASAuthorizationError where err.code == .canceled {
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    func signOut() async {
        do {
            let _: [String: String] = try await postEmpty("/api/v1/auth/logout")
            client.sessionCookie = nil
            authState = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    // MARK: - Passkey ceremony

    private func beginLogin() async throws -> [String: Any] {
        guard let url = URL(string: client.baseURL + "/api/v1/auth/passkey/login/begin") else {
            throw SpolaError.serverError("Bad URL")
        }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        req.setValue("1", forHTTPHeaderField: "X-Spola")
        if let cookie = client.sessionCookie {
            req.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        let (data, _) = try await URLSession.shared.data(for: req)
        guard let json = try JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw SpolaError.serverError("Bad JSON")
        }
        return json
    }

    private func finishLogin(ceremony: String, assertion: ASAuthorizationPlatformPublicKeyCredentialAssertion) async throws {
        let encoded = ceremony.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? ceremony
        guard let url = URL(string: client.baseURL + "/api/v1/auth/passkey/login/finish?ceremony=\(encoded)") else {
            throw SpolaError.serverError("Bad URL")
        }

        let body: [String: Any] = [
            "id": assertion.credentialID.base64URLEncodedString(),
            "rawId": assertion.credentialID.base64URLEncodedString(),
            "type": "public-key",
            "response": [
                "authenticatorData": assertion.rawAuthenticatorData.base64URLEncodedString(),
                "clientDataJSON": assertion.rawClientDataJSON.base64URLEncodedString(),
                "signature": assertion.signature.base64URLEncodedString(),
                "userHandle": assertion.userID.base64URLEncodedString(),
            ],
        ]

        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        req.setValue("1", forHTTPHeaderField: "X-Spola")
        if let cookie = client.sessionCookie {
            req.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        req.httpBody = try JSONSerialization.data(withJSONObject: body)

        let (_, response) = try await URLSession.shared.data(for: req)
        guard let http = response as? HTTPURLResponse else { return }

        if let headers = http.allHeaderFields as? [String: String], let u = http.url {
            let cookies = HTTPCookie.cookies(withResponseHeaderFields: headers, for: u)
            if let session = cookies.first(where: { $0.name == "spola_session" }) {
                client.sessionCookie = session.value
            }
        }

        guard (200..<300).contains(http.statusCode) else {
            throw SpolaError.serverError("Login failed: HTTP \(http.statusCode)")
        }
    }

    private func postEmpty<T: Decodable>(_ path: String) async throws -> T {
        guard let url = URL(string: client.baseURL + path) else {
            throw SpolaError.serverError("Bad URL")
        }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        req.setValue("1", forHTTPHeaderField: "X-Spola")
        if let cookie = client.sessionCookie {
            req.setValue("spola_session=\(cookie)", forHTTPHeaderField: "Cookie")
        }
        let (data, _) = try await URLSession.shared.data(for: req)
        return try JSONDecoder().decode(T.self, from: data)
    }

    @MainActor
    private func performAuthorization(request: ASAuthorizationRequest) async throws -> ASAuthorizationCredential {
        try await withCheckedThrowingContinuation { cont in
            self.continuation = cont
            let controller = ASAuthorizationController(authorizationRequests: [request])
            controller.delegate = self
            controller.performRequests()
        }
    }
}

extension AuthManager: ASAuthorizationControllerDelegate {
    func authorizationController(controller: ASAuthorizationController,
                                 didCompleteWithAuthorization authorization: ASAuthorization) {
        continuation?.resume(returning: authorization.credential)
        continuation = nil
    }

    func authorizationController(controller: ASAuthorizationController,
                                 didCompleteWithError error: Error) {
        continuation?.resume(throwing: error)
        continuation = nil
    }
}

// MARK: - Base64URL helpers

extension Data {
    init?(base64URLEncoded string: String) {
        var s = string.replacingOccurrences(of: "-", with: "+")
                      .replacingOccurrences(of: "_", with: "/")
        let pad = s.count % 4
        if pad > 0 { s += String(repeating: "=", count: 4 - pad) }
        self.init(base64Encoded: s)
    }

    func base64URLEncodedString() -> String {
        base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }
}
