import AVFoundation
import Testing

@testable import KairoNative

private func captionPacket(rate: Int, channels: Int, value: Float) throws -> CMSampleBuffer {
    let frames = rate / 100
    let format = try #require(AVAudioFormat(standardFormatWithSampleRate: Double(rate), channels: UInt32(channels)))
    let buffer = try #require(AVAudioPCMBuffer(pcmFormat: format, frameCapacity: UInt32(frames)))
    buffer.frameLength = UInt32(frames)
    let planes = try #require(buffer.floatChannelData)
    for channel in 0..<channels {
        planes[channel].update(repeating: channel == channels - 1 ? value : 0, count: frames)
    }
    let timing = CMSampleTimingInfo(
        duration: CMTime(value: 1, timescale: Int32(rate)), presentationTimeStamp: .zero, decodeTimeStamp: .invalid)
    let sample = try CMSampleBuffer(
        dataBuffer: nil, formatDescription: format.formatDescription, numSamples: frames, sampleTimings: [timing],
        sampleSizes: [])
    try sample.setDataBuffer(fromAudioBufferList: buffer.audioBufferList)
    return sample
}

@Suite struct CaptionAudioTests {
    @Test func sendsPCMOnlyToTheLocalModelAndStopsOnce() throws {
        final class Model: CaptionTranscriber {
            let audioFormat = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16_000, channels: 1, interleaved: false)!
            var frames = 0
            var stops = 0
            func append(_ pcm: AVAudioPCMBuffer) {
                #expect(pcm.format == audioFormat)
                frames += Int(pcm.frameLength)
            }
            func stop() { stops += 1 }
        }
        let model = Model()
        var statuses: [Int32] = []
        let capture = CaptionAudio(token: 42, pid: 0, speech: model) { _, pointer, count in
            #expect(pointer == nil)
            statuses.append(count)
        }
        let sample = try captionPacket(rate: 48_000, channels: 2, value: 0.5)
        capture.started {}
        for _ in 0..<20 { capture.receive(sample) }
        let frames = model.frames
        #expect((3_100...3_200).contains(frames))
        capture.stop()
        capture.receive(sample)
        capture.stop(.recognitionFailed)
        #expect(model.frames == frames && model.stops == 1)
        #expect(statuses == [0])
    }

    @Test func convertsStreamingAudioToLittleEndianMonoPCM16() throws {
        var bytes: [UInt8] = []
        var statuses: [Int32] = []
        let capture = CaptionAudio(token: 41, pid: 0) { token, pointer, count in
            #expect(token == 41)
            guard let pointer else { return statuses.append(count) }
            #expect(count > 0 && count % 2 == 0)
            bytes.append(contentsOf: UnsafeBufferPointer(start: pointer, count: Int(count)))
        }
        let mono = try captionPacket(rate: 48_000, channels: 1, value: -0.5)
        capture.receive(mono)
        #expect(bytes.isEmpty)
        capture.started {}
        for _ in 0..<20 { capture.receive(mono) }
        #expect(statuses == [0])
        // 200 ms at 24 kHz, allowing the filter's initial latency once per format.
        try #require((9_400...9_600).contains(bytes.count))
        #expect(bytes[4_800...4_801] == [0x00, 0xc0])

        bytes.removeAll()
        let stereo = try captionPacket(rate: 44_100, channels: 2, value: 0.5)
        for _ in 0..<20 { capture.receive(stereo) }
        try #require((9_400...9_600).contains(bytes.count))
        #expect(bytes[4_800...4_801] == [0x00, 0x20])
        capture.stop()
        let length = bytes.count
        capture.receive(stereo)
        #expect(bytes.count == length)
        #expect(statuses == [0])
    }

    @Test func replaceThenStopDiscardsLateSuccessAndErrors() throws {
        let controller = CaptionAudioController()
        var old: CaptionAudio?
        var current: CaptionAudio?
        var stops = 0
        var statuses: [Int32] = []
        let callback = { (_: UInt64, _: UnsafePointer<UInt8>?, count: Int32) in statuses.append(count) }
        controller.replace(token: 11, pid: 0, callback: callback, authorized: true) { old = $0 }
        controller.replace(token: 11, pid: 0, callback: callback, authorized: true) { current = $0 }
        old?.started { stops += 1 }
        old?.receive(try captionPacket(rate: 48_000, channels: 1, value: 0.25))
        old?.stop(.failed)
        #expect(statuses.isEmpty)
        current?.started { stops += 1 }
        controller.replace(token: 0, pid: 0, callback: callback, authorized: false) { _ in Issue.record("Started on stop") }
        current?.stop(.failed)
        #expect(stops == 2)
        #expect(statuses == [0])
    }

    @Test func appExitStopsEvenWithoutAudio() throws {
        let input = Pipe()
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/bin/cat")
        process.standardInput = input
        try process.run()
        let controller = CaptionAudioController()
        let stopped = DispatchSemaphore(value: 0)
        var stops = 0
        var statuses: [Int32] = []
        controller.replace(
            token: 42, pid: process.processIdentifier,
            callback: { token, pointer, count in
                #expect(token == 42)
                #expect(pointer == nil)
                statuses.append(count)
                if count < 0 { stopped.signal() }
            }, authorized: true
        ) { capture in
            capture.started { stops += 1 }
        }
        try input.fileHandleForWriting.close()
        process.waitUntilExit()
        try withExtendedLifetime(controller) {
            try #require(stopped.wait(timeout: .now() + 3) == .success)
        }
        #expect(stops == 1)
        #expect(statuses == [0, -3])
    }

    @Test func rejectsMissingPermissionAndInvalidSource() {
        var statuses: [Int32] = []
        let controller = CaptionAudioController()
        for pid: Int32 in [0, -1] {
            controller.replace(
                token: 84, pid: pid,
                callback: { token, pointer, count in
                    #expect(token == 84)
                    #expect(pointer == nil)
                    statuses.append(count)
                }, authorized: pid != 0
            ) { _ in Issue.record("Unexpected capture") }
        }
        #expect(statuses == [-1, -2])
    }
}
