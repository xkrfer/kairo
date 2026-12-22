import AVFoundation
import ImageIO
import ScreenCaptureKit
import UniformTypeIdentifiers

enum ClipFailure: Error { case invalidRegion, noFrames, encoding, invalidRange }

enum RecordingAudio: CaseIterable {
    case system, microphone
}

struct ClipRegion {
    let source: CGRect
    let width: Int
    let height: Int

    init(pixels: CGRect, display: CGSize, scale: Double) throws {
        let rect = CGRect(
            x: pixels.minX / scale, y: pixels.minY / scale,
            width: pixels.width / scale, height: pixels.height / scale)
        guard scale.isFinite, scale > 0, min(pixels.width, pixels.height) >= 32,
            CGRect(origin: .zero, size: display).contains(rect)
        else { throw ClipFailure.invalidRegion }
        source = rect
        let factor = max(1, max(pixels.width, pixels.height) / 3840)
        width = Int(pixels.width / factor / 2) * 2
        height = Int(pixels.height / factor / 2) * 2
        guard min(width, height) >= 16 else { throw ClipFailure.invalidRegion }
    }
}

// A single serial queue owns the writer, including finalization. Discard
// backpressured samples rather than retaining screen buffers in a backlog.
final class ClipWriter: NSObject, SCStreamOutput, @unchecked Sendable {
    let queue = DispatchQueue(label: "kairo.clip.frames")
    private let writer: AVAssetWriter
    private let input: AVAssetWriterInput
    private let frames: AVAssetWriterInputPixelBufferAdaptor
    private var audio: [RecordingAudio: AVAssetWriterInput] = [:]
    private var lastAudioTime: [RecordingAudio: CMTime] = [:]
    private var audioEnd = CMTime.zero
    private var segmentStart = CMTime.zero
    private weak var activeStream: SCStream?
    private var paused = false
    private var first: CMTime?
    private var onlyFrame: CVPixelBuffer?
    private let frameInterval: CMTime
    private var last = CMTime.invalid
    private var closed = false

    init(url: URL, region: ClipRegion, sources: Set<RecordingAudio> = [], fps: Int = 30) throws {
        let clampedFPS = max(5, min(60, fps))
        frameInterval = CMTime(value: 1, timescale: Int32(clampedFPS))
        writer = try AVAssetWriter(outputURL: url, fileType: .mp4)
        input = AVAssetWriterInput(
            mediaType: .video,
            outputSettings: [
                AVVideoCodecKey: AVVideoCodecType.h264, AVVideoWidthKey: region.width,
                AVVideoHeightKey: region.height,
                AVVideoCompressionPropertiesKey: [
                    AVVideoAverageBitRateKey: min(16_000_000, max(600_000, region.width * region.height * 4)),
                    AVVideoMaxKeyFrameIntervalKey: clampedFPS,
                ],
            ])
        input.expectsMediaDataInRealTime = true
        frames = AVAssetWriterInputPixelBufferAdaptor(assetWriterInput: input, sourcePixelBufferAttributes: nil)
        super.init()
        guard writer.canAdd(input) else { throw ClipFailure.encoding }
        writer.add(input)
        for source in RecordingAudio.allCases where sources.contains(source) {
            let channel = AVAssetWriterInput(
                mediaType: .audio,
                outputSettings: [
                    AVFormatIDKey: kAudioFormatMPEG4AAC, AVSampleRateKey: 48_000,
                    AVNumberOfChannelsKey: source == .system ? 2 : 1,
                    AVEncoderBitRateKey: source == .system ? 160_000 : 96_000,
                ])
            channel.expectsMediaDataInRealTime = true
            guard writer.canAdd(channel) else { throw ClipFailure.encoding }
            writer.add(channel)
            audio[source] = channel
        }
        guard writer.startWriting() else { throw ClipFailure.encoding }
        writer.startSession(atSourceTime: .zero)
    }

    // Start each segment with a fresh stream and a fresh screen frame. Late
    // callbacks from the previous stream must not become the new time origin.
    func connect(_ stream: SCStream) throws {
        try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: queue)
        if audio[.system] != nil { try stream.addStreamOutput(self, type: .audio, sampleHandlerQueue: queue) }
        if #available(macOS 15, *), audio[.microphone] != nil {
            try stream.addStreamOutput(self, type: .microphone, sampleHandlerQueue: queue)
        }
        queue.sync {
            activeStream = stream
            resume()
        }
    }

    func pause(at elapsed: Double) -> Double {
        queue.sync {
            activeStream = nil
            paused = true
            if last.isValid, first != nil {
                segmentStart = min(
                    Self.limit,
                    max(audioEnd, last + frameInterval, CMTime(seconds: elapsed, preferredTimescale: 600)))
            }
            first = nil
            return segmentStart.seconds
        }
    }

    func resume() {
        dispatchPrecondition(condition: .onQueue(queue))
        paused = false
    }

    private static let limit = CMTime(seconds: 300, preferredTimescale: 600)

    func stream(_ stream: SCStream, didOutputSampleBuffer sample: CMSampleBuffer, of type: SCStreamOutputType) {
        guard stream === activeStream else { return }
        if type == .audio {
            appendAudio(sample, from: .system)
            return
        }
        if #available(macOS 15, *), type == .microphone {
            appendAudio(sample, from: .microphone)
            return
        }
        guard type == .screen, sample.isValid,
            let info =
                (CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false) as? [[SCStreamFrameInfo: Any]])?
                .first,
            let status = info[.status] as? Int, status == SCFrameStatus.complete.rawValue,
            let frame = sample.imageBuffer
        else { return }
        append(frame, at: sample.presentationTimeStamp)
    }

    // ScreenCaptureKit supplies host-clock timestamps. Anchor every source to
    // the first accepted video frame. PCM timing describes one sample, not
    // the whole packet; preserve gaps and never queue late microphone data.
    @discardableResult func appendAudio(_ sample: CMSampleBuffer, from source: RecordingAudio) -> Bool {
        dispatchPrecondition(condition: .onQueue(queue))
        guard !closed, !paused, let first, let channel = audio[source], sample.isValid, sample.dataReadiness == .ready,
            sample.numSamples > 0, sample.presentationTimeStamp.isNumeric,
            let format = sample.formatDescription,
            let asbd = CMAudioFormatDescriptionGetStreamBasicDescription(format)?.pointee,
            asbd.mFormatID == kAudioFormatLinearPCM, (8000...192000).contains(asbd.mSampleRate),
            channel.isReadyForMoreMediaData
        else { return false }
        let pts = segmentStart + (sample.presentationTimeStamp - first)
        guard pts >= segmentStart, pts < Self.limit,
            lastAudioTime[source].map({ pts > $0 }) ?? true
        else { return false }
        var timing = CMSampleTimingInfo(
            duration: CMTime(value: 1, timescale: Int32(asbd.mSampleRate.rounded())),
            presentationTimeStamp: pts, decodeTimeStamp: .invalid)
        var packet: CMSampleBuffer?
        guard
            CMSampleBufferCreateCopyWithNewTiming(
                allocator: kCFAllocatorDefault, sampleBuffer: sample,
                sampleTimingEntryCount: 1, sampleTimingArray: &timing, sampleBufferOut: &packet) == noErr,
            let packet, channel.append(packet)
        else { return false }
        lastAudioTime[source] = pts
        audioEnd = max(audioEnd, pts + CMTimeMultiply(timing.duration, multiplier: Int32(sample.numSamples)))
        return true
    }

    @discardableResult func append(_ frame: CVPixelBuffer, at time: CMTime) -> Bool {
        dispatchPrecondition(condition: .onQueue(queue))
        guard !closed, !paused, time.isNumeric, input.isReadyForMoreMediaData else { return false }
        let origin = first ?? time
        let pts = segmentStart + (time - origin)
        guard pts < Self.limit, !last.isValid || pts > last, frames.append(frame, withPresentationTime: pts) else {
            return false
        }
        first = origin
        onlyFrame = last.isValid ? nil : frame
        last = pts
        return true
    }

    func finish(duration: Double) async throws {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            queue.async { [self] in
                closed = true
                guard last.isValid, writer.status == .writing else {
                    if writer.status == .writing { writer.cancelWriting() }
                    continuation.resume(throwing: ClipFailure.noFrames)
                    return
                }
                let frameTime = frameInterval
                let end = min(
                    Self.limit, max(segmentStart, last + frameTime, CMTime(seconds: duration, preferredTimescale: 600)))
                // With a single sample, H.264 can report just the default frame
                // duration despite endSession. Anchor the still image at the tail.
                if let onlyFrame, end > frameTime {
                    guard frames.append(onlyFrame, withPresentationTime: end - frameTime) else {
                        writer.cancelWriting()
                        continuation.resume(throwing: ClipFailure.encoding)
                        return
                    }
                }
                self.onlyFrame = nil
                writer.endSession(atSourceTime: end)
                input.markAsFinished()
                for channel in audio.values { channel.markAsFinished() }
                writer.finishWriting { [writer] in
                    if writer.status == .completed {
                        continuation.resume()
                    } else {
                        continuation.resume(throwing: ClipFailure.encoding)
                    }
                }
            }
        }
    }

    func cancel() {
        queue.sync {
            if !closed && writer.status == .writing { writer.cancelWriting() }
            closed = true
        }
    }
}

extension ClipSource {
    // Screen recordings have variable frame intervals. Walk presentation
    // timestamps in the original track, crossing cuts in edited time only.
    func step(_ edit: ClipTimeline, at position: Int64, forward: Bool) -> Int64 {
        let tick = min(edit.ticks - 1, max(0, position))
        let i = edit.index(at: tick)
        let part = edit.parts[i]
        let start = edit.position(i)
        let sourceTick = part.lowerBound + tick - start
        func cursor(at t: Int64) -> AVSampleCursor? {
            video.makeSampleCursor(presentationTimeStamp: ClipTimeline.time(t) + mediaOffset)
        }
        func timestamp(_ sample: AVSampleCursor) -> Int64 { ClipTimeline.ticks(sample.presentationTimeStamp - mediaOffset) }
        guard let sample = cursor(at: sourceTick) else { return tick }
        if forward {
            while sample.stepInPresentationOrder(byCount: 1) == 1 {
                let next = timestamp(sample)
                if next >= part.upperBound { break }
                if next > sourceTick { return start + next - part.lowerBound }
            }
            return i + 1 < edit.parts.count ? edit.position(i + 1) : tick
        }
        if timestamp(sample) > part.lowerBound {
            _ = sample.stepInPresentationOrder(byCount: -1)
            return start + max(0, timestamp(sample) - part.lowerBound)
        }
        guard i > 0 else { return 0 }
        let previous = edit.parts[i - 1]
        guard let last = cursor(at: previous.upperBound - 1) else { return start - 1 }
        return edit.position(i - 1) + max(0, timestamp(last) - previous.lowerBound)
    }

    func frameGenerator(_ edit: ClipTimeline) throws -> AVAssetImageGenerator {
        let (timeline, framing, _) = try build(edit, exporting: false, includeAudio: false)
        let generator = AVAssetImageGenerator(asset: timeline)
        generator.videoComposition = framing
        generator.requestedTimeToleranceBefore = .zero
        generator.requestedTimeToleranceAfter = .zero
        return generator
    }

    func frame(_ edit: ClipTimeline, at tick: Int64) async throws -> CGImage {
        let generator = try frameGenerator(edit)
        let time = ClipTimeline.time(min(edit.ticks - 1, max(0, tick)))
        let (image, _) = try await generator.image(at: time)
        return image
    }

    func framePNG(_ edit: ClipTimeline, at tick: Int64) async throws -> Data {
        let image = try await frame(edit, at: tick)
        let bytes = NSMutableData()
        guard let destination = CGImageDestinationCreateWithData(bytes, UTType.png.identifier as CFString, 1, nil) else {
            throw ClipFailure.encoding
        }
        CGImageDestinationAddImage(destination, image, nil)
        guard CGImageDestinationFinalize(destination) else { throw ClipFailure.encoding }
        return bytes as Data
    }
}

enum ClipExport {
    static let speeds = [0.25, 0.5, 1.0, 1.5, 2.0]

    static func canExportGIF(duration: Double, speed: Double) -> Bool {
        speeds.contains(speed) && duration > 0 && duration <= 30.001 && duration / speed <= 30.001
    }

    static func save(
        source: ClipSource, edit: ClipTimeline, to target: URL, gif: Bool, profile: GIFProfile = .normal,
        progressBar: Bool = false
    ) async throws {
        let staging = target.deletingLastPathComponent().appendingPathComponent(
            ".kairo-\(UUID().uuidString).\(gif ? "gif" : "mp4")")
        let fm = FileManager.default
        defer { try? fm.removeItem(at: staging) }
        try await encode(source: source, edit: edit, staging: staging, gif: gif, profile: profile, progressBar: progressBar)
        try Task.checkCancellation()
        if fm.fileExists(atPath: target.path) {
            _ = try fm.replaceItemAt(target, withItemAt: staging)
        } else {
            try fm.moveItem(at: staging, to: target)
        }
    }

    static func drawProgressBar(on frame: CGImage, fraction: Double) -> CGImage {
        let w = frame.width
        let h = frame.height
        guard w >= 16, h >= 16,
            let ctx = CGContext(
                data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0,
                space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { return frame }
        ctx.draw(frame, in: CGRect(x: 0, y: 0, width: w, height: h))
        let barH = max(4.0, min(8.0, Double(h) * 0.012))
        let clamped = max(0.0, min(1.0, fraction))
        // Bottom edge track (CGContext origin is bottom-left).
        ctx.setFillColor(CGColor(red: 0, green: 0, blue: 0, alpha: 0.32))
        ctx.fill(CGRect(x: 0, y: 0, width: Double(w), height: barH))
        ctx.setFillColor(CGColor(red: 0.90, green: 0.28, blue: 0.30, alpha: 0.95))
        ctx.fill(CGRect(x: 0, y: 0, width: Double(w) * clamped, height: barH))
        return ctx.makeImage() ?? frame
    }

    private static func encode(
        source: ClipSource, edit: ClipTimeline, staging: URL, gif: Bool, profile: GIFProfile, progressBar: Bool
    ) async throws {
        try Task.checkCancellation()
        guard !gif || canExportGIF(duration: edit.seconds, speed: edit.speed) else { throw ClipFailure.invalidRange }
        if gif {
            let fps = Double(profile.fps)
            let count = min(30 * profile.fps, max(1, Int(ceil(edit.seconds * fps / edit.speed - 1e-8))))
            let generator = try source.frameGenerator(edit)
            generator.maximumSize = CGSize(width: profile.edge, height: profile.edge)
            let destination = CGImageDestinationCreateWithURL(
                staging as CFURL, UTType.gif.identifier as CFString, count, nil)
            guard let destination else { throw ClipFailure.encoding }
            CGImageDestinationSetProperties(
                destination, [kCGImagePropertyGIFDictionary: [kCGImagePropertyGIFLoopCount: 0]] as CFDictionary)
            for i in 0..<count {
                try Task.checkCancellation()
                let tick = min(edit.ticks - 1, Int64(Double(i) * edit.speed * Double(ClipTimeline.scale) / fps))
                let time = ClipTimeline.time(tick)
                let (rawFrame, _) = try await generator.image(at: time)
                let frame = progressBar
                    ? drawProgressBar(on: rawFrame, fraction: Double(i + 1) / Double(count))
                    : rawFrame
                // GIF stores centiseconds. Round cumulative time to avoid drift at 8/15 fps.
                let delay = ((Double(i + 1) * 100 / fps).rounded() - (Double(i) * 100 / fps).rounded()) / 100
                CGImageDestinationAddImage(
                    destination, frame,
                    [kCGImagePropertyGIFDictionary: [kCGImagePropertyGIFDelayTime: delay]] as CFDictionary)
            }
            guard CGImageDestinationFinalize(destination) else { throw ClipFailure.encoding }
        } else if edit == source.original && source.sound.count < 2 {
            try FileManager.default.copyItem(at: source.asset.url, to: staging)
        } else {
            let (timeline, framing, mix) = try source.build(edit, exporting: true)
            try Task.checkCancellation()
            guard let job = AVAssetExportSession(asset: timeline, presetName: AVAssetExportPresetHighestQuality) else {
                throw ClipFailure.encoding
            }
            job.videoComposition = framing
            job.audioMix = mix
            job.audioTimePitchAlgorithm = .timeDomain
            if #available(macOS 15, *) {
                try await job.export(to: staging, as: .mp4)
            } else {
                job.outputURL = staging
                job.outputFileType = .mp4
                await job.export()
                guard job.status == .completed else { throw ClipFailure.encoding }
            }
            // A completed export may still be truncated on variable-rate input.
            // Keep the previous destination and the editable original in that case.
            let exported = AVURLAsset(url: staging)
            let written = try await exported.load(.duration).seconds
            guard written > 0, abs(written - edit.seconds / edit.speed) < 0.1 else { throw ClipFailure.encoding }
            if mix != nil, try await exported.loadTracks(withMediaType: .audio).isEmpty { throw ClipFailure.encoding }
        }
    }
}
