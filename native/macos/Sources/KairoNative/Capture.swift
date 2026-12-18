import CoreGraphics
import Foundation
import ScreenCaptureKit
import Darwin

struct CapturedFrame {
    let buffer: UnsafeMutableRawPointer
    let width: Int32
    let height: Int32
    let scale: Double
}

enum CaptureFailure: Error {
    case timedOut
    case invalidDisplay
    case imageConversionFailed

    var message: String {
        switch self {
        case .timedOut:
            return "screen capture timed out"
        case .invalidDisplay:
            return "screen capture: display not found"
        case .imageConversionFailed:
            return "screen capture: image conversion failed"
        }
    }
}

/// Captures a single frame of a display with ScreenCaptureKit and returns a tightly packed
/// top-down RGBA buffer. The caller owns the buffer and must release it with kairo_free_buffer.
func captureDisplay(displayID: UInt32, excludeKairo: Bool = false) throws -> CapturedFrame {
    guard let mode = CGDisplayCopyDisplayMode(displayID) else {
        throw CaptureFailure.invalidDisplay
    }
    let bounds = CGDisplayBounds(displayID)
    let physW = Int(mode.pixelWidth)
    let physH = Int(mode.pixelHeight)
    guard physW > 0, physH > 0, bounds.width > 0 else {
        throw CaptureFailure.invalidDisplay
    }
    let scale = Double(physW) / Double(bounds.width)

    let semaphore = DispatchSemaphore(value: 0)
    var outcome: Result<CGImage, Error>?
    let task = Task {
        do {
            let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
            guard let display = content.displays.first(where: { $0.displayID == displayID }) else {
                throw CaptureFailure.invalidDisplay
            }
            let toastID = await copyToastWindowID()
            let excluded = content.windows.filter {
                $0.windowID == toastID || (excludeKairo && $0.owningApplication?.processID == getpid())
            }
            let filter = SCContentFilter(display: display, excludingWindows: excluded)
            let config = SCStreamConfiguration()
            config.width = physW
            config.height = physH
            config.showsCursor = false
            config.capturesAudio = false
            config.minimumFrameInterval = CMTime(value: 1, timescale: 1)
            config.pixelFormat = kCVPixelFormatType_32BGRA
            let image = try await SCScreenshotManager.captureImage(contentFilter: filter, configuration: config)
            outcome = .success(image)
        } catch {
            outcome = .failure(error)
        }
        semaphore.signal()
    }

    if semaphore.wait(timeout: .now() + 15) == .timedOut {
        task.cancel()
        throw CaptureFailure.timedOut
    }
    guard let outcome = outcome else {
        throw CaptureFailure.imageConversionFailed
    }
    let image = try outcome.get()

    let bytesPerRow = physW * 4
    let byteCount = bytesPerRow * physH
    guard let buffer = malloc(byteCount) else {
        throw CaptureFailure.imageConversionFailed
    }
    // Screen frames are opaque, so premultipliedLast RGBA bytes are identical
    // to Go's image.NRGBA bytes (alpha is always 255). If semi-transparent
    // annotation compositing is introduced later, unify the pixel format then.
    guard let context = CGContext(
        data: buffer,
        width: physW,
        height: physH,
        bitsPerComponent: 8,
        bytesPerRow: bytesPerRow,
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue
    ) else {
        free(buffer)
        throw CaptureFailure.imageConversionFailed
    }
    context.interpolationQuality = .none
    context.draw(image, in: CGRect(x: 0, y: 0, width: physW, height: physH))

    return CapturedFrame(
        buffer: buffer,
        width: Int32(physW),
        height: Int32(physH),
        scale: scale
    )
}


struct WindowInfoPayload: Codable {
    let windowID: Int
    let x: Double
    let y: Double
    let w: Double
    let h: Double
    let layer: Int
}

/// Returns visible normal-layer windows from front to back as JSON, excluding
/// Kairo's own process windows (including capture overlays and pins).
func listVisibleWindowsJSON() throws -> Data {
    let options: CGWindowListOption = [.optionOnScreenOnly, .excludeDesktopElements]
    guard let list = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]] else {
        return try JSONEncoder().encode([WindowInfoPayload]())
    }
    let ownPID = Int(getpid())
    var windows: [WindowInfoPayload] = []
    for entry in list {
        let layer = entry[kCGWindowLayer as String] as? Int ?? 0
        if layer != 0 { continue }
        if let ownerPID = entry[kCGWindowOwnerPID as String] as? Int, ownerPID == ownPID { continue }
        guard let boundsDict = entry[kCGWindowBounds as String] as? NSDictionary,
              let bounds = CGRect(dictionaryRepresentation: boundsDict) else { continue }
        let width = Double(bounds.width)
        let height = Double(bounds.height)
        if width <= 0 || height <= 0 { continue }
        let windowID = entry[kCGWindowNumber as String] as? Int ?? 0
        windows.append(WindowInfoPayload(
            windowID: windowID,
            x: Double(bounds.origin.x),
            y: Double(bounds.origin.y),
            w: width,
            h: height,
            layer: layer
        ))
    }
    let encoder = JSONEncoder()
    encoder.outputFormatting = [.withoutEscapingSlashes]
    return try encoder.encode(windows)
}
