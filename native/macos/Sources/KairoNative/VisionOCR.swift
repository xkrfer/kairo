import CoreGraphics
import Foundation
import Vision

struct OCRBlockPayload: Codable {
    let text: String
    let x: Double
    let y: Double
    let w: Double
    let h: Double
    let confidence: Double
}

struct OCRPayload: Codable {
    let blocks: [OCRBlockPayload]
    let barcodes: [String]
    let codeBounds: [OCRBlockPayload]
}

enum VisionFailure: Error {
    case imageCreationFailed
    case requestFailed

    var message: String {
        switch self {
        case .imageCreationFailed:
            return "ocr: image creation failed"
        case .requestFailed:
            return "ocr: vision request failed"
        }
    }
}

func makeCGImage(rgba: UnsafeRawPointer, width: Int32, height: Int32) throws -> CGImage {
    let w = Int(width)
    let h = Int(height)
    guard w > 0, h > 0 else {
        throw VisionFailure.imageCreationFailed
    }
    let byteCount = w * h * 4
    let data = Data(bytes: rgba, count: byteCount)
    guard let provider = CGDataProvider(data: data as CFData) else {
        throw VisionFailure.imageCreationFailed
    }
    // Input is an opaque top-down RGBA buffer from Go image.NRGBA. Because
    // screen frames are opaque (alpha 255), premultipliedLast bytes match
    // Go's non-premultiplied NRGBA bytes; unify the pixel format later if
    // semi-transparent annotation compositing is added.
    guard let cgImage = CGImage(
        width: w,
        height: h,
        bitsPerComponent: 8,
        bitsPerPixel: 32,
        bytesPerRow: w * 4,
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue),
        provider: provider,
        decode: nil,
        shouldInterpolate: false,
        intent: .defaultIntent
    ) else {
        throw VisionFailure.imageCreationFailed
    }
    return cgImage
}

func makeTextRecognitionRequest(correctLanguage: Bool = true) -> VNRecognizeTextRequest {
    let textRequest = VNRecognizeTextRequest()
    textRequest.recognitionLevel = .accurate
    textRequest.usesLanguageCorrection = correctLanguage
    // Vision otherwise defaults to English even on mixed Chinese/English screenshots.
    textRequest.automaticallyDetectsLanguage = true
    if let supported = try? textRequest.supportedRecognitionLanguages() {
        let preferred = ["zh-Hans", "zh-Hant", "en-US"] + Locale.preferredLanguages
        var languages: [String] = []
        for language in preferred {
            if let match = supported.first(where: { language == $0 || language.hasPrefix($0 + "-") }),
               !languages.contains(match) { languages.append(match) }
        }
        if !languages.isEmpty { textRequest.recognitionLanguages = languages }
    }
    return textRequest
}

/// Runs Apple Vision offline text and barcode recognition over a top-down RGBA buffer.
/// The image data is copied into a CGImage and never leaves the process or the network.
func recognizeImage(rgba: UnsafeRawPointer, width: Int32, height: Int32, correctLanguage: Bool = true) throws -> Data {
    let cgImage = try makeCGImage(rgba: rgba, width: width, height: height)
    let textRequest = makeTextRecognitionRequest(correctLanguage: correctLanguage)
    let barcodeRequest = VNDetectBarcodesRequest()

    let handler = VNImageRequestHandler(cgImage: cgImage, options: [:])
    do {
        try handler.perform([textRequest])
    } catch {
        throw VisionFailure.requestFailed
    }

    var blocks: [OCRBlockPayload] = []
    if let observations = textRequest.results {
        for observation in observations {
            guard let candidate = observation.topCandidates(1).first else { continue }
            let box = observation.boundingBox
            blocks.append(OCRBlockPayload(
                text: candidate.string,
                x: Double(box.origin.x),
                y: Double(box.origin.y),
                w: Double(box.size.width),
                h: Double(box.size.height),
                confidence: Double(candidate.confidence)
            ))
        }
    }

    // Barcode detection is optional; its failure must not discard recognized text.
    try? handler.perform([barcodeRequest])
    var barcodes: [String] = []
    var codeBounds: [OCRBlockPayload] = []
    if let observations = barcodeRequest.results {
        for observation in observations {
            if let payload = observation.payloadStringValue, !payload.isEmpty {
                barcodes.append(payload)
                let box = observation.boundingBox
                codeBounds.append(OCRBlockPayload(text: payload, x: box.minX, y: box.minY,
                    w: box.width, h: box.height, confidence: Double(observation.confidence)))
            }
        }
    }

    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]
    return try encoder.encode(OCRPayload(blocks: blocks, barcodes: barcodes, codeBounds: codeBounds))
}
