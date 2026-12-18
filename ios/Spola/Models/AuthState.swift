import Foundation

struct AuthState: Codable, Sendable {
    let authenticated: Bool
    let user: String
    let method: String
    let passkeys: Int
    let setupRequired: Bool
    let tailnetUrl: String
    let viaTailnet: Bool
}
