import AVFoundation
import Testing

@testable import KairoNative

private func tone(_ hz: Double, at index: Int, rate: Int, channels: Int) throws -> CMSampleBuffer {
    let frames = rate / 50
    let format = try #require(
        AVAudioFormat(
            commonFormat: .pcmFormatFloat32, sampleRate: Double(rate), channels: AVAudioChannelCount(channels),
            interleaved: true))
    let buffer = try #require(AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(frames)))
    buffer.frameLength = AVAudioFrameCount(frames)
    let samples = try #require(buffer.floatChannelData?[0])
    for i in 0..<frames {
        let value = Float(0.5 * sin(2 * Double.pi * hz * Double(index * frames + i) / Double(rate)))
        for c in 0..<channels { samples[i * channels + c] = value }
    }
    var timing = CMSampleTimingInfo(
        duration: CMTime(value: 1, timescale: Int32(rate)),
        presentationTimeStamp: CMTime(value: Int64(5000 + index), timescale: 50), decodeTimeStamp: .invalid)
    var sample: CMSampleBuffer?
    try #require(
        CMSampleBufferCreate(
            allocator: kCFAllocatorDefault, dataBuffer: nil, dataReady: true, makeDataReadyCallback: nil, refcon: nil,
            formatDescription: format.formatDescription, sampleCount: frames, sampleTimingEntryCount: 1,
            sampleTimingArray: &timing, sampleSizeEntryCount: 0, sampleSizeArray: nil, sampleBufferOut: &sample) == noErr)
    let result = try #require(sample)
    try #require(
        CMSampleBufferSetDataBufferFromAudioBufferList(
            result, blockBufferAllocator: kCFAllocatorDefault, blockBufferMemoryAllocator: kCFAllocatorDefault, flags: 0,
            bufferList: buffer.audioBufferList) == noErr)
    return result
}

private func decodedAudio(_ asset: AVURLAsset) async throws -> [Float] {
    let tracks = try await asset.loadTracks(withMediaType: .audio)
    try #require(tracks.count == 1)
    let video = try await asset.loadTracks(withMediaType: .video)
    let soundLength = try await tracks[0].load(.timeRange).duration.seconds
    let videoLength = try await video[0].load(.timeRange).duration.seconds
    #expect(abs(soundLength - videoLength) < 0.05)
    let reader = try AVAssetReader(asset: asset)
    let output = AVAssetReaderTrackOutput(
        track: tracks[0],
        outputSettings: [
            AVFormatIDKey: kAudioFormatLinearPCM, AVLinearPCMIsFloatKey: true, AVLinearPCMBitDepthKey: 32,
            AVNumberOfChannelsKey: 1, AVSampleRateKey: 48000,
        ])
    reader.add(output)
    try #require(reader.startReading())
    var samples: [Float] = []
    while let sample = output.copyNextSampleBuffer(), let data = sample.dataBuffer {
        var copy = [Float](repeating: 0, count: data.dataLength / 4)
        let rc = copy.withUnsafeMutableBytes {
            CMBlockBufferCopyDataBytes(data, atOffset: 0, dataLength: $0.count, destination: $0.baseAddress!)
        }
        try #require(rc == noErr)
        samples.append(contentsOf: copy)
    }
    try #require(reader.status == .completed)
    return samples
}

private func amplitude(_ hz: Double, _ samples: ArraySlice<Float>) -> Double {
    var real = 0.0
    var imaginary = 0.0
    for (i, x) in samples.enumerated() {
        let t = 2 * Double.pi * hz * Double(i) / 48000
        real += Double(x) * cos(t)
        imaginary += Double(x) * sin(t)
    }
    return 2 * hypot(real, imaginary) / Double(samples.count)
}

private func feed(_ sink: ClipWriter, _ append: () -> Bool) async throws {
    let deadline = ContinuousClock.now + .seconds(2)
    while !sink.queue.sync(execute: append) {
        try #require(ContinuousClock.now < deadline)
        try await Task.sleep(for: .milliseconds(2))
    }
}

@Test(arguments: [RecordingAudio.system, .microphone])
func pauseDropsSamplesAndPreservesStaticFrames(_ source: RecordingAudio) async throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).mp4")
    defer { try? FileManager.default.removeItem(at: url) }
    let rect = CGRect(x: 0, y: 0, width: 320, height: 180)
    let region = try ClipRegion(pixels: rect, display: rect.size, scale: 1)
    let sink = try ClipWriter(url: url, region: region, sources: [source])
    let excluded = try tone(1600, at: 50, rate: 48000, channels: 1)
    for segment in 0..<3 {
        var buffer: CVPixelBuffer?
        try #require(CVPixelBufferCreate(nil, 320, 180, kCVPixelFormatType_32BGRA, nil, &buffer) == kCVReturnSuccess)
        let frame = try #require(buffer)
        CVPixelBufferLockBaseAddress(frame, [])
        memset(CVPixelBufferGetBaseAddress(frame), Int32(30 + 90 * segment), CVPixelBufferGetBytesPerRow(frame) * 180)
        CVPixelBufferUnlockBaseAddress(frame, [])
        let base = segment * 250
        if segment != 0 {
            #expect(!sink.queue.sync { sink.append(frame, at: CMTime(seconds: 102, preferredTimescale: 50)) })
            #expect(!sink.queue.sync { sink.appendAudio(excluded, from: source) })
            sink.queue.sync { sink.resume() }
            #expect(!sink.queue.sync { sink.appendAudio(excluded, from: source) })
        }
        try await feed(sink) { sink.append(frame, at: CMTime(value: Int64(5000 + base), timescale: 50)) }
        for i in 0..<20 {
            let packet = try tone(
                Double(440 * (segment + 1)), at: base + i, rate: 48000, channels: source == .microphone ? 1 : 2)
            try await feed(sink) { sink.appendAudio(packet, from: source) }
        }
        let elapsed = 0.4 * Double(segment + 1)
        #expect(abs(sink.pause(at: elapsed) - elapsed) < 0.001)
    }
    try await sink.finish(duration: 1.2)
    let asset = AVURLAsset(url: url)
    let pcm = try await decodedAudio(asset)
    try #require(abs(pcm.count - 57600) < 1500)
    let generator = AVAssetImageGenerator(asset: asset)
    generator.requestedTimeToleranceBefore = .zero
    generator.requestedTimeToleranceAfter = .zero
    for i in 0..<3 {
        let pos = i * 19200 + 4000
        let samples = pcm[pos..<(pos + 10000)]
        #expect(amplitude(Double(440 * (i + 1)), samples) > 0.18)
        #expect(amplitude(1600, samples) < 0.02)
        let (image, _) = try await generator.image(at: CMTime(value: Int64(i * 4 + 2), timescale: 10))
        #expect(try abs(grayLevel(image) - (30 + i * 90)) < 20)
    }
}

@Test func missingAudioDoesNotDiscardVideo() async throws {
    let url = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).mp4")
    defer { try? FileManager.default.removeItem(at: url) }
    let rect = CGRect(x: 0, y: 0, width: 320, height: 180)
    let region = try ClipRegion(pixels: rect, display: rect.size, scale: 1)
    let sink = try ClipWriter(url: url, region: region, sources: [.system, .microphone])
    var buffer: CVPixelBuffer?
    try #require(CVPixelBufferCreate(nil, 320, 180, kCVPixelFormatType_32BGRA, nil, &buffer) == kCVReturnSuccess)
    let frame = try #require(buffer)
    try await feed(sink) { sink.append(frame, at: .zero) }
    try await sink.finish(duration: 1)
    let source = try await ClipSource(url: url)
    #expect(source.sound.isEmpty)
    #expect(source.original.seconds == 1)
    let decoder = AVAssetImageGenerator(asset: source.asset)
    decoder.requestedTimeToleranceAfter = .zero
    decoder.requestedTimeToleranceBefore = .zero
    _ = try await decoder.image(at: ClipTimeline.time(570))
}

@Test func mixedRecordingCutsSoundAndPictureTogether() async throws {
    let fm = FileManager.default
    let dir = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try fm.createDirectory(at: dir, withIntermediateDirectories: false)
    defer { try? fm.removeItem(at: dir) }
    let url = dir.appendingPathComponent("take.mp4")
    let output = dir.appendingPathComponent("final.mp4")
    let rect = CGRect(x: 0, y: 0, width: 320, height: 180)
    let region = try ClipRegion(pixels: rect, display: rect.size, scale: 1)
    let sink = try ClipWriter(url: url, region: region, sources: [.system, .microphone])
    let early = try tone(440, at: 0, rate: 48000, channels: 2)
    #expect(!sink.queue.sync { sink.appendAudio(early, from: .system) })
    var buffer: CVPixelBuffer?
    try #require(CVPixelBufferCreate(nil, 320, 180, kCVPixelFormatType_32BGRA, nil, &buffer) == kCVReturnSuccess)
    let frame = try #require(buffer)
    for i in 0..<100 {
        if i % 5 == 0 { try await feed(sink) { sink.append(frame, at: CMTime(value: Int64(5000 + i), timescale: 50)) } }
        let system = try tone((30..<70).contains(i) ? 1600 : 440, at: i, rate: 48000, channels: 2)
        try await feed(sink) { sink.appendAudio(system, from: .system) }
        if i >= 10 {
            let mic = try tone(880, at: i, rate: 44100, channels: 1)
            try await feed(sink) { sink.appendAudio(mic, from: .microphone) }
        }
    }
    try await sink.finish(duration: 2)
    let source = try await ClipSource(url: url)
    #expect(source.sound.count == 2)
    var edit = source.original
    edit.split(at: 360)
    edit.split(at: 840)
    edit.delete(1)
    try await ClipExport.save(source: source, edit: edit, to: output, gif: false)
    let pcm = try await decodedAudio(AVURLAsset(url: output))
    try #require(abs(pcm.count - 57600) < 2500)
    #expect(amplitude(880, pcm[1500..<6500]) < 0.02)
    for window in [pcm[14500..<24000], pcm[34000..<53000]] {
        #expect(amplitude(440, window) > 0.08)
        #expect(amplitude(880, window) > 0.08)
        #expect(amplitude(1600, window) < 0.02)
    }
    edit.speed = 2
    let fastURL = dir.appendingPathComponent("fast.mp4")
    try await ClipExport.save(source: source, edit: edit, to: fastURL, gif: false)
    let fast = try await decodedAudio(AVURLAsset(url: fastURL))
    #expect(abs(fast.count - 28800) < 2500)
    edit.muted = true
    try await ClipExport.save(source: source, edit: edit, to: output, gif: false)
    let tracks = try await AVURLAsset(url: output).loadTracks(withMediaType: .audio)
    #expect(tracks.isEmpty)
}
