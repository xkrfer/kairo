import AppKit
import Foundation
import Testing
@testable import KairoNative

// MARK: - FPS arbitration / shared dedupe / all-paused stop

@Test func livePinPoolArbitratesMaxFPS() {
    var core = LivePinPoolCore()
    let a = LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps5)
    let b = LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps30)
    core.add(a)
    core.add(b)
    #expect(core.effectiveFPS == .fps30)
    #expect(core.shouldRunStream)
}

@Test func livePinPoolAllPausedStopsStream() {
    var core = LivePinPoolCore()
    let a = LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps15, paused: true)
    let b = LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps60, paused: true)
    core.add(a)
    core.add(b)
    #expect(core.effectiveFPS == nil)
    #expect(!core.shouldRunStream)
    a.paused = false
    #expect(core.effectiveFPS == .fps15)
    #expect(core.shouldRunStream)
}

@Test func livePinPoolSameSourceSharesOneCore() {
    var core = LivePinPoolCore()
    core.add(LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps15))
    #expect(core.consumers.count == 1)
    core.add(LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps15))
    #expect(core.consumers.count == 2)
    // Pausing one keeps the shared stream alive for the other.
    core.consumers[1]?.paused = true
    #expect(core.shouldRunStream)
    core.consumers[2]?.paused = true
    #expect(!core.shouldRunStream)
    core.remove(id: 1)
    core.remove(id: 2)
    #expect(core.consumers.isEmpty)
}

@Test func livePinAdaptiveSizeCapsBySourceAndDisplay() {
    var core = LivePinPoolCore()
    core.adaptiveScale = true
    core.sourceWidth = 1920
    core.sourceHeight = 1080
    let a = LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps15,
                            displayPhysicalSize: CGSize(width: 480, height: 300))
    let b = LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps30,
                            displayPhysicalSize: CGSize(width: 960, height: 600))
    core.add(a)
    core.add(b)
    let size = core.adaptiveSize()
    // Uniform aspect-preserving scale: max(960/1920, 600/1080) = 600/1080 -> 1067x600
    #expect(size?.width == 1067)
    #expect(size?.height == 600)
    // Oversized displays cap at source dimensions.
    b.displayPhysicalSize = CGSize(width: 4000, height: 3000)
    #expect(core.adaptiveSize()?.width == 1920)
    #expect(core.adaptiveSize()?.height == 1080)
    // Disabled adaptive scaling yields no resize.
    core.adaptiveScale = false
    #expect(core.adaptiveSize() == nil)
}

// MARK: - Canvas crop + opacity clamping

@Test func livePinCropNormalizationClamps() {
    func approx(_ a: LivePinNormalizedRect, _ b: LivePinNormalizedRect) -> Bool {
        let e = 1e-9
        return abs(a.x - b.x) < e && abs(a.y - b.y) < e && abs(a.w - b.w) < e && abs(a.h - b.h) < e
    }
    #expect(approx(LivePinNormalizedRect(x: -0.5, y: -0.5, w: 0.5, h: 0.5).clamped(),
                   LivePinNormalizedRect(x: 0, y: 0, w: 0.5, h: 0.5)))
    #expect(approx(LivePinNormalizedRect(x: 0.8, y: 0.8, w: 0.5, h: 0.5).clamped(),
                   LivePinNormalizedRect(x: 0.8, y: 0.8, w: 0.2, h: 0.2)))
    #expect(LivePinNormalizedRect(x: 0.1, y: 0.1, w: 0, h: 0.5).clamped() == .full)
    #expect(approx(LivePinCanvasMath.normalized(
        pixelRect: CGRect(x: 100, y: 50, width: 200, height: 100),
        sourceWidth: 1000, sourceHeight: 500),
        LivePinNormalizedRect(x: 0.1, y: 0.1, w: 0.2, h: 0.2)))
}

@Test func livePinOpacityClamps() {
    #expect(clampLivePinOpacity(0.0) == 0.15)
    #expect(clampLivePinOpacity(0.5) == 0.5)
    #expect(clampLivePinOpacity(2.0) == 1.0)
    #expect(clampLivePinCornerRadius(-5) == 0)
    #expect(clampLivePinCornerRadius(10) == 10)
    #expect(clampLivePinCornerRadius(99) == 24)
    #expect(clampLivePinMaxConcurrent(0) == 1)
    #expect(clampLivePinMaxConcurrent(99) == 12)
}

@MainActor @Test func livePinCanvasOpacityOnlyTouchesVideoView() throws {
    let canvas = LivePinCanvasView(frame: NSRect(x: 0, y: 0, width: 200, height: 120))
    canvas.contentOpacity = 0.01
    #expect(canvas.contentOpacity == 0.15)
    #expect(canvas.alphaValue == 0.15)
    canvas.contentOpacity = 0.5
    #expect(canvas.contentOpacity == 0.5)
    canvas.contentOpacity = 2.0
    #expect(canvas.contentOpacity == 1.0)
    #expect(canvas.alphaValue == 1.0)
}

// MARK: - Toolbar state

@MainActor @Test func livePinToolbarStatePillAndTransitions() {
    var state = LivePinToolbarState(fps: .fps30, opacity: 0.5)
    #expect(state.pillText == "LIVE")
    #expect(state.dotIsGreen)
    state.paused = true
    #expect(state.pillText == "已暂停")
    #expect(!state.dotIsGreen)
    state.paused = false
    state.reconnectingAttempt = 2
    #expect(state.pillText == "重连中 (2/3)")
    state.reconnectingAttempt = 0
    state.sourceLost = true
    #expect(state.pillText == "来源已关闭")
    state.chinese = false
    state.paused = true
    #expect(state.pillText == "Source closed")

    let toolbar = LivePinToolbar()
    // NSTrackingArea dispatches via ObjC selectors: NSResponder inheritance
    // must make both handlers respond (NSObject alone would not).
    #expect(toolbar.responds(to: #selector(NSResponder.mouseEntered(with:))))
    #expect(toolbar.responds(to: #selector(NSResponder.mouseExited(with:))))
    #expect(toolbar.state.autoHide)
    #expect(LivePinToolbar.height == 40)
    #expect(LivePinToolbar.gap == 8)
    #expect(LivePinToolbar.hideDelay == 0.240)
    // Live state machine: reconnect cap.
    #expect(LivePinLifecycle.maxReconnectAttempts == 3)
    #expect(LivePinLifecycle.backoffDelay(attempt: 1) == 0.5)
    #expect(LivePinLifecycle.backoffDelay(attempt: 2) == 1.5)
    #expect(LivePinLifecycle.backoffDelay(attempt: 3) == 3.0)
}

/// Rebuild-through-state tracking survival (P0 #2): rebuild() replaces
/// panel.contentView, so the tracking area must be re-installed on the new
/// surface or hover-hide breaks after the first state change.
@MainActor @Test func livePinToolbarTrackingSurvivesRebuild() throws {
    let manager = LivePinManager()
    var request = LivePinCreateRequest(kind: "window", windowID: 999)
    request.pinWidth = 320; request.pinHeight = 200
    let panel = manager.makePanel(request: request, sourceKey: .window(999))
    defer { manager.closePin(panel.pinID) }

    panel.pinToolbar.show(anchor: panel)
    #expect(!(panel.pinToolbar.panel.contentView?.trackingAreas.isEmpty ?? true),
            "tracking area missing after first show")

    // State change triggers rebuildIfNeeded -> rebuild (new contentView).
    panel.pinToolbar.state.paused = true
    #expect(!(panel.pinToolbar.panel.contentView?.trackingAreas.isEmpty ?? true),
            "tracking area lost after rebuild")
}

// MARK: - C-ABI exports / invalid JSON / limit

@Test func livePinCapabilitiesAndListAreFreed() throws {
    let caps = kairo_live_pin_capabilities_json()
    #expect(caps != nil)
    if let caps {
        let text = String(cString: caps)
        #expect(text.contains("\"l1\":true"))
        let wantSpace = LivePinSkyLight.shared.supportsSpaceCapture ? "true" : "false"
        let wantOcc = LivePinSkyLight.shared.supportsOcclusionSuppression ? "true" : "false"
        #expect(text.contains("\"l2Space\":\(wantSpace)"))
        #expect(text.contains("\"l2Occlusion\":\(wantOcc)"))
    }
    kairo_free_string(caps)

    let list = kairo_live_pin_list_json()
    #expect(list != nil)
    if let list {
        let text = String(cString: list)
        #expect(text.contains("\"pins\""))
        #expect(text.contains("\"sharedStreams\""))
    }
    kairo_free_string(list)
}

@Test func livePinCreateRejectsInvalidJSONAndNil() {
    var error: UnsafeMutablePointer<CChar>?
    let bad = "not-json".withCString { kairo_live_pin_create($0, &error) }
    #expect(bad == 0)
    if let error {
        #expect(String(cString: error).contains("live-pin"))
        kairo_free_string(error)
    }
    #expect(kairo_live_pin_create(nil, nil) == 0)
    // Unknown kind / zero IDs are rejected before any panel is created.
    let unknown = #"{"kind":"hologram","windowID":1}"#.withCString { kairo_live_pin_create($0, nil) }
    #expect(unknown == 0)
    let zeroWindow = #"{"kind":"window"}"#.withCString { kairo_live_pin_create($0, nil) }
    #expect(zeroWindow == 0)
}

@Test func livePinUpdateCloseRejectInvalidIDs() {
    #expect(kairo_live_pin_update(0, nil) == -1)
    #expect(kairo_live_pin_update(999_999, "{}".withCString { $0 }) == -1)
    #expect(kairo_live_pin_close(0) == -1)
    kairo_live_pin_set_callbacks(nil, nil)
    kairo_live_pin_set_all_hidden(0)
    kairo_live_pin_set_all_paused(0)
    kairo_live_pin_close_all()
}

func makeSolidPixelBuffer(width: Int, height: Int, byte: UInt8 = 200) -> CVPixelBuffer {
    var buffer: CVPixelBuffer?
    let attrs: [String: Any] = [
        kCVPixelBufferIOSurfacePropertiesKey as String: [:],
        kCVPixelBufferCGImageCompatibilityKey as String: true,
    ]
    let status = CVPixelBufferCreate(kCFAllocatorDefault, width, height,
                                     kCVPixelFormatType_32BGRA, attrs as CFDictionary, &buffer)
    precondition(status == noErr && buffer != nil, "pixel buffer create failed")
    let buf = buffer!
    CVPixelBufferLockBaseAddress(buf, [])
    let base = CVPixelBufferGetBaseAddressOfPlane(buf, 0)!.assumingMemoryBound(to: UInt8.self)
    let row = CVPixelBufferGetBytesPerRow(buf)
    for y in 0..<height {
        for x in 0..<width * 4 {
            base[y * row + x] = byte
        }
    }
    CVPixelBufferUnlockBaseAddress(buf, [])
    return buf
}

func pumpMainRunloop(seconds: TimeInterval) {
    let deadline = Date().addingTimeInterval(seconds)
    while Date() < deadline {
        RunLoop.main.run(mode: .default, before: Date().addingTimeInterval(0.02))
    }
}

/// Swift Testing owns the main runloop during @MainActor tests, so
/// DispatchQueue.main blocks enqueued from the frame path only drain when
/// the test yields. Poll with cooperative sleeps instead of runloop pumps.
@MainActor func expectEventually(timeout: TimeInterval = 10, _ condition: @MainActor () -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + .seconds(timeout)
    while ContinuousClock.now < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(25))
    }
    return condition()
}

// MARK: - Real regression: shared-stream fan-out (P0 #1)

@MainActor @Test func livePinSharedStreamFansOutToBothPanelsAndSurvivesClose() async throws {
    let manager = LivePinManager()
    manager.pool = LivePinPool()
    let pool = manager.pool
    let key = LivePinSourceKey.window(424242)
    var request = LivePinCreateRequest(kind: "window_region", windowID: 424242)
    request.cropX = 0; request.cropY = 0; request.cropW = 1; request.cropH = 1
    request.pinWidth = 480; request.pinHeight = 300

    let first = manager.makePanel(request: request, sourceKey: key)
    let second = manager.makePanel(request: request, sourceKey: key)
    defer {
        manager.closePin(first.pinID)
        manager.closePin(second.pinID)
    }
    pool.addConsumer(LivePinConsumer(id: first.pinID, normalizedRect: .full, fps: .fps15), key: key)
    pool.addConsumer(LivePinConsumer(id: second.pinID, normalizedRect: .full, fps: .fps15), key: key)
    manager.wireSharedStreamFanOut(for: key)

    let group = try #require(pool.group(for: key))
    #expect(group.onFrame != nil, "fan-out handler not wired")
    let frame = makeSolidPixelBuffer(width: 64, height: 48)
    group.deliverFrameForTest(frame)
    let gotFirst = await expectEventually { first.canvas.presentedFrames >= 1 }
    let gotSecond = await expectEventually { second.canvas.presentedFrames >= 1 }
    #expect(gotFirst, "first panel got no frame")
    #expect(gotSecond, "second panel got no frame (fan-out broken)")

    let secondFramesBefore = second.canvas.presentedFrames
    manager.closePin(first.pinID)
    group.deliverFrameForTest(frame)
    let survived = await expectEventually { second.canvas.presentedFrames > secondFramesBefore }
    #expect(survived, "closing one panel starved the surviving panel")
}

// MARK: - Real regression: cropped freeze export (P0 #2)

/// Builds a BGRA buffer filled blue (B=255,G=0,R=0) with the top-left
/// quadrant [0..<w/2, 0..<h/2] painted pure red (B=0,G=0,R=255), so a
/// cropped export can be color-checked pixel-by-pixel.
func makeQuadrantPixelBuffer(width: Int, height: Int) -> CVPixelBuffer {
    var buffer: CVPixelBuffer?
    let attrs: [String: Any] = [
        kCVPixelBufferIOSurfacePropertiesKey as String: [:],
        kCVPixelBufferCGImageCompatibilityKey as String: true,
    ]
    let status = CVPixelBufferCreate(kCFAllocatorDefault, width, height,
                                     kCVPixelFormatType_32BGRA, attrs as CFDictionary, &buffer)
    precondition(status == noErr && buffer != nil, "pixel buffer create failed")
    let buf = buffer!
    CVPixelBufferLockBaseAddress(buf, [])
    let base = CVPixelBufferGetBaseAddressOfPlane(buf, 0)!.assumingMemoryBound(to: UInt8.self)
    let row = CVPixelBufferGetBytesPerRow(buf)
    for y in 0..<height {
        for x in 0..<width {
            let off = y * row + x * 4 // BGRA byte order
            if x < width / 2 && y < height / 2 {
                base[off] = 0; base[off + 1] = 0; base[off + 2] = 255; base[off + 3] = 255 // red
            } else {
                base[off] = 255; base[off + 1] = 0; base[off + 2] = 0; base[off + 3] = 255 // blue
            }
        }
    }
    CVPixelBufferUnlockBaseAddress(buf, [])
    return buf
}

@Test func livePinRGBAExportsOnlyCroppedRegion() throws {
    // Top-left quadrant red, rest blue. Cropping the full top-left half
    // (x 0...0.5, y 0...0.5) must yield red pixels at the center — the
    // offset-origin bug would export zeros or the blue region instead.
    let frame = makeQuadrantPixelBuffer(width: 200, height: 160)
    let crop = LivePinNormalizedRect(x: 0, y: 0, w: 0.5, h: 0.5)
    let size = try #require(livePinCroppedPixelSize(sourceWidth: 200, sourceHeight: 160, normalizedRect: crop))
    #expect(size.width == 100 && size.height == 80)

    let cropped = try #require(livePinRGBA(from: frame, normalizedRect: crop))
    #expect(cropped.width == 100 && cropped.height == 80)
    #expect(cropped.buffer != nil)
    if let croppedBuffer = cropped.buffer {
        let pixels = croppedBuffer.assumingMemoryBound(to: UInt8.self)
        let centerX = Int(cropped.width) / 2
        let centerY = Int(cropped.height) / 2
        let off = (centerY * Int(cropped.width) + centerX) * 4 // RGBA order
        let r = pixels[off], g = pixels[off + 1], b = pixels[off + 2], a = pixels[off + 3]
        #expect(r > 200 && g < 60 && b < 60 && a > 200,
                "center pixel = RGBA(\(r),\(g),\(b),\(a)), want red quadrant")
        free(croppedBuffer)
    }

    let full = try #require(livePinRGBA(from: frame))
    #expect(full.width == 200 && full.height == 160)
    if let fullBuffer = full.buffer { free(fullBuffer) }

    // CALayer.contentsRect uses bottom-left origin on SCStream IOSurfaces
    // (empirically verified), so top-left half (y 0...0.5) maps to minY 0.5.
    let contentsRect = LivePinCropMath.flippedContentsRect(crop)
    #expect(abs(contentsRect.minY - 0.5) < 1e-9 && abs(contentsRect.height - 0.5) < 1e-9)

    // Effective crop composes user crop into SCStreamFrameInfo.contentRect
    // (e.g. Chrome on a secondary display where actual pixels fill 91.85% of width).
    let contentBounds = LivePinNormalizedRect(x: 0, y: 0, w: 0.9185, h: 1.0)
    let eff = LivePinCropMath.effectiveRect(
        crop: LivePinNormalizedRect(x: 0.25, y: 0.5, w: 0.5, h: 0.5),
        contentBounds: contentBounds)
    #expect(abs(eff.x - 0.25 * 0.9185) < 1e-9)
    #expect(abs(eff.w - 0.5 * 0.9185) < 1e-9)
    #expect(abs(eff.y - 0.5) < 1e-9)
    #expect(abs(eff.h - 0.5) < 1e-9)
}

// MARK: - Real regression: opacity isolation + live pill (P0 #4)

@MainActor @Test func livePinPanelOpacityNeverFadesPillAndPillTracksState() throws {
    let manager = LivePinManager()
    var request = LivePinCreateRequest(kind: "window", windowID: 777)
    request.pinWidth = 480; request.pinHeight = 300; request.opacity = 1.0
    let panel = manager.makePanel(request: request, sourceKey: .window(777))
    defer { manager.closePin(panel.pinID) }

    panel.setOpacity(0.5)
    #expect(panel.rootView.alphaValue == 1.0)
    #expect(panel.pinToolbar.pill?.alphaValue == 1.0)
    #expect(panel.canvas.alphaValue == 0.5)
    #expect(panel.canvas.contentOpacity == 0.5)

    #expect(panel.pinToolbar.pillLabelText == "LIVE")
    panel.setPaused(true)
    #expect(panel.pinToolbar.pillLabelText == "已暂停")
    #expect(panel.pinToolbar.pillTextField?.stringValue == "已暂停")
    panel.setPaused(false)
    panel.setFPS(.fps30)
    #expect(panel.pinToolbar.pillFPSLabelText == "30fps")
    #expect(panel.pinToolbar.pillTextField?.stringValue == "LIVE")
    let dotColor = panel.pinToolbar.pillDot?.layer?.backgroundColor
    #expect(dotColor != nil)
}

// MARK: - Real regression: lifecycle state machine on a real panel (P2 #11)

@MainActor @Test func livePinPanelReconnectCapAndManualPauseCancel() async throws {
    let manager = LivePinManager()
    var request = LivePinCreateRequest(kind: "window", windowID: 888)
    request.pinWidth = 320; request.pinHeight = 200
    let panel = manager.makePanel(request: request, sourceKey: .window(888))
    defer { manager.closePin(panel.pinID) }

    panel.handleStreamError()
    #expect(panel.lifecycle == .reconnecting(attempt: 1))
    #expect(panel.pinToolbar.pillLabelText.contains("(1/3)"))

    panel.setPaused(true)
    #expect(panel.lifecycle == .paused)
    try? await Task.sleep(for: .seconds(1))
    #expect(panel.lifecycle == .paused, "reconnect fired after manual pause")

    panel.setPaused(false)
    panel.handleStreamError()
    #expect(panel.lifecycle == .reconnecting(attempt: 1))
    var sawAttempt2 = false
    var sawAttempt3 = false
    let watcher = Task { @MainActor in
        while panel.lifecycle != .sourceLost {
            if panel.lifecycle == .reconnecting(attempt: 2) { sawAttempt2 = true }
            if panel.lifecycle == .reconnecting(attempt: 3) { sawAttempt3 = true }
            try? await Task.sleep(for: .milliseconds(30))
        }
    }
    let reached = await expectEventually(timeout: 12) { panel.lifecycle == .sourceLost }
    watcher.cancel()
    #expect(reached)
    #expect(panel.lifecycle == .sourceLost)
    #expect(sawAttempt2 && sawAttempt3)
    #expect(panel.pinToolbar.pillLabelText == "来源已关闭")
}

// MARK: - Real regression: lifecycle state machine on a real panel (P2 #11)

@MainActor @Test func livePinPanelReconnectCapAndManualPauseCancel() throws {
    let manager = LivePinManager()
    var request = LivePinCreateRequest(kind: "window", windowID: 888)
    request.pinWidth = 320; request.pinHeight = 200
    let panel = manager.makePanel(request: request, sourceKey: .window(888))
    defer { manager.closePin(panel.pinID) }

    panel.handleStreamError()
    #expect(panel.lifecycle == .reconnecting(attempt: 1))
    #expect(panel.pinToolbar.pillLabelText.contains("(1/3)"))

    // Manual pause must cancel the pending reconnect immediately.
    panel.setPaused(true)
    #expect(panel.lifecycle == .paused)
    pumpMainRunloop(seconds: 0.7)
    #expect(panel.lifecycle == .paused, "reconnect fired after manual pause")

    // Resume, then let the real backoff chain exhaust (0.5+1.5+3s).
    panel.setPaused(false)
    panel.handleStreamError()
    var sawAttempt2 = false
    var sawAttempt3 = false
    let deadline = Date().addingTimeInterval(9)
    while Date() < deadline && panel.lifecycle != .sourceLost {
        pumpMainRunloop(seconds: 0.1)
        if panel.lifecycle == .reconnecting(attempt: 2) { sawAttempt2 = true }
        if panel.lifecycle == .reconnecting(attempt: 3) { sawAttempt3 = true }
    }
    #expect(panel.lifecycle == .sourceLost)
    #expect(sawAttempt2 && sawAttempt3)
    #expect(panel.pinToolbar.pillLabelText == "来源已关闭")
}


// MARK: - Tooltips, LIVE pill toggle, lock & auto-arrange

@MainActor @Test func livePinHiddenBadgeStillWarnsAboutStaleFrames() throws {
    let manager = LivePinManager()
    let data = Data(#"{"kind":"window","windowID":902,"showPill":false}"#.utf8)
    let request = try JSONDecoder().decode(LivePinCreateRequest.self, from: data)
    let panel = manager.makePanel(request: request, sourceKey: .window(902))
    defer { manager.closeAll() }
    let pill = try #require(panel.pinToolbar.pill)
    #expect(pill.isHidden)
    panel.setLocked(true)
    #expect(pill.isHidden)
    panel.setPaused(true)
    #expect(!pill.isHidden)
    #expect(panel.pinToolbar.pillLabelText == "已暂停")
    #expect(panel.pinToolbar.pillFPSField?.isHidden == true)
    panel.setPaused(false)
    #expect(pill.isHidden)
    panel.lifecycle = .reconnecting(attempt: 2)
    #expect(!pill.isHidden)
    panel.lifecycle = .live
    #expect(pill.isHidden)
    panel.setShowPill(true)
    #expect(!pill.isHidden)
    #expect(panel.pinToolbar.pillFPSField?.isHidden == false)
    let second = manager.makePanel(request: request, sourceKey: .window(902))
    #expect(second.pinToolbar.pill?.isHidden == true)
    second.enterSourceLost()
    #expect(second.pinToolbar.pill?.isHidden == false)
    #expect(second.pinToolbar.pillLabelText == "来源已关闭")
}

@MainActor @Test func livePinToolbarHidesJumpWithoutSourceAndHasNoClickThrough() {
    let manager = LivePinManager()
    defer { manager.closeAll() }
    let sources: [(String, LivePinSourceKey)] = [
        ("window", .window(UInt32.max)), ("window_region", .window(UInt32.max)),
        ("display", .display(1)), ("display_region", .display(1)),
        ("display_region", .space(spaceID: 1, x: 0, y: 0, w: 320, h: 200)),
    ]
    for (kind, key) in sources {
        let panel = manager.makePanel(request: LivePinCreateRequest(kind: kind), sourceKey: key)
        panel.pinToolbar.show(anchor: panel)
        let views = panel.pinToolbar.panel.contentView?.subviews.flatMap { $0.subviews } ?? []
        let tips = views.compactMap { $0.toolTip }
        #expect(!tips.contains("鼠标穿透：操作下方窗口"))
        #expect(!tips.contains("跳转并激活源窗口"))
        manager.closePin(panel.pinID)
    }
}

@MainActor @Test func livePinToolbarTooltipsAndPillToggle() throws {
    let manager = LivePinManager()
    var request = LivePinCreateRequest(kind: "window", windowID: 901)
    request.pinWidth = 420; request.pinHeight = 260
    let panel = manager.makePanel(request: request, sourceKey: .window(901))
    defer { manager.closePin(panel.pinID) }

    #expect(panel.pinToolbar.panel.allowsToolTipsWhenApplicationIsInactive)
    panel.pinToolbar.show(anchor: panel)
    // Every StudioButton and StudioMenuButton in the dock must carry a non-empty tooltip.
    let buttons = panel.pinToolbar.panel.contentView?.subviews.flatMap { $0.subviews } ?? []
    let toolButtons = buttons.compactMap { $0 as? NSButton }
    #expect(toolButtons.count >= 9)
    for btn in toolButtons {
        #expect(!(btn.toolTip ?? "").isEmpty, "button \(btn.title) missing tooltip")
    }
    // Instant tooltip shows and hides cleanly.
    if let first = toolButtons.first {
        panel.pinToolbar.tooltip.showNow(text: "测试提示", anchor: first, hostWindow: panel.pinToolbar.panel)
        #expect(panel.pinToolbar.tooltip.currentText == "测试提示")
        panel.pinToolbar.tooltip.hide()
        #expect(panel.pinToolbar.tooltip.currentText.isEmpty)
    }

    // LIVE pill toggle hides and restores the top-left badge.
    #expect(panel.pinToolbar.pill?.isHidden == false)
    panel.setShowPill(false)
    #expect(panel.showPill == false)
    #expect(panel.pinToolbar.pill?.isHidden == true)
    panel.setShowPill(true)
    #expect(panel.pinToolbar.pill?.isHidden == false)
}

@MainActor @Test func livePinLockPreventsMoveAndResizeAndSkipsAutoArrange() throws {
    let manager = LivePinManager()
    var req1 = LivePinCreateRequest(kind: "window", windowID: 902)
    req1.pinX = 50; req1.pinY = 50; req1.pinWidth = 320; req1.pinHeight = 200
    let p1 = manager.makePanel(request: req1, sourceKey: .window(902))
    var req2 = LivePinCreateRequest(kind: "window", windowID: 903)
    req2.pinX = 80; req2.pinY = 80; req2.pinWidth = 320; req2.pinHeight = 200
    let p2 = manager.makePanel(request: req2, sourceKey: .window(903))
    defer { manager.closePin(p1.pinID); manager.closePin(p2.pinID) }

    p1.setLocked(true)
    #expect(!p1.isMovable)
    #expect(!p1.isMovableByWindowBackground)
    #expect(!p1.styleMask.contains(.resizable))
    let fixed = p1.frame.size
    #expect(p1.windowWillResize(p1, to: NSSize(width: 600, height: 400)) == fixed)
    #expect(p1.pinToolbar.pillLabelText.contains("已锁定"))

    // Auto-arrange must leave locked p1 completely untouched while tiling p2.
    let p1Before = p1.frame
    manager.arrangeAll()
    #expect(p1.frame == p1Before)

    p1.setLocked(false)
    #expect(p1.isMovable && p1.isMovableByWindowBackground)
    #expect(p1.styleMask.contains(.resizable))
}

@MainActor @Test func livePinArrangeCornerBridgeUpdatesSharedPreference() {
    let manager = LivePinManager.shared
    let original = manager.arrangeCorner
    defer { manager.arrangeCorner = original }
    for corner in LivePinArrangeCorner.allCases {
        corner.rawValue.withCString { kairo_live_pin_set_arrange_corner($0) }
        #expect(manager.arrangeCorner == corner)
    }
    "invalid".withCString { kairo_live_pin_set_arrange_corner($0) }
    #expect(manager.arrangeCorner == .topRight)
}

@Test func livePinAutoLayoutMirrorsOnSecondaryScreen() throws {
    let visible = CGRect(x: -1280, y: -300, width: 1280, height: 800)
    for count in [1, 4, 12] {
        let items = (1...count).map { index in
            LivePinLayoutItem(id: Int64(index), size: CGSize(width: 420, height: 200),
                              aspect: index.isMultiple(of: 2) ? 0.5 : 2)
        }
        let baseline = LivePinAutoLayout.arrange(items: items, in: visible)
        let first = try #require(baseline[1])
        #expect(first.maxX == visible.maxX - 16)
        #expect(first.maxY == visible.maxY - 16)
        for corner in LivePinArrangeCorner.allCases {
            let rects = LivePinAutoLayout.arrange(items: items, in: visible, corner: corner)
            var placed: [CGRect] = []
            for item in items {
                let rect = try #require(rects[item.id])
                let base = try #require(baseline[item.id])
                let left = corner == .topLeft || corner == .bottomLeft
                let bottom = corner == .bottomLeft || corner == .bottomRight
                #expect(rect.minX == (left ? 2 * visible.midX - base.maxX : base.minX))
                #expect(rect.minY == (bottom ? 2 * visible.midY - base.maxY : base.minY))
                #expect(rect.size == base.size)
                #expect(visible.contains(rect))
                #expect(abs(rect.width / rect.height - item.aspect) < 0.02)
                #expect(placed.allSatisfy { !$0.intersects(rect) })
                placed.append(rect)
            }
        }
    }
}

@Test func livePinAutoLayoutTilesWithoutOverlapAndPreservesAspect() throws {
    let visible = CGRect(x: 0, y: 40, width: 1440, height: 860)
    let items = [
        LivePinLayoutItem(id: 1, size: CGSize(width: 480, height: 300), aspect: 16.0 / 10.0),
        LivePinLayoutItem(id: 2, size: CGSize(width: 480, height: 270), aspect: 16.0 / 9.0),
        LivePinLayoutItem(id: 3, size: CGSize(width: 400, height: 400), aspect: 1.0),
        LivePinLayoutItem(id: 4, size: CGSize(width: 480, height: 300), aspect: 16.0 / 10.0),
    ]
    let rects = LivePinAutoLayout.arrange(items: items, in: visible)
    #expect(rects.count == 4)
    let allRects = items.compactMap { rects[$0.id] }
    for (item, r) in zip(items, allRects) {
        #expect(visible.contains(r), "rect \(r) escaped visibleFrame \(visible)")
        let ratio = r.width / r.height
        #expect(abs(ratio - item.aspect) < 0.08, "aspect drifted: \(ratio) vs \(item.aspect)")
    }
    for i in 0..<allRects.count {
        for j in (i + 1)..<allRects.count {
            #expect(!allRects[i].intersects(allRects[j]), "rects \(i) and \(j) overlap: \(allRects[i]) vs \(allRects[j])")
        }
    }
}

@Test func livePinL2SkyLightSpaceResolutionAndOcclusionRefCount() throws {
    // SkyLight runtime probe must detect Space & Occlusion on macOS 26+.
    #expect(LivePinSkyLight.shared.supportsSpaceCapture)
    #expect(LivePinSkyLight.shared.supportsOcclusionSuppression)

    // display_region with l2Space=true resolves to a fixed .space source key.
    let mainID = CGMainDisplayID()
    let req = LivePinCreateRequest(
        kind: "display_region", displayID: mainID,
        x: 100, y: 120, width: 320, height: 240,
        l2Space: true, l2Occlusion: true)
    let resolved = try #require(req.resolvedSourceKey())
    #expect(resolved.isFixedSpace)
    if case .space(let sid, let x, let y, let w, let h) = resolved.key {
        #expect(sid != 0 && x == 100 && y == 120 && w == 320 && h == 240)
    } else {
        Issue.record("expected .space key when l2Space=true, got \(resolved.key)")
    }

    // With l2Space=false it stays on L1 .display.
    var l1Req = req
    l1Req.l2Space = false
    let l1Resolved = try #require(l1Req.resolvedSourceKey())
    #expect(!l1Resolved.isFixedSpace)
    #expect(l1Resolved.key == .display(mainID))

    // Reference-counted occlusion guard acquires/releases symmetrically.
    let guardInst = LivePinOcclusionGuard()
    guardInst.spawnGuardianEnabled = false
    guardInst.acquire(windowIDs: [999991])
    guardInst.acquire(windowIDs: [999991])
    #expect(guardInst.activeWindowIDs.contains(999991))
    guardInst.release(windowIDs: [999991])
    #expect(guardInst.activeWindowIDs.contains(999991))
    guardInst.release(windowIDs: [999991])
    #expect(!guardInst.activeWindowIDs.contains(999991))
}

@MainActor @Test func livePinOcclusionSuppressionWaitsAndCancelsCleanly() async throws {
    let prevSpawn = LivePinOcclusionGuard.shared.spawnGuardianEnabled
    LivePinOcclusionGuard.shared.spawnGuardianEnabled = false
    defer { LivePinOcclusionGuard.shared.spawnGuardianEnabled = prevSpawn }

    let pool = LivePinPool()
    pool.occlusionSettleDelay = .milliseconds(80)
    let group = LivePinStreamGroup(key: .window(999992))
    group.isRunning = true
    group.suppressOcclusion = true

    // Scheduling must NOT acquire immediately (prevents freezing Chrome while
    // the fullscreen Kairo Capture overlay is still leaving WindowServer).
    pool.scheduleSuppressedWindows(for: group, desired: [999992])
    #expect(group.suppressedWindows.isEmpty)
    #expect(group.pendingSuppressedWindows == [999992])

    // Repeated ticks with the same desired set must keep the in-flight task.
    let firstTask = group.occlusionDelayTask
    pool.scheduleSuppressedWindows(for: group, desired: [999992])
    #expect(group.occlusionDelayTask != nil)
    _ = firstTask

    // Clearing desired before settle cancels without ever acquiring.
    pool.scheduleSuppressedWindows(for: group, desired: [])
    #expect(group.occlusionDelayTask == nil)
    #expect(group.pendingSuppressedWindows.isEmpty)
    try? await Task.sleep(for: .milliseconds(120))
    #expect(group.suppressedWindows.isEmpty)

    // After settle elapses on a running group, suppression is acquired and
    // then released symmetrically.
    pool.scheduleSuppressedWindows(for: group, desired: [999993])
    try? await Task.sleep(for: .milliseconds(160))
    #expect(group.suppressedWindows == [999993])
    pool.scheduleSuppressedWindows(for: group, desired: [])
    #expect(group.suppressedWindows.isEmpty)
}

@Test func livePinResolvedWindowFrameReconcilesFullscreenToolbarOffset() {
    // Normal window: captured logical size matches SCWindow.frame.
    let normal = CGRect(x: 100, y: 120, width: 1000, height: 732)
    #expect(LivePinStreamGroup.resolvedWindowFrame(
        reported: normal, capturedLogicalSize: CGSize(width: 1000, height: 732)) == normal)

    // macOS fullscreen Chrome: SCWindow.frame excludes 88pt top toolbar
    // (0, 88, 1440, 812) while SCStream captures the full 1440x900 surface.
    let fullscreen = CGRect(x: 0, y: 88, width: 1440, height: 812)
    let resolved = LivePinStreamGroup.resolvedWindowFrame(
        reported: fullscreen, capturedLogicalSize: CGSize(width: 1440, height: 900))
    #expect(resolved == CGRect(x: 0, y: 0, width: 1440, height: 900))
}

@Test func livePinRGBAFromCGImageProducesExactPixels() throws {
    let w = 40, h = 30
    var rgba = [UInt8](repeating: 0, count: w * h * 4)
    for i in stride(from: 0, to: rgba.count, by: 4) {
        rgba[i] = 12; rgba[i + 1] = 180; rgba[i + 2] = 240; rgba[i + 3] = 255
    }
    let ctx = try #require(CGContext(
        data: &rgba, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
        space: CGColorSpaceCreateDeviceRGB(),
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue))
    let cg = try #require(ctx.makeImage())
    let out = try #require(livePinRGBA(from: cg))
    defer { if let buf = out.buffer { free(buf) } }
    #expect(out.width == Int32(w) && out.height == Int32(h))
    let ptr = try #require(out.buffer).assumingMemoryBound(to: UInt8.self)
    #expect(ptr[0] == 12 && ptr[1] == 180 && ptr[2] == 240 && ptr[3] == 255)
}

// MARK: - Space-aware capture strategy, SLSHW cap & visibility/system suspension

@Test func livePinSpaceStrategyPrefersSCStreamOnSpaceAndCapsOffSpaceSLSHW() {
    // On source Space: prefer single-window SCStream, then display SCStream (never SLSHW when display fits).
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: true, coveringWindowID: 42, displayID: 1, currentMode: nil) == .windowStream(42))
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: true, coveringWindowID: nil, displayID: 1, currentMode: .windowStream(42)) == .displayStream(1))
    // Returning to source Space from off-Space SLSHW upgrades back to SCStream.
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: true, coveringWindowID: nil, displayID: 1, currentMode: .offSpaceSLSHW) == .displayStream(1))
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: true, coveringWindowID: 99, displayID: 1, currentMode: .offSpaceSLSHW) == .windowStream(99))
    // Region spanning displays (no single hosting display) falls back cleanly.
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: true, coveringWindowID: nil, displayID: nil, currentMode: nil) == .offSpaceSLSHW)

    // Off source Space: preserve single-window SCStream; switch display SCStream to off-Space SLSHW.
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: false, coveringWindowID: nil, displayID: nil, currentMode: .windowStream(42)) == .windowStream(42))
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: false, coveringWindowID: nil, displayID: nil, currentMode: .displayStream(1)) == .offSpaceSLSHW)
    #expect(LivePinSpaceStrategy.desiredMode(
        isOnSourceSpace: false, coveringWindowID: nil, displayID: nil, currentMode: nil) == .offSpaceSLSHW)

    // Off-Space SLSHW FPS must be hard-capped to prevent replayd/tccd permission storms.
    #expect(LivePinSpaceStrategy.effectiveSLSHWFPS(requested: .fps1) == 1)
    #expect(LivePinSpaceStrategy.effectiveSLSHWFPS(requested: .fps5) == 5)
    #expect(LivePinSpaceStrategy.effectiveSLSHWFPS(requested: .fps15) == LivePinSpaceStrategy.maxOffSpaceSLSHWFPS)
    #expect(LivePinSpaceStrategy.effectiveSLSHWFPS(requested: .fps30) == LivePinSpaceStrategy.maxOffSpaceSLSHWFPS)
    #expect(LivePinSpaceStrategy.effectiveSLSHWFPS(requested: .fps60) == LivePinSpaceStrategy.maxOffSpaceSLSHWFPS)
    #expect(LivePinSpaceStrategy.maxOffSpaceSLSHWFPS <= 10)
}

@Test func livePinSpaceDisplayLocalSourceRectHandlesSecondaryAndCrossDisplay() {
    let primary = CGRect(x: 0, y: 0, width: 1440, height: 900)
    #expect(LivePinSpaceStrategy.displayLocalSourceRect(
        globalRect: CGRect(x: 100, y: 120, width: 400, height: 300),
        displayBounds: primary) == CGRect(x: 100, y: 120, width: 400, height: 300))

    // Secondary display at positive X and negative Y offset.
    let rightDisplay = CGRect(x: 1440, y: -180, width: 1920, height: 1080)
    #expect(LivePinSpaceStrategy.displayLocalSourceRect(
        globalRect: CGRect(x: 1640, y: 20, width: 500, height: 400),
        displayBounds: rightDisplay) == CGRect(x: 200, y: 200, width: 500, height: 400))

    // Secondary display at negative X origin.
    let leftDisplay = CGRect(x: -1920, y: 0, width: 1920, height: 1080)
    #expect(LivePinSpaceStrategy.displayLocalSourceRect(
        globalRect: CGRect(x: -1800, y: 100, width: 300, height: 200),
        displayBounds: leftDisplay) == CGRect(x: 120, y: 100, width: 300, height: 200))

    // 1pt rounding overshoot at display border clips cleanly inside display bounds.
    #expect(LivePinSpaceStrategy.displayLocalSourceRect(
        globalRect: CGRect(x: 0, y: 0, width: 1441, height: 900),
        displayBounds: primary) == CGRect(x: 0, y: 0, width: 1440, height: 900))

    // Region straddling two displays must return nil so caller does not clip it.
    #expect(LivePinSpaceStrategy.displayLocalSourceRect(
        globalRect: CGRect(x: 1300, y: 100, width: 400, height: 300),
        displayBounds: primary) == nil)
}

@MainActor @Test func livePinHiddenAndSystemSuspensionStopStreamsPreservingManualPause() throws {
    // Pure core check: hidden and systemSuspended stop demand without altering paused.
    var core = LivePinPoolCore()
    let c1 = LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps15)
    let c2 = LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps30, paused: true)
    core.add(c1)
    core.add(c2)
    #expect(core.shouldRunStream)
    #expect(core.effectiveFPS == .fps15)

    c1.hidden = true
    #expect(!core.shouldRunStream)
    #expect(core.effectiveFPS == nil)

    c1.hidden = false
    #expect(core.shouldRunStream)
    #expect(c2.paused)

    core.systemSuspended = true
    #expect(!core.shouldRunStream)
    core.systemSuspended = false
    #expect(core.shouldRunStream)
    #expect(c2.paused)

    // Manager integration: setAllHidden(true) stops pool demand; setAllHidden(false) & locate() restore it.
    let manager = LivePinManager()
    manager.pool = LivePinPool()
    let key = LivePinSourceKey.window(555001)
    var req = LivePinCreateRequest(kind: "window", windowID: 555001)
    req.pinWidth = 320; req.pinHeight = 200
    let p1 = manager.makePanel(request: req, sourceKey: key)
    let p2 = manager.makePanel(request: req, sourceKey: key)
    defer { manager.closeAll() }

    manager.pool.addConsumer(LivePinConsumer(id: p1.pinID, normalizedRect: .full, fps: .fps15), key: key)
    manager.pool.addConsumer(LivePinConsumer(id: p2.pinID, normalizedRect: .full, fps: .fps30), key: key)
    p2.setPaused(true)

    let group = try #require(manager.pool.group(for: key))
    #expect(group.core.shouldRunStream)

    manager.setAllHidden(true)
    #expect(p1.hiddenByToggle && !p1.acceptsFrames)
    #expect(p1.lifecycle == .live)
    #expect(p2.lifecycle == .paused)
    #expect(!group.core.shouldRunStream)

    manager.setAllHidden(false)
    #expect(!p1.hiddenByToggle && p1.acceptsFrames)
    #expect(group.core.shouldRunStream)
    #expect(group.core.consumer(id: p2.pinID)?.paused == true)

    // locate() on a single hidden pin unhides its consumer too.
    manager.setAllHidden(true)
    #expect(!group.core.shouldRunStream)
    p1.locate()
    #expect(!p1.hiddenByToggle)
    #expect(group.core.consumer(id: p1.pinID)?.hidden == false)
    #expect(group.core.shouldRunStream)
}

@MainActor @Test func livePinPoolSuspensionReasonsComposeCleanly() throws {
    let pool = LivePinPool()
    let key = LivePinSourceKey.window(555002)
    pool.addConsumer(LivePinConsumer(id: 1, normalizedRect: .full, fps: .fps15), key: key)
    let group = try #require(pool.group(for: key))
    #expect(!pool.isSystemSuspended)
    #expect(group.core.shouldRunStream)

    pool.setSuspensionReason(.screensSleep, active: true)
    pool.setSuspensionReason(.screenLocked, active: true)
    #expect(pool.isSystemSuspended)
    #expect(!group.core.shouldRunStream)

    // Screen wakes while still locked: must stay suspended.
    pool.setSuspensionReason(.screensSleep, active: false)
    #expect(pool.isSystemSuspended)
    #expect(!group.core.shouldRunStream)

    // Consumer added while suspended inherits suspension immediately.
    let key2 = LivePinSourceKey.window(555003)
    pool.addConsumer(LivePinConsumer(id: 2, normalizedRect: .full, fps: .fps30), key: key2)
    let group2 = try #require(pool.group(for: key2))
    #expect(group2.core.systemSuspended)
    #expect(!group2.core.shouldRunStream)

    // Unlock clears the final reason -> both groups resume.
    pool.setSuspensionReason(.screenLocked, active: false)
    #expect(!pool.isSystemSuspended)
    #expect(group.core.shouldRunStream)
    #expect(group2.core.shouldRunStream)
}

@Test func livePinStreamGroupThrottlesSpaceOcclusionProbeAndDisplaySourceFrame() {
    let group = LivePinStreamGroup(key: .space(spaceID: 1, x: 10, y: 20, w: 300, h: 200))
    let t0 = ContinuousClock.now
    #expect(group.shouldProbeSpaceOcclusion(now: t0, interval: .milliseconds(500)))
    #expect(!group.shouldProbeSpaceOcclusion(now: t0.advanced(by: .milliseconds(100)), interval: .milliseconds(500)))
    #expect(!group.shouldProbeSpaceOcclusion(now: t0.advanced(by: .milliseconds(499)), interval: .milliseconds(500)))
    #expect(group.shouldProbeSpaceOcclusion(now: t0.advanced(by: .milliseconds(500)), interval: .milliseconds(500)))

    let rect = CGRect(x: 10, y: 20, width: 300, height: 200)
    group.reportedWindowFrame = rect
    group.lastActualLogicalSize = CGSize(width: 310, height: 210)
    group.spaceBackingMode = .displayStream(1)
    #expect(group.actualWindowFrame == rect)
}
