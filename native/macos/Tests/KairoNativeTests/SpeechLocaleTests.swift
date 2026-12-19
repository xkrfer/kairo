import Foundation
import Speech
import Testing

@testable import KairoNative

@Suite struct SpeechLocaleTests {
    @Test func mergesInstalledAndDownloadableLanguages() {
        let ja = Locale(identifier: "ja_JP")
        let en = Locale(identifier: "en_US")
        let rows = speechCatalog(installed: [en, en], supported: [ja, en, ja], reserved: [ja], display: Locale(identifier: "zh-CN"))
        #expect(rows.map(\.id) == ["en-US", "ja-JP"])
        #expect(rows.first?.available == true)
        #expect(rows.last?.available == false)
        #expect(rows.last?.reserved == true)
        #expect(rows.last?.name.contains("日语") == true)
    }

    @Test func invalidLocaleNeverReservesAReplacement() async {
        guard #available(macOS 26, *) else { return }
        let before = await AssetInventory.reservedLocales
        await #expect(throws: SpeechAssetError.unsupported) { try await speechModule(for: "und-ZZ") }
        #expect(await AssetInventory.reservedLocales == before)
    }
}
