import AppKit
import CoreGraphics
import CoreImage
import CoreMedia
import CoreVideo
import Darwin
import Foundation
import IOSurface
import ScreenCaptureKit

// MARK: - Source model

/// Capture source identity for stream sharing. Window regions and display
/// regions sharing one source reuse a single `SCStream`; each region is
/// rendered by cropping with `CALayer.contentsRect`.
enum LivePinSourceKey: Hashable {
    case window(CGWindowID)
    case display(CGDirectDisplayID)
    /// L2 fixed-Space hardware capture bound to a specific `spaceID` and
    /// global CG top-left logical rect (rounded to integer points).
    case space(spaceID: UInt64, x: Int, y: Int, w: Int, h: Int)

    var kind: String {
        switch self {
        case .window: return "window"
        case .display: return "display"
        case .space: return "space"
        }
    }
}

/// Normalized crop rect (0...1) within a source frame, clamped to unit bounds.
struct LivePinNormalizedRect: Equatable {
    var x: Double
    var y: Double
    var w: Double
    var h: Double

    static let full = LivePinNormalizedRect(x: 0, y: 0, w: 1, h: 1)

    func clamped() -> LivePinNormalizedRect {
        let cx = min(max(x, 0), 1)
        let cy = min(max(y, 0), 1)
        let cw = min(max(w, 0), max(0, 1 - cx))
        let ch = min(max(h, 0), max(0, 1 - cy))
        if cw <= 0 || ch <= 0 { return .full }
        return LivePinNormalizedRect(x: cx, y: cy, w: cw, h: ch)
    }

    var rect: CGRect { CGRect(x: x, y: y, width: w, height: h) }
}

enum LivePinFPS: Int, CaseIterable, Comparable {
    static func < (lhs: LivePinFPS, rhs: LivePinFPS) -> Bool { lhs.rawValue < rhs.rawValue }
    case fps1 = 1
    case fps5 = 5
    case fps15 = 15
    case fps30 = 30
    case fps60 = 60

    static func nearest(_ value: Int) -> LivePinFPS {
        allCases.min(by: { abs($0.rawValue - value) < abs($1.rawValue - value) }) ?? .fps15
    }

    static func valid(_ value: Int) -> Bool { allCases.contains { $0.rawValue == value } }
}

func clampLivePinOpacity(_ value: Double) -> Double {
    if value.isNaN { return 1.0 }
    return min(max(value, 0.15), 1.0)
}

func clampLivePinCornerRadius(_ value: Double) -> Double {
    if value.isNaN { return 10 }
    return min(max(value, 0), 24)
}

func clampLivePinMaxConcurrent(_ value: Int) -> Int {
    min(max(value, 1), 12)
}

// MARK: - Consumer

/// A single live pin consuming frames from a shared capture. The pool keeps
/// only the latest frame per stream; frozen pins keep their last frame.
final class LivePinConsumer: @unchecked Sendable {
    let id: Int64
    var normalizedRect: LivePinNormalizedRect
    var fps: LivePinFPS
    var paused: Bool
    /// Desired physical pixels (points * backing scale) for adaptive sizing.
    var displayPhysicalSize: CGSize

    private let lock = NSLock()
    private var _lastFrame: CVPixelBuffer?

    init(id: Int64, normalizedRect: LivePinNormalizedRect, fps: LivePinFPS,
         paused: Bool = false, displayPhysicalSize: CGSize = .zero) {
        self.id = id
        self.normalizedRect = normalizedRect.clamped()
        self.fps = fps
        self.paused = paused
        self.displayPhysicalSize = displayPhysicalSize
    }

    var lastFrame: CVPixelBuffer? {
        lock.lock(); defer { lock.unlock() }
        return _lastFrame
    }

    func storeFrame(_ buffer: CVPixelBuffer) {
        lock.lock(); _lastFrame = buffer; lock.unlock()
    }
}

// MARK: - FPS arbitration (pure, unit-testable)

struct LivePinPoolCore {
    private(set) var consumers: [Int64: LivePinConsumer] = [:]
    var adaptiveScale = true
    var sourceWidth = 0
    var sourceHeight = 0

    mutating func add(_ consumer: LivePinConsumer) { consumers[consumer.id] = consumer }
    mutating func remove(id: Int64) { consumers[id] = nil }
    func consumer(id: Int64) -> LivePinConsumer? { consumers[id] }

    var activeConsumers: [LivePinConsumer] { consumers.values.filter { !$0.paused } }

    /// Max demand among unpaused consumers; nil means the stream must stop.
    var effectiveFPS: LivePinFPS? { activeConsumers.map(\.fps).max().map { LivePinFPS(rawValue: $0.rawValue) ?? .fps15 } }

    var shouldRunStream: Bool { !activeConsumers.isEmpty }

    /// Adaptive width/height: computes a uniform scale <= 1.0 of the source
    /// dimensions so every active consumer (including cropped sub-regions)
    /// renders crisply while STRICTLY preserving the source aspect ratio
    /// (preventing ScreenCaptureKit letterboxing that would misalign crops).
    func adaptiveSize() -> (width: Int, height: Int)? {
        guard adaptiveScale else { return nil }
        let actives = activeConsumers
        guard !actives.isEmpty else { return nil }
        var maxW: CGFloat = 0
        var maxH: CGFloat = 0
        for c in actives {
            let crop = c.normalizedRect.clamped()
            let needW = crop.w > 0 ? c.displayPhysicalSize.width / CGFloat(crop.w) : c.displayPhysicalSize.width
            let needH = crop.h > 0 ? c.displayPhysicalSize.height / CGFloat(crop.h) : c.displayPhysicalSize.height
            maxW = max(maxW, needW)
            maxH = max(maxH, needH)
        }
        guard maxW > 0, maxH > 0 else { return nil }
        if sourceWidth > 0 && sourceHeight > 0 {
            let scaleW = maxW / CGFloat(sourceWidth)
            let scaleH = maxH / CGFloat(sourceHeight)
            let factor = min(1.0, max(scaleW, scaleH))
            let w = max(64, Int((CGFloat(sourceWidth) * factor).rounded()))
            let h = max(64, Int((CGFloat(sourceHeight) * factor).rounded()))
            return (w, h)
        }
        let w = Int(maxW.rounded())
        let h = Int(maxH.rounded())
        guard w >= 64, h >= 64 else { return nil }
        return (w, h)
    }
}

// MARK: - Shared stream group

final class LivePinStreamGroup: NSObject, SCStreamDelegate, SCStreamOutput, @unchecked Sendable {
    let key: LivePinSourceKey
    var core = LivePinPoolCore()
    var stream: SCStream?
    var configuration: SCStreamConfiguration?
    var isRunning = false
    var isStarting = false
    var lastFrame: CVPixelBuffer?
    var lastCGImage: CGImage?
    var lastContentBounds: LivePinNormalizedRect = .full
    /// `SCWindow.frame` reported by `SCShareableContent` when the stream started.
    var reportedWindowFrame: CGRect?
    /// Backing scale factor of the display hosting the captured window.
    var reportedWindowScale: CGFloat = 2.0
    /// True logical source size reported by `SCStream` (`contentRect.size / contentScale`).
    var lastActualLogicalSize: CGSize?
    var debounceTask: Task<Void, Never>?
    /// L2 fixed-Space timer (runs on `LivePinPool.frameQueue`).
    var spaceTimer: DispatchSourceTimer?
    var spaceTimerFPS: Int = 0
    /// When a `.space` group's rect is fully covered by one topmost window on
    /// its Space (e.g. Chrome video), it is backed by a live single-window
    /// `SCStream` so macOS keeps compositing hardware video planes off-Space.
    var spaceBackedWindowID: CGWindowID?
    /// Lightweight monitor checking whether another window has overlapped the
    /// fixed-Space rect while the user is on the source Space.
    var spaceMonitorTimer: DispatchSourceTimer?
    /// Whether L2 per-window occlusion suppression is active for this group.
    var suppressOcclusion = false
    /// Window IDs currently held in `LivePinOcclusionGuard` by this group.
    var suppressedWindows: Set<UInt32> = []
    /// Window IDs scheduled to be acquired after the capture overlay settles.
    var pendingSuppressedWindows: Set<UInt32> = []
    /// Delayed acquisition task so occlusion suppression never fires while
    /// `Kairo Capture` is still occluding the target window.
    var occlusionDelayTask: Task<Void, Never>?
    private let spaceCaptureLock = NSLock()
    private var spaceCaptureInFlight = false

    /// Invoked (async, off the frame queue's critical path) on structural
    /// changes only: start/stop, fps/size reconfiguration, stream errors.
    var onStructuralChange: (() -> Void)?
    /// Invoked on the frame queue with the newest frame, surface, and
    /// normalized content bounds within the pixel buffer.
    var onFrame: ((CVPixelBuffer, IOSurface?, LivePinNormalizedRect) -> Void)?
    /// Invoked on the frame queue when `SCStream` reports the captured source's
    /// true logical size (which may exceed `SCWindow.frame` on fullscreen apps).
    var onActualLogicalSize: ((CGSize) -> Void)?
    /// Invoked on the frame queue with the newest L2 fixed-Space CGImage.
    var onCGImage: ((CGImage) -> Void)?
    /// Invoked when the stream reports an unexpected stop.
    var onStreamError: (() -> Void)?

    func beginSpaceCaptureTick() -> Bool {
        spaceCaptureLock.lock(); defer { spaceCaptureLock.unlock() }
        if spaceCaptureInFlight { return false }
        spaceCaptureInFlight = true
        return true
    }

    func endSpaceCaptureTick() {
        spaceCaptureLock.lock()
        spaceCaptureInFlight = false
        spaceCaptureLock.unlock()
    }

    init(key: LivePinSourceKey) {
        self.key = key
        super.init()
    }

    // SCStreamDelegate (called on an arbitrary queue by ScreenCaptureKit).
    func stream(_ stream: SCStream, didStopWithError error: Error) {
        // Never wait on the main thread here. Snapshot + notify async.
        let cb = onStreamError
        DispatchQueue.global(qos: .userInitiated).async { cb?() }
    }

    // SCStreamOutput — runs on `dev.kairo.livepin.frames`; must never
    // synchronously wait on the main thread.
    func stream(_ stream: SCStream, didOutputSampleBuffer sampleBuffer: CMSampleBuffer,
                of type: SCStreamOutputType) {
        guard type == .screen, sampleBuffer.isValid,
              let attachments = CMSampleBufferGetSampleAttachmentsArray(sampleBuffer, createIfNecessary: false) as? [[SCStreamFrameInfo: Any]],
              let info = attachments.first,
              let status = info[.status] as? Int,
              status == SCFrameStatus.complete.rawValue,
              let pixelBuffer = sampleBuffer.imageBuffer else { return }
        let metrics = Self.extractFrameMetrics(info: info, pixelBuffer: pixelBuffer)
        let contentBounds = metrics.contentBounds
        lastFrame = pixelBuffer
        lastContentBounds = contentBounds
        if let logical = metrics.logicalSize {
            lastActualLogicalSize = logical
            onActualLogicalSize?(logical)
        }
        let surface = CVPixelBufferGetIOSurface(pixelBuffer)?.takeUnretainedValue()
        onFrame?(pixelBuffer, surface, contentBounds)
    }

    /// Reconciles `SCWindow.frame` with the true logical backing-store size
    /// reported by `SCStream` (`contentRect.size / contentScale`). On macOS
    /// fullscreen apps (e.g. Chrome fullscreen), `SCWindow.frame` excludes the
    /// detached top toolbar (`y = 88, h = 812`) while `SCStream` captures the
    /// full backing store (`y = 0, h = 900`).
    static func resolvedWindowFrame(reported: CGRect, capturedLogicalSize: CGSize) -> CGRect {
        guard capturedLogicalSize.width >= 1, capturedLogicalSize.height >= 1 else {
            return reported
        }
        let dW = capturedLogicalSize.width - reported.width
        let dH = capturedLogicalSize.height - reported.height
        if abs(dW) <= 2 && abs(dH) <= 2 {
            return reported
        }
        return CGRect(
            x: reported.origin.x - max(0, dW),
            y: reported.origin.y - max(0, dH),
            width: capturedLogicalSize.width,
            height: capturedLogicalSize.height
        )
    }

    /// True screen-space logical frame of the captured `.window` source, if known.
    var actualWindowFrame: CGRect? {
        guard let reported = reportedWindowFrame else { return nil }
        guard let logical = lastActualLogicalSize else { return reported }
        return Self.resolvedWindowFrame(reported: reported, capturedLogicalSize: logical)
    }

    /// Computes normalized (0...1, top-left) bounds of actual source content
    /// inside `pixelBuffer` and the true logical source size from
    /// `SCStreamFrameInfo.contentRect`, `.scaleFactor`, and `.contentScale`.
    static func extractFrameMetrics(info: [SCStreamFrameInfo: Any],
                                    pixelBuffer: CVPixelBuffer) -> (contentBounds: LivePinNormalizedRect, logicalSize: CGSize?) {
        let pbW = Double(CVPixelBufferGetWidth(pixelBuffer))
        let pbH = Double(CVPixelBufferGetHeight(pixelBuffer))
        guard pbW > 0, pbH > 0,
              let rectDict = info[.contentRect] as? NSDictionary else { return (.full, nil) }
        var cr = CGRect.zero
        guard CGRectMakeWithDictionaryRepresentation(rectDict, &cr),
              cr.width > 0, cr.height > 0 else { return (.full, nil) }
        let scale: Double
        if let n = info[.scaleFactor] as? NSNumber, n.doubleValue > 0 {
            scale = n.doubleValue
        } else {
            scale = 1.0
        }
        let bounds = LivePinNormalizedRect(
            x: Double(cr.origin.x) * scale / pbW,
            y: Double(cr.origin.y) * scale / pbH,
            w: Double(cr.size.width) * scale / pbW,
            h: Double(cr.size.height) * scale / pbH
        ).clamped()
        let logicalSize: CGSize?
        if let cs = info[.contentScale] as? NSNumber, cs.doubleValue > 0 {
            let lw = Double(cr.size.width) / cs.doubleValue
            let lh = Double(cr.size.height) / cs.doubleValue
            logicalSize = (lw >= 1 && lh >= 1) ? CGSize(width: lw, height: lh) : nil
        } else {
            logicalSize = nil
        }
        return (bounds, logicalSize)
    }

    /// Computes normalized (0...1, top-left) bounds of actual source content
    /// inside `pixelBuffer` from `SCStreamFrameInfo.contentRect` + `.scaleFactor`.
    static func extractContentBounds(info: [SCStreamFrameInfo: Any],
                                     pixelBuffer: CVPixelBuffer) -> LivePinNormalizedRect {
        extractFrameMetrics(info: info, pixelBuffer: pixelBuffer).contentBounds
    }

    func snapshotRGBA(normalizedRect: LivePinNormalizedRect = .full) -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32)? {
        if let frame = lastFrame {
            let eff = LivePinCropMath.effectiveRect(crop: normalizedRect, contentBounds: lastContentBounds)
            return livePinRGBA(from: frame, normalizedRect: eff)
        }
        if let img = lastCGImage {
            return livePinRGBA(from: img)
        }
        return nil
    }

    /// Test hook: deliver a frame through the normal output path.
    func deliverFrameForTest(_ pixelBuffer: CVPixelBuffer,
                             contentBounds: LivePinNormalizedRect = .full) {
        lastFrame = pixelBuffer
        lastContentBounds = contentBounds.clamped()
        let surface = CVPixelBufferGetIOSurface(pixelBuffer)?.takeUnretainedValue()
        onFrame?(pixelBuffer, surface, lastContentBounds)
    }
}

/// Cropped pixel size for a normalized rect inside a source of the given
/// pixel dimensions. Pure arithmetic so tests can assert freeze sizes.
func livePinCroppedPixelSize(sourceWidth: Int, sourceHeight: Int,
                             normalizedRect: LivePinNormalizedRect) -> (width: Int, height: Int)? {
    guard sourceWidth > 0, sourceHeight > 0 else { return nil }
    let r = normalizedRect.clamped()
    let w = max(1, Int((Double(sourceWidth) * r.w).rounded()))
    let h = max(1, Int((Double(sourceHeight) * r.h).rounded()))
    return (w, h)
}

/// Copies the (optionally cropped) region of a `CVPixelBuffer` into a
/// tightly packed RGBA malloc buffer for `onFreezePin`. Caller owns it.
/// `normalizedRect` uses top-left origin in source-image coordinates
/// (matching the Go-side crop math); CIImage is bottom-left, so the rect
/// is flipped before rendering.
func livePinRGBA(from pixelBuffer: CVPixelBuffer,
                 normalizedRect: LivePinNormalizedRect = .full) -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32)? {
    let srcW = CVPixelBufferGetWidth(pixelBuffer)
    let srcH = CVPixelBufferGetHeight(pixelBuffer)
    guard srcW > 0, srcH > 0 else { return nil }
    guard let size = livePinCroppedPixelSize(sourceWidth: srcW, sourceHeight: srcH, normalizedRect: normalizedRect) else { return nil }
    let r = normalizedRect.clamped()
    // CIImage coordinates are bottom-left; flip the top-left normalized rect.
    let ciRect = CGRect(x: r.x * Double(srcW),
                        y: (1 - (r.y + r.h)) * Double(srcH),
                        width: r.w * Double(srcW),
                        height: r.h * Double(srcH))
    let bytesPerRow = size.width * 4
    let byteCount = bytesPerRow * size.height
    guard let raw = malloc(byteCount) else { return nil }
    let ctx = CIContext(options: [.cacheIntermediates: false])
    // cropped(to:) keeps the ORIGINAL image origin, so rendering with a
    // (0,0)-based bounds would sample outside the crop (zeros). Translate
    // the crop back to the origin first, then render its exact extent.
    let ci = CIImage(cvPixelBuffer: pixelBuffer)
        .cropped(to: ciRect)
        .transformed(by: CGAffineTransform(translationX: -ciRect.minX, y: -ciRect.minY))
    ctx.render(ci, toBitmap: raw, rowBytes: bytesPerRow,
               bounds: CGRect(x: 0, y: 0, width: size.width, height: size.height),
               format: .RGBA8, colorSpace: CGColorSpaceCreateDeviceRGB())
    return (raw, Int32(size.width), Int32(size.height))
}

/// Copies a `CGImage` (from L2 fixed-Space capture) into a tightly packed
/// RGBA malloc buffer for `onFreezePin`. Caller owns the buffer.
func livePinRGBA(from cgImage: CGImage) -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32)? {
    let w = cgImage.width
    let h = cgImage.height
    guard w > 0, h > 0 else { return nil }
    let bytesPerRow = w * 4
    let byteCount = bytesPerRow * h
    guard let raw = malloc(byteCount) else { return nil }
    guard let ctx = CGContext(
        data: raw, width: w, height: h,
        bitsPerComponent: 8, bytesPerRow: bytesPerRow,
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue
    ) else {
        free(raw)
        return nil
    }
    ctx.draw(cgImage, in: CGRect(x: 0, y: 0, width: w, height: h))
    return (raw, Int32(w), Int32(h))
}

// MARK: - Pool

@MainActor final class LivePinPool {
    static let shared = LivePinPool()

    private var groups: [LivePinSourceKey: LivePinStreamGroup] = [:]
    var onStructuralChange: (() -> Void)?

    var groupCount: Int { groups.count }

    func group(for key: LivePinSourceKey) -> LivePinStreamGroup? { groups[key] }

    func consumerCount(for key: LivePinSourceKey) -> Int { groups[key]?.core.consumers.count ?? 0 }

    func addConsumer(_ consumer: LivePinConsumer, key: LivePinSourceKey, suppressOcclusion: Bool = false) {
        let group = groups[key] ?? {
            let g = LivePinStreamGroup(key: key)
            g.onStructuralChange = { [weak self] in
                DispatchQueue.main.async { self?.notifyStructural() }
            }
            g.onStreamError = { [weak self] in
                DispatchQueue.main.async { self?.notifyStructural() }
            }
            groups[key] = g
            return g
        }()
        if suppressOcclusion {
            group.suppressOcclusion = true
        }
        group.core.add(consumer)
        Task { await self.reconcile(group) }
        notifyStructural()
    }

    func removeConsumer(id: Int64, key: LivePinSourceKey) {
        guard let group = groups[key] else { return }
        group.core.remove(id: id)
        if group.core.consumers.isEmpty {
            stopGroup(group)
            groups[key] = nil
        } else {
            Task { await self.reconcile(group) }
        }
        notifyStructural()
    }

    func setPaused(_ paused: Bool, id: Int64, key: LivePinSourceKey) {
        guard let group = groups[key], let consumer = group.core.consumer(id: id) else { return }
        consumer.paused = paused
        Task { await self.reconcile(group) }
        notifyStructural()
    }

    func setFPS(_ fps: LivePinFPS, id: Int64, key: LivePinSourceKey) {
        guard let group = groups[key], let consumer = group.core.consumer(id: id) else { return }
        consumer.fps = fps
        Task { await self.reconcile(group) }
        notifyStructural()
    }

    func setDisplaySize(_ size: CGSize, id: Int64, key: LivePinSourceKey, adaptive: Bool) {
        guard let group = groups[key], let consumer = group.core.consumer(id: id) else { return }
        consumer.displayPhysicalSize = size
        group.core.adaptiveScale = adaptive
        scheduleAdaptiveResize(group)
    }

    func setNormalizedRect(_ rect: LivePinNormalizedRect, id: Int64, key: LivePinSourceKey) {
        guard let group = groups[key], let consumer = group.core.consumer(id: id) else { return }
        let clamped = rect.clamped()
        guard consumer.normalizedRect != clamped else { return }
        consumer.normalizedRect = clamped
        scheduleAdaptiveResize(group)
    }

    /// Updates a `.window` stream's physical source dimensions when `SCStream`
    /// reveals a backing store larger than `SCWindow.frame` (e.g. fullscreen
    /// Chrome), removing pillarbox padding on the next configuration update.
    func updateSourceLogicalSize(_ logicalSize: CGSize, for key: LivePinSourceKey) {
        guard let group = groups[key] else { return }
        switch key {
        case .window:
            break
        case .space:
            guard group.spaceBackedWindowID != nil else { return }
        case .display:
            return
        }
        let scale = group.reportedWindowScale > 0 ? group.reportedWindowScale : 2.0
        let trueW = max(64, Int((logicalSize.width * scale).rounded()))
        let trueH = max(64, Int((logicalSize.height * scale).rounded()))
        guard abs(trueW - group.core.sourceWidth) > 4 || abs(trueH - group.core.sourceHeight) > 4 else {
            return
        }
        group.core.sourceWidth = trueW
        group.core.sourceHeight = trueH
        scheduleAdaptiveResize(group)
    }

    func snapshot(for key: LivePinSourceKey,
                  normalizedRect: LivePinNormalizedRect = .full) -> (buffer: UnsafeMutableRawPointer?, width: Int32, height: Int32)? {
        groups[key]?.snapshotRGBA(normalizedRect: normalizedRect)
    }

    /// Panels registered for a source, in creation order. The manager uses
    /// this to fan frames/errors out to every pin sharing the stream.
    func panels(for key: LivePinSourceKey) -> [LivePinPanel] {
        groups[key]?.core.consumers.values.compactMap { consumer in
            LivePinManager.shared.panel(forID: consumer.id)
        }.sorted { $0.pinID < $1.pinID } ?? []
    }

    private func notifyStructural() { onStructuralChange?() }

    private func scheduleAdaptiveResize(_ group: LivePinStreamGroup) {
        group.debounceTask?.cancel()
        group.debounceTask = Task { [weak self, weak group] in
            try? await Task.sleep(for: .milliseconds(150))
            guard !Task.isCancelled, let self, let group else { return }
            await self.reconcile(group, forceSize: true)
        }
    }

    /// Settle duration after the fullscreen capture overlay leaves WindowServer
    /// so target apps (Chrome / Electron) receive `NSWindowOcclusionStateVisible`
    /// before occlusion notifications are suppressed. Overridable in tests.
    var occlusionSettleDelay: Duration = .milliseconds(300)
    /// `.space` groups start immediately with no SCStream startup latency, so
    /// give WindowServer + Chrome a full settle window before locking occlusion.
    var spaceOcclusionSettleDelay: Duration = .milliseconds(650)

    private func releaseSuppressedWindows(for group: LivePinStreamGroup) {
        group.occlusionDelayTask?.cancel()
        group.occlusionDelayTask = nil
        group.pendingSuppressedWindows.removeAll()
        guard !group.suppressedWindows.isEmpty else { return }
        let old = Array(group.suppressedWindows)
        group.suppressedWindows.removeAll()
        LivePinOcclusionGuard.shared.release(windowIDs: old)
    }

    /// Updates L2 occlusion suppression for `group`. Removed windows are
    /// restored immediately; newly added windows wait until any fullscreen
    /// capture overlay has left WindowServer plus `settle` so target windows
    /// are never frozen in an occluded state.
    func scheduleSuppressedWindows(for group: LivePinStreamGroup, desired: Set<UInt32>, settle: Duration? = nil) {
        let toRemove = group.suppressedWindows.subtracting(desired)
        if !toRemove.isEmpty {
            group.suppressedWindows.subtract(toRemove)
            LivePinOcclusionGuard.shared.release(windowIDs: Array(toRemove))
        }
        let toAdd = desired.subtracting(group.suppressedWindows)
        if toAdd.isEmpty {
            group.occlusionDelayTask?.cancel()
            group.occlusionDelayTask = nil
            group.pendingSuppressedWindows.removeAll()
            return
        }
        // Steady-state space ticks repeatedly report the same pending set:
        // keep the in-flight timer instead of resetting it every frame.
        if toAdd == group.pendingSuppressedWindows && group.occlusionDelayTask != nil {
            return
        }
        group.occlusionDelayTask?.cancel()
        group.pendingSuppressedWindows = toAdd
        let delay = settle ?? occlusionSettleDelay
        group.occlusionDelayTask = Task { @MainActor [weak group] in
            // Wait for any fullscreen Kairo Capture overlay to leave WindowServer.
            for _ in 0..<20 {
                if Task.isCancelled { return }
                if !LivePinSkyLight.shared.hasOwnOverlayOnScreen() { break }
                try? await Task.sleep(for: .milliseconds(30))
            }
            if delay > .zero {
                try? await Task.sleep(for: delay)
            }
            guard !Task.isCancelled, let group, group.isRunning, group.suppressOcclusion else {
                return
            }
            let stillNeeded = toAdd.subtracting(group.suppressedWindows)
            if !stillNeeded.isEmpty {
                LivePinOcclusionGuard.shared.acquire(windowIDs: Array(stillNeeded))
                group.suppressedWindows.formUnion(stillNeeded)
            }
            group.pendingSuppressedWindows.subtract(toAdd)
            group.occlusionDelayTask = nil
        }
    }

    private func stopGroup(_ group: LivePinStreamGroup) {
        group.debounceTask?.cancel()
        group.debounceTask = nil
        group.spaceTimer?.cancel()
        group.spaceTimer = nil
        group.spaceTimerFPS = 0
        group.spaceMonitorTimer?.cancel()
        group.spaceMonitorTimer = nil
        group.spaceBackedWindowID = nil
        group.stream?.stopCapture(completionHandler: nil)
        group.stream = nil
        group.lastFrame = nil
        group.lastCGImage = nil
        group.isRunning = false
        group.isStarting = false
        releaseSuppressedWindows(for: group)
    }

    /// Fallback called when a single-window `SCStream` backing a `.space`
    /// group stops (e.g. the covering window closed); switches smoothly to
    /// `SLSHWCaptureWindowListInRect` compositing on the same Space.
    func fallbackSpaceToComposite(for key: LivePinSourceKey) {
        guard case .space(let spaceID, let x, let y, let w, let h) = key,
              let group = groups[key],
              group.core.shouldRunStream else { return }
        group.spaceMonitorTimer?.cancel()
        group.spaceMonitorTimer = nil
        group.spaceBackedWindowID = nil
        group.stream?.stopCapture(completionHandler: nil)
        group.stream = nil
        group.lastFrame = nil
        let rect = CGRect(x: x, y: y, width: w, height: h)
        let fps = group.core.effectiveFPS ?? .fps15
        startSpaceSLSHWTimer(group, spaceID: spaceID, rect: rect, fps: fps)
    }

    private func startSpaceSLSHWTimer(_ group: LivePinStreamGroup, spaceID: UInt64, rect: CGRect, fps: LivePinFPS) {
        let targetFPS = fps.rawValue
        if group.spaceTimer != nil && group.spaceTimerFPS == targetFPS {
            return
        }
        group.spaceTimer?.cancel()
        let timer = DispatchSource.makeTimerSource(queue: LivePinPool.frameQueue)
        let intervalNs = max(16_000_000, Int(1_000_000_000 / max(1, targetFPS)))
        timer.schedule(deadline: .now(), repeating: .nanoseconds(intervalNs), leeway: .milliseconds(4))
        timer.setEventHandler { [weak self, weak group] in
            guard let group, group.beginSpaceCaptureTick() else { return }
            defer { group.endSpaceCaptureTick() }
            guard let captured = LivePinSkyLight.shared.captureSpace(spaceID: spaceID, rect: rect) else {
                return
            }
            group.lastCGImage = captured.image
            group.onCGImage?(captured.image)
            // Only discover new suppressed windows while the user is on the
            // captured Space (visibly on-screen windows). Retain already-locked
            // windows that still exist on `spaceID` so transient Space-switch
            // animations never release Chrome mid-swipe.
            if group.suppressOcclusion,
               LivePinSkyLight.shared.currentSpaceID(forRect: rect) == spaceID {
                let alive = Set(captured.windowIDs)
                let visibleNow = Set(LivePinSkyLight.shared.normalWindowsIntersecting(
                    rect: rect, candidates: captured.windowIDs, onScreenOnly: true))
                DispatchQueue.main.async { [weak self, weak group] in
                    guard let self, let group, group.isRunning else { return }
                    let retained = group.suppressedWindows.intersection(alive)
                    let desired = retained.union(visibleNow)
                    self.scheduleSuppressedWindows(
                        for: group, desired: desired, settle: self.spaceOcclusionSettleDelay)
                }
            }
        }
        group.spaceTimer = timer
        group.spaceTimerFPS = targetFPS
        group.isRunning = true
        timer.resume()
    }

    private func startSpaceBackedMonitor(_ group: LivePinStreamGroup, spaceID: UInt64, rect: CGRect, backedWID: CGWindowID) {
        group.spaceMonitorTimer?.cancel()
        let monitor = DispatchSource.makeTimerSource(queue: LivePinPool.frameQueue)
        monitor.schedule(deadline: .now() + .milliseconds(350), repeating: .milliseconds(300), leeway: .milliseconds(50))
        monitor.setEventHandler { [weak self, weak group] in
            guard let group, group.spaceBackedWindowID == backedWID else { return }
            // Only re-evaluate overlap while the user is on the source Space.
            guard LivePinSkyLight.shared.currentSpaceID(forRect: rect) == spaceID else { return }
            if LivePinSkyLight.shared.hasOwnOverlayOnScreen() { return }
            let current = LivePinSkyLight.shared.singleCoveringWindow(forRect: rect, inSpace: spaceID)
            if current != backedWID {
                DispatchQueue.main.async { [weak self, weak group] in
                    guard let self, let group, group.isRunning, group.spaceBackedWindowID == backedWID else { return }
                    self.fallbackSpaceToComposite(for: group.key)
                }
            }
        }
        group.spaceMonitorTimer = monitor
        monitor.resume()
    }

    private func reconcileSpaceGroup(_ group: LivePinStreamGroup, spaceID: UInt64, rect: CGRect, fps: LivePinFPS, forceSize: Bool) async {
        // Already running single-window SCStream backing for this Space rect:
        // update FPS / adaptive size just like a normal `.window` stream.
        if let stream = group.stream, let config = group.configuration, group.spaceBackedWindowID != nil {
            let interval = CMTime(value: 1, timescale: Int32(fps.rawValue))
            var changed = false
            if config.minimumFrameInterval != interval {
                config.minimumFrameInterval = interval
                changed = true
            }
            let adaptive = group.core.adaptiveSize()
            if let adaptive, (forceSize || config.width != adaptive.width || config.height != adaptive.height) {
                config.width = adaptive.width
                config.height = adaptive.height
                changed = true
            }
            if changed {
                do { try await stream.updateConfiguration(config) } catch { fallbackSpaceToComposite(for: group.key) }
            }
            return
        }
        // Already running SLSHW composite timer: update FPS if needed.
        if group.spaceTimer != nil {
            startSpaceSLSHWTimer(group, spaceID: spaceID, rect: rect, fps: fps)
            return
        }
        // Initial start: if one topmost on-screen window on `spaceID` covers
        // `rect`, back it with a live single-window `SCStream` so hardware
        // video layers (Chrome / Safari / Electron) stay alive off-Space.
        if LivePinSkyLight.shared.currentSpaceID(forRect: rect) == spaceID,
           let coveringWID = LivePinSkyLight.shared.singleCoveringWindow(forRect: rect, inSpace: spaceID) {
            group.isStarting = true
            defer { group.isStarting = false }
            do {
                let (filter, config, sourceW, sourceH, reportedFrame, winScale) = try await Self.makeFilterAndConfig(
                    key: .window(coveringWID), fps: fps, adaptive: nil)
                group.reportedWindowFrame = reportedFrame
                group.reportedWindowScale = winScale
                if let reportedFrame, reportedFrame.width >= 1, reportedFrame.height >= 1 {
                    let crop = LivePinNormalizedRect(
                        x: Double((rect.minX - reportedFrame.minX) / reportedFrame.width),
                        y: Double((rect.minY - reportedFrame.minY) / reportedFrame.height),
                        w: Double(rect.width / reportedFrame.width),
                        h: Double(rect.height / reportedFrame.height)
                    ).clamped()
                    for consumer in group.core.consumers.values {
                        consumer.normalizedRect = crop
                    }
                }
                if let sourceW, let sourceH, sourceW > 0, sourceH > 0 {
                    group.core.sourceWidth = sourceW
                    group.core.sourceHeight = sourceH
                    if let scaled = group.core.adaptiveSize() {
                        config.width = scaled.width
                        config.height = scaled.height
                    }
                }
                group.configuration = config
                let stream = SCStream(filter: filter, configuration: config, delegate: group)
                try stream.addStreamOutput(group, type: .screen, sampleHandlerQueue: LivePinPool.frameQueue)
                group.stream = stream
                group.spaceBackedWindowID = coveringWID
                try await stream.startCapture()
                group.isRunning = true
                if group.suppressOcclusion {
                    scheduleSuppressedWindows(for: group, desired: [coveringWID])
                }
                startSpaceBackedMonitor(group, spaceID: spaceID, rect: rect, backedWID: coveringWID)
                return
            } catch {
                group.stream = nil
                group.spaceBackedWindowID = nil
                group.isRunning = false
                // Fall through cleanly to SLSHW composite capture.
            }
        }
        startSpaceSLSHWTimer(group, spaceID: spaceID, rect: rect, fps: fps)
    }

    private func reconcile(_ group: LivePinStreamGroup, forceSize: Bool = false) async {
        guard !group.isStarting else { return }
        guard group.core.shouldRunStream else {
            stopGroup(group)
            return
        }
        let fps = group.core.effectiveFPS ?? .fps15
        // L2 fixed-Space capture path: stays locked to `spaceID` even when
        // the user switches to a different Mission Control Space.
        if case .space(let spaceID, let x, let y, let w, let h) = group.key {
            let rect = CGRect(x: x, y: y, width: w, height: h)
            await reconcileSpaceGroup(group, spaceID: spaceID, rect: rect, fps: fps, forceSize: forceSize)
            return
        }
        let adaptive = group.core.adaptiveSize()
        if group.stream == nil {
            group.isStarting = true
            defer { group.isStarting = false }
            do {
                // Start with exact source physical dimensions (preserving 1:1
                // aspect ratio with zero letterboxing) and fill sourceW/H
                // before applying aspect-preserving adaptive downscaling.
                let (filter, config, sourceW, sourceH, reportedFrame, winScale) = try await Self.makeFilterAndConfig(
                    key: group.key, fps: fps, adaptive: nil)
                group.reportedWindowFrame = reportedFrame
                group.reportedWindowScale = winScale
                if let sourceW, let sourceH, sourceW > 0, sourceH > 0 {
                    group.core.sourceWidth = sourceW
                    group.core.sourceHeight = sourceH
                    if let scaled = group.core.adaptiveSize() {
                        config.width = scaled.width
                        config.height = scaled.height
                    }
                }
                group.configuration = config
                let stream = SCStream(filter: filter, configuration: config, delegate: group)
                try stream.addStreamOutput(group, type: .screen,
                                           sampleHandlerQueue: LivePinPool.frameQueue)
                group.stream = stream
                try await stream.startCapture()
                group.isRunning = true
                // L2 per-window occlusion suppression starts only after the
                // stream is running and the capture overlay has settled.
                if case .window(let wid) = group.key {
                    if group.suppressOcclusion {
                        scheduleSuppressedWindows(for: group, desired: [wid])
                    } else {
                        releaseSuppressedWindows(for: group)
                    }
                }
            } catch {
                group.stream = nil
                group.isRunning = false
                group.onStreamError?()
                return
            }
            return
        }
        if case .window(let wid) = group.key {
            if group.suppressOcclusion {
                scheduleSuppressedWindows(for: group, desired: [wid])
            } else {
                releaseSuppressedWindows(for: group)
            }
        }
        guard let stream = group.stream, let config = group.configuration else { return }
        let interval = CMTime(value: 1, timescale: Int32(fps.rawValue))
        var changed = false
        if config.minimumFrameInterval != interval {
            config.minimumFrameInterval = interval
            changed = true
        }
        if let adaptive, (forceSize || config.width != adaptive.width || config.height != adaptive.height) {
            config.width = adaptive.width
            config.height = adaptive.height
            changed = true
        }
        if changed {
            do { try await stream.updateConfiguration(config) } catch { group.onStreamError?() }
        }
    }

    /// Builds a filter excluding Kairo's own process (anti self-nesting) and
    /// a configuration. Source dimensions are filled from shareable content
    /// when available; adaptive sizing may override them later.
    private static func makeFilterAndConfig(
        key: LivePinSourceKey, fps: LivePinFPS, adaptive: (width: Int, height: Int)?
    ) async throws -> (SCContentFilter, SCStreamConfiguration, Int?, Int?, CGRect?, CGFloat) {
        let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        let ownPID = getpid()
        let ownApps = content.applications.filter { $0.processID == ownPID }
        let config = SCStreamConfiguration()
        config.minimumFrameInterval = CMTime(value: 1, timescale: Int32(fps.rawValue))
        config.queueDepth = 8
        config.pixelFormat = kCVPixelFormatType_32BGRA
        config.scalesToFit = true
        config.showsCursor = false
        config.capturesAudio = false
        switch key {
        case .window(let windowID):
            guard let window = content.windows.first(where: { $0.windowID == windowID }) else {
                throw LivePinError.unavailable
            }
            // Desktop-independent window capture follows the window across
            // occlusion on the same Space (public API). Strip single-window
            // drop shadows so normalized region crops match window.frame 1:1.
            let filter = SCContentFilter(desktopIndependentWindow: window)
            config.ignoreShadowsSingleWindow = true
            let frame = window.frame
            // Real physical pixels: logical frame * backing scale of the
            // display the window lives on (fallback x2 on Retina).
            let windowScale = Self.backingScale(containing: frame)
            let physW = max(64, Int((frame.width * windowScale).rounded()))
            let physH = max(64, Int((frame.height * windowScale).rounded()))
            config.width = adaptive.map { min($0.width, physW) } ?? physW
            config.height = adaptive.map { min($0.height, physH) } ?? physH
            return (filter, config, physW, physH, frame, windowScale)
        case .display(let displayID):
            guard let display = content.displays.first(where: { $0.displayID == displayID }) else {
                throw LivePinError.unavailable
            }
            // Exclude Kairo's entire application (including live pins and
            // toolbars created after stream start) to prevent self-nesting.
            let filtered: SCContentFilter
            if !ownApps.isEmpty {
                filtered = SCContentFilter(display: display, excludingApplications: ownApps, exceptingWindows: [])
            } else {
                let excluding = content.windows.filter { $0.owningApplication?.processID == ownPID }
                filtered = SCContentFilter(display: display, excludingWindows: excluding)
            }
            // Real physical pixels from the display mode (fallback:
            // bounds * backing scale of the matching NSScreen).
            let (modeW, modeH): (Int, Int)
            if let mode = CGDisplayCopyDisplayMode(displayID) {
                modeW = Int(mode.pixelWidth)
                modeH = Int(mode.pixelHeight)
            } else {
                let bounds = CGDisplayBounds(displayID)
                let scale = Self.backingScale(displayID: displayID)
                modeW = Int((bounds.width * scale).rounded())
                modeH = Int((bounds.height * scale).rounded())
            }
            let physW = max(320, modeW)
            let physH = max(240, modeH)
            config.width = adaptive.map { min($0.width, physW) } ?? physW
            config.height = adaptive.map { min($0.height, physH) } ?? physH
            return (filtered, config, physW, physH, nil, Self.backingScale(displayID: displayID))
        case .space:
            throw LivePinError.unavailable
        }
    }

    /// Backing scale of the display running `displayID` (default 2).
    static func backingScale(displayID: CGDirectDisplayID) -> CGFloat {
        for screen in NSScreen.screens {
            if let number = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber,
               number.uint32Value == displayID {
                return screen.backingScaleFactor
            }
        }
        return 2.0
    }

    /// Backing scale of the display containing a CG top-left rect (default 2).
    static func backingScale(containing cgRect: CGRect) -> CGFloat {
        let center = CGPoint(x: cgRect.midX, y: cgRect.midY)
        var displayID: CGDirectDisplayID = 0
        var count: UInt32 = 0
        if CGGetDisplaysWithPoint(center, 1, &displayID, &count) == .success, count > 0 {
            return backingScale(displayID: displayID)
        }
        return NSScreen.main?.backingScaleFactor ?? 2.0
    }

    static let frameQueue = DispatchQueue(
        label: "dev.kairo.livepin.frames", qos: .userInteractive)
}

enum LivePinError: Error {
    case unavailable
    case invalidRequest
    case limitExceeded
    case permissionDenied
}
