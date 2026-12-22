import AppKit
import UniformTypeIdentifiers

private func preparePasteDirectory(_ directory: URL) throws {
    let fm = FileManager.default
    try fm.createDirectory(at: directory, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
    let attrs = try fm.attributesOfItem(atPath: directory.path)
    guard attrs[.type] as? FileAttributeType == .typeDirectory,
        (attrs[.ownerAccountID] as? NSNumber)?.uint32Value == getuid(),
        let mode = attrs[.posixPermissions] as? NSNumber, mode.intValue & 0o077 == 0
    else { throw CocoaError(.fileWriteNoPermission) }
}

// Paste a finished export, never the editable recording. Finder needs a
// persistent URL; clients that accept inline GIFs can request the bytes too.
enum ClipClipboard {
    enum Failure: Error { case changed, write }

    @MainActor static func copyFrame(
        source: ClipSource, edit: ClipTimeline, tick: Int64, clipboard: ClipboardProjection
    ) async throws {
        let generation = clipboard.board.changeCount
        let png = try await source.framePNG(edit, at: tick)
        try Task.checkCancellation()
        guard clipboard.board.changeCount == generation else { throw Failure.changed }
        guard clipboard.copy(png, to: PasteTarget(bundle: NSWorkspace.shared.frontmostApplication?.bundleIdentifier)) else {
            throw Failure.write
        }
    }

    @MainActor static func copy(
        source: ClipSource, edit: ClipTimeline, gif: Bool, profile: GIFProfile,
        board: NSPasteboard, directory: URL, expectedGeneration: Int? = nil, progressBar: Bool = false
    ) async throws {
        let generation = expectedGeneration ?? board.changeCount
        guard generation == board.changeCount else { throw Failure.changed }
        try preparePasteDirectory(directory)
        let url = directory.appendingPathComponent("clip-\(UUID().uuidString).\(gif ? "gif" : "mp4")")
        try await ClipExport.save(
            source: source, edit: edit, to: url, gif: gif, profile: profile, progressBar: progressBar)
        var published = false
        defer { if !published { try? FileManager.default.removeItem(at: url) } }
        try Task.checkCancellation()
        try FileManager.default.setAttributes([.posixPermissions: 0o600, .modificationDate: Date()], ofItemAtPath: url.path)
        let item = NSPasteboardItem()
        guard item.setString(url.absoluteString, forType: .fileURL) else { throw Failure.write }
        if gif, let size = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize, size <= 32 << 20 {
            let data = try Data(contentsOf: url, options: .mappedIfSafe)
            guard item.setData(data, forType: NSPasteboard.PasteboardType(UTType.gif.identifier)) else {
                throw Failure.write
            }
        }
        guard generation == board.changeCount else { throw Failure.changed }
        board.clearContents()
        guard board.writeObjects([item]) else { throw Failure.write }
        published = true
    }
}

enum PasteTarget {
    case image, finder, terminal

    init(bundle: String?) {
        switch bundle?.lowercased() {
        case "com.apple.finder": self = .finder
        case "com.apple.terminal", "com.googlecode.iterm2", "com.mitchellh.ghostty", "dev.warp.warp-stable",
            "org.alacritty", "net.kovidgoyal.kitty", "com.github.wez.wezterm":
            self = .terminal
        default: self = .image
        }
    }
}

// File and path requests for the same image share a single private file.
// AppKit can ask for promised types from a background thread.
private final class PasteFile {
    private let lock = NSLock()
    private let directory: URL
    private var saved: URL?

    init(directory: URL) { self.directory = directory }

    func materialize(_ png: Data) -> URL? {
        lock.lock()
        defer { lock.unlock() }
        let fm = FileManager.default
        do {
            try preparePasteDirectory(directory)
            if let saved, fm.fileExists(atPath: saved.path) { return saved }
            let url = directory.appendingPathComponent("shot-\(UUID().uuidString).png")
            try png.write(to: url, options: .withoutOverwriting)
            do { try fm.setAttributes([.posixPermissions: 0o600], ofItemAtPath: url.path) } catch {
                try? fm.removeItem(at: url)
                return nil
            }
            saved = url
            return url
        } catch { return nil }
    }
}

private final class PastePromise: NSObject, NSPasteboardItemDataProvider {
    let file: PasteFile
    let png: Data
    init(file: PasteFile, png: Data) {
        self.file = file
        self.png = png
    }

    func pasteboard(
        _ pasteboard: NSPasteboard?, item: NSPasteboardItem, provideDataForType type: NSPasteboard.PasteboardType
    ) {
        guard type == .fileURL || type == .string, let url = file.materialize(png) else { return }
        if type == .fileURL {
            item.setString(url.absoluteString, forType: type)
            return
        }
        let path = url.path
        guard !path.unicodeScalars.contains(where: CharacterSet.controlCharacters.contains) else { return }
        let safe = CharacterSet(charactersIn: "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-")
        let value =
            path.unicodeScalars.allSatisfy(safe.contains)
            ? path : "'" + path.replacingOccurrences(of: "'", with: "'\\''") + "'"
        item.setString(value, forType: type)
    }
}

// Re-advertise formats only while this exact Kairo copy still owns the
// pasteboard. Never inspect or rewrite content copied by another application.
@MainActor final class ClipboardProjection {
    static let shared = ClipboardProjection(board: .general)
    fileprivate let board: NSPasteboard
    private var generation: Int?
    private var target = PasteTarget.image
    private var file: PasteFile?
    private var observer: NSObjectProtocol?
    private var directory: URL?

    init(board: NSPasteboard) { self.board = board }
    var ownsCopy: Bool {
        guard let generation else { return false }
        return generation == board.changeCount
    }

    func configure(directory: URL?) {
        if self.directory == directory { return }
        if let observer {
            NSWorkspace.shared.notificationCenter.removeObserver(observer)
            self.observer = nil
        }
        if ownsCopy { activate(.image) }
        self.directory = directory
        generation = nil
        file = nil
        guard directory != nil else { return }
        observer = NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didActivateApplicationNotification, object: nil, queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.activate(PasteTarget(bundle: NSWorkspace.shared.frontmostApplication?.bundleIdentifier))
            }
        }
    }

    func copy(_ png: Data, to requested: @autoclosure () -> PasteTarget) -> Bool {
        generation = nil
        file = directory.map(PasteFile.init)
        let next = file == nil ? .image : requested()
        return publish(png, to: next, rebroadcast: false)
    }

    func activate(_ next: PasteTarget) {
        guard ownsCopy else {
            generation = nil
            file = nil
            return
        }
        guard next != target, let png = board.data(forType: .png), ownsCopy else { return }
        _ = publish(png, to: next, rebroadcast: true)
    }

    private func publish(_ png: Data, to next: PasteTarget, rebroadcast: Bool) -> Bool {
        let item = NSPasteboardItem()
        guard item.setData(png, forType: .png) else { return false }
        // Only foreground-switch re-advertisements carry the projected
        // marker (history watcher skips them); the first copy() stays
        // unmarked so Kairo's own screenshots can enter history.
        if rebroadcast {
            _ = item.setData(Data(), forType: NSPasteboard.PasteboardType(ClipboardHistoryTypes.projectedMarker))
        }
        if let file, next != .image {
            let types: [NSPasteboard.PasteboardType] = next == .finder ? [.fileURL] : [.fileURL, .string]
            guard item.setDataProvider(PastePromise(file: file, png: png), forTypes: types) else { return false }
        }
        if generation != nil && !ownsCopy { return false }
        generation = nil
        board.clearContents()
        guard board.writeObjects([item]) else { return false }
        target = next
        if file != nil { generation = board.changeCount }
        return true
    }
}

@_cdecl("kairo_clipboard_projection")
public func kairo_clipboard_projection(_ path: UnsafePointer<CChar>?) {
    let dir = path.map { String(cString: $0) } ?? ""
    onMain {
        MainActor.assumeIsolated {
            ClipboardProjection.shared.configure(directory: dir.isEmpty ? nil : URL(fileURLWithPath: dir, isDirectory: true))
        }
    }
}
