import AppKit
import Testing
@testable import KairoNative

@Test @MainActor func captionApplicationListUsesDisplayNamesAndStableIDs() throws {
    let raw = try #require(kairo_caption_applications())
    defer { free(raw) }
    let rows = try JSONDecoder().decode([[String: String]].self, from: Data(String(cString: raw).utf8))
    let ids = rows.compactMap { $0["id"] }
    #expect(Set(ids).count == rows.count)
    #expect(rows.allSatisfy { !($0["name"] ?? "").isEmpty })
    #expect(!ids.contains(Bundle.main.bundleIdentifier ?? ""))
    #expect(kairo_caption_pid("dev.kairo.missing.\(UUID().uuidString)") < 0)
}
