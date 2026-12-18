import SwiftUI
import CoreImage.CIFilterBuiltins

struct QRCodeView: View {
    let urlString: String
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        if let image = generateQRCode() {
            ShareLink(item: Image(uiImage: image), preview: SharePreview("QR Code", image: Image(uiImage: image))) {
                Image(uiImage: image)
                    .interpolation(.none)
                    .resizable()
                    .scaledToFit()
            }
        } else {
            ContentUnavailableView("Could not generate QR code", systemImage: "qrcode")
        }
    }

    private func generateQRCode() -> UIImage? {
        let context = CIContext()
        let filter = CIFilter.qrCodeGenerator()
        guard let data = urlString.data(using: .utf8) else { return nil }
        filter.message = data
        filter.correctionLevel = "M"

        guard let ciImage = filter.outputImage else { return nil }

        let fg = colorScheme == .dark ? CIColor.white : CIColor.black
        let bg = colorScheme == .dark ? CIColor.black : CIColor.white

        let colorFilter = CIFilter.falseColor()
        colorFilter.inputImage = ciImage
        colorFilter.color0 = fg
        colorFilter.color1 = bg

        guard let coloredImage = colorFilter.outputImage else { return nil }

        let scale = 10.0
        let transformed = coloredImage.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        guard let cgImage = context.createCGImage(transformed, from: transformed.extent) else { return nil }

        return UIImage(cgImage: cgImage)
    }
}
