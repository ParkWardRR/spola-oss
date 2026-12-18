import UIKit

@Observable
final class ClipboardMonitor: @unchecked Sendable {
    var detectedURL: URL?

    @MainActor
    func check() async {
        let pasteboard = UIPasteboard.general
        do {
            let patterns = try await pasteboard.detectedPatterns(for: [\.probableWebURL])
            if patterns.contains(\.probableWebURL) {
                detectedURL = pasteboard.url
            } else {
                detectedURL = nil
            }
        } catch {
            detectedURL = nil
        }
    }

    func clear() {
        detectedURL = nil
    }
}
