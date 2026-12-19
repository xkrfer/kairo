import Foundation
import Speech

struct SpeechLocale: Encodable {
    let id: String
    let name: String
    let available: Bool
    let reserved: Bool
}

private func speechID(_ locale: Locale) -> String {
    locale.identifier.replacingOccurrences(of: "_", with: "-")
}

func speechCatalog(installed: [Locale], supported: [Locale], reserved: [Locale], display: Locale) -> [SpeechLocale] {
    let local = Set(installed.map(speechID))
    let kept = Set(reserved.map(speechID))
    return local.union(supported.map(speechID)).map { id in
        SpeechLocale(id: id, name: display.localizedString(forIdentifier: id) ?? id,
                     available: local.contains(id), reserved: kept.contains(id))
    }.sorted {
        if $0.available != $1.available { return $0.available }
        return $0.name.localizedStandardCompare($1.name) == .orderedAscending
    }
}

private func speechLocales(display: Locale) async -> [SpeechLocale] {
    if #available(macOS 26, *) {
        var supported = await DictationTranscriber.supportedLocales
        if SpeechTranscriber.isAvailable { supported += await SpeechTranscriber.supportedLocales }
        return await speechCatalog(installed: Array(CaptionAnalyzer.installed().values), supported: supported,
                                   reserved: AssetInventory.reservedLocales, display: display)
    }
    let installed = SFSpeechRecognizer.supportedLocales().filter { locale in
        guard let recognizer = SFSpeechRecognizer(locale: locale) else { return false }
        return recognizer.supportsOnDeviceRecognition && recognizer.locale.language.maximalIdentifier == locale.language.maximalIdentifier
    }
    return speechCatalog(installed: Array(installed), supported: [], reserved: [], display: display)
}

@_cdecl("kairo_speech_locales")
public func kairo_speech_locales(_ language: UnsafePointer<CChar>) -> UnsafeMutablePointer<CChar>? {
    let display = Locale(identifier: String(cString: language))
    final class Result: @unchecked Sendable { var locales: [SpeechLocale] = [] }
    let result = Result()
    let ready = DispatchSemaphore(value: 0)
    let task = Task.detached {
        result.locales = await speechLocales(display: display)
        ready.signal()
    }
    guard ready.wait(timeout: .now() + 5) == .success else { task.cancel(); return nil }
    guard let data = try? JSONEncoder().encode(result.locales) else { return nil }
    return strdup(String(decoding: data, as: UTF8.self))
}

// 0...99 are progress. Only report 100 after the recognizer can use the model.
public typealias SpeechAssetCallback = @convention(c) (UInt64, Int32) -> Void

enum SpeechAssetError: Int32, Error {
    case failed = -1, unsupported = -2, limit = -3, cancelled = -4
}

@available(macOS 26, *)
func speechModule(for id: String) async throws -> any SpeechModule {
    if SpeechTranscriber.isAvailable, let locale = await SpeechTranscriber.supportedLocales.first(where: { speechID($0) == id }) {
        return SpeechTranscriber(locale: locale, preset: .progressiveTranscription)
    }
    guard let locale = await DictationTranscriber.supportedLocales.first(where: { speechID($0) == id }) else {
        throw SpeechAssetError.unsupported
    }
    return CaptionAnalyzer.dictation(locale)
}

@available(macOS 26, *)
private func updateSpeechAsset(_ id: String, release: Bool, progress: @escaping (Int32) -> Void) async throws {
    let reserved = await AssetInventory.reservedLocales
    let existing = reserved.first { speechID($0) == id }
    if release {
        guard let existing, await AssetInventory.release(reservedLocale: existing) else { throw SpeechAssetError.failed }
        return
    }
    if await CaptionAnalyzer.installed()[id] != nil { return }
    let module = try await speechModule(for: id)
    try Task.checkCancellation()
    guard existing != nil || reserved.count < AssetInventory.maximumReservedLocales else { throw SpeechAssetError.limit }
    // Creating the installation request reserves the locale. Never do this
    // while listing languages or when the preferences pane opens.
    if let request = try await AssetInventory.assetInstallationRequest(supporting: [module]) {
        try Task.checkCancellation()
        let observation = request.progress.observe(\.fractionCompleted, options: [.initial, .new]) { value, _ in
            let fraction = value.fractionCompleted
            if fraction.isFinite { progress(Int32(min(99, max(0, fraction * 100)))) }
        }
        defer { observation.invalidate() }
        try await withTaskCancellationHandler {
            try await request.downloadAndInstall()
        } onCancel: {
            request.progress.cancel()
        }
    }
    try Task.checkCancellation()
    guard await CaptionAnalyzer.installed()[id] != nil else { throw SpeechAssetError.failed }
}

private final class SpeechAssetTask: @unchecked Sendable {
    private let lock = NSLock()
    private var active: (token: UInt64, task: Task<Void, Never>)?

    func start(token: UInt64, id: String, release: Bool, callback: @escaping SpeechAssetCallback) {
        lock.lock()
        let previous = active
        active = (token, Task.detached { [self] in
            let code: Int32
            do {
                guard #available(macOS 26, *) else { throw SpeechAssetError.unsupported }
                try await updateSpeechAsset(id, release: release) { callback(token, $0) }
                code = 100
            } catch {
                code = ((error as? SpeechAssetError) ?? .failed).rawValue
            }
            if finish(token) { callback(token, code) }
        })
        lock.unlock()
        previous?.task.cancel()
        if let previous { callback(previous.token, SpeechAssetError.cancelled.rawValue) }
    }

    private func finish(_ token: UInt64) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard active?.token == token else { return false }
        active = nil
        return true
    }

    func cancel(_ token: UInt64) {
        lock.lock()
        let task = active?.token == token ? active?.task : nil
        if task != nil { active = nil }
        lock.unlock()
        task?.cancel()
    }
}

private let speechAssetTask = SpeechAssetTask()

@_cdecl("kairo_speech_asset")
public func kairo_speech_asset(_ token: UInt64, _ locale: UnsafePointer<CChar>, _ action: Int32,
                        _ callback: @escaping SpeechAssetCallback) {
    if action == 0 { speechAssetTask.cancel(token); return }
    speechAssetTask.start(token: token, id: String(cString: locale), release: action == 2, callback: callback)
}
