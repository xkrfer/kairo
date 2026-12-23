import AppKit
import CoreGraphics
import CoreImage
import CoreMedia
import CoreVideo
import Foundation
import IOSurface
import ScreenCaptureKit

// MARK: - Requests

struct LivePinCreateRequest: Decodable {
    var kind: String // window | window_region | display_region | display
    var windowID: UInt32?
    var displayID: UInt32?
    // Normalized crop inside the source (window_region / display_region).
    var cropX: Double?
    var cropY: Double?
    var cropW: Double?
    var cropH: Double?
    // Logical rects used to derive crops for region kinds.
    var x: Double?
    var y: Double?
    var width: Double?
    var height: Double?
    // Pin placement (points, top-left origin on the target display).
    var pinX: Double?
    var pinY: Double?
    var pinWidth: Double?
    var pinHeight: Double?
    var fps: Int?
    var opacity: Double?
    var cornerRadius: Double?
    var alwaysOnTop: Bool?
    var followSpaces: Bool?
    var maxConcurrent: Int?
    var adaptiveScale: Bool?
    var autoHide: Bool?
    var showPill: Bool?
    var chinese: Bool?
    var l2Space: Bool?
    var l2Occlusion: Bool?

    var sourceKey: LivePinSourceKey? {
        switch kind {
        case "window", "window_region":
            guard let windowID, windowID != 0 else { return nil }
            return .window(windowID)
        case "display", "display_region":
            guard let displayID, displayID != 0 else { return nil }
            return .display(displayID)
        default:
            return nil
        }
    }

    /// Resolves the active source key at creation time. When `l2Space` is
    /// enabled and SkyLight Space capture is supported, `display` and
    /// `display_region` bind to the display's current `spaceID` so switching
    /// Mission Control desktops keeps the pin locked to the original Space.
    func resolvedSourceKey() -> (key: LivePinSourceKey, isFixedSpace: Bool)? {
        if (kind == "display" || kind == "display_region"),
           l2Space == true,
           LivePinSkyLight.shared.supportsSpaceCapture,
           let displayID, displayID != 0,
           let spaceID = LivePinSkyLight.shared.currentSpaceID(for: displayID) {
            let rect: CGRect
            if kind == "display_region", let x, let y, let width, let height, width >= 1, height >= 1 {
                rect = CGRect(x: x, y: y, width: width, height: height)
            } else {
                rect = CGDisplayBounds(displayID)
            }
            if rect.width >= 1 && rect.height >= 1 {
                return (.space(
                    spaceID: spaceID,
                    x: Int(rect.origin.x.rounded()),
                    y: Int(rect.origin.y.rounded()),
                    w: Int(rect.size.width.rounded()),
                    h: Int(rect.size.height.rounded())
                ), true)
            }
        }
        guard let key = sourceKey else { return nil }
        return (key, false)
    }

    var normalizedRect: LivePinNormalizedRect {
        if let cropX, let cropY, let cropW, let cropH, cropW > 0, cropH > 0 {
            return LivePinNormalizedRect(x: cropX, y: cropY, w: cropW, h: cropH).clamped()
        }
        return .full
    }

    var kindLabel: String {
        switch kind {
        case "window_region": return "window_region"
        case "display_region": return "display_region"
        case "display": return "display"
        default: return "window"
        }
    }
}

struct LivePinUpdatePatch: Decodable {
    var paused: Bool?
    var fps: Int?
    var opacity: Double?
    var cornerRadius: Double?
    var showPill: Bool?
    var locked: Bool?
    var clickThrough: Bool?
    var alwaysOnTop: Bool?
    var followSpaces: Bool?
    var locate: Bool?
    var jumpToSource: Bool?
    var freeze: Bool?
}

// MARK: - Lifecycle state machine

enum LivePinLifecycle: Equatable {
    case live
    case paused
    case reconnecting(attempt: Int)
    case sourceLost

    /// Exponential backoff schedule; attempt is 1-based (1...3).
    static func backoffDelay(attempt: Int) -> TimeInterval {
        switch attempt {
        case 1: return 0.5
        case 2: return 1.5
        default: return 3.0
        }
    }

    static let maxReconnectAttempts = 3
}

// MARK: - Panel

@MainActor final class LivePinPanel: NSPanel, NSWindowDelegate {
    let pinID: Int64
    let sourceKey: LivePinSourceKey
    let kind: String
    var normalizedRect: LivePinNormalizedRect
    var fps: LivePinFPS
    var opacity: Double {
        didSet { canvas.contentOpacity = clampLivePinOpacity(opacity) }
    }
    var cornerRadius: Double {
        didSet { canvas.cornerRadius = CGFloat(clampLivePinCornerRadius(cornerRadius)) }
    }
    var showPill = true {
        didSet { pinToolbar.state.showPill = showPill }
    }
    var locked = false {
        didSet { applyInteractionBehavior() }
    }
    var clickThrough = false {
        didSet { applyInteractionBehavior() }
    }
    var followSpaces: Bool {
        didSet { applyCollectionBehavior() }
    }
    var alwaysOnTop = true {
        didSet { level = alwaysOnTop ? .floating : .normal }
    }
    var chinese = true {
        didSet { pinToolbar.state.chinese = chinese }
    }
    var lifecycle: LivePinLifecycle = .live {
        didSet { syncToolbarState() }
    }
    var hiddenByToggle = false
    var stopped = false
    var autoHide: Bool {
        didSet {
            pinToolbar.state.autoHide = autoHide
            if !autoHide { pinToolbar.cancelScheduledHide() }
        }
    }

    /// Transparent root container (alphaValue pinned at 1.0). Only `canvas`
    /// carries content opacity, so the pill/dock chrome never fades.
    let rootView = NSView(frame: .zero)
    let canvas = LivePinCanvasView(frame: .zero)
    let pinToolbar = LivePinToolbar()
    weak var manager: LivePinManager?

    /// Original screen-space logical selection rect for `window_region` pins,
    /// used to recompute normalized crop coordinates if `SCStream` captures a
    /// larger backing store than `SCWindow.frame` (e.g. Chrome fullscreen).
    let selectionLogicalRect: CGRect?
    private var didAlignWindowAspect = false
    private var hoverTrackingArea: NSTrackingArea?
    private var lostView: LivePinLostView?
    private var lostLabel: NSTextField?
    private var reconnectTask: Task<Void, Never>?
    private var streamGeneration = 0

    init(id: Int64, request: LivePinCreateRequest, sourceKey: LivePinSourceKey) {
        pinID = id
        self.sourceKey = sourceKey
        kind = request.kindLabel
        normalizedRect = request.normalizedRect
        if kind == "window_region",
           let x = request.x, let y = request.y,
           let w = request.width, let h = request.height, w >= 1, h >= 1 {
            selectionLogicalRect = CGRect(x: x, y: y, width: w, height: h)
        } else if case .space(_, let x, let y, let w, let h) = sourceKey, w >= 1, h >= 1 {
            selectionLogicalRect = CGRect(x: x, y: y, width: w, height: h)
        } else {
            selectionLogicalRect = nil
        }
        fps = LivePinFPS.valid(request.fps ?? 15) ? LivePinFPS(rawValue: request.fps ?? 15)! : .fps15
        opacity = clampLivePinOpacity(request.opacity ?? 1.0)
        cornerRadius = clampLivePinCornerRadius(request.cornerRadius ?? 10)
        followSpaces = request.followSpaces ?? true
        alwaysOnTop = request.alwaysOnTop ?? true
        chinese = request.chinese ?? true
        autoHide = request.autoHide ?? true
        showPill = request.showPill ?? true
        // Go sends CG top-left logical coords; AppKit windows are
        // bottom-left on the primary display. Convert before creating.
        let pinW = max(160, request.pinWidth ?? 480)
        let pinH = max(120, request.pinHeight ?? 300)
        let cgX = request.pinX ?? 120
        let cgY = request.pinY ?? 120
        let primaryH = Self.primaryDisplayHeight()
        let pt = LivePinCanvasMath.appKitPoint(cgX: cgX, cgY: cgY + pinH, primaryHeight: primaryH)
        let frame = NSRect(x: pt.x, y: pt.y, width: pinW, height: pinH)
        super.init(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel, .resizable],
                   backing: .buffered, defer: false)
        delegate = self
        isReleasedWhenClosed = false
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        hidesOnDeactivate = false
        isMovableByWindowBackground = true
        allowsToolTipsWhenApplicationIsInactive = true
        animationBehavior = .none
        level = alwaysOnTop ? .floating : .normal
        applyCollectionBehavior()

        rootView.alphaValue = 1.0
        rootView.wantsLayer = true
        rootView.layer?.backgroundColor = NSColor.clear.cgColor
        contentView = rootView

        canvas.contentOpacity = opacity
        canvas.cornerRadius = CGFloat(cornerRadius)
        canvas.normalizedRect = normalizedRect
        canvas.translatesAutoresizingMaskIntoConstraints = false
        rootView.addSubview(canvas)
        NSLayoutConstraint.activate([
            canvas.leadingAnchor.constraint(equalTo: rootView.leadingAnchor),
            canvas.trailingAnchor.constraint(equalTo: rootView.trailingAnchor),
            canvas.topAnchor.constraint(equalTo: rootView.topAnchor),
            canvas.bottomAnchor.constraint(equalTo: rootView.bottomAnchor),
        ])

        let pill = pinToolbar.makePill(chinese: chinese)
        pill.alphaValue = 1.0
        pill.translatesAutoresizingMaskIntoConstraints = false
        rootView.addSubview(pill)
        NSLayoutConstraint.activate([
            pill.topAnchor.constraint(equalTo: rootView.topAnchor, constant: 10),
            pill.leadingAnchor.constraint(equalTo: rootView.leadingAnchor, constant: 10),
        ])

        pinToolbar.actions = LivePinToolbarActions(
            onTogglePause: { [weak self] in self?.togglePaused() },
            onFreeze: { [weak self] in self?.manager?.freeze(self?.pinID ?? 0) },
            onFPS: { [weak self] fps in self?.setFPS(fps) },
            onOpacity: { [weak self] value in self?.setOpacity(value) },
            onTogglePill: { [weak self] in self?.setShowPill(!(self?.showPill ?? true)) },
            onToggleLock: { [weak self] in self?.setLocked(!(self?.locked ?? false)) },
            onArrangeAll: { [weak self] in self?.manager?.arrangeAll(on: self?.screen) },
            onToggleClickThrough: { [weak self] in self?.setClickThrough(!(self?.clickThrough ?? false)) },
            onToggleFollowSpaces: { [weak self] in self?.setFollowSpaces(!(self?.followSpaces ?? true)) },
            onJumpToSource: { [weak self] in self?.jumpToSource() },
            onClose: { [weak self] in self?.manager?.closePin(self?.pinID ?? 0) })
        pinToolbar.state = LivePinToolbarState(
            paused: false, fps: fps, opacity: opacity, showPill: showPill, locked: locked,
            clickThrough: false, followSpaces: followSpaces, sourceLost: false,
            reconnectingAttempt: 0, autoHide: autoHide, chinese: chinese)
        syncToolbarState()
        trackHover()
    }

    /// Source aspect (width/height) used to lock resizes. 0 = unlocked
    /// until the first frame reports real dimensions.
    var sourceAspectRatio: CGFloat = 0

    static func primaryDisplayHeight() -> CGFloat {
        let main = CGMainDisplayID()
        let bounds = CGDisplayBounds(main)
        return bounds.height > 0 ? bounds.height : 900
    }

    /// This panel's AppKit frame converted back to CG top-left logical
    /// coordinates (the Go-side convention).
    func cgTopLeftFrame(primaryHeight: CGFloat? = nil) -> CGRect {
        let h = primaryHeight ?? Self.primaryDisplayHeight()
        return CGRect(x: frame.minX, y: h - frame.maxY, width: frame.width, height: frame.height)
    }

    private func applyInteractionBehavior() {
        // WindowServer's background-drag region (isMovableByWindowBackground)
        // and resize borders (.resizable) can still capture clicks even when
        // ignoresMouseEvents is true on macOS, so click-through must disable
        // them and remove hover tracking before enabling ignoresMouseEvents.
        let interactive = !locked && !clickThrough
        isMovable = interactive
        isMovableByWindowBackground = interactive
        if interactive {
            styleMask.insert(.resizable)
        } else {
            styleMask.remove(.resizable)
        }
        ignoresMouseEvents = clickThrough
        if clickThrough {
            removeHoverTracking()
            pinToolbar.hide()
        } else {
            trackHover()
        }
        pinToolbar.state.locked = locked
        pinToolbar.state.clickThrough = clickThrough
    }

    private func applyCollectionBehavior() {
        collectionBehavior = followSpaces
            ? [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
            : [.fullScreenAuxiliary, .ignoresCycle]
    }

    func syncToolbarState() {
        var state = pinToolbar.state
        state.fps = fps
        state.opacity = clampLivePinOpacity(opacity)
        state.showPill = showPill
        state.locked = locked
        state.clickThrough = clickThrough
        state.followSpaces = followSpaces
        state.chinese = chinese
        switch lifecycle {
        case .live:
            state.paused = false; state.sourceLost = false; state.reconnectingAttempt = 0
        case .paused:
            state.paused = true; state.sourceLost = false; state.reconnectingAttempt = 0
        case .reconnecting(let attempt):
            state.paused = false; state.sourceLost = false; state.reconnectingAttempt = attempt
        case .sourceLost:
            state.paused = false; state.sourceLost = true; state.reconnectingAttempt = 0
        }
        pinToolbar.state = state
    }

    // MARK: Hover tracking (240ms delayed hide via toolbar)

    private func trackHover() {
        guard hoverTrackingArea == nil else { return }
        let area = NSTrackingArea(
            rect: canvas.bounds, options: [.mouseEnteredAndExited, .activeAlways, .inVisibleRect],
            owner: self, userInfo: nil)
        canvas.addTrackingArea(area)
        hoverTrackingArea = area
    }

    private func removeHoverTracking() {
        if let area = hoverTrackingArea {
            canvas.removeTrackingArea(area)
            hoverTrackingArea = nil
        }
    }

    override func mouseEntered(with event: NSEvent) {
        guard !clickThrough else { return }
        pinToolbar.cancelScheduledHide()
        pinToolbar.show(anchor: self)
    }

    override func mouseExited(with event: NSEvent) {
        guard !clickThrough else { return }
        // Fast dragging via isMovableByWindowBackground can transiently leave
        // the tracking rect before the window catches up; don't hide mid-drag.
        if (NSEvent.pressedMouseButtons & 1) != 0 { return }
        pinToolbar.scheduleHide()
    }

    override func mouseMoved(with event: NSEvent) {
        guard !clickThrough else { return }
        pinToolbar.cancelScheduledHide()
        if !pinToolbar.isVisible { pinToolbar.show(anchor: self) }
    }

    // MARK: Controls

    func togglePaused() { setPaused(lifecycle != .paused) }

    func setPaused(_ paused: Bool) {
        guard !stopped else { return }
        if paused {
            reconnectTask?.cancel(); reconnectTask = nil
            lifecycle = .paused
            manager?.pool.setPaused(true, id: pinID, key: sourceKey)
        } else {
            lifecycle = .live
            manager?.pool.setPaused(false, id: pinID, key: sourceKey)
        }
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setFPS(_ newFPS: LivePinFPS) {
        guard !stopped, newFPS != fps else { return }
        fps = newFPS
        manager?.pool.setFPS(newFPS, id: pinID, key: sourceKey)
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setOpacity(_ value: Double) {
        let clamped = clampLivePinOpacity(value)
        guard clamped != opacity else { return }
        opacity = clamped
        // Pill is a sibling of canvas under the opaque root; pin it anyway.
        pinToolbar.pill?.alphaValue = 1.0
        rootView.alphaValue = 1.0
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setAutoHide(_ value: Bool) {
        guard !stopped, value != autoHide else { return }
        autoHide = value
        manager?.notifyStateChange()
    }

    /// Locks the window aspect when the first real frame size is known.
    func lockAspect(to aspect: CGFloat) {
        guard aspect > 0 else { return }
        if abs(sourceAspectRatio - aspect) > 0.001 {
            sourceAspectRatio = aspect
        }
    }

    func setCornerRadius(_ value: Double) {
        let clamped = clampLivePinCornerRadius(value)
        guard clamped != cornerRadius else { return }
        cornerRadius = clamped
        manager?.notifyStateChange()
    }

    func setShowPill(_ value: Bool) {
        guard !stopped, value != showPill else { return }
        showPill = value
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setLocked(_ value: Bool) {
        guard !stopped, value != locked else { return }
        locked = value
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setClickThrough(_ value: Bool) {
        guard !stopped, value != clickThrough else { return }
        clickThrough = value
        manager?.notifyStateChange()
    }

    func setFollowSpaces(_ value: Bool) {
        guard !stopped, value != followSpaces else { return }
        followSpaces = value
        syncToolbarState()
        manager?.notifyStateChange()
    }

    func setAlwaysOnTop(_ value: Bool) {
        guard !stopped, value != alwaysOnTop else { return }
        alwaysOnTop = value
        manager?.notifyStateChange()
    }

    func locate() {
        guard !stopped else { return }
        if hiddenByToggle {
            hiddenByToggle = false
            orderFrontRegardless()
        }
        orderFrontRegardless()
        // Brief highlight flash via alpha pulse (chrome stays opaque).
        let original = alphaValue
        NSAnimationContext.runAnimationGroup({ ctx in
            ctx.duration = 0.18
            alphaValue = 0.35
        }, completionHandler: { [weak self] in
            guard let self else { return }
            NSAnimationContext.runAnimationGroup { ctx in
                ctx.duration = 0.3
                self.alphaValue = original
            }
        })
    }

    // Resolve only this window, both when presenting the action and when invoking it.
    var sourceApplication: NSRunningApplication? {
        guard !stopped, lifecycle != .sourceLost, case .window(let windowID) = sourceKey,
              let info = CGWindowListCopyWindowInfo(.optionIncludingWindow, windowID) as? [[String: Any]],
              let pid = info.first?[kCGWindowOwnerPID as String] as? pid_t, pid != getpid(),
              let app = NSRunningApplication(processIdentifier: pid), !app.isTerminated,
              app.activationPolicy != .prohibited else { return nil }
        return app
    }

    func jumpToSource() {
        sourceApplication?.activate()
    }

    var acceptsFrames: Bool {
        if stopped { return false }
        switch lifecycle {
        case .live, .reconnecting: return true
        case .paused, .sourceLost: return false
        }
    }

    func presentCGImage(_ image: CGImage) {
        guard acceptsFrames else { return }
        if case .reconnecting = lifecycle {
            lifecycle = .live
            reconnectTask?.cancel(); reconnectTask = nil
            clearLostPlaceholder()
            syncToolbarState()
        }
        if case .space = sourceKey, normalizedRect != .full {
            normalizedRect = .full
            canvas.normalizedRect = .full
        }
        if image.width > 0, image.height > 0 {
            lockAspect(to: CGFloat(image.width) / CGFloat(image.height))
        }
        canvas.setCGImage(image)
    }

    func presentFrame(_ pixelBuffer: CVPixelBuffer, surface: IOSurface?,
                      contentBounds: LivePinNormalizedRect = .full,
                      actualWindowFrame: CGRect? = nil) {
        guard acceptsFrames else { return }
        if case .reconnecting = lifecycle {
            lifecycle = .live
            reconnectTask?.cancel(); reconnectTask = nil
            clearLostPlaceholder()
            syncToolbarState()
        }
        // Reconcile crop against the true captured window backing store when
        // SCStream captures a window region or backs a fixed-Space region.
        let usesWindowRegionCrop: Bool
        if kind == "window_region" {
            usesWindowRegionCrop = true
        } else if case .space = sourceKey {
            usesWindowRegionCrop = true
        } else {
            usesWindowRegionCrop = false
        }
        if usesWindowRegionCrop,
           let sel = selectionLogicalRect,
           let winFrame = actualWindowFrame,
           winFrame.width >= 1, winFrame.height >= 1 {
            let adjusted = LivePinNormalizedRect(
                x: Double((sel.minX - winFrame.minX) / winFrame.width),
                y: Double((sel.minY - winFrame.minY) / winFrame.height),
                w: Double(sel.width / winFrame.width),
                h: Double(sel.height / winFrame.height)
            ).clamped()
            if adjusted != normalizedRect {
                normalizedRect = adjusted
                canvas.normalizedRect = adjusted
                manager?.pool.setNormalizedRect(adjusted, id: pinID, key: sourceKey)
            }
        }
        let pw = CVPixelBufferGetWidth(pixelBuffer)
        let ph = CVPixelBufferGetHeight(pixelBuffer)
        if pw > 0, ph > 0 {
            let eff = LivePinCropMath.effectiveRect(crop: normalizedRect, contentBounds: contentBounds)
            let effW = eff.w * Double(pw)
            let effH = eff.h * Double(ph)
            if effW > 0, effH > 0 {
                let actualAspect = CGFloat(effW / effH)
                lockAspect(to: actualAspect)
                // Whole-window pins sized from SCWindow.frame (e.g. 1440x812)
                // snap once to the true captured aspect (e.g. 1440x900) so the
                // live image is never stretched.
                if kind == "window", !didAlignWindowAspect {
                    didAlignWindowAspect = true
                    let curAspect = frame.width / max(1, frame.height)
                    if abs(actualAspect - curAspect) > 0.015 {
                        let newH = max(120, (frame.width / actualAspect).rounded())
                        let newFrame = NSRect(x: frame.minX, y: frame.maxY - newH, width: frame.width, height: newH)
                        setFrame(newFrame, display: true)
                        pinToolbar.reposition()
                        syncDisplaySize()
                    }
                }
            }
        }
        canvas.setFrame(pixelBuffer: pixelBuffer, surface: surface, contentBounds: contentBounds)
    }

    // MARK: Reconnect / sourceLost

    func handleStreamError() {
        guard !stopped, lifecycle == .live else { return }
        beginReconnect(attempt: 1)
    }

    private func beginReconnect(attempt: Int) {
        guard !stopped, lifecycle != .paused, attempt <= LivePinLifecycle.maxReconnectAttempts else {
            enterSourceLost()
            return
        }
        lifecycle = .reconnecting(attempt: attempt)
        syncToolbarState()
        manager?.notifyStateChange()
        let delay = LivePinLifecycle.backoffDelay(attempt: attempt)
        reconnectTask?.cancel()
        reconnectTask = Task { @MainActor [weak self] in
            try? await Task.sleep(for: .seconds(delay))
            guard let self, !Task.isCancelled, !self.stopped, self.lifecycle == .reconnecting(attempt: attempt) else { return }
            // Re-ask the pool to (re)start the shared stream; success is
            // signalled by the next presented frame flipping back to .live.
            self.manager?.poolRestart(sourceKey: self.sourceKey)
            if attempt < LivePinLifecycle.maxReconnectAttempts {
                // Optimistically schedule the next attempt; a frame arriving
                // in between cancels it via presentFrame.
                self.beginReconnect(attempt: attempt + 1)
            } else {
                self.enterSourceLost()
            }
        }
    }

    func enterSourceLost() {
        guard !stopped else { return }
        reconnectTask?.cancel(); reconnectTask = nil
        lifecycle = .sourceLost
        showLostPlaceholder()
        syncToolbarState()
        manager?.notifyStateChange()
    }

    private func showLostPlaceholder() {
        if lostView != nil { return }
        let group = manager?.pool.group(for: sourceKey)
        let frozen = group?.lastFrame
        let frozenCG = group?.lastCGImage
        let eff = LivePinCropMath.effectiveRect(
            crop: normalizedRect, contentBounds: group?.lastContentBounds ?? .full)
        let view = LivePinLostView.make(pixelBuffer: frozen, cgImage: frozenCG, normalizedRect: eff,
                                        cornerRadius: CGFloat(cornerRadius))
        view.translatesAutoresizingMaskIntoConstraints = false
        view.wantsLayer = true
        rootView.addSubview(view)
        NSLayoutConstraint.activate([
            view.leadingAnchor.constraint(equalTo: rootView.leadingAnchor),
            view.trailingAnchor.constraint(equalTo: rootView.trailingAnchor),
            view.topAnchor.constraint(equalTo: rootView.topAnchor),
            view.bottomAnchor.constraint(equalTo: rootView.bottomAnchor),
        ])
        let text = chinese ? "来源已关闭\n原窗口可能已关闭或显示器已断开" : "Source closed\nThe window may have closed or the display disconnected."
        if let label = view.subviews.compactMap({ $0 as? NSTextField }).first {
            label.stringValue = text
        } else {
            view.setMessage(text)
        }
        lostView = view
        canvas.alphaValue = 0.6
    }

    func clearLostPlaceholder() {
        lostView?.removeFromSuperview()
        lostView = nil
        canvas.alphaValue = CGFloat(clampLivePinOpacity(opacity))
    }

    // MARK: NSWindowDelegate (aspect lock + toolbar/pool sync)

    nonisolated func windowWillResize(_ sender: NSWindow, to frameSize: NSSize) -> NSSize {
        MainActor.assumeIsolated {
            if locked || clickThrough { return frame.size }
            guard sourceAspectRatio > 0 else { return frameSize }
            let aspect = sourceAspectRatio
            let w = max(frameSize.width, 120)
            let h = w / aspect
            if h < 90 { return NSSize(width: 90 * aspect, height: 90) }
            return NSSize(width: w.rounded(), height: h.rounded())
        }
    }

    func windowDidMove(_ notification: Notification) {
        pinToolbar.reposition()
    }

    func windowDidResize(_ notification: Notification) {
        pinToolbar.reposition()
        syncDisplaySize()
    }

    func syncDisplaySizeAfterArrange() {
        syncDisplaySize()
    }

    private func syncDisplaySize() {
        let scale = screen?.backingScaleFactor ?? 2.0
        let size = CGSize(width: frame.width * scale, height: frame.height * scale)
        manager?.pool.setDisplaySize(size, id: pinID, key: sourceKey,
                                      adaptive: manager?.adaptiveScale ?? true)
    }

    func shutdown() {
        stopped = true
        reconnectTask?.cancel(); reconnectTask = nil
        pinToolbar.hide()
        orderOut(nil)
        close()
    }
}

// MARK: - Manager

public typealias LivePinStateChanged = @convention(c) () -> Void
public typealias LivePinFreezePin = @convention(c) (
    UnsafeRawPointer?, Int32, Int32, Double, Int32, Int32) -> Int32

@MainActor final class LivePinManager {
    static let shared = LivePinManager()

    var pool = LivePinPool.shared
    private var pins: [Int64: LivePinPanel] = [:]
    private var nextID: Int64 = 1
    var maxConcurrent = 6
    var allHidden = false
    var adaptiveScale = true
    var arrangeCorner: LivePinArrangeCorner = .topRight

    func panel(forID id: Int64) -> LivePinPanel? { pins[id] }
    func panels(for key: LivePinSourceKey) -> [LivePinPanel] {
        pins.values.filter { $0.sourceKey == key }.sorted { $0.pinID < $1.pinID }
    }

    var onStateChange: LivePinStateChanged?
    var onFreezePin: LivePinFreezePin?

    private var stateDispatchScheduled = false

    func notifyStateChange() {
        // Async, coalesced dispatch: frame callbacks never reach here, and
        // bursts collapse into one Go notification.
        guard !stateDispatchScheduled else { return }
        stateDispatchScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.stateDispatchScheduled = false
            self.onStateChange?()
        }
    }

    var count: Int { pins.count }

    func listJSON() -> String {
        let sharedStreams = Set(pins.values.map { $0.sourceKey.kind + ":" + String(describing: $0.sourceKey) }).count
        struct Entry: Encodable {
            var id: Int64
            var kind: String
            var state: String
            var fps: Int
            var opacity: Double
            var cornerRadius: Double
            var showPill: Bool
            var locked: Bool
            var clickThrough: Bool
            var followSpaces: Bool
            var paused: Bool
        }
        let entries = pins.values.sorted { $0.pinID < $1.pinID }.map { pin in
            Entry(
                id: pin.pinID, kind: pin.kind,
                state: Self.stateName(pin.lifecycle),
                fps: pin.fps.rawValue,
                opacity: clampLivePinOpacity(pin.opacity),
                cornerRadius: clampLivePinCornerRadius(pin.cornerRadius),
                showPill: pin.showPill,
                locked: pin.locked,
                clickThrough: pin.clickThrough,
                followSpaces: pin.followSpaces,
                paused: pin.lifecycle == .paused)
        }
        struct Payload: Encodable {
            var pins: [Entry]
            var sharedStreams: Int
            var count: Int
        }
        let payload = Payload(pins: entries, sharedStreams: sharedStreams, count: entries.count)
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.withoutEscapingSlashes, .sortedKeys]
        guard let data = try? encoder.encode(payload), let json = String(data: data, encoding: .utf8) else {
            return "{\"pins\":[],\"sharedStreams\":0,\"count\":0}"
        }
        return json
    }

    static func stateName(_ lifecycle: LivePinLifecycle) -> String {
        switch lifecycle {
        case .live: return "live"
        case .paused: return "paused"
        case .reconnecting(let attempt): return "reconnecting(\(attempt))"
        case .sourceLost: return "sourceLost"
        }
    }

    @discardableResult
    func create(request: LivePinCreateRequest) -> (id: Int64, error: String?) {
        guard let resolved = request.resolvedSourceKey() else {
            return (0, "live-pin: invalid source")
        }
        let sourceKey = resolved.key
        var effectiveRequest = request
        if resolved.isFixedSpace {
            // SLSHWCaptureWindowListInRect already crops directly to the
            // target rect, so the panel displays the full captured image.
            effectiveRequest.cropX = 0
            effectiveRequest.cropY = 0
            effectiveRequest.cropW = 1
            effectiveRequest.cropH = 1
        }
        let limit = clampLivePinMaxConcurrent(effectiveRequest.maxConcurrent ?? maxConcurrent)
        guard pins.count < limit else {
            return (0, "live-pin: concurrent limit reached")
        }
        if !CGPreflightScreenCaptureAccess() {
            return (0, "live-pin: screen recording permission required")
        }
        let id = nextID
        nextID += 1
        let panel = LivePinPanel(id: id, request: effectiveRequest, sourceKey: sourceKey)
        panel.manager = self
        pins[id] = panel

        if let adaptive = effectiveRequest.adaptiveScale { adaptiveScale = adaptive }
        let backing = panel.screen?.backingScaleFactor ?? 2.0
        let consumer = LivePinConsumer(
            id: id, normalizedRect: effectiveRequest.normalizedRect,
            fps: LivePinFPS.valid(effectiveRequest.fps ?? 15) ? LivePinFPS(rawValue: effectiveRequest.fps ?? 15)! : .fps15,
            displayPhysicalSize: CGSize(
                width: max(160, effectiveRequest.pinWidth ?? 480) * backing,
                height: max(120, effectiveRequest.pinHeight ?? 300) * backing))
        pool.addConsumer(consumer, key: sourceKey, suppressOcclusion: effectiveRequest.l2Occlusion ?? false)
        wireSharedStreamFanOut(for: sourceKey)

        if allHidden {
            panel.hiddenByToggle = true
            panel.orderOut(nil)
        } else {
            panel.orderFrontRegardless()
        }
        notifyStateChange()
        return (id, nil)
    }

    func closePin(_ id: Int64) {
        guard let panel = pins[id] else { return }
        pins[id] = nil
        pool.removeConsumer(id: id, key: panel.sourceKey)
        panel.shutdown()
        notifyStateChange()
    }

    func closeAll() {
        let all = Array(pins.values)
        pins.removeAll()
        for panel in all {
            pool.removeConsumer(id: panel.pinID, key: panel.sourceKey)
            panel.shutdown()
        }
        LivePinOcclusionGuard.shared.releaseAll()
        notifyStateChange()
    }

    func update(id: Int64, patch: LivePinUpdatePatch) -> Bool {
        guard let panel = pins[id] else { return false }
        if let paused = patch.paused { panel.setPaused(paused) }
        if let fpsRaw = patch.fps, LivePinFPS.valid(fpsRaw) {
            panel.setFPS(LivePinFPS(rawValue: fpsRaw)!)
        }
        if let opacity = patch.opacity { panel.setOpacity(opacity) }
        if let radius = patch.cornerRadius { panel.setCornerRadius(radius) }
        if let showPill = patch.showPill { panel.setShowPill(showPill) }
        if let locked = patch.locked { panel.setLocked(locked) }
        if let through = patch.clickThrough { panel.setClickThrough(through) }
        if let top = patch.alwaysOnTop { panel.setAlwaysOnTop(top) }
        if let follow = patch.followSpaces { panel.setFollowSpaces(follow) }
        if patch.locate == true { panel.locate() }
        if patch.jumpToSource == true { panel.jumpToSource() }
        if patch.freeze == true { freeze(id) }
        return true
    }

    func setAllHidden(_ hidden: Bool) {
        allHidden = hidden
        for panel in pins.values {
            panel.hiddenByToggle = hidden
            panel.pinToolbar.hide()
            if hidden {
                panel.orderOut(nil)
            } else {
                panel.orderFrontRegardless()
            }
        }
        notifyStateChange()
    }

    func setAllPaused(_ paused: Bool) {
        for panel in pins.values { panel.setPaused(paused) }
        notifyStateChange()
    }

    func resetClickThrough() {
        for panel in pins.values { panel.setClickThrough(false) }
        notifyStateChange()
    }

    /// Pack visible, unlocked pins from the configured corner on the target screen.
    func arrangeAll(on screen: NSScreen? = nil) {
        let unlocked = pins.values
            .filter { !$0.stopped && !$0.hiddenByToggle && !$0.locked }
            .sorted { $0.pinID < $1.pinID }
        guard !unlocked.isEmpty else { return }
        let targetScreen = screen ?? unlocked.first?.screen ?? NSScreen.main ?? NSScreen.screens.first
        guard let visibleFrame = targetScreen?.visibleFrame else { return }
        let items = unlocked.map { panel in
            LivePinLayoutItem(
                id: panel.pinID,
                size: panel.frame.size,
                aspect: panel.sourceAspectRatio > 0 ? panel.sourceAspectRatio : (panel.frame.width / max(1, panel.frame.height)))
        }
        let rects = LivePinAutoLayout.arrange(items: items, in: visibleFrame, corner: arrangeCorner)
        for panel in unlocked {
            guard let target = rects[panel.pinID] else { continue }
            panel.setFrame(target, display: true, animate: true)
            panel.pinToolbar.reposition()
            panel.syncDisplaySizeAfterArrange()
        }
    }

    func freeze(_ id: Int64) {
        guard let panel = pins[id],
              let snapshot = pool.snapshot(for: panel.sourceKey, normalizedRect: panel.normalizedRect),
              let buffer = snapshot.buffer else { return }
        let cgFrame = panel.cgTopLeftFrame()
        let originX = Int32(cgFrame.minX.rounded())
        let originY = Int32(cgFrame.minY.rounded())
        _ = onFreezePin?(buffer, snapshot.width, snapshot.height,
                         Double(panel.screen?.backingScaleFactor ?? 2.0), originX, originY)
        // Swift owns the temporary RGBA buffer; release after the callback.
        free(buffer)
    }

    /// Unified per-source fan-out: frames and stream errors go to EVERY
    /// panel sharing the source, so closing one pin never starves the rest.
    /// Wiring is idempotent — re-calling replaces nothing but re-asserts the
    /// single manager-owned handlers.
    func wireSharedStreamFanOut(for key: LivePinSourceKey) {
        guard let group = pool.group(for: key) else { return }
        // onFrame runs on the frame queue: capture only the key and hop to
        // main BEFORE touching MainActor-isolated manager/panel state.
        group.onFrame = { [weak self, weak group] buffer, surface, contentBounds in
            let actualFrame = group?.actualWindowFrame
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                for panel in self.panels(for: key) where panel.acceptsFrames {
                    panel.presentFrame(buffer, surface: surface,
                                       contentBounds: contentBounds,
                                       actualWindowFrame: actualFrame)
                }
            }
        }
        group.onActualLogicalSize = { [weak self] logicalSize in
            DispatchQueue.main.async { [weak self] in
                self?.pool.updateSourceLogicalSize(logicalSize, for: key)
            }
        }
        group.onCGImage = { [weak self] image in
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                for panel in self.panels(for: key) where panel.acceptsFrames {
                    panel.presentCGImage(image)
                }
            }
        }
        group.onStreamError = { [weak self] in
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                if case .space = key {
                    // Single-window backing closed or lost: fall back cleanly
                    // to fixed-Space composite capture instead of losing the pin.
                    self.pool.fallbackSpaceToComposite(for: key)
                    return
                }
                for panel in self.panels(for: key) {
                    panel.handleStreamError()
                }
            }
        }
    }

    /// Test seam: builds a panel without touching ScreenCaptureKit.
    func makePanel(request: LivePinCreateRequest, sourceKey: LivePinSourceKey) -> LivePinPanel {
        let id = nextID
        nextID += 1
        let panel = LivePinPanel(id: id, request: request, sourceKey: sourceKey)
        panel.manager = self
        pins[id] = panel
        return panel
    }

    func poolRestart(sourceKey: LivePinSourceKey) {
        // Reconciling is enough: the pool restarts streams whose consumers
        // are active. Re-add is a no-op for membership; force a reconcile
        // by toggling through the pool API surface.
        guard let group = pool.group(for: sourceKey) else { return }
        for consumer in group.core.consumers.values where !consumer.paused {
            pool.setPaused(false, id: consumer.id, key: sourceKey)
        }
    }
}


// MARK: - Auto-arrange layout engine (pure, unit-testable)

struct LivePinLayoutItem {
    var id: Int64
    var size: CGSize
    var aspect: CGFloat
}

enum LivePinArrangeCorner: String, CaseIterable {
    case topLeft, topRight, bottomLeft, bottomRight

    var fromLeft: Bool { self == .topLeft || self == .bottomLeft }
    var fromTop: Bool { self == .topLeft || self == .topRight }
}

enum LivePinAutoLayout {
    /// Fill each column away from the chosen corner, then wrap toward the opposite edge.
    static func arrange(
        items: [LivePinLayoutItem],
        in visibleFrame: CGRect,
        corner: LivePinArrangeCorner = .topRight,
        margin: CGFloat = 16,
        gap: CGFloat = 12
    ) -> [Int64: CGRect] {
        guard !items.isEmpty, visibleFrame.width > margin * 2, visibleFrame.height > margin * 2 else {
            return [:]
        }
        let availW = visibleFrame.width - margin * 2
        let availH = visibleFrame.height - margin * 2
        // Target column count: 1 column for up to 3 pins, 2 columns for 4-6, etc.
        let cols = max(1, Int(ceil(Double(items.count) / 3.0)))
        let rowsPerCol = Int(ceil(Double(items.count) / Double(cols)))

        let maxColW = min(460, floor((availW - CGFloat(cols - 1) * gap) / CGFloat(cols)))
        let maxSlotH = floor((availH - CGFloat(rowsPerCol - 1) * gap) / CGFloat(rowsPerCol))
        guard maxColW >= 1, maxSlotH >= 1 else { return [:] }

        // Compute aspect-preserving target sizes capped by each slot.
        let sizes: [(Int64, CGSize)] = items.map { item in
            let aspect = item.aspect > 0 ? item.aspect : max(0.25, item.size.width / max(1, item.size.height))
            let w = min(max(160, item.size.width, 90 * aspect), maxColW, maxSlotH * aspect)
            return (item.id, CGSize(width: max(1, w.rounded()), height: max(1, (w / aspect).rounded())))
        }

        // Measure offsets from the screen edges, including for displays with negative origins.
        var result: [Int64: CGRect] = [:]
        var offsetX = margin
        var idx = 0
        while idx < sizes.count {
            let sliceEnd = min(idx + rowsPerCol, sizes.count)
            let colItems = sizes[idx..<sliceEnd]
            let colWidth = colItems.map(\.1.width).max() ?? maxColW
            var offsetY = margin
            for (id, sz) in colItems {
                let x = corner.fromLeft ? visibleFrame.minX + offsetX : visibleFrame.maxX - offsetX - sz.width
                let y = corner.fromTop ? visibleFrame.maxY - offsetY - sz.height : visibleFrame.minY + offsetY
                result[id] = CGRect(x: x.rounded(), y: y.rounded(), width: sz.width, height: sz.height)
                offsetY += sz.height + gap
            }
            offsetX += colWidth + gap
            idx = sliceEnd
        }
        return result
    }
}
