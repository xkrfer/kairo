import Foundation
import ImageIO
import ScreenCaptureKit
import UniformTypeIdentifiers

// Inspect dimensions before decoding. ImageIO also applies the EXIF orientation.
func readImageFile(_ url: URL, budget: Int) -> CGImage? {
    guard (try? url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile) == true,
          let src = CGImageSourceCreateWithURL(url as CFURL, nil),
          let identifier = CGImageSourceGetType(src), let type = UTType(identifier as String),
          allowedImageContentTypes().contains(where: { type.conforms(to: $0) }),
          let props = CGImageSourceCopyPropertiesAtIndex(src, 0, nil) as? [CFString: Any],
          let w = props[kCGImagePropertyPixelWidth] as? Int,
          let h = props[kCGImagePropertyPixelHeight] as? Int,
          w > 0, h > 0, max(w, h) <= 60000, w <= budget / 4 / h else { return nil }
    let options: [CFString: Any] = [kCGImageSourceCreateThumbnailFromImageAlways: true,
        kCGImageSourceCreateThumbnailWithTransform: true, kCGImageSourceThumbnailMaxPixelSize: max(w, h)]
    guard let image = CGImageSourceCreateThumbnailAtIndex(src, 0, options as CFDictionary),
          image.width <= budget / 4 / max(1, image.height) else { return nil }
    return image
}

@_cdecl("kairo_read_image_file")
public func kairo_read_image_file(_ path: UnsafePointer<CChar>?, _ budget: Int,
    _ width: UnsafeMutablePointer<Int32>?, _ height: UnsafeMutablePointer<Int32>?) -> UnsafeMutableRawPointer? {
    autoreleasepool {
        guard let path, let image = readImageFile(URL(fileURLWithPath: String(cString: path)), budget: budget) else { return nil }
        let pixels = straightRGBA(image)
        width?.pointee = pixels.width
        height?.pointee = pixels.height
        return pixels.buffer
    }
}

@_cdecl("kairo_capture_window")
public func kairo_capture_window(_ id: UInt32, _ w: Double, _ h: Double, _ shadow: Int32,
    _ width: UnsafeMutablePointer<Int32>?, _ height: UnsafeMutablePointer<Int32>?) -> UnsafeMutableRawPointer? {
    let ready = DispatchSemaphore(value: 0)
    final class ResultBox: @unchecked Sendable { var image: CGImage? }
    let result = ResultBox()
    let task = Task.detached {
        defer { ready.signal() }
        let list = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        guard let window = list.windows.first(where: { $0.windowID == id }),
              window.owningApplication?.processID != getpid(), window.windowLayer == 0,
              abs(window.frame.width - w) < 1, abs(window.frame.height - h) < 1 else { return }
        let filter = SCContentFilter(desktopIndependentWindow: window)
        let config = SCStreamConfiguration()
        config.width = Int((w * Double(filter.pointPixelScale)).rounded())
        config.height = Int((h * Double(filter.pointPixelScale)).rounded())
        guard config.width > 0, config.height > 0, config.width <= (128 << 20) / 4 / config.height else { return }
        config.showsCursor = false
        config.ignoreShadowsSingleWindow = shadow == 0
        config.shouldBeOpaque = false
        config.backgroundColor = CGColor.clear
        result.image = try await SCScreenshotManager.captureImage(contentFilter: filter, configuration: config)
    }
    guard ready.wait(timeout: .now() + 10) == .success, let image = result.image else { task.cancel(); return nil }
    let pixels = straightRGBA(image)
    width?.pointee = pixels.width
    height?.pointee = pixels.height
    return pixels.buffer
}
