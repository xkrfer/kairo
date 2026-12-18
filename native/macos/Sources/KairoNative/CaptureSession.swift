import AppKit

// Send a single bounded scroll step to the target window at (x, y). Never
// prompt for permission or scroll through a newly covering normal window.
@_cdecl("kairo_scroll_step")
public func kairo_scroll_step(_ window: UInt32, _ x: Double, _ y: Double, _ dx: Int32, _ dy: Int32) -> Int32 {
    guard window != 0, AXIsProcessTrusted(),
          dx >= -320, dy >= -320, dx <= 0, dy <= 0, (dx == 0) != (dy == 0),
          let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else { return 0 }
    let point = CGPoint(x: x, y: y)
    let ownPID = Int32(getpid())
    var matched = false
    for item in list {
        guard let pid = (item[kCGWindowOwnerPID as String] as? NSNumber)?.int32Value, pid != ownPID else { continue }
        let layer = (item[kCGWindowLayer as String] as? NSNumber)?.intValue ?? 0
        if layer != 0 { continue }
        let alpha = (item[kCGWindowAlpha as String] as? NSNumber)?.doubleValue ?? 1.0
        if alpha <= 0.01 { continue }
        guard let dict = item[kCGWindowBounds as String] as? NSDictionary,
              let bounds = CGRect(dictionaryRepresentation: dict),
              bounds.width > 0, bounds.height > 0,
              bounds.contains(point) else { continue }
        guard (item[kCGWindowNumber as String] as? NSNumber)?.uint32Value == window else { return 0 }
        matched = true
        break
    }
    guard matched, let source = CGEventSource(stateID: .hidSystemState) else { return 0 }
    source.localEventsSuppressionInterval = 0.0

    let savedCursor = CGEvent(source: nil)?.location
    let needWarp = savedCursor.map { hypot($0.x - point.x, $0.y - point.y) > 2.0 } ?? true
    if needWarp {
        CGWarpMouseCursorPosition(point)
        CGAssociateMouseAndMouseCursorPosition(1)
        usleep(8_000)
    }

    // Break larger jumps into smooth pixel micro-steps routed through WindowServer
    // so browsers, Electron apps, and AppKit scroll views all respond reliably.
    let total = max(abs(dx), abs(dy))
    let steps: Int32 = total >= 40 ? 4 : 1
    var remX = dx
    var remY = dy
    for i in 0..<steps {
        let left = steps - i
        let stepX = left == 1 ? remX : remX / left
        let stepY = left == 1 ? remY : remY / left
        remX -= stepX
        remY -= stepY
        guard let event = CGEvent(scrollWheelEvent2Source: source, units: .pixel, wheelCount: 2, wheel1: stepY, wheel2: stepX, wheel3: 0) else {
            if needWarp, let saved = savedCursor {
                CGWarpMouseCursorPosition(saved)
                CGAssociateMouseAndMouseCursorPosition(1)
            }
            return 0
        }
        event.location = point
        event.flags = []
        event.post(tap: .cgSessionEventTap)
        if i + 1 < steps {
            usleep(5_000)
        }
    }

    if needWarp, let saved = savedCursor {
        usleep(12_000)
        CGWarpMouseCursorPosition(saved)
        CGAssociateMouseAndMouseCursorPosition(1)
    }
    return 1
}

// Main-thread state shared by all display overlays in one capture session.
private var spaceObserver: NSObjectProtocol?
private var shortcutMonitor: Any?
private var borders: [NSPanel] = []

private func endSession() {
    if let observer = spaceObserver {
        NSWorkspace.shared.notificationCenter.removeObserver(observer)
        spaceObserver = nil
    }
    if let monitor = shortcutMonitor {
        NSEvent.removeMonitor(monitor)
        shortcutMonitor = nil
    }
    for panel in borders { panel.orderOut(nil) }
    borders.removeAll()
}

@_cdecl("kairo_capture_session")
public func kairo_capture_session(_ cancel: (@convention(c) () -> Void)?) {
    onMain {
        endSession()
        guard let cancel else { return }
        shortcutMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
            if event.modifierFlags.contains(.control), [123, 124, 125, 126].contains(event.keyCode) {
                return nil
            }
            return event
        }
        // System gestures can bypass a local monitor. Never carry a frozen
        // screenshot or a running stitcher into the new Space.
        spaceObserver = NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.activeSpaceDidChangeNotification, object: nil, queue: .main
        ) { _ in cancel() }
    }
}

@_cdecl("kairo_scroll_outline")
public func kairo_scroll_outline(_ window: UnsafeRawPointer, _ x: Double, _ y: Double, _ w: Double, _ h: Double) {
    onMain {
        let frame = Unmanaged<NSWindow>.fromOpaque(window).takeUnretainedValue().frame
        let rect = NSRect(x: frame.minX + x, y: frame.maxY - y - h, width: w, height: h)
        borders.append(contentsOf: outlinePanels(rect, color: .systemBlue))
    }
}

func outlinePanels(_ rect: NSRect, color: NSColor) -> [NSPanel] {
        let w = rect.width, h = rect.height
        let thickness = min(2, w, h)
        let edges = [
            NSRect(x: rect.minX, y: rect.minY, width: w, height: thickness),
            NSRect(x: rect.minX, y: rect.maxY - thickness, width: w, height: thickness),
            NSRect(x: rect.minX, y: rect.minY, width: thickness, height: h),
            NSRect(x: rect.maxX - thickness, y: rect.minY, width: thickness, height: h)
        ]
        return edges.map { edge in
            let panel = NSPanel(contentRect: edge, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
            panel.isReleasedWhenClosed = false
            panel.backgroundColor = color
            panel.hasShadow = false
            panel.ignoresMouseEvents = true
            panel.hidesOnDeactivate = false
            panel.level = .screenSaver
            panel.collectionBehavior = [.fullScreenAuxiliary, .transient, .ignoresCycle]
            panel.animationBehavior = .none
            panel.orderFrontRegardless()
            return panel
        }
}
