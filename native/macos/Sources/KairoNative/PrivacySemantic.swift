import Foundation
#if canImport(FoundationModels)
import FoundationModels
#endif

struct PrivacySemanticLineInput: Codable {
    let lineIdx: Int
    let text: String
}

struct PrivacySemanticPayload: Codable {
    let spanHits: [PrivacySpanHitPayload]
    let available: Bool
    let elapsedMs: Int
}

func isPrivacySemanticAvailable() -> Bool {
    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        return SystemLanguageModel.default.availability == .available
    }
    #endif
    return false
}

#if canImport(FoundationModels)
@available(macOS 26.0, *)
@Generable
struct SemanticEntityItem: Codable {
    @Guide(description: "Zero-based line number from the input list")
    var lineIdx: Int

    @Guide(description: "Exact verbatim sensitive substring copied from that line")
    var substring: String

    @Guide(description: "One of: person, nickname, address, org")
    var category: String
}

@available(macOS 26.0, *)
@Generable
struct SemanticEntityBatch: Codable {
    @Guide(description: "Detected sensitive text spans")
    var items: [SemanticEntityItem]
}
#endif

/// Runs Pass 2 on-device semantic PII detection using macOS 26 FoundationModels
/// when Apple Intelligence is available. Falls back gracefully with empty hits
/// when unavailable or timed out.
func scanPrivacySemantic(linesJSON: String) -> Data {
    let startTime = CFAbsoluteTimeGetCurrent()
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]

    func emptyPayload(available: Bool) -> Data {
        let elapsed = max(0, Int(((CFAbsoluteTimeGetCurrent() - startTime) * 1000.0).rounded()))
        return (try? encoder.encode(PrivacySemanticPayload(
            spanHits: [],
            available: available,
            elapsedMs: elapsed
        ))) ?? Data("{\"spanHits\":[],\"available\":false,\"elapsedMs\":0}".utf8)
    }

    guard let data = linesJSON.data(using: .utf8),
          let lines = try? JSONDecoder().decode([PrivacySemanticLineInput].self, from: data),
          !lines.isEmpty else {
        return emptyPayload(available: isPrivacySemanticAvailable())
    }

    #if canImport(FoundationModels)
    if #available(macOS 26.0, *), SystemLanguageModel.default.availability == .available {
        // Cap input lines and characters so local inference finishes quickly.
        let capped = Array(lines.prefix(60))
        var lineMap: [Int: String] = [:]
        var promptLines: [String] = []
        var totalChars = 0
        for item in capped {
            let trimmed = item.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty { continue }
            if totalChars + trimmed.count > 3600 { break }
            lineMap[item.lineIdx] = item.text
            promptLines.append("[\(item.lineIdx)] \(trimmed)")
            totalChars += trimmed.count
        }
        guard !promptLines.isEmpty else {
            return emptyPayload(available: true)
        }

        let prompt = """
        Extract personal privacy spans from the OCR lines below.
        Identify:
        - person: real names, baby names, creative names, or usernames mentioned in text
        - nickname: chat sender nicknames, kinship labels used as sender names, or quoted author names
        - address: street addresses, apartment/building/room numbers, delivery addresses
        - org: private company or school names tied to a person

        Rules:
        - Copy `substring` verbatim from the referenced line.
        - Never return full sentences when only a name or address inside the sentence is sensitive.
        - Skip generic timestamps, UI labels, and normal conversation words.

        Lines:
        \(promptLines.joined(separator: "\n"))
        """

        final class ResultBox: @unchecked Sendable {
            var items: [SemanticEntityItem] = []
        }
        let box = ResultBox()
        let sem = DispatchSemaphore(value: 0)
        let task = Task.detached(priority: .userInitiated) {
            defer { sem.signal() }
            do {
                let session = LanguageModelSession(
                    instructions: "You are a strict on-device PII span extractor. Only return exact verbatim substrings from the provided numbered lines."
                )
                let response = try await session.respond(to: prompt, generating: SemanticEntityBatch.self)
                if !Task.isCancelled {
                    box.items = response.content.items
                }
            } catch {
                // Non-fatal: fall back cleanly to Pass 1 detections.
            }
        }
        if sem.wait(timeout: .now() + .seconds(5)) == .timedOut {
            task.cancel()
        }

        let spanHits = mapSemanticEntitiesToSpans(items: box.items, lineMap: lineMap)
        let elapsed = max(0, Int(((CFAbsoluteTimeGetCurrent() - startTime) * 1000.0).rounded()))
        if let encoded = try? encoder.encode(PrivacySemanticPayload(
            spanHits: spanHits,
            available: true,
            elapsedMs: elapsed
        )) {
            return encoded
        }
    }
    #endif

    return emptyPayload(available: false)
}

#if canImport(FoundationModels)
@available(macOS 26.0, *)
private func mapSemanticEntitiesToSpans(
    items: [SemanticEntityItem],
    lineMap: [Int: String]
) -> [PrivacySpanHitPayload] {
    var out: [PrivacySpanHitPayload] = []
    for item in items {
        let needle = item.substring.trimmingCharacters(in: .whitespacesAndNewlines)
        guard needle.unicodeScalars.count >= 2,
              let lineText = lineMap[item.lineIdx] else {
            continue
        }
        let cat = normalizeSemanticCategory(item.category)
        guard !cat.isEmpty else { continue }
        var searchStart = lineText.startIndex
        while searchStart < lineText.endIndex,
              let range = lineText.range(of: needle, range: searchStart..<lineText.endIndex) {
            let startRune = lineText.unicodeScalars.distance(from: lineText.startIndex, to: range.lowerBound)
            let endRune = lineText.unicodeScalars.distance(from: lineText.startIndex, to: range.upperBound)
            if endRune > startRune {
                out.append(PrivacySpanHitPayload(
                    lineIdx: item.lineIdx,
                    startRune: startRune,
                    endRune: endRune,
                    category: cat,
                    source: "foundation",
                    confidence: 0.82
                ))
            }
            searchStart = range.upperBound
        }
    }
    return out
}
#endif

func normalizeSemanticCategory(_ raw: String) -> String {
    switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
    case "person", "name", "per":
        return "person"
    case "nickname", "nick", "username", "handle":
        return "nickname"
    case "address", "addr", "location", "place":
        return "address"
    case "org", "organization", "company":
        return "org"
    default:
        return ""
    }
}
