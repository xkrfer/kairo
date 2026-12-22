import AppKit
import CoreGraphics
import Darwin
import Foundation

// MARK: - Runtime SkyLight symbol loader (L2, optional, auto-fallback to L1)

/// Lazily loads private SkyLight symbols via `dlopen`/`dlsym`. Never links
/// against SkyLight at build time; if any symbol disappears on a future macOS
/// release, the corresponding L2 capability cleanly reports `false` and Live
/// Pin falls back to pure public ScreenCaptureKit (L1).
final class LivePinSkyLight: @unchecked Sendable {
    static let shared = LivePinSkyLight()

    private typealias MainCIDFn = @convention(c) () -> Int32
    private typealias BestDisplayForRectFn = @convention(c) (Int32, CGRect) -> Unmanaged<CFString>?
    private typealias ManagedCurrentSpaceFn = @convention(c) (Int32, CFString) -> UInt64
    private typealias CopyWindowsFn = @convention(c) (
        Int32, Int32, CFArray, UInt32,
        UnsafeMutablePointer<UInt64>, UnsafeMutablePointer<UInt64>
    ) -> Unmanaged<CFArray>?
    private typealias CaptureListRectFn = @convention(c) (
        Int32, UnsafePointer<UInt32>, Int32, UInt32, CGRect
    ) -> Unmanaged<CFArray>?
    private typealias GetWindowOwnerFn = @convention(c) (Int32, UInt32, UnsafeMutablePointer<Int32>) -> Int32
    private typealias ConnectionGetPIDFn = @convention(c) (Int32, UnsafeMutablePointer<pid_t>) -> Int32
    private typealias EnableOcclusionFn = @convention(c) (
        Int32, UInt32, Bool, UnsafeMutablePointer<Bool>?
    ) -> Int32

    private let mainCIDFn: MainCIDFn?
    private let bestDisplayForRectFn: BestDisplayForRectFn?
    private let managedCurrentSpaceFn: ManagedCurrentSpaceFn?
    private let copyWindowsFn: CopyWindowsFn?
    private let captureListRectFn: CaptureListRectFn?
    private let getWindowOwnerFn: GetWindowOwnerFn?
    private let connectionGetPIDFn: ConnectionGetPIDFn?
    private let enableOcclusionFn: EnableOcclusionFn?

    private init() {
        let path = "/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight"
        guard let handle = dlopen(path, RTLD_LAZY) else {
            mainCIDFn = nil
            bestDisplayForRectFn = nil
            managedCurrentSpaceFn = nil
            copyWindowsFn = nil
            captureListRectFn = nil
            getWindowOwnerFn = nil
            connectionGetPIDFn = nil
            enableOcclusionFn = nil
            return
        }
        func load<T>(_ name: String, as type: T.Type) -> T? {
            dlsym(handle, name).map { unsafeBitCast($0, to: type) }
        }
        mainCIDFn = load("SLSMainConnectionID", as: MainCIDFn.self)
        bestDisplayForRectFn = load("SLSCopyBestManagedDisplayForRect", as: BestDisplayForRectFn.self)
        managedCurrentSpaceFn = load("SLSManagedDisplayGetCurrentSpace", as: ManagedCurrentSpaceFn.self)
        copyWindowsFn = load("SLSCopyWindowsWithOptionsAndTags", as: CopyWindowsFn.self)
        captureListRectFn = load("SLSHWCaptureWindowListInRect", as: CaptureListRectFn.self)
        getWindowOwnerFn = load("SLSGetWindowOwner", as: GetWindowOwnerFn.self)
        connectionGetPIDFn = load("SLSConnectionGetPID", as: ConnectionGetPIDFn.self)
        enableOcclusionFn = load("SLSPackagesEnableWindowOcclusionNotifications", as: EnableOcclusionFn.self)
    }

    var supportsSpaceCapture: Bool {
        mainCIDFn != nil &&
        bestDisplayForRectFn != nil &&
        managedCurrentSpaceFn != nil &&
        copyWindowsFn != nil &&
        captureListRectFn != nil
    }

    var supportsOcclusionSuppression: Bool {
        mainCIDFn != nil && enableOcclusionFn != nil
    }

    /// Returns the active Space ID for the display containing `displayID`.
    func currentSpaceID(for displayID: CGDirectDisplayID) -> UInt64? {
        currentSpaceID(forRect: CGDisplayBounds(displayID))
    }

    /// Returns the active Space ID for the display best matching `rect`.
    func currentSpaceID(forRect rect: CGRect) -> UInt64? {
        guard let mainCIDFn, let bestDisplayForRectFn, let managedCurrentSpaceFn else { return nil }
        guard rect.width > 0, rect.height > 0 else { return nil }
        let cid = mainCIDFn()
        guard cid != 0,
              let uuid = bestDisplayForRectFn(cid, rect)?.takeRetainedValue() else { return nil }
        let spaceID = managedCurrentSpaceFn(cid, uuid)
        return spaceID != 0 ? spaceID : nil
    }

    /// Returns all window IDs belonging to `spaceID`, excluding `excludingPID`
    /// (anti self-nesting for Kairo's own live pin panels and toolbars).
    func windowIDs(inSpace spaceID: UInt64, excludingPID: pid_t = getpid()) -> [UInt32] {
        guard let mainCIDFn, let copyWindowsFn, spaceID != 0 else { return [] }
        let cid = mainCIDFn()
        guard cid != 0 else { return [] }
        var setTags: UInt64 = 0
        var clearTags: UInt64 = 0
        guard let raw = copyWindowsFn(
            cid, 0, [NSNumber(value: spaceID)] as CFArray, 0x7, &setTags, &clearTags
        )?.takeRetainedValue() as? [NSNumber] else { return [] }
        let ownPID = excludingPID
        if let getWindowOwnerFn, let connectionGetPIDFn {
            return raw.map(\.uint32Value).filter { wid in
                var ownerCID: Int32 = 0
                guard getWindowOwnerFn(cid, wid, &ownerCID) == 0 else { return true }
                var pid: pid_t = 0
                guard connectionGetPIDFn(ownerCID, &pid) == 0 else { return true }
                return pid != ownPID
            }
        }
        // Fallback PID filter via public CGWindowListCopyWindowInfo.
        var ownWindows = Set<UInt32>()
        if let info = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] {
            for entry in info {
                if let pid = entry[kCGWindowOwnerPID as String] as? Int, pid == Int(ownPID),
                   let wid = entry[kCGWindowNumber as String] as? Int {
                    ownWindows.insert(UInt32(wid))
                }
            }
        }
        return raw.map(\.uint32Value).filter { !ownWindows.contains($0) }
    }

    /// Captures a hardware-composited full-resolution image of `rect` (global
    /// CG top-left coordinates) restricted strictly to windows on `spaceID`,
    /// excluding Kairo's own windows. Works even after switching to another Space.
    func captureSpace(spaceID: UInt64, rect: CGRect, excludingPID: pid_t = getpid()) -> (image: CGImage, windowIDs: [UInt32])? {
        guard let mainCIDFn, let captureListRectFn,
              spaceID != 0, rect.width >= 1, rect.height >= 1 else { return nil }
        let cid = mainCIDFn()
        guard cid != 0 else { return nil }
        var wids = windowIDs(inSpace: spaceID, excludingPID: excludingPID)
        guard !wids.isEmpty else { return nil }
        // Option 0x1 = kCGSWindowCaptureIgnoreGlobalClipShape (full Retina
        // composite into a single CGImage).
        guard let arr = captureListRectFn(cid, &wids, Int32(wids.count), 0x1, rect)?.takeRetainedValue() as? [Any],
              let first = arr.first,
              CFGetTypeID(first as CFTypeRef) == CGImage.typeID else { return nil }
        return (first as! CGImage, wids)
    }

    /// Returns normal-layer (layer == 0) non-Kairo window IDs from `candidates`
    /// whose bounds intersect `rect` (used for targeted occlusion suppression
    /// inside a fixed-Space region). When `onScreenOnly` is true, only visibly
    /// mapped windows (`kCGWindowIsOnscreen` + non-zero alpha) are returned so
    /// hidden or already-occluded auxiliary windows are never frozen.
    func normalWindowsIntersecting(rect: CGRect, candidates: [UInt32], onScreenOnly: Bool = false, excludingPID: pid_t = getpid()) -> [UInt32] {
        let options: CGWindowListOption = onScreenOnly
            ? [.optionOnScreenOnly, .excludeDesktopElements]
            : [.optionAll, .excludeDesktopElements]
        guard !candidates.isEmpty,
              let info = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]] else {
            return []
        }
        let candidateSet = Set(candidates)
        var result: [UInt32] = []
        for entry in info {
            guard let widInt = entry[kCGWindowNumber as String] as? Int else { continue }
            let wid = UInt32(widInt)
            guard candidateSet.contains(wid) else { continue }
            if let layer = entry[kCGWindowLayer as String] as? Int, layer != 0 { continue }
            if let pid = entry[kCGWindowOwnerPID as String] as? Int, pid == Int(excludingPID) { continue }
            if onScreenOnly, let alpha = entry[kCGWindowAlpha as String] as? Double, alpha <= 0.01 { continue }
            guard let bDict = entry[kCGWindowBounds as String] as? NSDictionary,
                  let bounds = CGRect(dictionaryRepresentation: bDict),
                  bounds.intersects(rect) else { continue }
            result.append(wid)
        }
        return result
    }

    /// Returns the single frontmost on-screen normal window (`layer == 0`) on
    /// `spaceID` that fully covers `rect` with no window from another process
    /// intersecting `rect` above it. Used to back fixed-Space regions over a
    /// single app (such as Chrome video) with a live `SCStream`, which keeps
    /// hardware video overlay planes compositing across Spaces on macOS.
    func singleCoveringWindow(forRect rect: CGRect, inSpace spaceID: UInt64, excludingPID: pid_t = getpid()) -> CGWindowID? {
        guard spaceID != 0, rect.width >= 1, rect.height >= 1 else { return nil }
        let candidates = Set(windowIDs(inSpace: spaceID, excludingPID: excludingPID))
        guard !candidates.isEmpty,
              let info = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else {
            return nil
        }
        let ownPID = Int(excludingPID)
        var displayBounds = CGDisplayBounds(CGMainDisplayID())
        var displayID: CGDirectDisplayID = 0
        var displayCount: UInt32 = 0
        if CGGetDisplaysWithPoint(CGPoint(x: rect.midX, y: rect.midY), 1, &displayID, &displayCount) == .success, displayCount > 0 {
            let b = CGDisplayBounds(displayID)
            if b.width > 0, b.height > 0 { displayBounds = b }
        }
        let tol: CGFloat = 1.0
        var frontPID: Int?
        for entry in info {
            guard let widInt = entry[kCGWindowNumber as String] as? Int else { continue }
            let wid = UInt32(widInt)
            guard candidates.contains(wid) else { continue }
            if let layer = entry[kCGWindowLayer as String] as? Int, layer != 0 { continue }
            guard let pid = entry[kCGWindowOwnerPID as String] as? Int, pid != ownPID else { continue }
            if let alpha = entry[kCGWindowAlpha as String] as? Double, alpha <= 0.01 { continue }
            guard let bDict = entry[kCGWindowBounds as String] as? NSDictionary,
                  let bounds = CGRect(dictionaryRepresentation: bDict),
                  bounds.width > 0, bounds.height > 0 else { continue }
            // Fullscreen main windows (e.g. Chrome fullscreen) exclude the top
            // toolbar strip from CGWindowBounds even though SCStream captures
            // the full display-height backing store from displayBounds.minY.
            var effective = bounds
            if bounds.width >= displayBounds.width - 2,
               bounds.maxY >= displayBounds.maxY - 2,
               bounds.minY > displayBounds.minY,
               bounds.minY <= displayBounds.minY + 140 {
                effective = CGRect(x: bounds.minX, y: displayBounds.minY,
                                   width: bounds.width, height: displayBounds.maxY - displayBounds.minY)
            }
            guard effective.intersects(rect) else { continue }
            if frontPID == nil {
                frontPID = pid
            } else if frontPID != pid {
                // Another application overlaps `rect` before any single window
                // of `frontPID` covered it -> must composite multiple windows.
                return nil
            }
            if rect.minX >= effective.minX - tol,
               rect.minY >= effective.minY - tol,
               rect.maxX <= effective.maxX + tol,
               rect.maxY <= effective.maxY + tol {
                return CGWindowID(wid)
            }
        }
        return nil
    }

    /// Returns true if this process still has a screen-saver-level capture
    /// overlay (`layer >= 1000`, e.g. `Kairo Capture`) on screen. Occlusion
    /// suppression must wait until the capture overlay is gone and WindowServer
    /// has restored `NSWindowOcclusionStateVisible` to underlying windows;
    /// otherwise disabling occlusion notifications freezes target apps (such
    /// as Chrome) in their occluded state.
    func hasOwnOverlayOnScreen(excludingPID: pid_t = getpid()) -> Bool {
        guard let info = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] else {
            return false
        }
        let ownPID = Int(excludingPID)
        for entry in info {
            guard let pid = entry[kCGWindowOwnerPID as String] as? Int, pid == ownPID else { continue }
            if let layer = entry[kCGWindowLayer as String] as? Int, layer >= 1000 {
                return true
            }
        }
        return false
    }

    /// Enables or suppresses per-window occlusion notifications for `windowID`.
    /// When `enable == false`, macOS stops telling the target window (e.g.
    /// Chrome / Electron / Safari) that it is occluded or on an inactive Space,
    /// so its compositor continues rendering live frames.
    @discardableResult
    func setOcclusionNotifications(windowID: UInt32, enable: Bool) -> Bool {
        guard let mainCIDFn, let enableOcclusionFn, windowID != 0 else { return false }
        let cid = mainCIDFn()
        guard cid != 0 else { return false }
        var prev = true
        return enableOcclusionFn(cid, windowID, enable, &prev) == 0
    }
}

// MARK: - Reference-counted Occlusion Guard + Crash-Safe Guardian

/// Manages per-window occlusion suppression with reference counting and a
/// lightweight child guardian process (`--kairo-occlusion-guardian`).
///
/// The guardian reads newline-delimited active window IDs from its stdin pipe
/// (0% CPU while blocked in `read`). If Kairo crashes or is killed (`SIGKILL`),
/// the OS kernel closes the pipe write end immediately; the guardian sees EOF,
/// restores occlusion notifications for every tracked window, and exits.
final class LivePinOcclusionGuard: @unchecked Sendable {
    static let shared = LivePinOcclusionGuard()

    private let lock = NSLock()
    private var refCounts: [UInt32: Int] = [:]
    private var guardianProcess: Process?
    private var guardianPipe: Pipe?

    /// Tests may disable child process spawning while still exercising refcounts.
    var spawnGuardianEnabled: Bool = {
        let env = ProcessInfo.processInfo.environment
        if env["XCTestConfigurationFilePath"] != nil || env["KAIRO_DISABLE_GUARDIAN"] == "1" {
            return false
        }
        return true
    }()

    var activeWindowIDs: Set<UInt32> {
        lock.lock(); defer { lock.unlock() }
        return Set(refCounts.keys)
    }

    func acquire(windowIDs: [UInt32]) {
        guard LivePinSkyLight.shared.supportsOcclusionSuppression else { return }
        let unique = Set(windowIDs.filter { $0 != 0 })
        guard !unique.isEmpty else { return }

        var newlySuppressed: [UInt32] = []
        var snapshot: [UInt32] = []
        lock.lock()
        for wid in unique {
            let next = (refCounts[wid] ?? 0) + 1
            refCounts[wid] = next
            if next == 1 {
                newlySuppressed.append(wid)
            }
        }
        snapshot = Array(refCounts.keys).sorted()
        lock.unlock()

        for wid in newlySuppressed {
            LivePinSkyLight.shared.setOcclusionNotifications(windowID: wid, enable: false)
        }
        if !newlySuppressed.isEmpty {
            syncGuardianLocked(windowIDs: snapshot)
        }
    }

    func release(windowIDs: [UInt32]) {
        let unique = Set(windowIDs.filter { $0 != 0 })
        guard !unique.isEmpty else { return }

        var toRestore: [UInt32] = []
        var snapshot: [UInt32] = []
        lock.lock()
        for wid in unique {
            guard let cur = refCounts[wid] else { continue }
            if cur <= 1 {
                refCounts.removeValue(forKey: wid)
                toRestore.append(wid)
            } else {
                refCounts[wid] = cur - 1
            }
        }
        snapshot = Array(refCounts.keys).sorted()
        lock.unlock()

        for wid in toRestore {
            LivePinSkyLight.shared.setOcclusionNotifications(windowID: wid, enable: true)
        }
        if !toRestore.isEmpty {
            syncGuardianLocked(windowIDs: snapshot)
        }
    }

    func releaseAll() {
        lock.lock()
        let all = Array(refCounts.keys)
        refCounts.removeAll()
        lock.unlock()

        for wid in all {
            LivePinSkyLight.shared.setOcclusionNotifications(windowID: wid, enable: true)
        }
        stopGuardian()
    }

    private func syncGuardianLocked(windowIDs: [UInt32]) {
        guard spawnGuardianEnabled else { return }
        if windowIDs.isEmpty {
            stopGuardian()
            return
        }
        lock.lock()
        ensureGuardianLocked()
        let handle = guardianPipe?.fileHandleForWriting
        lock.unlock()

        guard let handle else { return }
        let line = windowIDs.map(String.init).joined(separator: ",") + "\n"
        if let data = line.data(using: .utf8) {
            try? handle.write(contentsOf: data)
        }
    }

    private func ensureGuardianLocked() {
        if let proc = guardianProcess, proc.isRunning { return }
        let execPath = Bundle.main.executablePath ?? ProcessInfo.processInfo.arguments.first ?? ""
        guard !execPath.isEmpty, FileManager.default.isExecutableFile(atPath: execPath) else { return }
        let pipe = Pipe()
        // Prevent SIGPIPE on the pipe write end without altering process-wide signal handlers.
        _ = fcntl(pipe.fileHandleForWriting.fileDescriptor, F_SETNOSIGPIPE, 1)
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: execPath)
        proc.arguments = ["--kairo-occlusion-guardian"]
        proc.standardInput = pipe
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = FileHandle.nullDevice
        do {
            try proc.run()
            guardianProcess = proc
            guardianPipe = pipe
        } catch {
            guardianProcess = nil
            guardianPipe = nil
        }
    }

    private func stopGuardian() {
        lock.lock()
        let pipe = guardianPipe
        let proc = guardianProcess
        guardianPipe = nil
        guardianProcess = nil
        lock.unlock()
        // Closing the write end cleanly signals EOF; guardian restores nothing
        // (we already sent empty or restored) and exits on its own.
        if let handle = pipe?.fileHandleForWriting {
            try? handle.write(contentsOf: Data("\n".utf8))
            try? handle.close()
        }
        if let proc, proc.isRunning {
            proc.waitUntilExit()
        }
    }
}

/// Entrypoint for `--kairo-occlusion-guardian` child process.
/// Reads comma-separated window IDs per line from stdin until EOF, then
/// immediately re-enables occlusion notifications for all remaining IDs.
func livePinRunOcclusionGuardian() {
    var tracked: [UInt32] = []
    let bufferSize = 4096
    var buf = [UInt8](repeating: 0, count: bufferSize)
    var pending = ""
    while true {
        let n = read(STDIN_FILENO, &buf, bufferSize)
        if n <= 0 { break }
        if let chunk = String(bytes: buf[0..<n], encoding: .utf8) {
            pending.append(chunk)
            while let nl = pending.firstIndex(of: "\n") {
                let line = String(pending[..<nl]).trimmingCharacters(in: .whitespacesAndNewlines)
                pending.removeSubrange(...nl)
                if line.isEmpty {
                    tracked.removeAll()
                } else {
                    tracked = line.split(separator: ",").compactMap { UInt32($0) }
                }
            }
        }
    }
    for wid in tracked {
        LivePinSkyLight.shared.setOcclusionNotifications(windowID: wid, enable: true)
    }
}
