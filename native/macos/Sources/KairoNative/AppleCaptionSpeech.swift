import AVFoundation
import Speech

protocol AppleCaptionRecognizer {
    var supportsOnDeviceRecognition: Bool { get }
    func recognize(
        _ request: SFSpeechAudioBufferRecognitionRequest, receive: @escaping (String, Bool, Error?) -> Void
    ) -> () -> Void
}

extension SFSpeechRecognizer: AppleCaptionRecognizer {
    func recognize(
        _ request: SFSpeechAudioBufferRecognitionRequest, receive: @escaping (String, Bool, Error?) -> Void
    ) -> () -> Void {
        let task = recognitionTask(with: request) { result, error in
            receive(result?.bestTranscription.formattedString ?? "", result?.isFinal ?? false, error)
        }
        return task.cancel
    }
}

final class AppleCaptionSpeech: CaptionTranscriber {
    let audioFormat = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 24_000, channels: 1, interleaved: true)!

    private final class Turn {
        let request: SFSpeechAudioBufferRecognitionRequest
        let cancel: () -> Void
        var text = ""
        var boundary = SpeechBoundary()
        var pending: [AVAudioPCMBuffer] = []
        var pendingFrames = 0

        init(request: SFSpeechAudioBufferRecognitionRequest, cancel: @escaping () -> Void) {
            self.request = request
            self.cancel = cancel
        }
    }

    private enum Phase {
        case idle, listening(Turn), finishing(Turn), stopped
    }

    private let recognizer: AppleCaptionRecognizer
    private let makeRequest: () -> SFSpeechAudioBufferRecognitionRequest
    private let emit: (UInt64, String, Bool) -> Void
    private let failed: () -> Void
    private var phase = Phase.idle
    private var id: UInt64 = 1
    private let timeout: DispatchSourceTimer

    convenience init(
        locale: String, emit: @escaping (UInt64, String, Bool) -> Void, failed: @escaping () -> Void
    ) throws {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        let language = Locale(identifier: locale)
        guard let recognizer = SFSpeechRecognizer(locale: language),
              recognizer.locale.language.maximalIdentifier == language.language.maximalIdentifier
        else { throw CaptionAudioFailure.unsupportedLanguage }
        // Deliver Speech results on the same serial queue as capture and cancellation.
        let queue = OperationQueue()
        queue.maxConcurrentOperationCount = 1
        queue.underlyingQueue = captionQueue
        recognizer.queue = queue
        try self.init(recognizer: recognizer, emit: emit, failed: failed)
    }

    init(
        recognizer: AppleCaptionRecognizer,
        makeRequest: @escaping () -> SFSpeechAudioBufferRecognitionRequest = SFSpeechAudioBufferRecognitionRequest.init,
        emit: @escaping (UInt64, String, Bool) -> Void, failed: @escaping () -> Void
    ) throws {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        guard recognizer.supportsOnDeviceRecognition else { throw CaptionAudioFailure.unsupportedLanguage }
        self.recognizer = recognizer
        self.makeRequest = makeRequest
        self.emit = emit
        self.failed = failed
        timeout = DispatchSource.makeTimerSource(queue: captionQueue)
        timeout.setEventHandler { [weak self] in
            guard let self else { return }
            switch self.phase {
            case .listening(let turn): self.finish(turn)
            case .finishing: self.fail()
            case .idle, .stopped: break
            }
        }
        timeout.activate()
    }

    func append(_ pcm: AVAudioPCMBuffer) {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        let count = Int(pcm.frameLength)
        guard count > 0, let samples = pcm.int16ChannelData?[0] else { return }
        let turn: Turn
        switch phase {
        case .stopped: return
        case .finishing(let previous):
            // Speech rejects concurrent tasks. Keep the next packets until the final arrives.
            previous.pendingFrames += count
            guard previous.pendingFrames <= Int(audioFormat.sampleRate) * 4 else { return fail() }
            previous.pending.append(pcm)
            return
        case .listening(let current): turn = current
        case .idle:
            guard UnsafeBufferPointer(start: samples, count: count).contains(where: { $0 != 0 }) else { return }
            guard recognizer.supportsOnDeviceRecognition else { return fail() }
            let request = makeRequest()
            request.requiresOnDeviceRecognition = true
            request.shouldReportPartialResults = true
            request.addsPunctuation = true
            let cancel = recognizer.recognize(request) { [weak self, weak request] text, final, error in
                guard let request else { return }
                self?.receive(request, text: text, final: final, error: error as NSError?)
            }
            turn = Turn(request: request, cancel: cancel)
            phase = .listening(turn)
        }

        turn.request.append(pcm)
        if turn.boundary.append(pcm) {
            finish(turn)
        } else {
            // Capture can also pause without sending silent packets.
            timeout.schedule(deadline: .now() + .milliseconds(500))
        }
    }

    private func finish(_ turn: Turn) {
        phase = .finishing(turn)
        timeout.schedule(deadline: .now() + .seconds(4))
        turn.request.endAudio()
    }

    private func receive(_ request: SFSpeechAudioBufferRecognitionRequest, text: String, final: Bool, error: NSError?) {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        let turn: Turn
        switch phase {
        case .listening(let current), .finishing(let current): turn = current
        case .idle, .stopped: return
        }
        guard turn.request === request else { return }
        // Speech reports a normal no-speech result as an error.
        if let error, error.domain != "kAFAssistantErrorDomain" || error.code != 1110 { return fail() }
        let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if !final && error == nil {
            guard !text.isEmpty, text != turn.text else { return }
            turn.text = text
            return emit(id, text, false)
        }

        phase = .idle
        timeout.schedule(deadline: .distantFuture)
        let transcript = text.isEmpty ? turn.text : text
        if !transcript.isEmpty {
            let completed = id
            id += 1
            emit(completed, transcript, true)
        }
        for packet in turn.pending { append(packet) }
    }

    private func fail() {
        stop()
        failed()
    }

    func stop() {
        dispatchPrecondition(condition: .onQueue(captionQueue))
        let previous = phase
        phase = .stopped
        timeout.cancel()
        switch previous {
        case .listening(let turn), .finishing(let turn): turn.cancel()
        case .idle, .stopped: break
        }
    }
}
