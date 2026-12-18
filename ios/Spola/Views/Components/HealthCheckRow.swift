import SwiftUI

struct HealthCheckRow: View {
    let check: HealthCheck
    @State private var appeared = false

    var body: some View {
        HStack(spacing: 10) {
            statusIcon
                .font(.body)
                .frame(width: 24)

            VStack(alignment: .leading, spacing: 2) {
                Text(check.name)
                    .font(.subheadline.weight(.medium))

                Text(check.detail)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }

            Spacer()

            Text("\(check.elapsed)ms")
                .font(.caption.monospacedDigit())
                .foregroundStyle(.tertiary)
        }
        .opacity(appeared ? 1 : 0)
        .offset(y: appeared ? 0 : 8)
        .onAppear {
            withAnimation(.easeOut(duration: 0.3)) {
                appeared = true
            }
        }
    }

    @ViewBuilder
    private var statusIcon: some View {
        switch check.status {
        case "pass":
            Image(systemName: "checkmark.circle.fill")
                .foregroundStyle(.green)
        case "fail":
            Image(systemName: "xmark.circle.fill")
                .foregroundStyle(.red)
        default:
            Image(systemName: "minus.circle.fill")
                .foregroundStyle(.secondary)
        }
    }
}
