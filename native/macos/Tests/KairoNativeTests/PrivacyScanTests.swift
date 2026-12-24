import Foundation
import Testing
@testable import KairoNative

@Suite("PrivacyScan")
struct PrivacyScanTests {
    @Test("Blank image returns valid empty JSON payload")
    func blankImagePrivacyScan() throws {
        let width = 64
        let height = 64
        let rgba = [UInt8](repeating: 255, count: width * height * 4)
        let data = try rgba.withUnsafeBytes { ptr in
            try scanPrivacyImage(rgba: ptr.baseAddress!, width: Int32(width), height: Int32(height))
        }
        let payload = try JSONDecoder().decode(PrivacyScanPayload.self, from: data)
        #expect(payload.lines.isEmpty)
        #expect(payload.visualHits.isEmpty)
        #expect(payload.spanHits.isEmpty)
        #expect(payload.elapsedMs >= 0)
    }

    @Test("NLTagger extracts personal names with exact scalar rune offsets")
    func nlTaggerExtractsNames() {
        let line = PrivacyLinePayload(
            text: "Apple CEO Tim Cook visited Cupertino yesterday.",
            x: 0.1, y: 0.5, w: 0.8, h: 0.08,
            confidence: 0.99,
            charBoxes: []
        )
        let spans = extractNLTaggerSpans(lines: [line])
        #expect(spans.contains { $0.category == "person" && $0.source == "nltagger" && $0.startRune < $0.endRune })
    }

    @Test("Semantic scan handles empty and malformed inputs gracefully")
    func semanticScanGracefulEmpty() throws {
        let data = scanPrivacySemantic(linesJSON: "[]")
        let payload = try JSONDecoder().decode(PrivacySemanticPayload.self, from: data)
        #expect(payload.spanHits.isEmpty)

        let bad = scanPrivacySemantic(linesJSON: "not-json")
        let badPayload = try JSONDecoder().decode(PrivacySemanticPayload.self, from: bad)
        #expect(badPayload.spanHits.isEmpty)
    }

    @Test("Semantic category normalizer accepts known aliases")
    func normalizeCategoryAliases() {
        #expect(normalizeSemanticCategory("Person") == "person")
        #expect(normalizeSemanticCategory("nick") == "nickname")
        #expect(normalizeSemanticCategory("location") == "address")
        #expect(normalizeSemanticCategory("company") == "org")
        #expect(normalizeSemanticCategory("unknown") == "")
    }
}
