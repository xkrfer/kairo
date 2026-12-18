import Foundation
import CoreServices
import NaturalLanguage
#if canImport(Translation)
import Translation
import SwiftUI
#endif

@_cdecl("kairo_text_language")
public func kairo_text_language(_ text: UnsafePointer<CChar>?) -> UnsafeMutablePointer<CChar>? {
    guard let text else { return nil }
    let sample = String(cString: text)
    guard let detected = NLLanguageRecognizer.dominantLanguage(for: sample) else { return nil }
    // Short strings such as 你好 have no script-specific characters. Keep
    // Kairo's default language pack when the two scripts are identical.
    if detected == .traditionalChinese,
       sample.applyingTransform(StringTransform("Hant-Hans"), reverse: false) == sample {
        return strdup(NLLanguage.simplifiedChinese.rawValue)
    }
    return strdup(detected.rawValue)
}

@_cdecl("kairo_dictionary_lookup")
public func kairo_dictionary_lookup(_ word: UnsafePointer<CChar>?) -> UnsafeMutablePointer<CChar>? {
    guard let word else { return nil }
    let query = String(cString: word)
    let range = CFRange(location: 0, length: query.utf16.count)
    guard let definition = DCSCopyTextDefinition(nil, query as CFString, range) else { return nil }
    return strdup(definition.takeRetainedValue() as String)
}

struct SystemTranslateResult {
    let text: String?
    let error: String?
}

#if canImport(Translation)
// On macOS 15 the public API vends a session only for the lifetime of a
// SwiftUI view. Each request owns its own non-key host; cancellation of the
// waiting task also tears it down if the framework never supplies a session.
@available(macOS 15, *)
@MainActor private func translateInView(_ text: String, from: Locale.Language, to: Locale.Language) async throws -> String {
    try Task.checkCancellation()
    let (values, result) = AsyncThrowingStream<String, Error>.makeStream()
    let host = NSPanel(contentRect: CGRect(x: 0, y: 0, width: 1, height: 1),
                       styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    host.isReleasedWhenClosed = false
    host.ignoresMouseEvents = true
    host.isOpaque = false
    host.backgroundColor = .clear
    host.hasShadow = false
    host.hidesOnDeactivate = false
    host.contentView = NSHostingView(rootView: Color.clear.translationTask(source: from, target: to) { session in
        do { result.yield(try await session.translate(text).targetText); result.finish() }
        catch { result.finish(throwing: error) }
    })
    host.orderFrontRegardless()
    defer { result.finish(); host.contentView = nil; host.close() }
    for try await translated in values { return translated }
    throw CancellationError()
}
#endif

/// Runs Apple's native offline Translation framework (macOS 15.0+) synchronously
/// using an installed language pair. On older macOS versions or when a language
/// pack is not installed, returns a concise diagnostic error without leaking input.
func systemTranslate(text: String, sourceTag: String, targetTag: String) -> SystemTranslateResult {
    let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
    if trimmed.isEmpty {
        return SystemTranslateResult(text: nil, error: "translate: empty text")
    }
    #if canImport(Translation)
    if #available(macOS 15.0, *) {
        let srcID = sourceTag.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "en" : sourceTag
        let tgtID = targetTag.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "zh-Hans" : targetTag
        let sourceLang = Locale.Language(identifier: normalizeAppleLang(srcID))
        let targetLang = Locale.Language(identifier: normalizeAppleLang(tgtID))

        final class Box: @unchecked Sendable {
            var text: String?
            var error: String?
        }
        let box = Box()
        let sem = DispatchSemaphore(value: 0)
        let task = Task.detached(priority: .userInitiated) {
            defer { sem.signal() }
            let status = await LanguageAvailability().status(from: sourceLang, to: targetLang)
            guard !Task.isCancelled else { return }
            guard status == .installed else {
                box.error = status == .supported ? "translate: missing language pack" : "translate: unsupported language pair"
                return
            }
            do {
                if #available(macOS 26.0, *) {
                    let session = TranslationSession(installedSource: sourceLang, target: targetLang)
                    box.text = try await session.translate(trimmed).targetText
                } else {
                    box.text = try await translateInView(trimmed, from: sourceLang, to: targetLang)
                }
            } catch {
                box.error = "translate: system translation unavailable"
            }
        }
        if sem.wait(timeout: .now() + .seconds(15)) == .timedOut {
            task.cancel()
            return SystemTranslateResult(text: nil, error: "translate: system translation timed out")
        }
        return SystemTranslateResult(text: box.text, error: box.error)
    }
    #endif
    return SystemTranslateResult(text: nil, error: "translate: system translation requires macOS 15+")
}

private func normalizeAppleLang(_ raw: String) -> String {
    switch raw.lowercased() {
    case "zh-cn", "zh", "zh-hans":
        return "zh-Hans"
    case "zh-tw", "zh-hk", "zh-hant":
        return "zh-Hant"
    case "en", "en-us", "en-gb":
        return "en"
    default:
        return raw
    }
}
