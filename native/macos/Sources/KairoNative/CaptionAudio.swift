import AVFoundation
@preconcurrency import ScreenCaptureKit
import Speech

let captionQueue = DispatchQueue(label: "kairo.caption.audio")
private let captions = CaptionAudioController()

/// A zero token stops capture. Positive lengths borrow PCM bytes until the
/// callback returns. A nil pointer signals start (0) or a terminal failure.
@_cdecl("kairo_caption_audio")
public func kairo_caption_audio(
    _ token: UInt64, _ pid: Int32,
    _ callback: @escaping @convention(c) (UInt64, UnsafePointer<UInt8>?, Int32) -> Void
) {
    captionQueue.async {
        captions.replace(token: token, pid: pid, callback: callback, authorized: CGPreflightScreenCaptureAccess()) {
            $0.discover()
        }
    }
}

enum CaptionAudioFailure: Int32, Error {
    case denied = -1
    case failed = -2
    case vanished = -3
    case speechDenied = -6
    case unsupportedLanguage = -7
    case recognitionFailed = -8
}

final class CaptionAudioController: @unchecked Sendable {
    private var current: CaptionAudio?

    func replace(
        token: UInt64, pid: Int32, callback: @escaping (UInt64, UnsafePointer<UInt8>?, Int32) -> Void,
        authorized: @autoclosure () -> Bool, connect: (CaptionAudio) -> Void
    ) {
        current?.stop()
        current = nil
        guard token != 0 else { return }
        let capture = CaptionAudio(token: token, pid: pid, callback: callback)
        current = capture
        guard authorized() else { return capture.stop(.denied) }
        guard pid >= 0 else { return capture.stop(.failed) }
        if pid > 0 {
            capture.watchExit()
            guard !capture.appExited else { return capture.stop(.vanished) }
        }
        connect(capture)
    }
}

final class CaptionAudio: NSObject, SCStreamDelegate, SCStreamOutput, @unchecked Sendable {
    private enum Phase {
        case starting
        case live(stop: () -> Void)
        case stopped
    }

    private let token: UInt64
    private let pid: Int32
    private let callback: (UInt64, UnsafePointer<UInt8>?, Int32) -> Void
    private var phase = Phase.starting
    private var exitSource: DispatchSourceProcess?
    private var converter: AVAudioConverter?
    private var speech: CaptionTranscriber?
    private var preparation: Task<Void, Never>?

    fileprivate func prepareSpeech(locale: String, emit: @escaping AppleTranscriptCallback) {
        let transcript: (UInt64, String, Bool) -> Void = { [weak self] turn, text, final in
            guard let self, case .live = self.phase else { return }
            text.withCString { emit(self.token, turn, $0, Int32(text.utf8.count), final ? 1 : 0) }
        }
        let failure: () -> Void = { [weak self] in self?.stop(.recognitionFailed) }
        if #available(macOS 26, *) {
            preparation = Task { [weak self] in
                do {
                    let stream = try await CaptionAnalyzer.make(locale: locale, emit: transcript, failed: failure)
                    captionQueue.async { [weak self] in
                        guard let self, case .starting = self.phase else { stream.stop(); return }
                        self.speech = stream
                        self.discover()
                    }
                } catch {
                    let problem = (error as? CaptionAudioFailure) ?? .recognitionFailed
                    captionQueue.async { [weak self] in self?.stop(problem) }
                }
            }
            return
        }
        guard Bundle.main.object(forInfoDictionaryKey: "NSSpeechRecognitionUsageDescription") != nil else {
            return stop(.speechDenied)
        }
        let authorize: (SFSpeechRecognizerAuthorizationStatus) -> Void = { [weak self] status in
            captionQueue.async { [weak self] in
                guard let self, case .starting = self.phase else { return }
                guard status == .authorized else { return self.stop(.speechDenied) }
                do {
                    self.speech = try AppleCaptionSpeech(locale: locale, emit: transcript, failed: failure)
                    self.discover()
                } catch {
                    self.stop(.unsupportedLanguage)
                }
            }
        }
        let status = SFSpeechRecognizer.authorizationStatus()
        if status == .notDetermined {
            DispatchQueue.main.async { SFSpeechRecognizer.requestAuthorization(authorize) }
        } else {
            authorize(status)
        }
    }

    init(token: UInt64, pid: Int32, speech: CaptionTranscriber? = nil,
         callback: @escaping (UInt64, UnsafePointer<UInt8>?, Int32) -> Void) {
        self.token = token
        self.pid = pid
        self.speech = speech
        self.callback = callback
    }

    fileprivate func watchExit() {
        let source = DispatchSource.makeProcessSource(identifier: pid, eventMask: .exit, queue: captionQueue)
        source.setEventHandler { [weak self] in self?.stop(.vanished) }
        exitSource = source
        source.activate()
    }

    fileprivate func discover() {
        SCShareableContent.getExcludingDesktopWindows(true, onScreenWindowsOnly: false) { content, error in
            captionQueue.async {
                guard case .starting = self.phase else { return }
                guard let content else { return self.fail(error) }
                do { try self.connect(content) } catch { self.fail(error) }
            }
        }
    }

    fileprivate var appExited: Bool {
        pid > 0 && kill(pid, 0) == -1 && errno == ESRCH
    }

    private func connect(_ content: SCShareableContent) throws {
        guard let display = content.displays.first else { return stop(.failed) }
        let filter: SCContentFilter
        if pid == 0 {
            filter = SCContentFilter(display: display, excludingWindows: [])
        } else {
            guard let app = content.applications.first(where: { $0.processID == pid }), !appExited else {
                return stop(.vanished)
            }
            filter = SCContentFilter(display: display, including: [app], exceptingWindows: [])
        }
        let config = SCStreamConfiguration()
        config.capturesAudio = true
        config.excludesCurrentProcessAudio = pid == 0
        config.sampleRate = 48_000
        config.channelCount = 1
        let stream = SCStream(filter: filter, configuration: config, delegate: self)
        try stream.addStreamOutput(self, type: .audio, sampleHandlerQueue: captionQueue)
        stream.startCapture { error in
            captionQueue.async {
                if let error { return self.fail(error) }
                self.started { stream.stopCapture(completionHandler: nil) }
            }
        }
    }

    func started(stop: @escaping () -> Void) {
        guard case .starting = phase else { return stop() }
        phase = .live(stop: stop)
        guard !appExited else { return self.stop(.vanished) }
        callback(token, nil, 0)
    }

    func stop(_ failure: CaptionAudioFailure? = nil) {
        let previous = phase
        phase = .stopped
        switch previous {
        case .stopped: return
        case .live(let stop): stop()
        case .starting: break
        }
        exitSource?.cancel()
        exitSource = nil
        preparation?.cancel()
        preparation = nil
        speech?.stop()
        speech = nil
        converter = nil
        if let failure { callback(token, nil, failure.rawValue) }
    }

    private func fail(_ error: Error?) {
        if appExited { return stop(.vanished) }
        let error = error as NSError?
        let denied = error?.domain == SCStreamErrorDomain && error?.code == SCStreamError.Code.userDeclined.rawValue
        stop(denied ? .denied : .failed)
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        captionQueue.async { self.fail(error) }
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer sample: CMSampleBuffer, of type: SCStreamOutputType) {
        if type == .audio { receive(sample) }
    }

    func receive(_ sample: CMSampleBuffer) {
        guard case .live = phase, sample.isValid, sample.dataReadiness == .ready, sample.numSamples > 0 else { return }
        do {
            let pcm = try convert(sample)
            guard pcm.frameLength > 0 else { return }
            if let speech {
                speech.append(pcm)
                return
            }
            withExtendedLifetime(pcm) {
                let buffer = pcm.audioBufferList.pointee.mBuffers
                callback(token, buffer.mData?.assumingMemoryBound(to: UInt8.self), Int32(buffer.mDataByteSize))
            }
        } catch { stop(.failed) }
    }

    // Keep the resampler's history across packets. macOS PCM integers are little-endian.
    private func convert(_ sample: CMSampleBuffer) throws -> AVAudioPCMBuffer {
        guard let description = sample.formatDescription, description.mediaSubType == .linearPCM else {
            throw CaptionAudioFailure.failed
        }
        let format = AVAudioFormat(cmAudioFormatDescription: description)
        if converter?.inputFormat != format {
            let mono = speech?.audioFormat ?? AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 24_000, channels: 1, interleaved: true)!
            converter = AVAudioConverter(from: format, to: mono)
            converter?.downmix = true
        }
        let frames = AVAudioFrameCount(sample.numSamples)
        guard let converter, let input = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: frames) else {
            throw CaptionAudioFailure.failed
        }
        input.frameLength = frames
        try sample.copyPCMData(fromRange: 0..<sample.numSamples, into: input.mutableAudioBufferList)
        let capacity = ceil(Double(frames) * converter.outputFormat.sampleRate / format.sampleRate)
        guard let output = AVAudioPCMBuffer(pcmFormat: converter.outputFormat, frameCapacity: AVAudioFrameCount(capacity))
        else { throw CaptionAudioFailure.failed }
        var supplied = false
        let result = converter.convert(to: output, error: nil) { _, status in
            status.pointee = supplied ? .noDataNow : .haveData
            if supplied { return nil }
            supplied = true
            return input
        }
        guard result != .error else { throw CaptionAudioFailure.failed }
        return output
    }
}

public typealias AppleTranscriptCallback = @convention(c) (UInt64, UInt64, UnsafePointer<CChar>, Int32, Int32) -> Void

@_cdecl("kairo_caption_apple")
public func kairo_caption_apple(
    _ token: UInt64, _ pid: Int32, _ locale: UnsafePointer<CChar>,
    _ status: @escaping @convention(c) (UInt64, UnsafePointer<UInt8>?, Int32) -> Void,
    _ emit: @escaping AppleTranscriptCallback
) {
    let identifier = String(cString: locale)
    captionQueue.async {
        captions.replace(token: token, pid: pid, callback: status, authorized: CGPreflightScreenCaptureAccess()) {
            $0.prepareSpeech(locale: identifier, emit: emit)
        }
    }
}
