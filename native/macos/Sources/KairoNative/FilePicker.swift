import AppKit
import Foundation
import ImageIO
import UniformTypeIdentifiers

func allowedImageContentTypes() -> [UTType] {
    var types: [UTType] = [.png, .jpeg, .webP, .tiff, .heic]
    if let jpg = UTType(filenameExtension: "jpg"), !types.contains(jpg) {
        types.append(jpg)
    }
    return types
}

func encodePathsJSON(_ paths: [String]) -> String? {
    guard let data = try? JSONEncoder().encode(paths) else {
        return nil
    }
    return String(data: data, encoding: .utf8)
}

/// Presents a multi-select image file panel on the AppKit main thread.
/// Cancellation returns "[]"; failures return a sanitized error string.
func pickImageFiles() -> (pathsJSON: String?, error: String?) {
    return onMain {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.canCreateDirectories = false
        panel.allowedContentTypes = allowedImageContentTypes()
        let response = panel.runModal()
        if response == .OK {
            let paths = panel.urls.map { $0.path }
            guard let json = encodePathsJSON(paths) else {
                return (nil, "file picker: encode failed")
            }
            return (json, nil)
        }
        return ("[]", nil)
    }
}

private var canWriteHEIC: Bool {
    (CGImageDestinationCopyTypeIdentifiers() as? [String])?.contains(UTType.heic.identifier) == true
}

@_cdecl("kairo_encode_heic")
public func kairo_encode_heic(_ pixels: UnsafeRawPointer?, _ width: Int32, _ height: Int32,
                              _ quality: Int32, _ length: UnsafeMutablePointer<Int>?) -> UnsafeMutableRawPointer? {
    length?.pointee = 0
    guard let pixels, let length, width > 0, height > 0, canWriteHEIC else { return nil }
    let w = Int(width), h = Int(height)
    guard w <= Int.max / 4 / h,
          let provider = CGDataProvider(data: Data(bytes: pixels, count: w * h * 4) as CFData),
          let image = CGImage(width: w, height: h, bitsPerComponent: 8, bitsPerPixel: 32,
                              bytesPerRow: w * 4, space: CGColorSpaceCreateDeviceRGB(),
                              bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.last.rawValue),
                              provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent)
    else { return nil }
    let data = NSMutableData()
    guard let dest = CGImageDestinationCreateWithData(data, UTType.heic.identifier as CFString, 1, nil) else { return nil }
    let options = [kCGImageDestinationLossyCompressionQuality: Double(quality) / 100.0] as CFDictionary
    CGImageDestinationAddImage(dest, image, options)
    guard CGImageDestinationFinalize(dest), data.length > 0, let buffer = malloc(data.length) else { return nil }
    data.getBytes(buffer, length: data.length)
    length.pointee = data.length
    return buffer
}

final class SaveFormatAccessory: NSObject {
    weak var panel: NSSavePanel?
    let popup: NSPopUpButton

    init(panel: NSSavePanel, initial: Int) {
        self.panel = panel
        self.popup = NSPopUpButton(frame: NSRect(x: 0, y: 0, width: 220, height: 28), pullsDown: false)
        super.init()
        popup.addItems(withTitles: ["PNG (*.png)", "JPEG (*.jpg)"])
        if canWriteHEIC { popup.addItem(withTitle: "HEIC (*.heic)") }
        popup.selectItem(at: initial)
        popup.target = self
        popup.action = #selector(formatChanged(_:))
    }

    @objc func formatChanged(_ sender: NSPopUpButton) {
        guard let panel = panel else { return }
        let types: [UTType] = [.png, .jpeg, .heic]
        let index = sender.indexOfSelectedItem
        guard types.indices.contains(index) else { return }
        panel.allowedContentTypes = [types[index]]
        let cur = panel.nameFieldStringValue
        let base = (cur as NSString).deletingPathExtension
        let ext = ["png", "jpg", "heic"][index]
        if !base.isEmpty {
            panel.nameFieldStringValue = "\(base).\(ext)"
        }
    }
}

/// Presents a native save panel with formats supported by this machine.
/// Returns empty string on cancel.
func saveImagePanel(defaultName: String, defaultDir: String) -> (path: String?, error: String?) {
    return onMain {
        NSApp.activate(ignoringOtherApps: true)
        let panel = NSSavePanel()
        panel.title = "图像另存为"
        panel.canCreateDirectories = true
        panel.isExtensionHidden = false
        let trimmedName = defaultName.trimmingCharacters(in: .whitespacesAndNewlines)
        let lower = trimmedName.lowercased()
        let isJPEG = lower.hasSuffix(".jpg") || lower.hasSuffix(".jpeg")
        let initial = isJPEG ? 1 : (lower.hasSuffix(".heic") && canWriteHEIC ? 2 : 0)
        let types: [UTType] = [.png, .jpeg, .heic]
        panel.allowedContentTypes = [types[initial]]
        var name = trimmedName.isEmpty ? "Kairo.png" : trimmedName
        if initial == 0 && !name.lowercased().hasSuffix(".png") {
            name = (name as NSString).deletingPathExtension + ".png"
        }
        panel.nameFieldStringValue = name
        if !defaultDir.isEmpty {
            let expanded = (defaultDir as NSString).expandingTildeInPath
            var isDir: ObjCBool = false
            if FileManager.default.fileExists(atPath: expanded, isDirectory: &isDir), isDir.boolValue {
                panel.directoryURL = URL(fileURLWithPath: expanded, isDirectory: true)
            }
        }
        let accessory = SaveFormatAccessory(panel: panel, initial: initial)
        let container = NSView(frame: NSRect(x: 0, y: 0, width: 260, height: 40))
        accessory.popup.frame = NSRect(x: 20, y: 6, width: 220, height: 28)
        container.addSubview(accessory.popup)
        panel.accessoryView = container
        // Keep accessory alive during modal loop.
        let response = withExtendedLifetime(accessory) {
            panel.runModal()
        }
        if response == .OK, let url = panel.url {
            return (url.path, nil)
        }
        return ("", nil)
    }
}

/// Presents a native macOS directory picker panel. Returns empty string on cancel.
func pickDirectory(defaultDir: String) -> (path: String?, error: String?) {
    return onMain {
        NSApp.activate(ignoringOtherApps: true)
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = false
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.canCreateDirectories = true
        if !defaultDir.isEmpty {
            let expanded = (defaultDir as NSString).expandingTildeInPath
            var isDir: ObjCBool = false
            if FileManager.default.fileExists(atPath: expanded, isDirectory: &isDir), isDir.boolValue {
                panel.directoryURL = URL(fileURLWithPath: expanded, isDirectory: true)
            }
        }
        if panel.runModal() == .OK, let url = panel.url {
            return (url.path, nil)
        }
        return ("", nil)
    }
}

/// Opens a directory in Finder or reveals a file in its parent folder.
func revealInFinder(path: String) -> Int32 {
    let expanded = (path as NSString).expandingTildeInPath
    guard !expanded.isEmpty else { return -1 }
    return onMain {
        var isDir: ObjCBool = false
        if FileManager.default.fileExists(atPath: expanded, isDirectory: &isDir) {
            if isDir.boolValue {
                return NSWorkspace.shared.open(URL(fileURLWithPath: expanded, isDirectory: true)) ? 0 : -1
            }
            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: expanded)])
            return 0
        }
        let parent = (expanded as NSString).deletingLastPathComponent
        if !parent.isEmpty {
            return NSWorkspace.shared.open(URL(fileURLWithPath: parent, isDirectory: true)) ? 0 : -1
        }
        return -1
    }
}
