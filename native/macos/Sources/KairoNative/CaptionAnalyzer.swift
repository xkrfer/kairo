import AVFoundation
import Speech

protocol CaptionTranscriber: AnyObject {
    var audioFormat: AVAudioFormat { get }
    func append(_ pcm: AVAudioPCMBuffer)
    func stop()
}

// Match the Realtime turn limits at the sample rate requested by each local model.
struct SpeechBoundary {
    private var frames = 0
    private var quiet = 0

    mutating func append(_ pcm: AVAudioPCMBuffer) -> Bool {
        let count = Int(pcm.frameLength)
        let rate = Int(pcm.format.sampleRate)
        guard count > 0, rate > 0 else { return false }
        var power = 0.0
        if let samples = pcm.int16ChannelData?[0] {
            for i in 0..<count { power += Double(samples[i]) * Double(samples[i]) }
        } else if let samples = pcm.floatChannelData?[0] {
            for i in 0..<count { power += Double(samples[i]) * Double(samples[i]) * 32768 * 32768 }
        }
        frames += count
        quiet = power > Double(count) * 160 * 160 ? 0 : quiet + count
        return (quiet < frames && quiet >= rate * 3 / 10 && frames >= rate / 2) || frames >= rate * 5
    }
}

@available(macOS 26, *)
final class CaptionAnalyzer: CaptionTranscriber, @unchecked Sendable {
    private let analyzer: SpeechAnalyzer
    private let input: AsyncStream<AnalyzerInput>.Continuation
    let audioFormat: AVAudioFormat
    private let emit: (UInt64, String, Bool) -> Void
    private let failed: () -> Void
    private var receiver: Task<Void, Never>?
    private var turn: UInt64 = 1
    private var previous = ""
    private var boundary = SpeechBoundary()
    private var finalizing: Task<Void, Never>?
    private let silence: DispatchSourceTimer

    static func installed() async -> [String: Locale] {
        var choices: [String: Locale] = [:]
        var locales = await DictationTranscriber.installedLocales
        if SpeechTranscriber.isAvailable { locales += await SpeechTranscriber.installedLocales }
        for locale in locales { choices[locale.identifier.replacingOccurrences(of: "_", with: "-")] = locale }
        return choices
    }

    static func make(locale: String, emit: @escaping (UInt64, String, Bool) -> Void,
                     failed: @escaping () -> Void) async throws -> CaptionAnalyzer {
        func match(_ candidate: Locale) -> Bool { candidate.identifier.replacingOccurrences(of: "_", with: "-") == locale }
        if SpeechTranscriber.isAvailable, let model = await SpeechTranscriber.installedLocales.first(where: match) {
            let speech = SpeechTranscriber(locale: model, preset: .progressiveTranscription)
            return try await CaptionAnalyzer(module: speech, text: { $0.text }, emit: emit, failed: failed)
        }
        guard let model = await DictationTranscriber.installedLocales.first(where: match) else {
            throw CaptionAudioFailure.unsupportedLanguage
        }
        let speech = dictation(model)
        return try await CaptionAnalyzer(module: speech, text: { $0.text }, emit: emit, failed: failed)
    }

    static func dictation(_ locale: Locale) -> DictationTranscriber {
        var preset = DictationTranscriber.Preset.progressiveLongDictation
        preset.reportingOptions.insert(.frequentFinalization)
        return DictationTranscriber(locale: locale, preset: preset)
    }

    private init<M: SpeechModule>(module: M, text: @escaping (M.Result) -> AttributedString,
                                  emit: @escaping (UInt64, String, Bool) -> Void, failed: @escaping () -> Void) async throws {
        guard let format = await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) else {
            throw CaptionAudioFailure.unsupportedLanguage
        }
        audioFormat = format
        self.emit = emit
        self.failed = failed
        let (stream, continuation) = AsyncStream.makeStream(of: AnalyzerInput.self, bufferingPolicy: .bufferingOldest(256))
        input = continuation
        analyzer = SpeechAnalyzer(modules: [module])
        try await analyzer.prepareToAnalyze(in: format)
        try Task.checkCancellation()
        try await analyzer.start(inputSequence: stream)
        silence = DispatchSource.makeTimerSource(queue: captionQueue)
        // All mutable recognition state and results belong to the capture queue.
        captionQueue.sync {
            silence.setEventHandler { [weak self] in self?.finalizeTurn() }
            silence.activate()
            receiveResults(module, text: text)
        }
    }

    private func receiveResults<M: SpeechModule>(_ module: M, text: @escaping (M.Result) -> AttributedString) {
        receiver = Task { [weak self] in
            do {
                for try await result in module.results {
                    guard !Task.isCancelled else { return }
                    let value = String(text(result).characters).trimmingCharacters(in: .whitespacesAndNewlines)
                    let final = result.isFinal
                    captionQueue.async { [weak self] in self?.receive(value, final: final) }
                }
            } catch {
                if Task.isCancelled { return }
            }
            captionQueue.async { [weak self] in self?.failedIfActive() }
        }
    }

    private func finalizeTurn() {
        guard receiver != nil, finalizing == nil else { return }
        boundary = SpeechBoundary()
        silence.schedule(deadline: .distantFuture)
        finalizing = Task { [weak self, analyzer] in
            do {
                try await analyzer.finalize(through: nil)
                captionQueue.async { [weak self] in self?.finalizing = nil }
            } catch {
                captionQueue.async { [weak self] in self?.failedIfActive() }
            }
        }
    }

    private func receive(_ text: String, final: Bool) {
        guard receiver != nil, final || text != previous else { return }
        if !text.isEmpty || !previous.isEmpty { emit(turn, text, final) }
        previous = final ? "" : text
        if final { turn += 1 }
    }

    private func failedIfActive() {
        if receiver != nil { failed() }
    }

    func append(_ pcm: AVAudioPCMBuffer) {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        guard receiver != nil else { return }
        guard case .enqueued = input.yield(AnalyzerInput(buffer: pcm)) else { return failed() }
        if boundary.append(pcm) {
            finalizeTurn()
        } else {
            silence.schedule(deadline: .now() + .milliseconds(500))
        }
    }

    func stop() {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        guard let receiver else { return }
        self.receiver = nil
        silence.cancel()
        finalizing?.cancel()
        receiver.cancel()
        input.finish()
        Task { [analyzer] in await analyzer.cancelAndFinishNow() }
    }
}
