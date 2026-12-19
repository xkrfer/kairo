import AVFoundation
import Speech
import Testing

@testable import KairoNative

private final class Request: SFSpeechAudioBufferRecognitionRequest {
    var packets: [Int16] = []
    var ends = 0
    let ended = DispatchSemaphore(value: 0)
    var cancellations = 0
    var send: ((String, Bool, Error?) -> Void)?

    override func append(_ pcm: AVAudioPCMBuffer) {
        #expect(ends == 0)
        packets.append(pcm.int16ChannelData![0][0])
        super.append(pcm)
    }

    override func endAudio() {
        super.endAudio()
        ends += 1
        ended.signal()
    }
}

private final class Recognizer: AppleCaptionRecognizer {
    var supportsOnDeviceRecognition = true
    var requests: [Request] = []
    var captions: [String] = []
    var failures = 0

    func recognize(
        _ request: SFSpeechAudioBufferRecognitionRequest, receive: @escaping (String, Bool, Error?) -> Void
    ) -> () -> Void {
        #expect(request.requiresOnDeviceRecognition)
        #expect(request.shouldReportPartialResults)
        let request = request as! Request
        requests.append(request)
        request.send = receive
        return { request.cancellations += 1 }
    }

    func session() throws -> AppleCaptionSpeech {
        try AppleCaptionSpeech(
            recognizer: self, makeRequest: Request.init,
            emit: { id, text, final in
                dispatchPrecondition(condition: .onQueue(captionQueue))
                self.captions.append("\(id) \(text) \(final)")
            }, failed: { self.failures += 1 })
    }
}

private func packet(_ sample: Int16) throws -> AVAudioPCMBuffer {
    let format = try #require(
        AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 24_000, channels: 1, interleaved: true))
    let pcm = try #require(AVAudioPCMBuffer(pcmFormat: format, frameCapacity: 2_400))
    pcm.frameLength = 2_400 // 100 ms
    pcm.int16ChannelData![0].update(repeating: sample, count: 2_400)
    return pcm
}

@Suite struct AppleCaptionSpeechTests {
    @Test func missingModelCannotStartOrSwitchLanguages() async {
        guard #available(macOS 26, *) else { return }
        await #expect(throws: CaptionAudioFailure.unsupportedLanguage) {
            try await CaptionAnalyzer.make(locale: "und-ZZ", emit: { _, _, _ in
                Issue.record("Unexpected transcript")
            }, failed: { Issue.record("Unexpected recognition task") })
        }
    }

    @Test func pausePreservesIncomingAudioAndFinalizesEachTurnOnce() throws {
        try captionQueue.sync {
            let recognizer = Recognizer()
            let speech = try recognizer.session()
            defer { speech.stop() }
            let voice = try packet(500)
            let silence = try packet(0)
            speech.append(voice)
            speech.append(voice)
            let first = try #require(recognizer.requests.first)
            first.send?("One", false, nil)
            first.send?("One two", false, nil)
            speech.append(silence)
            speech.append(silence)
            #expect(first.ends == 0)
            speech.append(silence)
            #expect(first.ends == 1)
            speech.append(try packet(600))
            speech.append(try packet(700))
            #expect(recognizer.requests.count == 1)
            first.send?("One, two.", true, nil)
            try #require(recognizer.requests.count == 2)
            let second = recognizer.requests[1]
            #expect(second.packets == [600, 700])
            first.send?("duplicate", true, nil)
            first.send?("", false, NSError(domain: "kLSRErrorDomain", code: 301))
            second.send?("Three", false, nil)
            second.send?("Three", true, nil)
            #expect(recognizer.captions == [
                "1 One false", "1 One two false", "1 One, two. true", "2 Three false", "2 Three true",
            ])
            #expect(recognizer.failures == 0)
        }
    }

    @Test func endsAudioWhenCapturePausesWithoutSilentPackets() throws {
        let recognizer = Recognizer()
        let (speech, first) = try captionQueue.sync {
            let speech = try recognizer.session()
            speech.append(try packet(500))
            return (speech, try #require(recognizer.requests.first))
        }
        #expect(first.ended.wait(timeout: .now() + 3) == .success)
        captionQueue.sync {
            first.send?("Done", true, nil)
            #expect(recognizer.captions == ["1 Done true"])
            #expect(recognizer.failures == 0)
            speech.stop()
        }
    }

    @Test func boundsContinuousSpeechAndStopsWhenTheFinalNeverArrives() throws {
        try captionQueue.sync {
            let recognizer = Recognizer()
            let speech = try recognizer.session()
            let voice = try packet(.min)
            for _ in 0..<50 { speech.append(voice) }
            let first = try #require(recognizer.requests.first)
            #expect(first.packets.count == 50)
            #expect(first.ends == 1)
            for _ in 0..<60 { speech.append(voice) }
            #expect(first.cancellations == 1)
            #expect(recognizer.failures == 1)
            #expect(recognizer.requests.count == 1)
        }
    }

    @Test func silenceAndNoSpeechDoNotConsumeCaptionIDsOrEndTheSession() throws {
        try captionQueue.sync {
            let recognizer = Recognizer()
            let speech = try recognizer.session()
            defer { speech.stop() }
            let silence = try packet(0)
            for _ in 0..<100 { speech.append(silence) }
            #expect(recognizer.requests.isEmpty)
            let voice = try packet(1000)
            let noSpeech = NSError(domain: "kAFAssistantErrorDomain", code: 1110)
            speech.append(voice)
            let first = try #require(recognizer.requests.first)
            first.send?("", false, noSpeech)
            speech.append(voice)
            let next = try #require(recognizer.requests.last)
            first.send?("late", true, nil)
            next.send?("Hello", false, nil)
            next.send?("", false, noSpeech)
            #expect(recognizer.captions == ["1 Hello false", "1 Hello true"])
            #expect(recognizer.failures == 0)
        }
    }

    @Test func requiresLocalSupportAtInitializationAndForEachRequest() throws {
        try captionQueue.sync {
            let recognizer = Recognizer()
            recognizer.supportsOnDeviceRecognition = false
            #expect(throws: CaptionAudioFailure.unsupportedLanguage) { try recognizer.session() }
            recognizer.supportsOnDeviceRecognition = true
            let speech = try recognizer.session()
            let voice = try packet(400)
            speech.append(voice)
            let first = try #require(recognizer.requests.first)
            first.send?("Hello", true, nil)
            recognizer.supportsOnDeviceRecognition = false
            speech.append(voice)
            #expect(recognizer.requests.count == 1)
            #expect(recognizer.failures == 1)
        }
    }

    @Test(arguments: [true, false]) func stopOrFatalErrorCancelsAndIgnoresLateResults(stop: Bool) throws {
        try captionQueue.sync {
            let recognizer = Recognizer()
            let speech = try recognizer.session()
            let voice = try packet(400)
            speech.append(voice)
            let first = try #require(recognizer.requests.first)
            let fatal = NSError(domain: "kLSRErrorDomain", code: 102)
            if stop { speech.stop() } else { first.send?("", false, fatal) }
            first.send?("late", true, nil)
            first.send?("", false, fatal)
            speech.append(voice)
            speech.stop()
            #expect(recognizer.failures == (stop ? 0 : 1))
            #expect(first.cancellations == 1)
            #expect(recognizer.requests.count == 1)
            #expect(recognizer.captions.isEmpty)
        }
    }
}
