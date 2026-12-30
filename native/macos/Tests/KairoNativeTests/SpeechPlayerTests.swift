import AVFoundation
import Testing

@testable import KairoNative

@Test func speechCopiesUnalignedSamples() throws {
    let format = try #require(AVAudioFormat(standardFormatWithSampleRate: 24000, channels: 1))
    var bytes: [UInt8] = [1, 0, 128, 0, 0, 255, 127]
    let buffer = try bytes.withUnsafeBytes { raw in
        #expect(speechBuffer(raw, format: format) == nil)
        return try #require(speechBuffer(UnsafeRawBufferPointer(rebasing: raw[1...]), format: format))
    }
    bytes.removeAll()
    #expect(buffer.frameLength == 3)
    let values = try #require(buffer.floatChannelData?[0])
    #expect(values[0] == -1)
    #expect(values[1] == 0)
    #expect(values[2] == 32767.0 / 32768.0)
}
