import AVFoundation

enum ClipAspect: Int, CaseIterable, Sendable {
    case original, wide, standard, square, portrait

    func crop(in size: CGSize) -> CGRect {
        let ratio: CGFloat
        switch self {
        case .original: return CGRect(origin: .zero, size: size)
        case .wide: ratio = 16 / 9
        case .standard: ratio = 4 / 3
        case .square: ratio = 1
        case .portrait: ratio = 9 / 16
        }
        let w = floor(min(size.width, size.height * ratio) / 2) * 2
        let h = floor(min(size.height, size.width / ratio) / 2) * 2
        return CGRect(x: floor((size.width - w) / 2), y: floor((size.height - h) / 2), width: w, height: h)
    }
}

enum GIFProfile: Int, CaseIterable, Sendable {
    case compact, normal, sharp
    var edge: Int { [640, 960, 1280][rawValue] }
    var fps: Int { [8, 10, 15][rawValue] }
}

// Work in integer ticks. Ranges address the immutable source, but all edit
// commands take a playhead position in the gap-free preview timeline.
struct ClipTimeline: Equatable, Sendable {
    static let scale: CMTimeScale = 600
    static let minPart: Int64 = 20
    private(set) var parts: [Range<Int64>]
    var aspect: ClipAspect = .original { didSet { customCrop = nil } }
    private(set) var customCrop: CGRect?
    var speed = 1.0
    var muted = false
    var ticks: Int64 { parts.reduce(0) { $0 + Int64($1.count) } }
    var seconds: Double { Double(ticks) / Double(Self.scale) }

    init(duration: CMTime) throws {
        guard duration.isNumeric, duration.seconds > 0, duration.seconds < 3600 else { throw ClipFailure.invalidRange }
        let length = Self.ticks(duration)
        guard length > 0 else { throw ClipFailure.invalidRange }
        parts = [0..<length]
    }

    static func ticks(_ time: CMTime) -> Int64 {
        CMTimeConvertScale(time, timescale: scale, method: .roundHalfAwayFromZero).value
    }
    static func time(_ ticks: Int64) -> CMTime { CMTime(value: ticks, timescale: scale) }

    func position(_ index: Int) -> Int64 {
        parts.prefix(index).reduce(0) { $0 + Int64($1.count) }
    }
    func index(at tick: Int64) -> Int {
        var remaining = tick
        for (i, part) in parts.enumerated() {
            remaining -= Int64(part.count)
            if remaining < 0 { return i }
        }
        return parts.count - 1
    }

    // Top-left source pixels. Round inward so encoding cannot reveal pixels
    // outside the selection. H.264 requires even output dimensions.
    static func pixelCrop(_ rect: CGRect, in size: CGSize) -> CGRect? {
        let full = CGRect(origin: .zero, size: size)
        let region = rect.standardized.intersection(full)
        guard !region.isNull else { return nil }
        let x = ceil(region.minX)
        let y = ceil(region.minY)
        let w = floor((region.maxX - x) / 2) * 2
        let h = floor((region.maxY - y) / 2) * 2
        guard min(w, h) >= 16 else { return nil }
        return CGRect(x: x, y: y, width: w, height: h)
    }

    mutating func crop(to rect: CGRect, in size: CGSize) {
        guard let crop = Self.pixelCrop(rect, in: size) else { return }
        aspect = .original
        customCrop = crop.size == size ? nil : crop
    }

    func crop(in size: CGSize) -> CGRect { customCrop ?? aspect.crop(in: size) }

    mutating func split(at tick: Int64) {
        guard parts.count < 64, tick > 0, tick < ticks else { return }
        let i = index(at: tick)
        let part = parts[i]
        let cut = part.lowerBound + tick - position(i)
        guard cut - part.lowerBound >= Self.minPart, part.upperBound - cut >= Self.minPart else { return }
        parts.replaceSubrange(i...i, with: [part.lowerBound..<cut, cut..<part.upperBound])
    }

    mutating func delete(_ index: Int) {
        guard parts.count > 1, parts.indices.contains(index) else { return }
        parts.remove(at: index)
    }

    // A cut can reveal unused source frames, but never overlap the next
    // retained interval. Delta is measured against the pre-drag timeline.
    mutating func trim(_ index: Int, leading: Bool, delta: Int64, sourceTicks: Int64) {
        guard parts.indices.contains(index) else { return }
        let part = parts[index]
        guard part.count >= Self.minPart else { return }
        if leading {
            let lower = index == 0 ? 0 : parts[index - 1].upperBound
            let start = min(part.upperBound - Self.minPart, max(lower, part.lowerBound + delta))
            parts[index] = start..<part.upperBound
        } else {
            let upper = index + 1 == parts.count ? sourceTicks : parts[index + 1].lowerBound
            let end = max(part.lowerBound + Self.minPart, min(upper, part.upperBound + delta))
            parts[index] = part.lowerBound..<end
        }
    }

    mutating func retain(from: Int64, until: Int64) {
        guard from >= 0, until <= ticks, until > from, until - from >= Self.minPart else { return }
        var cursor: Int64 = 0
        var kept: [Range<Int64>] = []
        for part in parts {
            let next = cursor + Int64(part.count)
            let lo = max(from, cursor)
            let hi = min(until, next)
            if hi > lo {
                guard hi - lo >= Self.minPart else { return }
                kept.append((part.lowerBound + lo - cursor)..<(part.lowerBound + hi - cursor))
            }
            cursor = next
        }
        if !kept.isEmpty { parts = kept }
    }
}

struct ClipHistory {
    private(set) var current: ClipTimeline
    private var undoStack: [ClipTimeline] = []
    private var redoStack: [ClipTimeline] = []
    var canUndo: Bool { !undoStack.isEmpty }
    var canRedo: Bool { !redoStack.isEmpty }

    init(_ timeline: ClipTimeline) { current = timeline }
    mutating func edit(_ change: (inout ClipTimeline) -> Void) {
        var next = current
        change(&next)
        guard next != current else { return }
        if undoStack.count == 50 { undoStack.removeFirst() }
        undoStack.append(current)
        redoStack.removeAll()
        current = next
    }
    mutating func undo() {
        guard let previous = undoStack.popLast() else { return }
        redoStack.append(current)
        current = previous
    }
    mutating func redo() {
        guard let next = redoStack.popLast() else { return }
        undoStack.append(current)
        current = next
    }
}

// Preview and both encoders use the same cut list and crop transform. Only
// the export timeline stretches time; the player can change its own rate.
struct ClipSource {
    let asset: AVURLAsset
    let video: AVAssetTrack
    // AVSampleCursor uses media timestamps, before the MP4 edit list
    // removes the encoder's initial frame-reordering delay.
    let mediaOffset: CMTime
    let sound: [(track: AVAssetTrack, range: CMTimeRange)]
    let size: CGSize
    let original: ClipTimeline

    init(url: URL) async throws {
        let asset = AVURLAsset(url: url)
        guard let video = try await asset.loadTracks(withMediaType: .video).first else { throw ClipFailure.noFrames }
        self.asset = asset
        self.video = video
        let mapping = try await video.load(.segments).first { !$0.isEmpty }?.timeMapping
        mediaOffset = mapping.map { $0.source.start - $0.target.start } ?? .zero
        size = try await video.load(.naturalSize)
        original = try ClipTimeline(duration: await video.load(.timeRange).duration)
        var tracks: [(AVAssetTrack, CMTimeRange)] = []
        for audio in try await asset.loadTracks(withMediaType: .audio) {
            let range = try await audio.load(.timeRange)
            if !range.isEmpty { tracks.append((audio, range)) }
        }
        sound = tracks
    }

    func build(_ edit: ClipTimeline, exporting: Bool, includeAudio: Bool = true) throws -> (
        AVComposition, AVVideoComposition?, AVAudioMix?
    ) {
        let timeline = AVMutableComposition()
        guard let track = timeline.addMutableTrack(withMediaType: .video, preferredTrackID: kCMPersistentTrackID_Invalid),
            ClipExport.speeds.contains(edit.speed)
        else { throw ClipFailure.invalidRange }
        var cursor = CMTime.zero
        for part in edit.parts {
            guard part.upperBound <= original.ticks else { throw ClipFailure.invalidRange }
            let range = CMTimeRange(
                start: ClipTimeline.time(part.lowerBound), duration: ClipTimeline.time(Int64(part.count)))
            try track.insertTimeRange(range, of: video, at: cursor)
            cursor = cursor + range.duration
        }
        var inputs: [AVMutableAudioMixInputParameters] = []
        if includeAudio && !edit.muted {
            for source in sound {
                guard
                    let dest = timeline.addMutableTrack(
                        withMediaType: .audio, preferredTrackID: kCMPersistentTrackID_Invalid)
                else { throw ClipFailure.encoding }
                var position = CMTime.zero
                for part in edit.parts {
                    let range = CMTimeRange(
                        start: ClipTimeline.time(part.lowerBound), end: ClipTimeline.time(part.upperBound))
                    let overlap = CMTimeRangeGetIntersection(range, otherRange: source.range)
                    if overlap.isValid && !overlap.isEmpty {
                        try dest.insertTimeRange(overlap, of: source.track, at: position + (overlap.start - range.start))
                    }
                    position = position + range.duration
                }
                if dest.segments.isEmpty {
                    timeline.removeTrack(dest)
                    continue
                }
                let parameters = AVMutableAudioMixInputParameters(track: dest)
                parameters.setVolume(sound.count > 1 ? 0.5 : 1, at: .zero)
                inputs.append(parameters)
            }
        }
        let mix = AVMutableAudioMix()
        mix.inputParameters = inputs
        let audioMix: AVAudioMix? = inputs.isEmpty ? nil : mix
        if exporting && edit.speed != 1 {
            let output = CMTimeMultiplyByFloat64(cursor, multiplier: 1 / edit.speed)
            timeline.scaleTimeRange(CMTimeRange(start: .zero, duration: cursor), toDuration: output)
            cursor = output
        }
        let crop = edit.crop(in: size)
        guard CGRect(origin: .zero, size: size).contains(crop) else { throw ClipFailure.invalidRegion }
        guard crop.size != size else { return (timeline, nil, audioMix) }
        guard min(crop.width, crop.height) >= 16 else { throw ClipFailure.invalidRegion }
        let layer = AVMutableVideoCompositionLayerInstruction(assetTrack: track)
        layer.setTransform(CGAffineTransform(translationX: -crop.minX, y: -crop.minY), at: .zero)
        let instruction = AVMutableVideoCompositionInstruction()
        instruction.timeRange = CMTimeRange(start: .zero, duration: cursor)
        instruction.layerInstructions = [layer]
        let framing = AVMutableVideoComposition()
        framing.instructions = [instruction]
        framing.renderSize = crop.size
        framing.frameDuration = CMTime(value: 1, timescale: 30)
        // ScreenCaptureKit can hold a static frame across multiple cuts.
        // A fixed-rate compositor may truncate the tail at the last change.
        framing.sourceTrackIDForFrameTiming = track.trackID
        return (timeline, framing, audioMix)
    }
}
