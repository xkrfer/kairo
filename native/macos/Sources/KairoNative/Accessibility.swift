import AppKit
import ApplicationServices
import CoreGraphics
import Foundation

struct PermissionPayload: Codable {
    let screenRecording: Bool
    let accessibility: Bool
}

struct ClipboardSnapshotPayload: Codable {
    let changeCount: Int
    let text: String?
    let imageBase64: String?
}

func onMain<T>(_ body: () -> T) -> T {
    if Thread.isMainThread {
        return body()
    }
    return DispatchQueue.main.sync(execute: body)
}

private func copyAXString(_ element: AXUIElement, attribute: String) -> String? {
    var value: CFTypeRef?
    let err = AXUIElementCopyAttributeValue(element, attribute as CFString, &value)
    guard err == .success, let text = value as? String, !text.isEmpty else {
        return nil
    }
    return text
}

private func copyAXParameterizedString(_ element: AXUIElement, rangeAttribute: String, stringAttribute: String) -> String? {
    var rangeValue: CFTypeRef?
    let rangeErr = AXUIElementCopyAttributeValue(element, rangeAttribute as CFString, &rangeValue)
    guard rangeErr == .success, let range = rangeValue else {
        return nil
    }
    var textValue: CFTypeRef?
    let textErr = AXUIElementCopyParameterizedAttributeValue(
        element,
        stringAttribute as CFString,
        range,
        &textValue
    )
    guard textErr == .success, let text = textValue as? String, !text.isEmpty else {
        return nil
    }
    return text
}

// A token is valid only for the last editable AX selection. No synthetic
// keystrokes or pasteboard mutations are needed to replace its text.
private struct EditableSelection {
    let token: UInt64
    let pid: pid_t
    let element: AXUIElement
    let range: CFRange

    static func read(_ element: AXUIElement) -> EditableSelection? {
        var pid: pid_t = 0
        var writable = DarwinBoolean(false)
        var raw: CFTypeRef?
        var range = CFRange()
        guard AXUIElementGetPid(element, &pid) == .success,
              copyAXString(element, attribute: kAXSubroleAttribute) != kAXSecureTextFieldSubrole,
              AXUIElementIsAttributeSettable(element, kAXSelectedTextAttribute as CFString, &writable) == .success,
              writable.boolValue,
              AXUIElementCopyAttributeValue(element, kAXSelectedTextRangeAttribute as CFString, &raw) == .success,
              let raw, CFGetTypeID(raw) == AXValueGetTypeID(),
              AXValueGetValue(raw as! AXValue, .cfRange, &range), range.length > 0 else { return nil }
        return EditableSelection(token: UInt64.random(in: 1...UInt64.max), pid: pid, element: element, range: range)
    }
}

private let selectionLock = NSLock()
private var lastSelection: EditableSelection?

struct ToolbarSelection {
    let pid: pid_t
    let element: AXUIElement
    let text: String
    let range: NSRange?
    let editable: Bool

    static let maxLength = 16_384

    func matches(_ other: ToolbarSelection) -> Bool {
        pid == other.pid && CFEqual(element, other.element) && range == other.range && text.utf8.elementsEqual(other.text.utf8)
    }

    func saveForTranslation() -> UInt64 {
        guard editable, let range else { return 0 }
        let selection = EditableSelection(token: UInt64.random(in: 1...UInt64.max), pid: pid, element: element,
                                          range: CFRange(location: range.location, length: range.length))
        selectionLock.withLock { lastSelection = selection }
        return selection.token
    }

    static func read(pid: pid_t, forTranslation: Bool) -> ToolbarSelection? {
        guard pid > 0, pid != getpid(), AXIsProcessTrusted(), !Task.isCancelled else { return nil }
        let app = AXUIElementCreateApplication(pid)
        var focused: CFTypeRef?
        guard AXUIElementSetMessagingTimeout(app, 0.1) == .success,
              AXUIElementCopyAttributeValue(app, kAXFocusedUIElementAttribute as CFString, &focused) == .success,
              let focused, CFGetTypeID(focused) == AXUIElementGetTypeID() else { return nil }
        let element = focused as! AXUIElement
        var owner: pid_t = 0
        guard AXUIElementGetPid(element, &owner) == .success, owner == pid,
              AXUIElementSetMessagingTimeout(element, 0.1) == .success else { return nil }

        func value(_ name: String, parameter: CFTypeRef? = nil) throws -> CFTypeRef? {
            try Task.checkCancellation()
            var value: CFTypeRef?
            let error: AXError
            if let parameter {
                error = AXUIElementCopyParameterizedAttributeValue(element, name as CFString, parameter, &value)
            } else {
                error = AXUIElementCopyAttributeValue(element, name as CFString, &value)
            }
            switch error {
            case .success: return value
            case .attributeUnsupported, .parameterizedAttributeUnsupported, .noValue: return nil
            default: throw NSError(domain: "AXError", code: Int(error.rawValue))
            }
        }
        return try? read(pid: pid, element: element, attribute: { try value($0) }, parameterized: {
            try value($0, parameter: $1)
        }, writable: {
            var writable = DarwinBoolean(false)
            return forTranslation && !Task.isCancelled &&
                AXUIElementIsAttributeSettable(element, kAXSelectedTextAttribute as CFString, &writable) == .success && writable.boolValue
        })
    }

    static func read(pid: pid_t, element: AXUIElement, attribute: (String) throws -> CFTypeRef?,
                     parameterized: ((String, CFTypeRef) throws -> CFTypeRef?)? = nil,
                     writable: () -> Bool) rethrows -> ToolbarSelection? {
        guard let role = try attribute(kAXRoleAttribute) as? String, role != kAXSecureTextFieldSubrole else { return nil }
        if let subrole = try attribute(kAXSubroleAttribute) {
            guard let name = subrole as? String, name != kAXSecureTextFieldSubrole else { return nil }
        }
        if let protected = try attribute(NSAccessibility.Attribute.containsProtectedContent.rawValue) {
            guard (protected as? Bool) == false else { return nil }
        }
        let raw = try attribute(kAXSelectedTextRangeAttribute)
        var value = CFRange()
        var range: NSRange?
        if let raw, CFGetTypeID(raw) == AXValueGetTypeID(), AXValueGetValue(raw as! AXValue, .cfRange, &value) {
            guard value.length <= maxLength else { return nil }
            if value.length > 0, value.location >= 0, value.location <= Int.max - value.length {
                range = NSRange(location: value.location, length: value.length)
            }
        }

        func selection(_ text: String, range: NSRange?, direct: Bool = false) -> ToolbarSelection? {
            guard text.utf16.count <= maxLength, !text.utf8.contains(0),
                  !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
            return ToolbarSelection(pid: pid, element: element, text: text, range: range,
                                    editable: direct && range?.length == text.utf16.count && writable())
        }

        if let text = try attribute(kAXSelectedTextAttribute) as? String, !text.isEmpty {
            return selection(text, range: range, direct: true)
        }
        if let raw, let range,
           let text = try parameterized?(kAXStringForRangeParameterizedAttribute, raw) as? String, !text.isEmpty {
            return selection(text, range: range)
        }
        guard let marker = try attribute("AXSelectedTextMarkerRange"),
              CFGetTypeID(marker) == AXTextMarkerRangeGetTypeID() else { return nil }
        if let rawLength = try parameterized?("AXLengthForTextMarkerRange", marker) {
            guard CFGetTypeID(rawLength) == CFNumberGetTypeID(), let length = rawLength as? Int,
                  (1...maxLength).contains(length) else { return nil }
        }
        guard let text = try parameterized?("AXStringForTextMarkerRange", marker) as? String else { return nil }
        return selection(text, range: nil)
    }
}

@_cdecl("kairo_replace_selection")
public func kairo_replace_selection(_ token: UInt64, _ original: UnsafePointer<CChar>?, _ replacement: UnsafePointer<CChar>?) -> Int32 {
    guard let original, let replacement, AXIsProcessTrusted() else { return 0 }
    guard let saved = selectionLock.withLock({ lastSelection }), saved.token == token else { return 0 }
    let front = onMain { NSWorkspace.shared.frontmostApplication?.processIdentifier }
    guard front == saved.pid || front == getpid() else { return 0 }
    var raw: CFTypeRef?
    let app = AXUIElementCreateApplication(saved.pid)
    AXUIElementSetMessagingTimeout(app, 0.25)
    AXUIElementSetMessagingTimeout(saved.element, 0.25)
    guard AXUIElementCopyAttributeValue(app, kAXFocusedUIElementAttribute as CFString, &raw) == .success,
          let raw, CFEqual(raw, saved.element),
          let now = EditableSelection.read(saved.element),
          now.pid == saved.pid, now.range.location == saved.range.location, now.range.length == saved.range.length,
          copyAXString(saved.element, attribute: kAXSelectedTextAttribute) == String(cString: original),
          onMain({ NSWorkspace.shared.frontmostApplication?.processIdentifier }) == front else { return 0 }
    let valid = selectionLock.withLock {
        guard lastSelection?.token == token else { return false }
        lastSelection = nil
        return true
    }
    guard valid else { return 0 }
    return AXUIElementSetAttributeValue(saved.element, kAXSelectedTextAttribute as CFString,
                                       String(cString: replacement) as CFString) == .success ? 1 : 0
}

func selectedTextResult(outID: UnsafeMutablePointer<UInt64>? = nil) -> (text: String, permissionDenied: Bool) {
    selectionLock.withLock { lastSelection = nil }
    guard AXIsProcessTrusted() else {
        return ("", true)
    }
    let systemWide = AXUIElementCreateSystemWide()
    var focused: CFTypeRef?
    let focusErr = AXUIElementCopyAttributeValue(systemWide, kAXFocusedUIElementAttribute as CFString, &focused)
    guard focusErr == .success, let focused = focused else {
        return ("", false)
    }
    guard CFGetTypeID(focused) == AXUIElementGetTypeID() else {
        return ("", false)
    }
    let element = focused as! AXUIElement
    if let text = copyAXString(element, attribute: kAXSelectedTextAttribute) {
        if let outID, let selection = EditableSelection.read(element) {
            selectionLock.withLock { lastSelection = selection }
            outID.pointee = selection.token
        }
        return (text, false)
    }
    if let text = copyAXParameterizedString(
        element,
        rangeAttribute: kAXSelectedTextRangeAttribute,
        stringAttribute: kAXStringForRangeParameterizedAttribute
    ) {
        return (text, false)
    }
    if let text = copyAXParameterizedString(
        element,
        rangeAttribute: "AXSelectedTextMarkerRange",
        stringAttribute: "AXStringForTextMarkerRange"
    ) {
        return (text, false)
    }
    return ("", false)
}

func selectedText() -> String {
    return selectedTextResult().text
}

/// Probes the Accessibility UI element beneath Kairo's overlay at global screen
/// coordinates (top-left origin) by finding the topmost non-Kairo window owner
/// PID and querying AXUIElementCopyElementAtPosition on that application.
func axElementRectAt(x: Double, y: Double) -> CGRect? {
    guard AXIsProcessTrusted() else {
        return nil
    }
    let selfPID = ProcessInfo.processInfo.processIdentifier
    let options: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
    guard let list = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]] else {
        return nil
    }
    var targetPID: pid_t = 0
    for item in list {
        guard let pid = item[kCGWindowOwnerPID as String] as? Int32, pid != selfPID else {
            continue
        }
        let layer = item[kCGWindowLayer as String] as? Int ?? 0
        if layer != 0 {
            continue
        }
        guard let boundsDict = item[kCGWindowBounds as String] as? NSDictionary,
              let rect = CGRect(dictionaryRepresentation: boundsDict) else {
            continue
        }
        if rect.width < 16 || rect.height < 16 {
            continue
        }
        if rect.contains(CGPoint(x: x, y: y)) {
            targetPID = pid_t(pid)
            break
        }
    }
    guard targetPID != 0 else {
        return nil
    }
    let appElement = AXUIElementCreateApplication(targetPID)
    var hit: AXUIElement?
    let err = AXUIElementCopyElementAtPosition(appElement, Float(x), Float(y), &hit)
    guard err == .success, let element = hit else {
        return nil
    }
    var posRef: CFTypeRef?
    var sizeRef: CFTypeRef?
    guard AXUIElementCopyAttributeValue(element, kAXPositionAttribute as CFString, &posRef) == .success,
          AXUIElementCopyAttributeValue(element, kAXSizeAttribute as CFString, &sizeRef) == .success,
          let posVal = posRef, let sizeVal = sizeRef,
          CFGetTypeID(posVal) == AXValueGetTypeID(),
          CFGetTypeID(sizeVal) == AXValueGetTypeID() else {
        return nil
    }
    var pt = CGPoint.zero
    var sz = CGSize.zero
    guard AXValueGetValue(posVal as! AXValue, .cgPoint, &pt),
          AXValueGetValue(sizeVal as! AXValue, .cgSize, &sz) else {
        return nil
    }
    guard sz.width >= 12, sz.height >= 12 else {
        return nil
    }
    return CGRect(origin: pt, size: sz)
}

func permissionStatusJSON() throws -> Data {
    let payload = PermissionPayload(
        screenRecording: CGPreflightScreenCaptureAccess(),
        accessibility: AXIsProcessTrusted()
    )
    return try JSONEncoder().encode(payload)
}

func openPermissionSettings(kind: Int32) -> Int32 {
    let target: String
    switch kind {
    case 0:
        target = "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"
    case 1:
        target = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
    default:
        return -1
    }
    guard let url = URL(string: target) else {
        return -1
    }
    return onMain {
        NSWorkspace.shared.open(url) ? 0 : -1
    }
}

func sendCopyKeystroke() -> Int32 {
    guard AXIsProcessTrusted() else {
        return -2
    }

    // Wait briefly for physical non-Command modifiers (e.g. Option from Alt+D)
    // to be released so they do not combine with the synthetic Cmd+C.
    let interferingModifiers: CGEventFlags = [.maskAlternate, .maskControl, .maskShift]
    let deadline = Date().addingTimeInterval(0.25)
    while Date() < deadline {
        let currentFlags = CGEventSource.flagsState(.hidSystemState)
        if currentFlags.intersection(interferingModifiers).isEmpty {
            break
        }
        usleep(10_000)
    }

    guard let source = CGEventSource(stateID: .privateState),
          let cmdDown = CGEvent(keyboardEventSource: source, virtualKey: 0x37, keyDown: true),
          let keyDown = CGEvent(keyboardEventSource: source, virtualKey: 0x08, keyDown: true),
          let keyUp = CGEvent(keyboardEventSource: source, virtualKey: 0x08, keyDown: false),
          let cmdUp = CGEvent(keyboardEventSource: source, virtualKey: 0x37, keyDown: false) else {
        return -1
    }

    cmdDown.flags = .maskCommand
    keyDown.flags = .maskCommand
    keyUp.flags = .maskCommand
    cmdUp.flags = []

    cmdDown.post(tap: .cgSessionEventTap)
    usleep(5_000)
    keyDown.post(tap: .cgSessionEventTap)
    usleep(12_000)
    keyUp.post(tap: .cgSessionEventTap)
    usleep(5_000)
    cmdUp.post(tap: .cgSessionEventTap)
    return 0
}

func clipboardChangeCount() -> Int {
    return onMain { NSPasteboard.general.changeCount }
}

func systemLocale() -> String {
    let preferred = Locale.preferredLanguages.first ?? Locale.current.identifier
    let trimmed = preferred.trimmingCharacters(in: .whitespacesAndNewlines)
    return trimmed.isEmpty ? "en" : trimmed
}

func clipboardWriteText(_ text: String) -> Int32 {
    return onMain {
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        return pasteboard.setString(text, forType: .string) ? 0 : -1
    }
}

func encodePNGData(rgba: UnsafeRawPointer, width: Int32, height: Int32) -> Data? {
    let w = Int(width)
    let h = Int(height)
    guard w > 0, h > 0 else { return nil }
    let byteCount = w * h * 4
    let data = Data(bytes: rgba, count: byteCount)
    guard let provider = CGDataProvider(data: data as CFData) else { return nil }
    guard let cgImage = CGImage(
        width: w,
        height: h,
        bitsPerComponent: 8,
        bitsPerPixel: 32,
        bytesPerRow: w * 4,
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.last.rawValue | CGBitmapInfo.byteOrder32Big.rawValue),
        provider: provider,
        decode: nil,
        shouldInterpolate: false,
        intent: .defaultIntent
    ) else { return nil }
    let rep = NSBitmapImageRep(cgImage: cgImage)
    return rep.representation(using: .png, properties: [:])
}

func clipboardWritePNG(rgba: UnsafeRawPointer?, width: Int32, height: Int32) -> Int32 {
    guard let rgba = rgba, width > 0, height > 0 else { return -1 }
    guard let png = encodePNGData(rgba: rgba, width: width, height: height) else {
        return -1
    }
    return onMain {
        MainActor.assumeIsolated {
            ClipboardProjection.shared.copy(png, to: PasteTarget(bundle: NSWorkspace.shared.frontmostApplication?.bundleIdentifier)) ? 0 : -1
        }
    }
}

func clipboardSnapshotJSON() throws -> Data {
    let snapshot: ClipboardSnapshotPayload = onMain {
        let pasteboard = NSPasteboard.general
        let projected = MainActor.assumeIsolated { ClipboardProjection.shared.ownsCopy }
        let text = projected ? nil : pasteboard.string(forType: .string)
        var imageBase64: String?
        if let png = pasteboard.data(forType: .png) {
            imageBase64 = png.base64EncodedString()
        } else if let tiff = pasteboard.data(forType: .tiff),
                  let rep = NSBitmapImageRep(data: tiff),
                  let png = rep.representation(using: .png, properties: [:]) {
            imageBase64 = png.base64EncodedString()
        }
        return ClipboardSnapshotPayload(
            changeCount: pasteboard.changeCount,
            text: text,
            imageBase64: imageBase64
        )
    }
    return try JSONEncoder().encode(snapshot)
}

func restoreClipboardJSON(_ json: String) -> Int32 {
    guard let data = json.data(using: .utf8),
          let snapshot = try? JSONDecoder().decode(ClipboardSnapshotPayload.self, from: data) else {
        return -1
    }
    return onMain {
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        var wrote = false
        if let encoded = snapshot.imageBase64, let imageData = Data(base64Encoded: encoded) {
            if pasteboard.setData(imageData, forType: .png) {
                wrote = true
            }
        }
        if let text = snapshot.text {
            if pasteboard.setString(text, forType: .string) {
                wrote = true
            }
        }
        let hadContent = snapshot.text != nil || snapshot.imageBase64 != nil
        if !hadContent {
            return 0
        }
        return wrote ? 0 : -1
    }
}


/// Reads a PNG or TIFF image from the system clipboard on the main thread and returns
/// a tightly packed top-down RGBA buffer. The caller owns the buffer and must release
/// it with kairo_free_buffer. Returns nil when the clipboard has no image.
func clipboardReadPNG() -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32) {
    return onMain {
        let pasteboard = NSPasteboard.general
        var image: CGImage?
        if let png = pasteboard.data(forType: .png), let rep = NSBitmapImageRep(data: png) {
            image = rep.cgImage
        }
        if image == nil, let tiff = pasteboard.data(forType: .tiff), let rep = NSBitmapImageRep(data: tiff) {
            image = rep.cgImage
        }
        guard let cgImage = image else {
            return (nil, 0, 0)
        }
        return straightRGBA(cgImage)
    }
}

func straightRGBA(_ cgImage: CGImage) -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32) {
        let w = cgImage.width
        let h = cgImage.height
        guard w > 0, h > 0, w <= (512 << 20) / 4 / h else {
            return (nil, 0, 0)
        }
        let byteCount = w * h * 4
        guard let buffer = calloc(1, byteCount) else {
            return (nil, 0, 0)
        }
        guard let context = CGContext(
            data: buffer,
            width: w,
            height: h,
            bitsPerComponent: 8,
            bytesPerRow: w * 4,
            space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue
        ) else {
            free(buffer)
            return (nil, 0, 0)
        }
        context.interpolationQuality = .none
        context.draw(cgImage, in: CGRect(x: 0, y: 0, width: w, height: h))
        // CoreGraphics renders premultiplied RGBA; Go image.NRGBA expects
        // non-premultiplied channels for semi-transparent pixels.
        let pixels = buffer.bindMemory(to: UInt8.self, capacity: byteCount)
        var i = 0
        while i + 3 < byteCount {
            let alpha = Int(pixels[i + 3])
            if alpha > 0 && alpha < 255 {
                pixels[i] = UInt8(min(255, (Int(pixels[i]) * 255 + alpha / 2) / alpha))
                pixels[i + 1] = UInt8(min(255, (Int(pixels[i + 1]) * 255 + alpha / 2) / alpha))
                pixels[i + 2] = UInt8(min(255, (Int(pixels[i + 2]) * 255 + alpha / 2) / alpha))
            }
            i += 4
        }
        return (buffer, Int32(w), Int32(h))
}
