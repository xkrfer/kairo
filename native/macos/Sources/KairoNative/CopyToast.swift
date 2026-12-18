import AppKit

// Only accessed on the main queue. A new confirmation replaces the previous one.
private var copyToast: NSPanel?

@_cdecl("kairo_show_copy_toast")
public func kairo_show_copy_toast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?) {
    showToast(displayID, message, warning: false)
}

@_cdecl("kairo_show_warning_toast")
public func kairo_show_warning_toast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?) {
    showToast(displayID, message, warning: true)
}

private func showToast(_ displayID: UInt32, _ message: UnsafePointer<CChar>?, warning: Bool) {
    guard let message, let text = String(validatingUTF8: message), !text.isEmpty else { return }
    DispatchQueue.main.async {
        let display = NSScreen.screens.first {
            ($0.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value == displayID
        }
        guard let screen = display ?? NSScreen.main else { return }
        copyToast?.orderOut(nil)

        let label = NSTextField(labelWithString: text)
        label.font = .systemFont(ofSize: 13, weight: .medium)
        label.textColor = .labelColor
        label.sizeToFit()
        let symbol = warning ? "exclamationmark.triangle.fill" : "checkmark.circle.fill"
        let icon = NSImageView(image: NSImage(systemSymbolName: symbol, accessibilityDescription: nil) ?? NSImage())
        icon.contentTintColor = warning ? .systemOrange : .systemGreen
        icon.frame = NSRect(x: 14, y: 10, width: 18, height: 18)
        label.setFrameOrigin(NSPoint(x: 39, y: floor((38 - label.frame.height) / 2)))

        let width = ceil(label.frame.maxX) + 16
        let area = screen.visibleFrame
        let height: CGFloat = 38
        let frame = NSRect(x: round(area.midX - width / 2), y: area.maxY - 16 - height, width: width, height: height)
        let panel = NSPanel(contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.ignoresMouseEvents = true
        panel.hidesOnDeactivate = false
        panel.level = .statusBar
        panel.collectionBehavior = [.transient, .ignoresCycle, .fullScreenAuxiliary]
        panel.animationBehavior = .none

        let background = NSVisualEffectView(frame: NSRect(origin: .zero, size: frame.size))
        background.material = .popover
        background.state = .active
        background.wantsLayer = true
        background.layer?.cornerRadius = 19
        background.layer?.masksToBounds = true
        background.addSubview(icon)
        background.addSubview(label)
        panel.contentView = background
        copyToast = panel
        panel.orderFrontRegardless()

        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak panel] in
            guard let panel, copyToast === panel else { return }
            panel.orderOut(nil)
            copyToast = nil
        }
    }
}

// ScreenCaptureKit can include a previous confirmation on rapid captures.
@MainActor func copyToastWindowID() -> CGWindowID? {
    guard let panel = copyToast else { return nil }
    return CGWindowID(panel.windowNumber)
}
