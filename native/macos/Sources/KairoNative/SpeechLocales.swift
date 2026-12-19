import Foundation
import Speech

private struct SpeechLocale: Encodable {
    let id: String
    let name: String
    let available: Bool
}

func installedSpeechLocales() async -> [Locale] {
    if #available(macOS 26, *) {
        return Array(await CaptionAnalyzer.installed().values)
    }
    return SFSpeechRecognizer.supportedLocales().filter { locale in
        SFSpeechRecognizer(locale: locale)?.supportsOnDeviceRecognition == true
    }
}

@_cdecl("kairo_speech_locales")
public func kairo_speech_locales(_ language: UnsafePointer<CChar>) -> UnsafeMutablePointer<CChar>? {
    let display = Locale(identifier: String(cString: language))
    final class Result: @unchecked Sendable { var locales: [Locale] = [] }
    let result = Result()
    let ready = DispatchSemaphore(value: 0)
    let task = Task.detached {
        result.locales = await installedSpeechLocales()
        ready.signal()
    }
    guard ready.wait(timeout: .now() + 5) == .success else { task.cancel(); return nil }
    let locales = result.locales.map { locale -> SpeechLocale in
        let id = locale.identifier.replacingOccurrences(of: "_", with: "-")
        return SpeechLocale(id: id, name: display.localizedString(forIdentifier: id) ?? id, available: true)
    }.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    guard let data = try? JSONEncoder().encode(locales) else { return nil }
    return strdup(String(decoding: data, as: UTF8.self))
}
