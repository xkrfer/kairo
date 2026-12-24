import CoreGraphics
import Foundation
import NaturalLanguage
import Vision

struct PrivacyNormRect: Codable {
    let x: Double
    let y: Double
    let w: Double
    let h: Double
}

struct PrivacyLinePayload: Codable {
    let text: String
    let x: Double
    let y: Double
    let w: Double
    let h: Double
    let confidence: Double
    let charBoxes: [PrivacyNormRect]
}

struct PrivacyVisualHitPayload: Codable {
    let kind: String
    let x: Double
    let y: Double
    let w: Double
    let h: Double
    let confidence: Double
    let text: String?
}

struct PrivacySpanHitPayload: Codable {
    let lineIdx: Int
    let startRune: Int
    let endRune: Int
    let category: String
    let source: String
    let confidence: Double
}

struct PrivacyScanPayload: Codable {
    let lines: [PrivacyLinePayload]
    let visualHits: [PrivacyVisualHitPayload]
    let spanHits: [PrivacySpanHitPayload]
    let semanticAvailable: Bool
    let elapsedMs: Int
}

/// Runs Pass 1 of the on-device privacy pipeline over a top-down RGBA buffer:
/// Vision OCR with exact per-scalar bounding boxes, barcodes, human faces, and
/// offline NaturalLanguage entity recognition. All data stays inside the process.
func scanPrivacyImage(rgba: UnsafeRawPointer, width: Int32, height: Int32) throws -> Data {
    let startTime = CFAbsoluteTimeGetCurrent()
    let cgImage = try makeCGImage(rgba: rgba, width: width, height: height)

    // Dispatch onto a standard macOS GCD worker thread with an autoreleasepool
    // so Vision/TextRecognition never runs directly on a purego/Go g0 stack.
    final class Box: @unchecked Sendable {
        var result: Result<Data, Error>?
    }
    let box = Box()
    let sem = DispatchSemaphore(value: 0)
    DispatchQueue.global(qos: .userInitiated).async {
        autoreleasepool {
            box.result = Result {
                try runPrivacyScanPipeline(cgImage: cgImage, startTime: startTime)
            }
        }
        sem.signal()
    }
    sem.wait()
    switch box.result {
    case .success(let data):
        return data
    case .failure(let error):
        throw error
    case .none:
        throw VisionFailure.requestFailed
    }
}

private func runPrivacyScanPipeline(cgImage: CGImage, startTime: CFAbsoluteTime) throws -> Data {
    let textRequest = makeTextRecognitionRequest(correctLanguage: true)
    let barcodeRequest = VNDetectBarcodesRequest()
    let faceRequest = VNDetectFaceRectanglesRequest()

    let handler = VNImageRequestHandler(cgImage: cgImage, options: [:])
    do {
        try handler.perform([textRequest])
    } catch {
        throw VisionFailure.requestFailed
    }

    var lines: [PrivacyLinePayload] = []
    if let observations = textRequest.results {
        lines.reserveCapacity(observations.count)
        for observation in observations {
            guard let candidate = observation.topCandidates(1).first else { continue }
            let text = candidate.string
            if text.isEmpty { continue }
            let box = observation.boundingBox
            let charBoxes = extractCharBoxes(candidate: candidate, lineBox: box)
            lines.append(PrivacyLinePayload(
                text: text,
                x: Double(box.origin.x),
                y: Double(box.origin.y),
                w: Double(box.size.width),
                h: Double(box.size.height),
                confidence: Double(candidate.confidence),
                charBoxes: charBoxes
            ))
        }
    }

    // Visual detectors are optional; failures must not discard recognized text.
    try? handler.perform([barcodeRequest, faceRequest])

    var visualHits: [PrivacyVisualHitPayload] = []
    if let observations = barcodeRequest.results {
        for observation in observations {
            let box = observation.boundingBox
            guard box.width > 0, box.height > 0 else { continue }
            let payload = observation.payloadStringValue
            visualHits.append(PrivacyVisualHitPayload(
                kind: "barcode",
                x: Double(box.minX),
                y: Double(box.minY),
                w: Double(box.width),
                h: Double(box.height),
                confidence: Double(observation.confidence),
                text: payload
            ))
        }
    }
    if let observations = faceRequest.results {
        for observation in observations {
            let box = observation.boundingBox
            guard box.width > 0, box.height > 0 else { continue }
            visualHits.append(PrivacyVisualHitPayload(
                kind: "face",
                x: Double(box.minX),
                y: Double(box.minY),
                w: Double(box.width),
                h: Double(box.height),
                confidence: Double(observation.confidence),
                text: nil
            ))
        }
    }

    let spanHits = extractNLTaggerSpans(lines: lines)
    let elapsedMs = max(0, Int(((CFAbsoluteTimeGetCurrent() - startTime) * 1000.0).rounded()))

    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]
    return try encoder.encode(PrivacyScanPayload(
        lines: lines,
        visualHits: visualHits,
        spanHits: spanHits,
        semanticAvailable: isPrivacySemanticAvailable(),
        elapsedMs: elapsedMs
    ))
}

private func extractCharBoxes(candidate: VNRecognizedText, lineBox: CGRect) -> [PrivacyNormRect] {
    let text = candidate.string
    let scalars = text.unicodeScalars
    let count = scalars.count
    guard count > 0 else { return [] }

    // Precompute weighted proportional fallback coordinates so every Unicode scalar
    // has a valid box even for whitespace or unsupported glyphs.
    var weights: [Double] = []
    weights.reserveCapacity(count)
    var totalWeight = 0.0
    for scalar in scalars {
        let w = scalarWidthWeight(scalar)
        weights.append(w)
        totalWeight += w
    }
    if totalWeight <= 0 { totalWeight = Double(count) }

    var out: [PrivacyNormRect] = []
    out.reserveCapacity(count)

    var accumWeight = 0.0
    var idx = scalars.startIndex
    var i = 0
    while idx < scalars.endIndex {
        let next = scalars.index(after: idx)
        var resolved: CGRect?
        if let rectObs = try? candidate.boundingBox(for: idx..<next),
           rectObs.boundingBox.width > 0, rectObs.boundingBox.height > 0 {
            resolved = rectObs.boundingBox
        } else {
            let composed = text.rangeOfComposedCharacterSequence(at: idx)
            if let rectObs = try? candidate.boundingBox(for: composed),
               rectObs.boundingBox.width > 0, rectObs.boundingBox.height > 0 {
                resolved = rectObs.boundingBox
            }
        }

        let w = weights[i]
        if let rect = resolved {
            out.append(PrivacyNormRect(
                x: Double(rect.origin.x),
                y: Double(rect.origin.y),
                w: Double(rect.size.width),
                h: Double(rect.size.height)
            ))
        } else {
            let fracStart = accumWeight / totalWeight
            let fracWidth = w / totalWeight
            out.append(PrivacyNormRect(
                x: Double(lineBox.origin.x) + Double(lineBox.size.width) * fracStart,
                y: Double(lineBox.origin.y),
                w: max(0.001, Double(lineBox.size.width) * fracWidth),
                h: Double(lineBox.size.height)
            ))
        }

        accumWeight += w
        idx = next
        i += 1
    }
    return out
}

private func scalarWidthWeight(_ scalar: UnicodeScalar) -> Double {
    let v = scalar.value
    // CJK Unified Ideographs, Hiragana, Katakana, Hangul, Fullwidth forms.
    if (v >= 0x2E80 && v <= 0x9FFF) ||
       (v >= 0xAC00 && v <= 0xD7AF) ||
       (v >= 0xF900 && v <= 0xFAFF) ||
       (v >= 0xFF00 && v <= 0xFF60) ||
       (v >= 0x20000 && v <= 0x2FA1F) {
        return 1.0
    }
    if scalar == " " || scalar == "\t" {
        return 0.35
    }
    return 0.55
}

func extractNLTaggerSpans(lines: [PrivacyLinePayload]) -> [PrivacySpanHitPayload] {
    var out: [PrivacySpanHitPayload] = []
    let tagger = NLTagger(tagSchemes: [.nameType])
    let options: NLTagger.Options = [.omitPunctuation, .omitWhitespace, .joinNames]

    for (lineIdx, line) in lines.enumerated() {
        let text = line.text
        if text.unicodeScalars.count < 2 { continue }
        tagger.string = text
        let fullRange = text.startIndex..<text.endIndex
        if let lang = detectLineLanguage(text) {
            tagger.setLanguage(lang, range: fullRange)
        }
        tagger.enumerateTags(in: fullRange, unit: .word, scheme: .nameType, options: options) { tag, range in
            guard let tag = tag else { return true }
            let category: String
            let confidence: Double
            switch tag {
            case .personalName:
                category = "person"
                confidence = 0.78
            case .placeName:
                category = "address"
                confidence = 0.70
            case .organizationName:
                category = "org"
                confidence = 0.70
            default:
                return true
            }
            let snippet = String(text[range]).trimmingCharacters(in: .whitespacesAndNewlines)
            if snippet.unicodeScalars.count < 2 { return true }
            let startRune = text.unicodeScalars.distance(from: text.startIndex, to: range.lowerBound)
            let endRune = text.unicodeScalars.distance(from: text.startIndex, to: range.upperBound)
            if endRune > startRune {
                out.append(PrivacySpanHitPayload(
                    lineIdx: lineIdx,
                    startRune: startRune,
                    endRune: endRune,
                    category: category,
                    source: "nltagger",
                    confidence: confidence
                ))
            }
            return true
        }
    }
    return out
}

private func detectLineLanguage(_ text: String) -> NLLanguage? {
    var hasCJK = false
    for scalar in text.unicodeScalars {
        let v = scalar.value
        if (v >= 0x4E00 && v <= 0x9FFF) || (v >= 0x3400 && v <= 0x4DBF) {
            hasCJK = true
            break
        }
    }
    if hasCJK {
        return .simplifiedChinese
    }
    if let detected = NLLanguageRecognizer.dominantLanguage(for: text) {
        return detected
    }
    return .english
}
