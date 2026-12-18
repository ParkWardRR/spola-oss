import SwiftUI

struct LinkRow: View {
    let link: Link
    let linkBaseURL: String

    var shortURL: String {
        let base = linkBaseURL.isEmpty ? "https://ohto.nl" : linkBaseURL
        return "\(base)/\(link.slug)"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text("/\(link.slug)")
                    .font(.system(.body, design: .monospaced))
                    .foregroundStyle(Color.accentColor)
                    .lineLimit(1)

                Spacer()

                if link.hits > 0 {
                    Text("\(link.hits)")
                        .font(.caption2.weight(.medium))
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(.fill.tertiary)
                        .clipShape(Capsule())
                }
            }

            Text(link.target)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.middle)

            if let date = ISO8601DateFormatter().date(from: link.createdAt) {
                Text(date, style: .relative)
                    .font(.caption)
                    .foregroundStyle(.tertiary)
            }
        }
        .padding(.vertical, 2)
    }
}
