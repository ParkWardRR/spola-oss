import Foundation

struct Link: Codable, Identifiable, Hashable, Sendable {
    var id: String { slug }
    let slug: String
    let target: String
    let status: Int
    let createdAt: String
    let updatedAt: String
    let expiresAt: String?
    let hits: Int
}

struct SpolaFile: Codable, Identifiable, Sendable {
    let id: String
    let slug: String
    let name: String
    let size: Int64
    let contentType: String
    let storagePath: String
    let createdAt: String
    let expiresAt: String?
    let revoked: Bool
}
