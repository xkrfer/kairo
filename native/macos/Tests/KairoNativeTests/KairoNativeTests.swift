import AppKit
import CoreImage
import Foundation
import ImageIO
import UniformTypeIdentifiers
import Testing
@testable import KairoNative

@Test func failureMessagesDoNotExposeContent() {
    #expect(CaptureFailure.invalidDisplay.message == "screen capture: display not found")
    #expect(VisionFailure.imageCreationFailed.message == "ocr: image creation failed")
}

@Test func permissionStatusJSONShape() throws {
    let data = try permissionStatusJSON()
    let object = try JSONSerialization.jsonObject(with: data)
    let dict = try #require(object as? [String: Any])
    #expect(dict["screenRecording"] as? Bool != nil)
    #expect(dict["accessibility"] as? Bool != nil)
}

@Test func ocrRejectsEmptyDimensions() {
    var byte: UInt8 = 0
    #expect(throws: (any Error).self) {
        try withUnsafePointer(to: &byte) { pointer in
            try recognizeImage(rgba: UnsafeRawPointer(pointer), width: 0, height: 0)
        }
    }
}

@Test @MainActor func visionReadsMixedScreenshotThroughBridge() throws {
    let w = 840, h = 160
    let space = CGColorSpaceCreateDeviceRGB()
    let ctx = try #require(CGContext(data: nil, width: w, height: h, bitsPerComponent: 8,
        bytesPerRow: w * 4, space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
    ctx.setFillColor(NSColor.white.cgColor)
    ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(cgContext: ctx, flipped: false)
    ("截图文字识别 Kairo 123" as NSString).draw(at: NSPoint(x: 40, y: 44),
        withAttributes: [.font: NSFont.systemFont(ofSize: 56), .foregroundColor: NSColor.black])
    NSGraphicsContext.restoreGraphicsState()
    var result: UnsafeMutablePointer<CChar>?
    var error: UnsafeMutablePointer<CChar>?
    defer { kairo_free_string(result); kairo_free_string(error) }
    let rc = kairo_ocr_recognize(ctx.data, Int32(w), Int32(h), &result, &error)
    try #require(rc == 0)
    let json = String(cString: try #require(result))
    let payload = try JSONDecoder().decode(OCRPayload.self, from: Data(json.utf8))
    let text = payload.blocks.map(\.text).joined().replacingOccurrences(of: " ", with: "")
    #expect(text.contains("文字识别"))
    #expect(text.contains("123"))
}

@Test func visionReturnsSelectableCodeLocations() throws {
    let w = 720, h = 360
    let ctx = try #require(CGContext(data: nil, width: w, height: h, bitsPerComponent: 8,
        bytesPerRow: w * 4, space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
    ctx.setFillColor(CGColor(gray: 1, alpha: 1))
    ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
    ctx.interpolationQuality = .none
    let ci = CIContext()
    for (x, payload) in [(50, "Kairo Left"), (410, "Kairo Right")] {
        let filter = try #require(CIFilter(name: "CIQRCodeGenerator"))
        filter.setValue(Data(payload.utf8), forKey: "inputMessage")
        let output = try #require(filter.outputImage)
        let qr = try #require(ci.createCGImage(output, from: output.extent))
        ctx.draw(qr, in: CGRect(x: x, y: 50, width: 260, height: 260))
    }
    let data = try recognizeImage(rgba: #require(ctx.data), width: Int32(w), height: Int32(h))
    let payload = try JSONDecoder().decode(OCRPayload.self, from: data)
    let codes = payload.codeBounds.sorted { $0.x < $1.x }
    try #require(codes.count == 2)
    #expect(codes[0].text == "Kairo Left" && codes[0].x + codes[0].w < 0.5)
    #expect(codes[1].text == "Kairo Right" && codes[1].x > 0.5)
}

@Test func clipboardRestoreRejectsInvalidJSON() {
    #expect(restoreClipboardJSON("not-json") == -1)
}

@Test func systemLocaleIsNotEmpty() {
    let locale = systemLocale()
    #expect(!locale.isEmpty)
}

@Test func clipboardWritePNGRejectsInvalidArguments() {
    #expect(clipboardWritePNG(rgba: nil, width: 2, height: 2) == -1)
    var byte: UInt8 = 255
    let code = withUnsafePointer(to: &byte) { pointer in
        clipboardWritePNG(rgba: UnsafeRawPointer(pointer), width: 0, height: 2)
    }
    #expect(code == -1)
}

@Test func heicExportRoundTrip() throws {
    guard (CGImageDestinationCopyTypeIdentifiers() as? [String])?.contains(UTType.heic.identifier) == true else { return }
    let pixels = [UInt8](repeating: 255, count: 128 * 96 * 4)
    var size = 0
    let data = pixels.withUnsafeBytes { kairo_encode_heic($0.baseAddress, 128, 96, 90, &size) }
    defer { kairo_free_buffer(data) }
    let bytes = Data(bytes: try #require(data), count: size)
    let source = try #require(CGImageSourceCreateWithData(bytes as CFData, nil))
    #expect(CGImageSourceGetType(source) as String? == UTType.heic.identifier)
    let image = try #require(CGImageSourceCreateImageAtIndex(source, 0, nil))
    #expect(image.width == 128 && image.height == 96)
}

@Test func encodePNGFromRGBAProducesDecodableImage() throws {
    let width = 2
    let height = 2
    var pixels: [UInt8] = [
        255, 0, 0, 255, 0, 255, 0, 255,
        0, 0, 255, 255, 255, 255, 255, 255,
    ]
    let data = try withUnsafeBytes(of: &pixels) { raw -> Data in
        let pointer = try #require(raw.baseAddress)
        return try #require(encodePNGData(rgba: pointer, width: Int32(width), height: Int32(height)))
    }
    #expect(data.count > 8)
    #expect(Array(data.prefix(4)) == [0x89, 0x50, 0x4E, 0x47])
}

@Test func recentCdeclSymbolsAreExported() {
    let locale = kairo_system_locale()
    #expect(locale != nil)
    kairo_free_string(locale)
}


@Test func safeURLValidationBlocksDangerousSchemes() {
    #expect(validateWebURL("https://example.com/path?q=1") != nil)
    #expect(validateWebURL("http://localhost:11434") != nil)
    let dangerous = [
        "file:///etc/passwd",
        "javascript:alert(1)",
        "applescript:do shell script",
        "data:text/html,<script>alert(1)</script>",
        "mailto:test@example.com",
        "ftp://example.com/file",
        "about:blank",
        "http://",
        "https://",
        "https://example.com\nfile:///etc/passwd",
    ]
    for raw in dangerous {
        #expect(validateWebURL(raw) == nil, "expected rejection for \(raw)")
    }
}

@Test func ttsInvalidArgumentsAndStop() {
    #expect(kairo_tts_speak(nil, nil) == -1)
    #expect(kairo_tts_stop() == 0)
    var empty: [CChar] = [0]
    let code = withUnsafePointer(to: &empty[0]) { pointer in
        kairo_tts_speak(pointer, nil)
    }
    #expect(code == -1)
}

@Test func clipboardReadPNGDoesNotCrash() {
    var width: Int32 = 0
    var height: Int32 = 0
    let buffer = kairo_clipboard_read_png(&width, &height, nil)
    if buffer != nil {
        #expect(width > 0 && height > 0)
        kairo_free_buffer(buffer)
    } else {
        #expect(width == 0 && height == 0)
    }
}

@Test func listWindowsReturnsJSONArray() throws {
    var error: UnsafeMutablePointer<CChar>?
    let ptr = kairo_list_windows(&error)
    if let error = error {
        kairo_free_string(error)
    }
    let raw = try #require(ptr)
    defer { kairo_free_string(raw) }
    let data = Data(String(cString: raw).utf8)
    let object = try JSONSerialization.jsonObject(with: data)
    #expect(object is [[String: Any]])
    if let windows = object as? [[String: Any]] {
        for window in windows {
            #expect(window["windowID"] != nil)
            #expect(window["x"] != nil)
            #expect(window["y"] != nil)
            #expect(window["w"] != nil)
            #expect(window["h"] != nil)
            #expect(window["layer"] as? Int == 0)
        }
    }
}

@Test func openURLRejectsDangerousSchemesViaExport() {
    for raw in ["file:///etc/passwd", "javascript:alert(1)", "applescript:do shell script", "data:text/plain,hi"] {
        let code = raw.withCString { kairo_open_url($0) }
        #expect(code == -1)
    }
    #expect(kairo_open_url(nil) == -1)
}

@Test func translationHelpersAndInvalidSelection() throws {
    let source = try #require("Voici un exemple de phrase écrite en français.".withCString { kairo_text_language($0) })
    defer { kairo_free_string(source) }
    #expect(String(cString: source) == "fr")
    #expect(kairo_dictionary_lookup(nil) == nil)
    #expect(systemTranslate(text: "   ", sourceTag: "en", targetTag: "zh-CN").error == "translate: empty text")
    #expect(kairo_replace_selection(0, nil, nil) == 0)
}

@Test func newCdeclSymbolsAreExported() throws {
    #expect(kairo_tts_stop() == 0)
    let listPtr = kairo_list_windows(nil)
    #expect(listPtr != nil)
    kairo_free_string(listPtr)
    var w: Int32 = 0
    var h: Int32 = 0
    let clip = kairo_clipboard_read_png(&w, &h, nil)
    if clip != nil { kairo_free_buffer(clip) }
    #expect(kairo_open_url(nil) == -1)
}
