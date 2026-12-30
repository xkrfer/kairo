import AVFoundation
import Foundation

// Input is mono signed PCM16LE. The Go buffer may be unaligned and is valid
// only for the duration of the call.
func speechBuffer(_ bytes: UnsafeRawBufferPointer, format: AVAudioFormat) -> AVAudioPCMBuffer? {
    guard !bytes.isEmpty, bytes.count.isMultiple(of: 2),
        let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(bytes.count / 2)),
        let output = buffer.floatChannelData?[0] else { return nil }
    buffer.frameLength = buffer.frameCapacity
    for i in 0..<Int(buffer.frameLength) {
        let sample = bytes.loadUnaligned(fromByteOffset: 2 * i, as: Int16.self)
        output[i] = Float(Int16(littleEndian: sample)) / 32768
    }
    return buffer
}

private final class SpeechPlayer {
    private var file: AVAudioPlayer?
    private var engine: AVAudioEngine?
    private let node = AVAudioPlayerNode()
    private var format: AVAudioFormat?
    // Only completion callbacks run concurrently with the owner.
    private let lock = NSLock()
    private var frames = 0

    func write(_ bytes: UnsafeRawBufferPointer, rate: Int32) throws -> Bool {
        if rate == 0 {
            guard engine == nil, file == nil else { return false }
            let player = try AVAudioPlayer(data: Data(bytes))
            file = player
            return player.play()
        }
        guard file == nil, (8000...192000).contains(rate) else { return false }
        if engine == nil {
            guard let fmt = AVAudioFormat(standardFormatWithSampleRate: Double(rate), channels: 1) else { return false }
            let audio = AVAudioEngine()
            audio.attach(node)
            audio.connect(node, to: audio.mainMixerNode, format: fmt)
            try audio.start()
            engine = audio
            format = fmt
        }
        guard let format, format.sampleRate == Double(rate), engine?.isRunning == true,
            let buffer = speechBuffer(bytes, format: format) else { return false }
        let count = Int(buffer.frameLength)
        lock.withLock { frames += count }
        node.scheduleBuffer(buffer, completionCallbackType: .dataPlayedBack) { [weak self] _ in
            guard let self else { return }
            self.lock.withLock { self.frames -= count }
        }
        if !node.isPlaying { node.play() }
        return true
    }

    var pending: Int32 {
        if let file { return file.isPlaying ? 1 : 0 }
        guard let format, engine?.isRunning == true else { return -1 }
        return lock.withLock { Int32(ceil(Double(frames) * 1000 / format.sampleRate)) }
    }

    func stop() {
        file?.stop()
        if engine != nil {
            node.stop()
            engine?.stop()
        }
    }
}

@_cdecl("kairo_speech_create")
public func kairo_speech_create() -> UnsafeMutableRawPointer {
    Unmanaged.passRetained(SpeechPlayer()).toOpaque()
}

@_cdecl("kairo_speech_write")
public func kairo_speech_write(_ handle: UnsafeMutableRawPointer, _ data: UnsafeRawPointer, _ size: Int32, _ rate: Int32) -> Int32 {
    guard size > 0 else { return -1 }
    return autoreleasepool {
        let player = Unmanaged<SpeechPlayer>.fromOpaque(handle).takeUnretainedValue()
        let bytes = UnsafeRawBufferPointer(start: data, count: Int(size))
        return (try? player.write(bytes, rate: rate)) == true ? 0 : -1
    }
}

@_cdecl("kairo_speech_pending")
public func kairo_speech_pending(_ handle: UnsafeMutableRawPointer) -> Int32 {
    Unmanaged<SpeechPlayer>.fromOpaque(handle).takeUnretainedValue().pending
}

@_cdecl("kairo_speech_close")
public func kairo_speech_close(_ handle: UnsafeMutableRawPointer) {
    Unmanaged<SpeechPlayer>.fromOpaque(handle).takeRetainedValue().stop()
}
